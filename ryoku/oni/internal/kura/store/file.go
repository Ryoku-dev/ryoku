package store

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/sys/unix"
)

const (
	magic = "RYOKURA1"
	// formatVersion 2 has X25519 slots that the store can wrap again for a
	// new data key.
	formatVersion = 2
	maxHeader     = 64 << 10
	maxFile       = 64 << 20
	// sealedOverhead is the nonce that leads the sealed body plus its tag.
	sealedOverhead = chacha20poly1305.NonceSizeX + chacha20poly1305.Overhead
	lockName       = "kura.lock"
)

// header is the part of the file readable without a key. Its encoded bytes,
// with the magic and length before them, are the body's associated data, so
// a changed, swapped or truncated header never opens a body.
type header struct {
	Version int    `json:"version"`
	Store   string `json:"store"`
	Seq     uint64 `json:"seq"`
	Size    int    `json:"size"`
	Slots   []slot `json:"slots"`
}

// image is one generation of the file, split into its parts.
type image struct {
	prefix []byte
	head   header
	body   []byte
	raw    []byte
}

func backupPath(path string) string { return path + ".bak" }

func lockPath(path string) string { return filepath.Join(filepath.Dir(path), lockName) }

// parseImage checks a file's structure without any key: magic, header,
// slot shapes and the exact body length, so a truncated file reads as
// unreadable rather than as a wrong passphrase.
func parseImage(raw []byte) (*image, error) {
	if len(raw) < len(magic)+4 || string(raw[:len(magic)]) != magic || len(raw) > maxFile {
		return nil, ErrDamaged
	}
	size := binary.BigEndian.Uint32(raw[len(magic):])
	if size == 0 || size > maxHeader || int(size) > len(raw)-len(magic)-4 {
		return nil, ErrDamaged
	}
	end := len(magic) + 4 + int(size)
	var head header
	decoder := json.NewDecoder(bytes.NewReader(raw[len(magic)+4 : end]))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&head); err != nil {
		return nil, ErrDamaged
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrDamaged
	}
	if head.Version != formatVersion || !validStoreID(head.Store) || head.Size != len(raw)-end || head.Size < sealedOverhead {
		return nil, ErrDamaged
	}
	seen := map[slotKind]bool{}
	for _, s := range head.Slots {
		if seen[s.Kind] || !s.wellFormed() {
			return nil, ErrDamaged
		}
		seen[s.Kind] = true
	}
	if !seen[slotPassphrase] {
		return nil, ErrDamaged
	}
	return &image{prefix: raw[:end], head: head, body: raw[end:], raw: raw}, nil
}

func validStoreID(id string) bool {
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == 16 && hex.EncodeToString(decoded) == id
}

// readImage reads the store, falling back to the previous generation only
// when the main file is missing or structurally unreadable. A main file that
// parses but was tampered with is never replaced by the backup: it fails to
// unlock instead.
func readImage(path string) (img *image, fromBackup bool, err error) {
	raw, mainErr := os.ReadFile(path)
	if mainErr == nil {
		if img, mainErr = parseImage(raw); mainErr == nil {
			return img, false, nil
		}
	}
	raw, backErr := os.ReadFile(backupPath(path))
	if backErr == nil {
		if img, backErr = parseImage(raw); backErr == nil {
			return img, true, nil
		}
	}
	if errors.Is(mainErr, os.ErrNotExist) && errors.Is(backErr, os.ErrNotExist) {
		return nil, false, ErrMissing
	}
	return nil, false, ErrDamaged
}

// encodePrefix lays out magic, header length and header.
func encodePrefix(head header) ([]byte, error) {
	encoded, err := json.Marshal(head)
	if err != nil {
		return nil, err
	}
	prefix := make([]byte, 0, len(magic)+4+len(encoded))
	prefix = append(prefix, magic...)
	prefix = binary.BigEndian.AppendUint32(prefix, uint32(len(encoded)))
	return append(prefix, encoded...), nil
}

// writeAtomic replaces path with data so a crash leaves either the old file
// or the new one: temp file, fsync, rename, fsync of the directory. The
// temp file has a random name and is made new, never through a link, so a
// file or link planted beside the store is neither written nor followed.
func writeAtomic(path string, data []byte) error {
	temp := tempPath(path)
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return syncDir(filepath.Dir(path))
}

// tempPath names a fresh temp file beside path.
func tempPath(path string) string {
	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	return path + "." + hex.EncodeToString(suffix) + ".tmp"
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// acquire takes the store's single-writer lock without waiting: a second
// keeper on the same store is refused rather than queued.
func acquire(path string) (*os.File, error) {
	f, err := os.OpenFile(lockPath(path), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, err
	}
	return f, nil
}

func release(f *os.File) {
	if f == nil {
		return
	}
	_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
	_ = f.Close()
}
