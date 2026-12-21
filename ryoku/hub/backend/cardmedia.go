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
	videoDomain = "ryoku-playable-video-v1"
	videoChunk  = "ryVD"
	musicDomain = "ryoku-playable-audio-v1"
	musicChunk  = "ryMU"
	mediaBlock  = 1 << 20 // keep unknown chunks small for ordinary PNG readers
	afterIHDR   = 8 + 12 + 13
)

type cardMedia struct {
	kind string
	body []byte
}

func (m cardMedia) domain() string {
	if m.kind == videoChunk {
		return videoDomain
	}
	return musicDomain
}

func videoScene(s *studioScene) bool {
	return s.Preset == "print" && s.LoopMS == 0 && s.Parallax == nil && s.Builtin == ""
}

// The outer PNG/GIF proof authenticates the original file. This second
// signature binds the clip to its sticker after Binder normalizes the print.
func mediaPayload(packet, clip []byte) []byte {
	digest := sha256.Sum256(clip)
	return append(bytes.Clone(packet), digest[:]...)
}

// Only called on fresh pngBytes output. The GIF carries this same print once.
func (m cardMedia) embed(raw []byte) []byte {
	if len(m.body) == 0 {
		return raw
	}
	out := make([]byte, 0, len(raw)+len(m.body)+12*((len(m.body)+mediaBlock-1)/mediaBlock))
	out = append(out, raw[:afterIHDR]...)
	for len(m.body) > 0 {
		n := min(mediaBlock, len(m.body))
		out = binary.BigEndian.AppendUint32(out, uint32(n))
		start := len(out)
		out = append(out, m.kind...)
		out = append(out, m.body[:n]...)
		out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
		m.body = m.body[n:]
	}
	return append(out, raw[afterIHDR:]...)
}

func readCardMedia(raw, packet, device []byte) (cardMedia, error) {
	if len(raw) < afterIHDR+8 {
		return cardMedia{}, nil
	}
	m := cardMedia{kind: string(raw[afterIHDR+4 : afterIHDR+8])}
	limit, shape := maxMusicBytes, musicClipShape
	switch m.kind {
	case videoChunk:
		limit, shape = maxVideoBytes, videoShape
	case musicChunk:
	default:
		return cardMedia{}, nil
	}
	if !bytes.HasPrefix(packet, []byte(playableMagic)) {
		return cardMedia{}, errStickerSignature
	}
	rest := raw[afterIHDR:]
	var body []byte
	for len(rest) >= 8 {
		kind := string(rest[4:8])
		if kind != videoChunk && kind != musicChunk {
			break
		}
		n := int(binary.BigEndian.Uint32(rest))
		if kind != m.kind || len(body)%mediaBlock != 0 || n <= 0 || n > mediaBlock ||
			len(body)+n > limit+ed25519.SignatureSize || n+12 > len(rest) ||
			crc32.ChecksumIEEE(rest[4:8+n]) != binary.BigEndian.Uint32(rest[8+n:]) {
			return cardMedia{}, errStickerSignature
		}
		body = append(body, rest[8:8+n]...)
		rest = rest[n+12:]
	}
	if len(body) <= ed25519.SignatureSize {
		return cardMedia{}, errStickerSignature
	}
	clip := body[ed25519.SignatureSize:]
	if !verifyDomain(device, m.domain(), mediaPayload(packet, clip), body[:ed25519.SignatureSize]) {
		return cardMedia{}, errStickerSignature
	}
	// Keep the media decoder off the import/list path. Only the explicit
	// play action below ever turns another user's clip into local playback media.
	if err := shape(clip); err != nil {
		return cardMedia{}, err
	}
	m.body = body
	return m, nil
}

func playCardMedia(id, rev string, video bool) (string, error) {
	kind, prefix, suffix, decode := musicChunk, "card-audio-", ".wav", musicWave
	if video {
		kind, prefix, suffix, decode = videoChunk, "card-video-", ".mp4", videoPlayback
	}
	unavailable := errors.New("this card's media is missing or has changed")
	if !validCardID(id) || !validPictureRev(rev) {
		return "", unavailable
	}
	var entry binderCard
	base := filepath.Join(cardsDir(), id)
	meta, err := readBoundedFile(base+".json", 96<<10)
	if err != nil || json.Unmarshal(meta, &entry) != nil || entry.ID != id || !entry.SceneSticker ||
		(video && entry.VideoRev != rev || !video && entry.MusicRev != rev) || !validPictureRev(entry.PrintRev) {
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
	if err != nil || !gift.full || gift.media.kind != kind || pictureRev(gift.media.body) != rev ||
		!bytes.Equal(entry.StickerProof, gift.packet) || hex.EncodeToString(gift.design.cardID[:]) != id {
		return "", unavailable
	}
	data, err := decode(gift.media.body[ed25519.SignatureSize:])
	if err != nil {
		return "", err
	}
	cache, err := teamCacheDir()
	if err != nil {
		return "", err
	}
	if err := removePrefixed(cache, prefix); err != nil {
		return "", err
	}
	path := filepath.Join(cache, prefix+id+"-"+rev+suffix)
	return path, atomicWrite(path, data, 0600)
}
