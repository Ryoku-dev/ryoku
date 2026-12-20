package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/draw"
)

// A portable card is a regular, lossless PNG. Clipboards often strip ancillary
// chunks, so use one low blue bit per opaque pixel. Keep the visible sticker
// reader independent for pictures that have been resized or recompressed.
const (
	sceneMagic            = "RYSC\x01"
	signedSceneMagic      = "RYSC\x02"
	sceneHeader           = len(sceneMagic) + 2 + 4
	maxSceneArtBytes      = 224 << 10
	maxSceneSettingsBytes = 40 << 10
)

type sceneEnvelope struct {
	Code  []byte      `json:"code"`
	Scene studioScene `json:"scene"`
}

var errScenePrint = errors.New("damaged or unsupported interactive card. Send the original PNG or .ryokucard")

// Only a flattened PNG of the visible overlay can accompany a preset.
// Pass it through the same media worker as the outer print, in both directions.
func sceneArtwork(raw []byte, scene studioScene) ([]byte, error) {
	if len(raw) == 0 && scene.LoopMS == 0 && scene.Parallax == nil {
		return nil, nil
	}
	if len(raw) > maxSceneArtBytes || len(raw) < 24 || !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) || !sceneArtSize(int(binary.BigEndian.Uint32(raw[16:])), int(binary.BigEndian.Uint32(raw[20:])), scene) {
		return nil, errScenePrint
	}
	art, err := inspectMedia(context.Background(), raw, false)
	if err != nil {
		return nil, fmt.Errorf("scene overlay: %w", err)
	}
	if art.Extension != "png" || art.Frames != 1 || !sceneArtSize(art.Width, art.Height, scene) || len(art.Poster) > maxSceneArtBytes {
		return nil, errScenePrint
	}
	return art.Poster, nil
}

func attachScenePrint(img image.Image, levels [][]int, scene studioScene, overlayBytes ...[]byte) (image.Image, error) {
	if len(overlayBytes) > 1 {
		return nil, errScenePrint
	}
	var overlay []byte
	if len(overlayBytes) == 1 {
		overlay = overlayBytes[0]
	}
	art, err := sceneArtwork(overlay, scene)
	if err != nil {
		return nil, err
	}
	return attachSceneVersion(img, levels, scene, sceneMagic, art)
}

func attachSceneVersion(img image.Image, levels [][]int, scene studioScene, magic string, art []byte) (image.Image, error) {
	if img == nil || !validPictureSize(img.Bounds().Dx(), img.Bounds().Dy()) || scene.Preset == "" || !scene.Sticker.Enabled {
		return nil, errScenePrint
	}
	if err := validateStudioScene(scene); err != nil {
		return nil, err
	}
	d, err := decodeLevels(levels)
	if err != nil {
		return nil, err
	}
	meta, err := json.Marshal(sceneEnvelope{Code: d.bytes(), Scene: scene})
	if err != nil || len(meta) > maxSceneSettingsBytes {
		return nil, errScenePrint
	}
	payload := binary.BigEndian.AppendUint16([]byte(magic), uint16(len(meta)))
	payload = binary.BigEndian.AppendUint32(payload, uint32(len(art)))
	payload = append(payload, meta...)
	payload = append(payload, art...)
	payload = binary.BigEndian.AppendUint32(payload, crc32.ChecksumIEEE(payload))
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	bit := 0
	for i := 2; i < len(out.Pix); i += 4 {
		if out.Pix[i+1] != 255 {
			continue
		}
		out.Pix[i] = out.Pix[i]&0xfe | (payload[bit/8]>>uint(bit%8))&1
		bit++
		if bit == len(payload)*8 {
			return out, nil
		}
	}
	return nil, errors.New("use a smaller overlay or fill the background to leave enough opaque pixels for this card")
}

// Read the small header first. The cap on pixels inspected also bounds work
// when an image contains no opaque pixels.
func readScenePrint(img image.Image) (codedDesign, *studioScene, []byte, error) {
	return readSceneVersion(img, sceneMagic, nil)
}

