package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"image"
)

// A GIF application block immediately after the global colour table carries the
// same signed print as the still export. Never search for arbitrary metadata,
// invoke an external handler, or recursively open another animation.
const gifPrintID = "\x21\xff\x0bRYOKUPNG001"

func gifPrintStart(raw []byte) int {
	if len(raw) < 13 || string(raw[:6]) != "GIF89a" {
		return 0
	}
	pos := 13
	if raw[10]&0x80 != 0 {
		pos += 3 << (1 + int(raw[10]&7))
	}
	if pos > len(raw) {
		return 0
	}
	return pos
}

const gifDomain = "ryoku-playable-gif-v1"

// The first frame identifies the device. Bind every byte of the original
// animation and its playable print, including frames Binder never decodes.
func gifPayload(before, after, print []byte) []byte {
	animation := sha256.New()
	animation.Write(before)
	animation.Write(after)
	poster := sha256.Sum256(print)
	return append(animation.Sum(nil), poster[:]...)
}

func hasGIFPrint(raw []byte) bool {
	start := gifPrintStart(raw)
	return start != 0 && bytes.HasPrefix(raw[start:], []byte(gifPrintID))
}

func embedGIFPrint(gif, print []byte) ([]byte, error) {
	start := gifPrintStart(gif)
	if start == 0 || len(print) == 0 || len(print) > movingCardBytes {
		return nil, errScenePrint
	}
	size := len(gif) + len(gifPrintID) + 1 + ed25519.SignatureSize + len(print) + (len(print)+254)/255 + 1
	if size > movingCardBytes {
		return nil, errPictureTooLarge
	}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	sig := signDomain(seed, gifDomain, gifPayload(gif, nil, print))
	out := make([]byte, 0, size)
	out = append(out, gif[:start]...)
	out = append(out, gifPrintID...)
	out = append(out, ed25519.SignatureSize)
	out = append(out, sig...)
	for len(print) > 0 {
		n := min(len(print), 255)
		out = append(out, byte(n))
		out = append(out, print[:n]...)
		print = print[n:]
	}
	out = append(out, 0)
	return append(out, gif[start:]...), nil
}

func gifPrint(raw, device []byte) ([]byte, error) {
	start := gifPrintStart(raw)
	if !hasGIFPrint(raw) || len(raw) > movingCardBytes {
		return nil, errStickerSignature
	}
	data := raw[start+len(gifPrintID):]
	if len(data) < 1+ed25519.SignatureSize || data[0] != ed25519.SignatureSize {
		return nil, errStickerSignature
	}
	sig := data[1 : 1+ed25519.SignatureSize]
	data = data[1+ed25519.SignatureSize:]
	var print []byte
	for len(data) > 0 {
		size := int(data[0])
		data = data[1:]
		if size == 0 {
			if !bytes.HasPrefix(print, []byte("\x89PNG\r\n\x1a\n")) || bytes.HasPrefix(data, []byte(gifPrintID)) {
				return nil, errStickerSignature
			}
			if !verifyDomain(device, gifDomain, gifPayload(raw[:start], data, print), sig) {
				return nil, errStickerSignature
			}
			return print, nil
		}
		if size > len(data) || len(print)+size > movingCardBytes || size < 255 && (size == len(data) || data[size] != 0) {
			return nil, errStickerSignature
		}
		print = append(print, data[:size]...)
		data = data[size:]
	}
	return nil, errStickerSignature
}

func stampMovingFrames(path string, frames [][]byte, w, h int) ([]byte, error) {
	raw, err := readPictureFile(path)
	if err != nil {
		return nil, err
	}
	img, err := decodePicture(raw)
	if err != nil {
		return nil, err
	}
	gift, err := openCardImage(raw, img)
	if err != nil {
		return nil, err
	}
	id, err := ownCardID()
	if err != nil {
		return nil, err
	}
	if !gift.full || gift.design.cardID != id || gift.media.kind == videoChunk {
		return nil, errStickerSignature
	}
	for _, pix := range frames {
		frame := &image.NRGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
		if err = paintMatrix(frame, gift.packet, matrixStyle(*gift.scene)); err != nil {
			return nil, err
		}
	}
	print, err := pngBytes(img)
	if err != nil {
		return nil, err
	}
	return gift.media.embed(print), nil
}
