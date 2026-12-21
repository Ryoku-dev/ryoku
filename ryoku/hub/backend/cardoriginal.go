package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"hash/crc32"
	"image"
)

// A private, unsafe-to-copy PNG chunk immediately before IEND authenticates
// the encoded file. Pixel signatures alone survive a lossless screen capture.
const (
	pngProofDomain = "ryoku-playable-png-v1"
	pngProofType   = "ryOK"
	pngProofSize   = 12 + ed25519.SignatureSize
	pngEnd         = "\x00\x00\x00\x00IEND\xae\x42\x60\x82"
)

func hasPNGProof(raw []byte) bool {
	start := len(raw) - len(pngEnd) - pngProofSize
	return start >= 8 && string(raw[start+4:start+8]) == pngProofType
}

func verifyPNGProof(raw, device []byte) error {
	if !hasPNGProof(raw) {
		return errOriginalRequired
	}
	end := len(raw) - len(pngEnd)
	start := end - pngProofSize
	chunk := raw[start:end]
	if !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) || string(raw[end:]) != pngEnd ||
		binary.BigEndian.Uint32(chunk) != ed25519.SignatureSize ||
		binary.BigEndian.Uint32(chunk[len(chunk)-4:]) != crc32.ChecksumIEEE(chunk[4:len(chunk)-4]) {
		return errStickerSignature
	}
	digest := sha256.New()
	digest.Write(raw[:start])
	digest.Write(raw[end:])
	if !verifyDomain(device, pngProofDomain, digest.Sum(nil), chunk[8:len(chunk)-4]) {
		return errStickerSignature
	}
	return nil
}

func writePlayablePNG(img image.Image, dst string, media cardMedia) error {
	raw, err := pngBytes(img)
	if err != nil {
		return err
	}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		return err
	}
	defer clear(seed)
	if len(media.body) != 0 {
		packet, err := readMatrix(img)
		if err != nil {
			return err
		}
		proof := signDomain(seed, media.domain(), mediaPayload(packet, media.body))
		media.body = append(proof, media.body...)
		raw = media.embed(raw)
	}
	if len(raw)+pngProofSize > maxPictureBytes {
		return errPictureTooLarge
	}
	digest := sha256.Sum256(raw)
	start := len(raw) - len(pngEnd)
	out := binary.BigEndian.AppendUint32(raw[:start], ed25519.SignatureSize)
	out = append(out, pngProofType...)
	out = append(out, signDomain(seed, pngProofDomain, digest[:])...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start+4:]))
	out = append(out, pngEnd...)
	if dst == "--copy" || dst == "--copy-file" {
		// Image clipboards and chat previews often re-encode the pixels.
		return copyCardFile("Ryoku-"+rand.Text()+".png", out)
	}
	return atomicWrite(dst, out, 0600)
}
