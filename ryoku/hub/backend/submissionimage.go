package main

// Header facts the inspector bounds before any decoder runs (policy.py
// image_info): the container must match the name, every chunk or block must be
// whole, and size, frame count and play time must fit hosted publication. Walked
// the same way and in the same order, so the first refused rule is the same.

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"
)

type submissionImage struct {
	width, height int
	durations     []int
	pixels        int64
}

func submissionImageInfo(raw []byte, name string) (submissionImage, string) {
	ext := name[strings.LastIndexByte(name, '.')+1:]
	var w, h int
	var durations []int
	var reason string
	switch {
	case bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")):
		w, h, reason = submissionPNG(raw, ext)
		durations = []int{0}
	case bytes.HasPrefix(raw, []byte("GIF87a")) || bytes.HasPrefix(raw, []byte("GIF89a")):
		w, h, durations, reason = submissionGIF(raw, ext)
	case len(raw) >= 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP":
		w, h, durations, reason = submissionWebP(raw, ext)
	case bytes.HasPrefix(raw, []byte{0xff, 0xd8}):
		w, h, reason = submissionJPEG(raw, ext)
		durations = []int{0}
	default:
		reason = "unsupported image magic"
	}
	if reason != "" {
		return submissionImage{}, reason
	}
	if w < 1 || w > submissionCanvasLimit || h < 1 || h > submissionCanvasLimit || len(durations) < 1 || len(durations) > submissionFrameLimit {
		return submissionImage{}, "image/frame budget"
	}
	total := 0
	for _, d := range durations {
		total += d
	}
	if total > submissionMovingMillis {
		return submissionImage{}, "animation duration budget"
	}
	return submissionImage{width: w, height: h, durations: durations, pixels: int64(w) * int64(h) * int64(len(durations))}, ""
}

func submissionPNG(raw []byte, ext string) (int, int, string) {
	be := binary.BigEndian
	if ext != "png" || len(raw) < 33 || !bytes.Equal(raw[8:16], []byte("\x00\x00\x00\x0dIHDR")) {
		return 0, 0, "PNG type"
	}
	w, h := int(be.Uint32(raw[16:])), int(be.Uint32(raw[20:]))
	n := int64(len(raw))
	var pos int64 = 8
	kind := ""
	for pos < n {
		if pos+12 > n {
			return 0, 0, "PNG chunk"
		}
		size := int64(be.Uint32(raw[pos:]))
		kind = string(raw[pos+4 : pos+8])
		if pos+12+size > n {
			return 0, 0, "PNG bounds"
		}
		if crc32.ChecksumIEEE(raw[pos+4:pos+8+size]) != be.Uint32(raw[pos+8+size:]) {
			return 0, 0, "PNG CRC"
		}
		// Qt and the local sandbox would show only the first frame; hosted cards
		// must play the same everywhere, so animation comes as GIF or WebP.
		if kind == "acTL" || kind == "fcTL" || kind == "fdAT" {
			return 0, 0, "APNG unsupported"
		}
		pos += 12 + size
		if kind == "IEND" {
			if size != 0 || pos != n {
				return 0, 0, "PNG trailer"
			}
			break
		}
	}
	if kind != "IEND" {
		return 0, 0, "PNG missing end"
	}
	return w, h, ""
}

func submissionGIF(raw []byte, ext string) (int, int, []int, string) {
	le := binary.LittleEndian
	if ext != "gif" || len(raw) < 13 {
		return 0, 0, nil, "GIF type"
	}
	w, h := int(le.Uint16(raw[6:])), int(le.Uint16(raw[8:]))
	n := len(raw)
	pos := 13
	if raw[10]&128 != 0 {
		pos += 3 << (raw[10]&7 + 1)
	}
	blocks := func(p int) (int, string) {
		for {
			if p >= n {
				return p, "GIF truncated block"
			}
			size := int(raw[p])
			p++
			if size == 0 {
				return p, ""
			}
			p += size
			if p > n {
				return p, "GIF block bounds"
			}
		}
	}
	var durations []int
	delay, loop := 0, -1
	for {
		if pos >= n {
			return 0, 0, nil, "GIF missing trailer"
		}
		tag := raw[pos]
		pos++
		var reason string
		switch tag {
		case 0x3b:
			if pos != n {
				return 0, 0, nil, "GIF trailer"
			}
			// worker.py decode_all(): GIF counts repeats after the first play and the
			// canonical WebP counts plays, so 65535 repeats has no exact WebP form.
			if loop == 65535 {
				return 0, 0, nil, "finite GIF loop cannot be represented losslessly"
			}
			return w, h, durations, ""
		case 0x21:
			if pos >= n {
				return 0, 0, nil, "GIF extension"
			}
			label := raw[pos]
			pos++
			if label == 0xf9 {
				if pos+6 > n || raw[pos] != 4 {
					return 0, 0, nil, "GIF control"
				}
				delay = int(le.Uint16(raw[pos+2:])) * 10
			}
			// Pillow takes the loop count only from extensions before the first frame.
			if label == 0xff && len(durations) == 0 && pos+12 <= n && raw[pos] >= 11 && string(raw[pos+1:pos+12]) == "NETSCAPE2.0" {
				next := pos + 1 + int(raw[pos])
				if next+4 <= n && raw[next] >= 3 && raw[next+1] == 1 {
					loop = int(le.Uint16(raw[next+2:]))
				}
			}
			pos, reason = blocks(pos)
		case 0x2c:
			if pos+9 > n {
				return 0, 0, nil, "GIF frame"
			}
			x, y, fw, fh := int(le.Uint16(raw[pos:])), int(le.Uint16(raw[pos+2:])), int(le.Uint16(raw[pos+4:])), int(le.Uint16(raw[pos+6:]))
			packed := raw[pos+8]
			pos += 9
			if fw == 0 || fh == 0 || x+fw > w || y+fh > h {
				return 0, 0, nil, "GIF frame bounds"
			}
			if packed&128 != 0 {
				pos += 3 << (packed&7 + 1)
			}
			if pos >= n {
				return 0, 0, nil, "GIF code size"
			}
			pos, reason = blocks(pos + 1)
			durations = append(durations, delay)
			delay = 0
			if len(durations) > submissionFrameLimit {
				return 0, 0, nil, "frame budget"
			}
		default:
			return 0, 0, nil, "GIF block type"
		}
		if reason != "" {
			return 0, 0, nil, reason
		}
	}
}

