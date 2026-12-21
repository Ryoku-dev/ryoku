package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"image"
	"path/filepath"
	"reflect"
)

const (
	photoRecipe         = 0x20
	playableDomain      = "ryoku-playable-sticker-v1"
	legacyPlayableMagic = "RYM\x01"
	playableMagic       = "RYM\x02"
)

var (
	errStickerSignature = errors.New("the Ryoku sticker or its original picture failed verification. Ask for the original PNG or GIF")
	errOriginalRequired = errors.New("This copy is missing the original Ryoku file signature. Ask for the original PNG or GIF as a file.")
)

func hasPlayableMagic(raw []byte) bool {
	return bytes.HasPrefix(raw, []byte(playableMagic)) || bytes.HasPrefix(raw, []byte(legacyPlayableMagic))
}

// The embedded key identifies a device only. Team badges and reviewed designs
// still require their respective external trust roots. No URLs or instructions
// are interpreted from a sticker, even when its sender has signed it.
type playableSticker struct {
	device  []byte
	badgeID string
	design  codedDesign
	digest  []byte
	recipe  []byte
}

func sceneDigest(d codedDesign, scene studioScene, art []byte) []byte {
	meta, _ := json.Marshal(sceneEnvelope{Code: d.bytes(), Scene: scene})
	sum := sha256.New()
	sum.Write(meta)
	sum.Write(art)
	return sum.Sum(nil)
}

func sceneRecipe(scene studioScene, art []byte) []byte {
	// Exact bundled vector templates have a local renderer. Their captured
	// atlas is an optional fallback. Never omit a user's own visible layers.
	if len(art) != 0 && scene.Builtin == "" {
		return nil
	}
	recipe, err := compactScene(scene)
	if err != nil {
		return nil
	}
	return recipe
}

func stickerPacket(seed []byte, badgeID string, d codedDesign, scene studioScene, art, poster []byte) ([]byte, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, errStickerSignature
	}
	pub := badgeDevicePublic(seed)
	if d.cardID != cardID(pub) || d.kind != 2 || d.gallerySrc != "" || badgeID != "" && !validCardID(badgeID) {
		return nil, errStickerSignature
	}
	code := d.bytes()
	data := append([]byte(playableMagic), pub...)
	data = append(data, byte(len(badgeID)))
	data = append(data, badgeID...)
	data = append(data, byte(len(code)))
	data = append(data, code...)
	data = append(data, sceneDigest(d, scene, art)...)
	recipe := sceneRecipe(scene, art)
	if scene.Preset == "print" && scene.Builtin == "" && len(recipe) > 0 {
		// Two photos can have identical filters and no separate artwork.
		// Distinguish their editions without trusting pixels from a chat copy.
		id := sha256.Sum256(poster)
		data = append(data, photoRecipe)
		data = append(data, id[:8]...)
	}
	data = append(data, recipe...)
	packet := append(data, signDomain(seed, playableDomain, data)...)
	if len(packet) > matrixCapacity {
		return nil, errScenePrint
	}
	return packet, nil
}

func parseStickerPacket(raw []byte) (playableSticker, error) {
	const header = len(playableMagic) + ed25519.PublicKeySize
	if len(raw) < header+2+sha256.Size+ed25519.SignatureSize || len(raw) > matrixCapacity || !hasPlayableMagic(raw) {
		return playableSticker{}, errStickerSignature
	}
	pub := raw[len(playableMagic):header]
	end := len(raw) - ed25519.SignatureSize
	if !verifyDomain(pub, playableDomain, raw[:end], raw[end:]) {
		return playableSticker{}, errStickerSignature
	}
	fields := raw[header:end]
	n := int(fields[0])
	if n != 0 && n != 16 || len(fields) < 2+n+sha256.Size {
		return playableSticker{}, errStickerSignature
	}
	badge := string(fields[1 : 1+n])
	if badge != "" && !validCardID(badge) {
		return playableSticker{}, errStickerSignature
	}
	size := int(fields[1+n])
	fields = fields[2+n:]
	if size+sha256.Size > len(fields) {
		return playableSticker{}, errStickerSignature
	}
	d, err := parseDesign(fields[:size])
	if err != nil || d.kind != 2 || d.gallerySrc != "" || !bytes.Equal(d.bytes(), fields[:size]) || d.cardID != cardID(pub) {
		return playableSticker{}, errStickerSignature
	}
	recipe := fields[size+sha256.Size:]
	if len(recipe) > 0 {
		photo := recipe[0] == photoRecipe
		if photo {
			if len(recipe) < 9 {
				return playableSticker{}, errStickerSignature
			}
			recipe = recipe[9:]
		}
		spec, e := parseCompactScene(recipe)
		if e != nil || photo != (spec.Preset == "print" && spec.Builtin == "") {
			return playableSticker{}, errStickerSignature
		}
	}
	return playableSticker{pub, badge, d, fields[size : size+sha256.Size], recipe}, nil
}

func signPlayableImage(img image.Image, levels [][]int, scene studioScene, art []byte, badgeID string) (image.Image, error) {
	d, err := decodeLevels(levels)
	if err != nil {
		return nil, err
	}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	art, err = sceneArtwork(art, scene)
	if err != nil {
		return nil, err
	}
	base := studioNRGBA(img)
	packet, err := stickerPacket(seed, badgeID, d, scene, art, base.Pix)
	if err != nil {
		return nil, err
	}
	if err = paintMatrix(base, packet, matrixStyle(scene)); err != nil {
		return nil, err
	}
	full, err := attachSceneVersion(base, levels, scene, signedSceneMagic, art)
	if err != nil {
		return nil, err
	}
	n := studioNRGBA(full)
	if scenePinBits(n, nil) == nil {
		return nil, errScenePrint
	}
	scenePinBits(n, signDomain(seed, scenePinDomain, scenePinPayload(n, badgeID)))
	// Reject ambiguous layouts before the user sends the image.
	gift, err := readCardImage(nil, n, true)
	if err != nil {
		return nil, err
	}
	if !gift.full || !bytes.Equal(gift.packet, packet) {
		return nil, errStickerSignature
	}
	return n, nil
}

