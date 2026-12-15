package mobile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const receiptLimit = 40

type receipt struct {
	ID      string `json:"id"`
	Device  string `json:"device"`
	From    string `json:"from"`
	At      int64  `json:"at"`
	Name    string `json:"name,omitempty"`
	Folder  string `json:"folder,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Expires int64  `json:"expires,omitempty"`
}

type clipReceipt struct {
	receipt
	Digest string `json:"digest"`
}

// Receipt details are local to Kit. Neither another phone nor a generic
// settings refresh should see filenames, text or the clipboard digest.
type kitStatus struct {
	ScreenSession *screenSession        `json:"screenSession,omitempty"`
	UpdateName    string                `json:"updateName,omitempty"`
	Invite        string                `json:"invite,omitempty"`
	Received      []receipt             `json:"received"`
	Latest        *receipt              `json:"latest,omitempty"`
	Folder        string                `json:"folder"`
	Waiting       map[string][]transfer `json:"waiting"`
}

func receivedDir() string {
	dir := os.Getenv("XDG_DOWNLOAD_DIR")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(os.Getenv("HOME"), "Downloads")
	}
	return filepath.Join(dir, "Ryoku Hub")
}

func (st *state) inviteID() string {
	if st.pending() && len(st.Invite) >= 16 {
		return st.Invite[:16]
	}
	return ""
}

func (s Service) kitStatus(st state, running bool) *kitStatus {
	out := &kitStatus{Invite: st.inviteID(), Received: st.Received, Folder: receivedDir(), Waiting: make(map[string][]transfer)}
	if running && st.Screen {
		out.ScreenSession, _ = s.screenCommand("status", "")
	}
	if st.Build != nil {
		out.UpdateName = st.Build.Name
	}
	if running && st.Clipboard && st.Latest != nil && st.Latest.Expires > time.Now().Unix() {
		out.Latest = &st.Latest.receipt
	}
	if st.Files {
		for _, d := range st.Devices {
			if validID(d.ID) {
				out.Waiting[d.ID] = s.pending(st, d.ID)
			}
		}
	}
	return out
}

func (st *state) forgetReceipts(id string) {
	st.Received = slices.DeleteFunc(st.Received, func(r receipt) bool { return r.Device == id })
	if st.Latest != nil && st.Latest.Device == id {
		st.Latest = nil
	}
}

func (st *state) receipt(id string) receipt {
	for _, d := range st.Devices {
		if d.ID == id {
			return receipt{ID: newID(), Device: id, From: d.Name, At: time.Now().Unix()}
		}
	}
	return receipt{}
}

func (s Service) noteFile(id, folder string, item transfer) {
	_ = s.change(func(st *state) error {
		r := st.receipt(id)
		if r.ID == "" {
			return os.ErrPermission
		}
		r.Name, r.Folder, r.Size = item.Name, folder, item.Size
		st.Received = append([]receipt{r}, st.Received[:min(len(st.Received), receiptLimit-1)]...)
		return nil
	})
}

// Keep just a salted fingerprint. An explicit reveal must still match
// the Wayland selection, so replacing it makes the old text unrecoverable.
func (s Service) noteClip(id, text string) {
	_ = s.change(func(st *state) error {
		r := st.receipt(id)
		if !st.Clipboard || r.ID == "" {
			return os.ErrPermission
		}
		st.Latest = nil
		if text != "" && !strings.HasPrefix(strings.TrimSpace(text), "ryokuhub://") {
			r.Expires = r.At + 120
			st.Latest = &clipReceipt{r, hash(r.ID + text)}
		}
		return nil
	})
}

func (s Service) reveal(id string) (map[string]string, error) {
	ctx := context.Background()
	allowed := func() *clipReceipt {
		st, err := s.read()
		if err != nil || !st.Clipboard || st.Latest == nil || st.Latest.ID != id || st.Latest.Expires <= time.Now().Unix() || st.Keys[st.Latest.Device] == "" || !s.running() || !s.unlocked(ctx) {
			return nil
		}
		return st.Latest
	}
	if allowed() == nil {
		return nil, errors.New("shared text unavailable")
	}
	text, err := s.clipText(ctx)
	current := allowed()
	if err != nil || current == nil || current.Digest != hash(id+text) {
		return nil, errors.New("the clipboard changed or the text expired")
	}
	return map[string]string{"text": text}, nil
}
