package keeper

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"ryoku/oni/internal/paths"
)

// waitState is the content of the wait file. It holds two numbers, never
// anything from a passphrase. It slows guesses made through Oni; a program
// running as the person outside the Shield can read it and guess against
// the store on its own, and nothing here stands in its way.
type waitState struct {
	Failures  int   `json:"failures"`
	WaitUntil int64 `json:"waitUntil"`
}

// loadWait reads the saved count and wait. A missing or damaged file is no
// count at all.
func (k *Keeper) loadWait() {
	if k.cfg.waitFile == "" {
		return
	}
	f, err := os.OpenFile(k.cfg.waitFile, os.O_RDONLY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return
	}
	var st waitState
	if json.Unmarshal(raw, &st) != nil || st.Failures < 0 {
		return
	}
	k.mu.Lock()
	k.failures = st.Failures
	if st.WaitUntil > 0 {
		k.waitUntil = time.UnixMilli(st.WaitUntil)
	}
	k.mu.Unlock()
}

// persistWait writes the current count and wait; a count of zero removes
// the file. Writes are serialised so an older state never lands last.
func (k *Keeper) persistWait() {
	if k.cfg.waitFile == "" {
		return
	}
	k.waitMu.Lock()
	defer k.waitMu.Unlock()
	k.mu.Lock()
	st := waitState{Failures: k.failures, WaitUntil: millis(k.waitUntil)}
	k.mu.Unlock()
	var err error
	if st.Failures == 0 {
		err = os.Remove(k.cfg.waitFile)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	} else {
		err = writeWait(k.cfg.waitFile, st)
	}
	if err != nil {
		k.logf("The passphrase wait could not be saved: %v", err)
	}
}

// writeWait writes the file the way the store writes its own: a fresh
// temp file with a random name, never through a link, synced, renamed
// over the old one, and the folder synced.
func writeWait(path string, st waitState) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if _, err := paths.EnsureState(); err != nil {
		return err
	}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	tmp := path + "." + hex.EncodeToString(suffix) + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