func submissionWebP(raw []byte, ext string) (int, int, []int, string) {
	le := binary.LittleEndian
	u24 := func(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }
	n := int64(len(raw))
	if ext != "webp" || n < 20 || int64(le.Uint32(raw[4:]))+8 != n {
		return 0, 0, nil, "WebP type/length"
	}
	var pos int64 = 12
	w, h := 0, 0
	var durations []int
	for pos < n {
		if pos+8 > n {
			return 0, 0, nil, "WebP chunk"
		}
		tag := string(raw[pos : pos+4])
		size := int64(le.Uint32(raw[pos+4:]))
		p, end := pos+8, pos+8+size
		if end > n {
			return 0, 0, nil, "WebP chunk bounds"
		}
		b := raw[p:end]
		switch {
		case tag == "VP8X":
			if size != 10 {
				return 0, 0, nil, "WebP VP8X"
			}
			w, h = u24(b[4:])+1, u24(b[7:])+1
		case tag == "VP8 " && w == 0:
			if size < 10 || !bytes.Equal(b[3:6], []byte{0x9d, 0x01, 0x2a}) {
				return 0, 0, nil, "WebP VP8"
			}
			w, h = int(le.Uint16(b[6:]))&16383, int(le.Uint16(b[8:]))&16383
		case tag == "VP8L" && w == 0:
			if size < 5 || b[0] != 0x2f {
				return 0, 0, nil, "WebP VP8L"
			}
			v := le.Uint32(b[1:])
			w, h = int(v&16383)+1, int(v>>14&16383)+1
		case tag == "ANMF":
			if size < 16 || w == 0 || h == 0 {
				return 0, 0, nil, "WebP frame"
			}
			x, y, fw, fh := 2*u24(b), 2*u24(b[3:]), 1+u24(b[6:]), 1+u24(b[9:])
			if x+fw > w || y+fh > h {
				return 0, 0, nil, "WebP frame bounds"
			}
			durations = append(durations, u24(b[12:]))
			if len(durations) > submissionFrameLimit {
				return 0, 0, nil, "frame budget"
			}
		}
		pos = end + size&1
	}
	if pos != n {
		return 0, 0, nil, "WebP padding"
	}
	if len(durations) == 0 {
		durations = []int{0}
	}
	return w, h, durations, ""
}

func submissionJPEG(raw []byte, ext string) (int, int, string) {
	be := binary.BigEndian
	n := len(raw)
	if (ext != "jpg" && ext != "jpeg") || !bytes.HasSuffix(raw, []byte{0xff, 0xd9}) {
		return 0, 0, "JPEG type/trailer"
	}
	pos, w, h := 2, 0, 0
	for pos < n-2 {
		if raw[pos] != 255 {
			return 0, 0, "JPEG marker"
		}
		pos++
		for pos < n && raw[pos] == 255 {
			pos++
		}
		if pos >= n {
			return 0, 0, "JPEG marker"
		}
		tag := raw[pos]
		pos++
		if tag == 0xda {
			break
		}
		if tag == 0xd8 || tag == 0xd9 || (tag >= 0xd0 && tag <= 0xd7) {
			continue
		}
		if pos+2 > n {
			return 0, 0, "JPEG segment"
		}
		size := int(be.Uint16(raw[pos:]))
		if size < 2 || pos+size > n {
			return 0, 0, "JPEG segment bounds"
		}
		if tag == 0xc0 || tag == 0xc1 || tag == 0xc2 {
			if size < 8 {
				return 0, 0, "JPEG SOF"
			}
			h, w = int(be.Uint16(raw[pos+3:])), int(be.Uint16(raw[pos+5:]))
		}
		pos += size
	}
	return w, h, ""
}
