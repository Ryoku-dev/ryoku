package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// WebExtension native-messaging host for the Ryoku desktop palette.
// Frames carry a four-byte little-endian length followed by UTF-8 JSON.
func runBrowserHost() int {
	if mark := browserConnectionMark(browserIdentify(os.Getppid(), os.Args[2:])); mark != "" {
		defer os.Remove(mark)
	}
	h := newBrowserHost(os.Stdin, os.Stdout)
	return h.run()
}

// Host to browser frames are capped at 1 MiB by the browsers; browser to host
// frames can be larger (readable page text), so the host takes up to 4 MiB.
const (
	browserHostOutMax = 1 << 20
	browserHostInMax  = 4 << 20
	browserHostPoll   = 500 * time.Millisecond
)

type browserHost struct {
	in    io.Reader
	out   io.Writer
	outMu sync.Mutex
	poll  time.Duration
}

func newBrowserHost(in io.Reader, out io.Writer) *browserHost {
	return &browserHost{in: in, out: out, poll: browserHostPoll}
}

// send writes one frame to the browser; frames over the browser's limit are
// dropped rather than cut.
func (h *browserHost) send(v any) bool {
	b, err := json.Marshal(v)
	if err != nil || len(b) > browserHostOutMax {
		return false
	}
	var hdr [4]byte
	binary.LittleEndian.PutUint32(hdr[:], uint32(len(b)))
	h.outMu.Lock()
	defer h.outMu.Unlock()
	if _, err := h.out.Write(hdr[:]); err != nil {
		return false
	}
	_, err = h.out.Write(b)
	return err == nil
}

// readFrames drains browser frames until EOF or malformed framing.
func (h *browserHost) readFrames() {
	var hdr [4]byte
	for {
		if _, err := io.ReadFull(h.in, hdr[:]); err != nil {
			return
		}
		n := binary.LittleEndian.Uint32(hdr[:])
		if n == 0 || n > browserHostInMax {
			return
		}
		if _, err := io.CopyN(io.Discard, h.in, int64(n)); err != nil {
			return
		}
	}
}

func (h *browserHost) run() int {
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.readFrames()
	}()

	sendPalette := func() {
		if msg := browserPalette(); msg != nil {
			h.send(msg)
		}
	}
	sendPalette()
	var last time.Time
	if fi, err := os.Stat(matugenColorsPath()); err == nil {
		last = fi.ModTime()
	}
	ticker := time.NewTicker(h.poll)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return 0
		case <-ticker.C:
			fi, err := os.Stat(matugenColorsPath())
			if err != nil {
				continue
			}
			if fi.ModTime().After(last) {
				last = fi.ModTime()
				sendPalette()
			}
		}
	}
}

// browserPalette reads colors.json and returns the payload the extension reads:
// snake_case M3 roles plus base16, and a light/dark mode from surface luminance.
func browserPalette() map[string]any {
	b, err := os.ReadFile(matugenColorsPath())
	if err != nil {
		return nil
	}
	var raw map[string]string
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	colors := map[string]string{}
	for _, kv := range matugenRoleKeys { // camelCase in colors.json -> snake_case
		if v := raw[kv[1]]; v != "" {
			colors[kv[0]] = v
		}
	}
	for k, v := range raw {
		if strings.HasPrefix(k, "color") || k == "background" || k == "foreground" || k == "cursor" {
			colors[k] = v
		}
	}
	if len(colors) == 0 {
		return nil
	}
	return map[string]any{"mode": staticPaletteMode(colors), "colors": colors}
}
