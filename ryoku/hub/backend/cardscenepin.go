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

// The regular scene reader uses blue bits. A badge holder also signs the
// complete print, including that scene, using the low red bit of the first
// 512 opaque pixels. No role, certificate or key comes from the picture.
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

func mountScenePin(img image.Image, b badgeInfo) {
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		return
	}
	defer clear(seed)
	n, ok := img.(*image.NRGBA)
	if !ok || scenePinBits(n, nil) == nil {
		return
	}
	scenePinBits(n, signDomain(seed, scenePinDomain, scenePinPayload(n, b.ID)))
}

// Only the current verified team list can supply a pin. Recheck the actual
// pixels and sidecar on refresh, including when a signed record also exists.
func verifiedScenePin(entry binderCard, b badgeInfo) *badgeView {
	if entry.Scene == nil || !validPictureRev(entry.PrintRev) || !validCardID(entry.ID) || b.CardID != entry.ID {
		return nil
	}
	raw, err := readPictureFile(filepath.Join(cardsDir(), entry.ID+".png"))
	if err != nil || pictureRev(raw) != entry.PrintRev {
		return nil
	}
	img, err := decodePicture(raw)
	if err != nil {
		return nil
	}
	n := studioNRGBA(img)
	sig := scenePinBits(n, nil)
	if !verifyDomain(b.device, scenePinDomain, scenePinPayload(n, b.ID), sig) {
		return nil
	}
	d, scene, art, err := readScenePrint(img)
	expected, levelErr := decodeLevels(entry.Levels)
	if err != nil || levelErr != nil || d != expected || d.cardID != cardID(b.device) || !reflect.DeepEqual(scene, entry.Scene) {
		return nil
	}
	if len(art) > 0 {
		stored, err := readBoundedFile(filepath.Join(cardsDir(), entry.ID+".scene.png"), maxSceneArtBytes)
		if err != nil || !bytes.Equal(art, stored) || pictureRev(art) != entry.SceneArtRev {
			return nil
		}
	} else if entry.SceneArtRev != "" {
		return nil
	}
	return badgeViewFor(b, false)
}