type cardImage struct {
	img     image.Image
	design  codedDesign
	sticker bool
	scene   *studioScene
	art     []byte
	media   cardMedia // signed clip, carried once in the print
	packet  []byte
	full    bool
}

func openCardImage(raw []byte, img image.Image) (cardImage, error) {
	return readCardImage(raw, img, false)
}

// Only local render checks and Binder's normalized archive have no original
// container. Imports (including manual scans) must authenticate the file.
func readCardImage(raw []byte, img image.Image, local bool) (cardImage, error) {
	gift := cardImage{img: img}
	packet, err := readMatrix(img)
	hasPrint := hasGIFPrint(raw)
	if errors.Is(err, errNoMatrix) && !hasPrint && !hasPNGProof(raw) {
		gift.design, gift.sticker, gift.scene, gift.art, err = readLegacyPrint(img)
		return gift, err
	}
	if err != nil {
		return cardImage{}, errStickerSignature
	}
	s, err := parseStickerPacket(packet)
	if err != nil {
		return cardImage{}, err
	}
	legacy := bytes.HasPrefix(packet, []byte(legacyPlayableMagic))
	if !local && !hasPrint {
		if !legacy || hasPNGProof(raw) {
			if err := verifyPNGProof(raw, s.device); err != nil {
				return cardImage{}, err
			}
		} else if !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
			return cardImage{}, errOriginalRequired
		}
	}
	if _, _, e := readVisibleCard(img); !errors.Is(e, errNoCardCode) && !errors.Is(e, errSmallCardCode) {
		return cardImage{}, errMultipleCards
	}
	if hasPrint {
		companion, e := gifPrint(raw, s.device)
		if e != nil {
			return cardImage{}, e
		}
		img, err = decodePicture(companion)
		if err != nil {
			return cardImage{}, errStickerSignature
		}
		raw = companion
		inner, e := readMatrix(img)
		if e != nil || !bytes.Equal(packet, inner) {
			return cardImage{}, errStickerSignature
		}
		if _, _, e := readVisibleCard(img); !errors.Is(e, errNoCardCode) && !errors.Is(e, errSmallCardCode) {
			return cardImage{}, errMultipleCards
		}
	}
	gift = cardImage{img: img, design: s.design, sticker: true, packet: packet}
	d, scene, art, err := readSceneVersion(img, signedSceneMagic, &s)
	if err != nil {
		return cardImage{}, errStickerSignature
	}
	if scene == nil {
		// A previously collected v1 frame can reopen offline. A sticker on
		// its own no longer authorizes a new import, even with a valid recipe.
		if !local || !legacy || len(s.recipe) == 0 {
			return cardImage{}, errOriginalRequired
		}
		spec, err := parseCompactScene(s.recipe)
		if err != nil {
			return cardImage{}, errStickerSignature
		}
		gift.scene = &spec
		return gift, nil
	}
	// Early signed photo prints carried the complete authenticated body
	// without a compact recipe. Verify any recipe that does accompany it.
	if d != s.design || len(s.recipe) > 0 && !bytes.Equal(sceneRecipe(*scene, art), s.recipe) {
		return cardImage{}, errStickerSignature
	}
	gift.scene, gift.art, gift.full = scene, art, true
	gift.media, err = readCardMedia(raw, packet, s.device)
	if gift.media.kind == videoChunk && (hasPrint || !videoScene(scene) || len(art) > 0) {
		return cardImage{}, errStickerSignature
	}
	if err != nil {
		return cardImage{}, err
	}
	return gift, nil
}

// Re-check the signed settings on every Binder read without decoding every
// full-size picture. A badge additionally requires independently verified pixels.
func storedStickerMatches(entry binderCard, art []byte) bool {
	s, err := parseStickerPacket(entry.StickerProof)
	if err != nil || !entry.SceneSticker || entry.Scene == nil {
		return false
	}
	d, err := decodeLevels(entry.Levels)
	if err != nil || d != s.design || entry.ID != cardIDText(s.device) {
		return false
	}
	if bytes.Equal(s.digest, sceneDigest(d, *entry.Scene, art)) {
		return true
	}
	if len(art) > 0 {
		// A different PNG encoder may have produced equivalent clean art.
		// Only accept it if the exact signed print normalizes to these bytes.
		old, ok := previousSticker(filepath.Join(cardsDir(), entry.ID+".png"), entry.PrintRev, entry.StickerProof)
		return ok && old.full && reflect.DeepEqual(old.scene, entry.Scene) && bytes.Equal(art, old.art)
	}
	if bytes.HasPrefix(entry.StickerProof, []byte(legacyPlayableMagic)) {
		spec, err := parseCompactScene(s.recipe)
		return err == nil && reflect.DeepEqual(spec, *entry.Scene)
	}
	return false
}

func previousSticker(path, rev string, packet []byte) (cardImage, bool) {
	raw, err := readPictureFile(path)
	if err != nil || pictureRev(raw) != rev {
		return cardImage{}, false
	}
	img, err := decodePicture(raw)
	if err != nil {
		return cardImage{}, false
	}
	old, err := readCardImage(nil, img, true)
	return old, err == nil && bytes.Equal(old.packet, packet)
}
