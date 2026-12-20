package mobile

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const maxCardBytes = 16 << 20

func binderEnabled(p permissions) bool { return p.Binder }

type binderBridge struct {
	Service
	slot chan struct{}
}

// The desktop's binder also contains local media paths, signatures and design data.
type tradedCard struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Added    string `json:"added"`
	Verified bool   `json:"verified"`
}

func cardID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 16 && strings.ToLower(id) == id && err == nil
}

func (b binderBridge) handle(w http.ResponseWriter, r *http.Request, _ state, phone string) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
	defer cancel()
	go b.watchAccess(ctx, cancel, r, phone, binderEnabled, 500*time.Millisecond)
	select {
	case b.slot <- struct{}{}:
		defer func() { <-b.slot }()
	case <-ctx.Done():
		fail(w, 503, "The Binder is busy. Try again.")
		return
	}
	dir, err := os.MkdirTemp(b.Dir, ".card-")
	if err != nil {
		fail(w, 503, "Can’t prepare the Binder.")
		return
	}
	defer os.RemoveAll(dir)
	id := r.PathValue("id")
	moving := r.URL.Query().Get("format") == "gif"
	method := r.Method
	path := filepath.Join(dir, "card.png")
	mime := "image/png"
	args := []string{"list"}
	switch {
	case method == http.MethodPost:
		if !receiveCard(ctx, w, r, path) {
			return
		}
		args = []string{"scan", path}
	case method != http.MethodGet:
		fail(w, 405, "Open the Binder on your phone.")
		return
	case id != "":
		if (id != "own" && (!cardID(id) || moving)) || (r.URL.Query().Get("format") != "" && !moving) {
			fail(w, 400, "Choose a card in your Binder.")
			return
		}
		form := "still"
		if moving {
			form = "moving"
			path = filepath.Join(dir, "card.gif")
			mime = "image/gif"
		}
		args = []string{"render", id, form, path}
	}
	if ctx.Err() != nil || !b.stillAllowed(r, binderEnabled) {
		fail(w, 403, "Binder access paused.")
		return
	}
	cmd := exec.CommandContext(ctx, b.CardTool, append([]string{"cards"}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	var reason bytes.Buffer
	if method == http.MethodPost {
		cmd.Stderr = &reason
	}
	raw, err := b.Output(cmd, maxCardBytes)
	if ctx.Err() != nil || !b.stillAllowed(r, binderEnabled) {
		fail(w, 403, "Binder access paused.")
		return
	}
	if err != nil {
		switch {
		case method == http.MethodPost:
			fail(w, 422, scanMessage(reason.String()))
		case moving:
			fail(w, 503, "Couldn’t make the animation. Try sharing a still.")
		default:
			fail(w, 503, "Couldn’t open the card on your computer. Try again.")
		}
		return
	}
	switch {
	case method == http.MethodPost:
		var card tradedCard
		if json.Unmarshal(raw, &card) != nil || !cardID(card.ID) {
			fail(w, 502, "Refresh the Binder to check the new card.")
			return
		}
		send(w, 200, card)
	case id == "":
		var list struct {
			Cards []tradedCard `json:"cards"`
		}
		if json.Unmarshal(raw, &list) != nil {
			fail(w, 502, "Couldn’t read the collection.")
			return
		}
		for _, card := range list.Cards {
			if !cardID(card.ID) {
				fail(w, 502, "Invalid card in the collection.")
				return
			}
		}
		if list.Cards == nil {
			list.Cards = []tradedCard{}
		}
		send(w, 200, list)
	default:
		sendCard(ctx, w, path, mime)
	}
}

func sendCard(ctx context.Context, w http.ResponseWriter, path, mime string) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		fail(w, 503, "The card was not rendered.")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	var header [8]byte
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxCardBytes {
		fail(w, 503, "The card is too large.")
		return
	}
	if _, err = io.ReadFull(f, header[:]); err != nil || http.DetectContentType(header[:]) != mime {
		fail(w, 502, "Couldn’t read the rendered card.")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Write(header[:])
	remaining := st.Size() - 8
	for remaining > 0 && ctx.Err() == nil {
		n, err := io.CopyN(w, f, min(64<<10, remaining))
		if err != nil {
			return
		}
		remaining -= n
	}
}

func receiveCard(ctx context.Context, w http.ResponseWriter, r *http.Request, path string) bool {
	stop := context.AfterFunc(ctx, func() { r.Body.Close() })
	defer stop()
	if r.ContentLength > maxCardBytes {
		fail(w, 413, "Choose a card under 16 MB.")
		return false
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		fail(w, 503, "Can’t receive the picture.")
		return false
	}
	n, err := io.Copy(f, io.LimitReader(r.Body, maxCardBytes+1))
	closed := f.Close()
	if n > maxCardBytes {
		fail(w, 413, "Choose a card under 16 MB.")
		return false
	}
	if err != nil || closed != nil || n == 0 {
		fail(w, 400, "The picture didn’t arrive. Try again.")
		return false
	}
	return true
}

func scanMessage(reason string) string {
	switch {
	case strings.Contains(reason, "original Ryoku file signature"), strings.Contains(reason, "Ryoku sticker"):
		return "Open the original PNG or GIF in Binder. Screenshots and previews can’t verify this card."
	case strings.Contains(reason, "your own card"):
		return "That’s your card. Scan a friend’s card instead."
	case strings.Contains(reason, "owner deleted"):
		return "The owner deleted this card."
	case strings.Contains(reason, "newer Ryoku"):
		return "Update Ryoku on your computer to read this card."
	case strings.Contains(reason, "older Ryoku"):
		return "Ask the owner to share their card from an updated Ryoku desktop."
	case strings.Contains(reason, "too small"):
		return "Card too small. Move closer or open the original image."
	default:
		return "Couldn’t read the three tick rows. Keep all four corners in view, or open the original image."
	}
}