func readSceneVersion(img image.Image, magic string, auth *playableSticker) (codedDesign, *studioScene, []byte, error) {
	b := img.Bounds()
	frame := make([]byte, sceneHeader)
	bit, metaLen, artLen := 0, 0, 0
	for i := 0; i < min(b.Dx()*b.Dy(), maxPicturePixels); i++ {
		_, _, blue, alpha := img.At(b.Min.X+i%b.Dx(), b.Min.Y+i/b.Dx()).RGBA()
		if alpha != 0xffff {
			continue
		}
		frame[bit/8] |= byte(blue>>8&1) << uint(bit%8)
		bit++
		if bit == len(sceneMagic)*8 && string(frame[:len(sceneMagic)]) != magic {
			// Never fall through from a recognized signed print to the legacy reader.
			if string(frame[:len(sceneMagic)]) == signedSceneMagic {
				return codedDesign{}, nil, nil, errStickerSignature
			}
			if string(frame[:4]) == "RYSC" {
				return codedDesign{}, nil, nil, errScenePrint
			}
			return codedDesign{}, nil, nil, nil
		}
		if bit == sceneHeader*8 {
			// Before allocating for a payload, parsing JSON or inspecting its
			// artwork, authenticate the exact pixels of a signed original.
			if magic == signedSceneMagic && auth == nil || auth != nil && !validSceneSignature(img, auth.device, auth.badgeID) {
				return codedDesign{}, nil, nil, errStickerSignature
			}
			metaLen = int(binary.BigEndian.Uint16(frame[len(sceneMagic):]))
			artLen = int(binary.BigEndian.Uint32(frame[len(sceneMagic)+2:]))
			if metaLen == 0 || metaLen > maxSceneSettingsBytes || artLen < 0 || artLen > maxSceneArtBytes {
				return codedDesign{}, nil, nil, errScenePrint
			}
			frame = append(frame, make([]byte, metaLen+artLen+4)...)
		}
		if bit == len(frame)*8 {
			break
		}
	}
	if bit < len(sceneMagic)*8 {
		return codedDesign{}, nil, nil, nil
	}
	if bit != len(frame)*8 || crc32.ChecksumIEEE(frame[:len(frame)-4]) != binary.BigEndian.Uint32(frame[len(frame)-4:]) {
		return codedDesign{}, nil, nil, errScenePrint
	}
	var envelope sceneEnvelope
	raw := frame[sceneHeader : sceneHeader+metaLen]
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return codedDesign{}, nil, nil, errScenePrint
	}
	// No unrecognized fields, duplicate keys, paths or code from a project.
	canonical, err := json.Marshal(envelope)
	if err != nil || !bytes.Equal(raw, canonical) || envelope.Scene.Preset == "" || !envelope.Scene.Sticker.Enabled || validateStudioScene(envelope.Scene) != nil {
		return codedDesign{}, nil, nil, errScenePrint
	}
	d, err := parseDesign(envelope.Code)
	if err != nil {
		return codedDesign{}, nil, nil, errScenePrint
	}
	// Check wire bytes before the recipient's PNG encoder can change
	// their representation. Only the worker's cleaned image goes to disk.
	overlay := frame[sceneHeader+metaLen : len(frame)-4]
	if auth != nil && len(auth.digest) != 0 && !bytes.Equal(sceneDigest(d, envelope.Scene, overlay), auth.digest) {
		return codedDesign{}, nil, nil, errStickerSignature
	}
	art, err := sceneArtwork(overlay, envelope.Scene)
	if err != nil {
		return codedDesign{}, nil, nil, err
	}
	return d, &envelope.Scene, art, nil
}

func readSharedPrint(img image.Image) (codedDesign, bool, *studioScene, []byte, error) {
	gift, err := openCardImage(nil, img)
	return gift.design, gift.sticker, gift.scene, gift.art, err
}

func readLegacyPrint(img image.Image) (codedDesign, bool, *studioScene, []byte, error) {
	visible, sticker, err := readVisibleCard(img)
	if err != nil && !errors.Is(err, errNoCardCode) && !errors.Is(err, errSmallCardCode) {
		return codedDesign{}, false, nil, nil, err
	}
	d, scene, art, e := readScenePrint(img)
	if e != nil {
		return codedDesign{}, false, nil, nil, e
	}
	if scene == nil {
		return visible, sticker, nil, nil, err
	}
	if err == nil && d != visible {
		return codedDesign{}, false, nil, nil, errMultipleCards
	}
	return d, true, scene, art, nil
}
