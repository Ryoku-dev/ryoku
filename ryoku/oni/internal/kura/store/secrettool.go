package store

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"os/exec"
	"path/filepath"
	"time"
)

// SecretToolPath is where secret-tool is. It is a variable so a package can
// set it at link time where secret-tool lives elsewhere, as on NixOS. It is
// never looked up through PATH: an earlier, writable directory there would
// hand the key to another program.
var SecretToolPath = "/usr/bin/secret-tool"

const (
	secretToolTimeout = 20 * time.Second
	keyringLabel      = "Ryoku Oni Kura"
)

var errKeyringUnavailable = errors.New("The login keyring could not be reached, so Kura cannot unlock when you log in.")

// SecretTool keeps the slot key in the login keyring by running secret-tool.
// The key goes on its stdin as hex text, never in its arguments.
type SecretTool struct {
	// Path is the secret-tool program, a full path; empty means
	// SecretToolPath.
	Path string
	// Env is secret-tool's environment; it needs the session bus address.
	Env []string
}

func (s SecretTool) run(stdin []byte, args ...string) ([]byte, error) {
	path := s.Path
	if path == "" {
		path = SecretToolPath
	}
	if !filepath.IsAbs(path) {
		return nil, errKeyringUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), secretToolTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = s.Env
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.Stdin = bytes.NewReader(stdin)
	out := bytes.NewBuffer(make([]byte, 0, 512))
	cmd.Stdout = out
	err := cmd.Run()
	return out.Bytes(), err
}

func keyringAttributes(storeID string) []string {
	return []string{"service", "dev.ryoku.oni", "kura", storeID}
}

// Store keeps key for the store.
func (s SecretTool) Store(storeID string, key []byte) error {
	if !validStoreID(storeID) {
		return ErrInvalid
	}
	text := make([]byte, hex.EncodedLen(len(key)))
	hex.Encode(text, key)
	defer clear(text)
	out, err := s.run(text, append([]string{"store", "--label=" + keyringLabel}, keyringAttributes(storeID)...)...)
	clear(out)
	if err != nil {
		return errKeyringUnavailable
	}
	return nil
}

// Lookup returns the key kept for the store.
func (s SecretTool) Lookup(storeID string) ([]byte, error) {
	if !validStoreID(storeID) {
		return nil, ErrInvalid
	}
	out, err := s.run(nil, append([]string{"lookup"}, keyringAttributes(storeID)...)...)
	defer clear(out)
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(bytes.TrimSpace(out)) == 0 {
		return nil, ErrKeyringMissing
	}
	if err != nil {
		return nil, errKeyringUnavailable
	}
	text := bytes.TrimSpace(out)
	key := make([]byte, hex.DecodedLen(len(text)))
	if n, err := hex.Decode(key, text); err != nil || n != keySize {
		clear(key)
		return nil, ErrKeyringMissing
	}
	return key, nil
}

// Clear removes the key kept for the store.
func (s SecretTool) Clear(storeID string) error {
	if !validStoreID(storeID) {
		return ErrInvalid
	}
	out, err := s.run(nil, append([]string{"clear"}, keyringAttributes(storeID)...)...)
	clear(out)
	if err != nil {
		return errKeyringUnavailable
	}
	return nil
}
