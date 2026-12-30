package mobile

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

type Service struct {
	CardTool  string
	Dir       string
	Write     func(string, []byte, os.FileMode) error
	Output    func(*exec.Cmd, int64) ([]byte, error)
	Shell     func() (net.Conn, error)
	Look      func() Look
	Wallpaper func() string
	monitor   *desktopMonitor
	view      *screenBridge
}

type phoneGrants struct {
	Ryoni          bool `json:"ryoni,omitempty"`
	Reviews        bool `json:"reviews,omitempty"`
	Mirror         bool `json:"mirror,omitempty"`
	LockedControls bool `json:"lockedControls,omitempty"`
	RyoniLocked    bool `json:"ryoniLocked,omitempty"`
}

func (st state) forPhone(id string) permissions {
	p := st.permissions
	p.phoneGrants = phoneGrants{}
	for _, d := range st.Devices {
		if d.ID == id {
			p.phoneGrants = d.phoneGrants
			break
		}
	}
	return p
}

type permissions struct {
	phoneGrants
	Binder    bool `json:"binder"`
	Screen    bool `json:"screen"`
	Input     bool `json:"input"`
	Downloads bool `json:"downloads"`
	Bots      bool `json:"bots"`
	Updates   bool `json:"updates"`
	Music     bool `json:"music"`
	Clipboard bool `json:"clipboard"`
	Files     bool `json:"files"`
	Controls  bool `json:"controls"`
	Preview   bool `json:"preview"`
}

type device struct {
	phoneGrants
	Battery  *int   `json:"battery,omitempty"`
	Charging bool   `json:"charging,omitempty"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Active   bool   `json:"active,omitempty"`
}

type state struct {
	Desk         map[string][]deskCommand `json:"desk,omitempty"`
	DownloadJobs map[string][]string      `json:"downloadJobs,omitempty"`
	Build        *apkBuild                `json:"build,omitempty"`
	Received     []receipt                `json:"received,omitempty"`
	Latest       *clipReceipt             `json:"latest,omitempty"`
	Networks     []networkAddress         `json:"networks"`
	Loopback     bool                     `json:"loopback,omitempty"`
	permissions
	Devices  []device                 `json:"devices"`
	Keys     map[string]string        `json:"keys"`
	Captures map[string]captureTarget `json:"captures,omitempty"`
	Tunes    map[string]tuneOffer     `json:"tunes,omitempty"`
	Invite   string                   `json:"invite,omitempty"`
	Expires  int64                    `json:"expires,omitempty"`
	Port     int                      `json:"port,omitempty"`
	Pin      string                   `json:"pin,omitempty"`
}

func (s Service) read() (state, error) {
	st := state{Devices: []device{}, Keys: map[string]string{}}
	data, err := os.ReadFile(filepath.Join(s.Dir, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		st.permissions = permissions{
			Clipboard: true, Files: true, Controls: true, Preview: true, Music: true, Binder: true,
			Screen: true, Input: true, Downloads: true, Bots: true, Updates: true,
		}
		return st, nil
	}
	if err != nil {
		return state{}, err
	}
	// Older records may omit newer permissions. Keep their original defaults.
	st.permissions = permissions{Clipboard: true, Files: true, Controls: true}
	if err := json.Unmarshal(data, &st); err != nil {
		return state{}, err
	}
	if st.Keys == nil {
		return state{}, errors.New("missing mobile device keys")
	}
	return st, nil
}

// CLI and service share one atomic record. Holding the lock through redemption makes each QR single-use.
func (s Service) change(fn func(*state) error) error {
	f, err := os.OpenFile(filepath.Join(s.Dir, "state.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	st, err := s.read()
	if err != nil {
		return err
	}
	if err := fn(&st); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.Write(filepath.Join(s.Dir, "state.json"), data, 0600)
}

func secret() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func newID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func hash(s string) string {
	v := sha256.Sum256([]byte(s))
	return hex.EncodeToString(v[:])
}

func match(raw, digest string) bool {
	return len(raw) == 43 && subtle.ConstantTimeCompare([]byte(hash(raw)), []byte(digest)) == 1
}

func (st *state) pending() bool {
	return st.Invite != "" && time.Now().Unix() < st.Expires
}

func hostname() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "Ryoku"
}

func (s Service) acquire() (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(s.Dir, "listener.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s Service) running() bool {
	f, err := s.acquire()
	if err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	f.Close()
	return false
}
