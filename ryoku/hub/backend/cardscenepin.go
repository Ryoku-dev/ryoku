package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"image"
	"path/filepath"
	"reflect"
)

const scenePinDomain = "ryoku-scene-pin-v1"

// The regular scene reader uses blue bits. Signed prints use the low red
// bit of the first 512 opaque pixels for a signature over the complete
// print. An empty badge ID binds a scene only to its owner's device.
// No role, certificate or public key comes from the picture.
func scenePinBits(img *image.NRGBA, replace []byte) []byte {
	sig := make([]byte, ed25519.SignatureSize)
	bit := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] != 255 {
			continue
		}
		sig[bit/8] |= (img.Pix[i] & 1) << uint(bit%8)
		img.Pix[i] &= 0xfe
		if replace != nil {
			img.Pix[i] |= (replace[bit/8] >> uint(bit%8)) & 1
		}
		bit++
		if bit == len(sig)*8 {
			return sig
		}
	}
	return nil
}

func scenePinPayload(img *image.NRGBA, badgeID string) []byte {
	payload := appendPrefixed(nil, badgeID)
	payload = binary.BigEndian.AppendUint32(payload, uint32(img.Rect.Dx()))
	payload = binary.BigEndian.AppendUint32(payload, uint32(img.Rect.Dy()))
	digest := sha256.Sum256(img.Pix)
	return append(payload, digest[:]...)
}

func signScenePrint(img image.Image, badgeID string) {
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		return
	}
	defer clear(seed)
	n, ok := img.(*image.NRGBA)
	if !ok || scenePinBits(n, nil) == nil {
		return
	}
	scenePinBits(n, signDomain(seed, scenePinDomain, scenePinPayload(n, badgeID)))
}

// Only the current verified team list can supply a pin. Recheck the actual
// pixels and sidecar on refresh, including when a signed record also exists.
func verifiedScenePin(entry binderCard, b badgeInfo) *badgeView {
	if b.ID == "" || b.CardID != entry.ID || !verifiedScenePrint(entry, b.device, b.ID) {
		return nil
	}
	return badgeViewFor(b, false)
}

func validSceneSignature(img image.Image, device []byte, badgeID string) bool {
	n := studioNRGBA(img)
	sig := scenePinBits(n, nil)
	if sig == nil {
		return false
	}
	defer scenePinBits(n, sig)
	return verifyDomain(device, scenePinDomain, scenePinPayload(n, badgeID), sig)
}

func verifiedScenePrint(entry binderCard, device []byte, badgeID string) bool {
	if entry.Scene == nil || !validPictureRev(entry.PrintRev) || len(device) != ed25519.PublicKeySize || cardIDText(device) != entry.ID {
		return false
	}
	raw, err := readPictureFile(filepath.Join(cardsDir(), entry.ID+".png"))
	if err != nil || pictureRev(raw) != entry.PrintRev {
		return false
	}
	img, err := decodePicture(raw)
	if err != nil {
		return false
	}
	magic := sceneMagic
	if entry.SceneSticker {
		magic = signedSceneMagic
	}
	d, scene, art, err := readSceneVersion(img, magic, &playableSticker{device: device, badgeID: badgeID})
	expected, levelErr := decodeLevels(entry.Levels)
	if err != nil || levelErr != nil || d != expected || d.cardID != cardID(device) || !reflect.DeepEqual(scene, entry.Scene) {
		return false
	}
	if len(art) > 0 {
		stored, err := readBoundedFile(filepath.Join(cardsDir(), entry.ID+".scene.png"), maxSceneArtBytes)
		if err != nil || !bytes.Equal(art, stored) || pictureRev(art) != entry.SceneArtRev {
			return false
		}
	} else if entry.SceneArtRev != "" {
		return false
	}
	return true
}

func appendPrefixed(out []byte, s string) []byte {
	return append(binary.BigEndian.AppendUint16(out, uint16(len(s))), s...)
}
