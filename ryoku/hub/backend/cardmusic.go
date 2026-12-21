package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"path/filepath"
)

const (
	musicDomain = "ryoku-playable-audio-v1"
	musicChunk  = "ryMU"
	afterIHDR   = 8 + 12 + 13
)

// The outer PNG/GIF proof authenticates the original file. This second
// signature binds the clip to its sticker after Binder normalizes the print.
func musicPayload(packet, clip []byte) []byte {
	digest := sha256.Sum256(clip)
	return append(bytes.Clone(packet), digest[:]...)
}

// Only called on fresh pngBytes output. The GIF carries this same print once.
func withMusic(raw, music []byte) []byte {
	if len(music) == 0 {
		return raw
	}
	out := make([]byte, 0, len(raw)+len(music)+12)
	out = append(out, raw[:afterIHDR]...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(music)))
	out = append(out, musicChunk...)
	out = append(out, music...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[afterIHDR+4:]))
	return append(out, raw[afterIHDR:]...)
}

func readCardMusic(raw, packet, device []byte) ([]byte, error) {
	if len(raw) < afterIHDR+8 || string(raw[afterIHDR+4:afterIHDR+8]) != musicChunk {
		return nil, nil
	}
	chunk := raw[afterIHDR:]
	n := binary.BigEndian.Uint32(chunk)
	if !bytes.HasPrefix(packet, []byte(playableMagic)) || n <= ed25519.SignatureSize ||
		n > maxMusicBytes+ed25519.SignatureSize || int(n)+12 > len(chunk) ||
		crc32.ChecksumIEEE(chunk[4:8+n]) != binary.BigEndian.Uint32(chunk[8+n:]) {
		return nil, errStickerSignature
	}
	body := chunk[8 : 8+n]
	clip := body[ed25519.SignatureSize:]
	if !verifyDomain(device, musicDomain, musicPayload(packet, clip), body[:ed25519.SignatureSize]) {
		return nil, errStickerSignature
	}
	// Keep the media decoder off the import/list path. Only the explicit
	// play action below ever turns another user's clip into playable PCM.
	if err := musicClipShape(clip); err != nil {
		return nil, err
	}
	return body, nil
}

func playCardMusic(id, rev string) (string, error) {
	unavailable := errors.New("this card's music is missing or has changed")
	if !validCardID(id) || !validPictureRev(rev) {
		return "", unavailable
	}
	var entry binderCard
	base := filepath.Join(cardsDir(), id)
	meta, err := readBoundedFile(base+".json", 96<<10)
	if err != nil || json.Unmarshal(meta, &entry) != nil || entry.ID != id || !entry.SceneSticker ||
		entry.MusicRev != rev || !validPictureRev(entry.PrintRev) {
		return "", unavailable
	}
	raw, err := readPictureFile(base + ".png")
	if err != nil || pictureRev(raw) != entry.PrintRev {
		return "", unavailable
	}
	img, err := decodePicture(raw)
	if err != nil {
		return "", unavailable
	}
	gift, err := readCardImage(raw, img, true)
	if err != nil || !gift.full || len(gift.music) == 0 || pictureRev(gift.music) != rev ||
		!bytes.Equal(entry.StickerProof, gift.packet) || hex.EncodeToString(gift.design.cardID[:]) != id {
		return "", unavailable
	}
	wave, err := musicWave(gift.music[ed25519.SignatureSize:])
	if err != nil {
		return "", err
	}
	cache, err := teamCacheDir()
	if err != nil {
		return "", err
	}
	if err := removePrefixed(cache, "card-audio-"); err != nil {
		return "", err
	}
	path := filepath.Join(cache, "card-audio-"+id+"-"+rev+".wav")
	return path, atomicWrite(path, wave, 0600)
}
