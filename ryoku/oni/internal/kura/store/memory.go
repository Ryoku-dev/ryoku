package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// What Changed says about a store file, with the values of
// wire.KuraChangedOther and wire.KuraChangedOlder.
const (
	// ChangedOther is another store than the one this machine last opened.
	ChangedOther = "other"
	// ChangedOlder is an earlier save than the last one this machine made.
	ChangedOlder = "older"
)

// ErrChanged refuses the keyring slot for a store file that is not the one
// this machine last used: the person has to open it with the passphrase or
// the recovery code, which also accepts it.
var ErrChanged = errors.New("Kura's file is not the one last used on this computer, so it opens only with the passphrase or the recovery code.")

// memory is what this machine remembers, outside the store file, about the
// store it last used: its id and the last sequence number saved. Anything
// that can rewrite the store file as the person can rewrite this file as
// well; it catches a file swapped or rolled back by someone who forgot it.
type memory struct {
	Store string `json:"store"`
	Seq   uint64 `json:"seq"`
}

// recall reads the memory file. A missing or unreadable file remembers
// nothing, as on first use or after the state folder was cleared.
func recall(path string) (memory, bool) {
	if path == "" {
		return memory{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return memory{}, false
	}
	var m memory
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&m) != nil || !validStoreID(m.Store) {
		return memory{}, false
	}
	return m, true
}

// remember records head as the store this machine last used.
func remember(path string, head header) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(memory{Store: head.Store, Seq: head.Seq})
	if err != nil {
		return err
	}
	return writeAtomic(path, raw)
}

// changed compares a store's header with the memory file at path.
func changed(path string, head header) string {
	m, ok := recall(path)
	switch {
	case !ok:
		return ""
	case m.Store != head.Store:
		return ChangedOther
	case head.Seq < m.Seq:
		return ChangedOlder
	}
	return ""
}
