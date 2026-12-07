package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"ryoku/oni/internal/paths"
)

var errNotJSON = errors.New("the desktop settings file is not valid JSON, so Oni left it as it is; fix or remove it and try again")

// Patch sets one dotted path under oni, such as "gate.on", creating the
// objects on the way. Every other key of the file is written back with the
// same meaning.
func Patch(key string, value any) error {
	segs, err := split(key)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("the value for oni.%s cannot be stored as JSON: %w", key, err)
	}
	v, err := decodeExact(raw)
	if err != nil {
		return fmt.Errorf("the value for oni.%s cannot be stored as JSON: %w", key, err)
	}
	return update(func(full map[string]any) (bool, error) {
		parent, err := walk(full, segs, true)
		if err != nil {
			return false, err
		}
		parent[segs[len(segs)-1]] = v
		return true, nil
	})
}

// Remove deletes one dotted path under oni. A path that is not there is
// already removed.
func Remove(key string) error {
	segs, err := split(key)
	if err != nil {
		return err
	}
	return update(func(full map[string]any) (bool, error) {
		parent, err := walk(full, segs, false)
		if err != nil || parent == nil {
			return false, err
		}
		leaf := segs[len(segs)-1]
		if _, ok := parent[leaf]; !ok {
			return false, nil
		}
		delete(parent, leaf)
		return true, nil
	})
}

func split(key string) ([]string, error) {
	segs := strings.Split(key, ".")
	for _, s := range segs {
		if s == "" {
			return nil, fmt.Errorf("%q is not a settings key", key)
		}
	}
	return append([]string{"oni"}, segs...), nil
}

// walk returns the object that holds the last segment. With create it makes
// the missing objects; without it a missing object gives nil.
func walk(full map[string]any, segs []string, create bool) (map[string]any, error) {
	cur := full
	for i, seg := range segs[:len(segs)-1] {
		next, ok := cur[seg]
		if !ok || next == nil {
			if !create {
				return nil, nil
			}
			obj := map[string]any{}
			cur[seg] = obj
			cur = obj
			continue
		}
		obj, ok := next.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s in the desktop settings is not an object", strings.Join(segs[:i+1], "."))
		}
		cur = obj
	}
	return cur, nil
}

// update runs change on the whole file under the shell daemon's lock and
// writes the result the way the shell daemon does.
func update(change func(full map[string]any) (bool, error)) error {
	path := paths.ShellJSON()
	unlock, err := lockFile(path)
	if err != nil {
		return err
	}
	defer unlock()

	mode := os.FileMode(0o644)
	full := map[string]any{}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("could not read the desktop settings: %w", err)
	default:
		v, err := decodeExact(b)
		obj, ok := v.(map[string]any)
		if err != nil || !ok {
			return errNotJSON
		}
		full = obj
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
	}
	changed, err := change(full)
	if err != nil || !changed {
		return err
	}
	return persist(path, full, mode)
}

// lockFile takes the flock the shell daemon's lockSettingsFile takes. The
// name is fixed by that protocol, so a symbolic link planted there is
// refused rather than followed to a file somewhere else.
func lockFile(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("could not create %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, openError(path+".lock", err)
	}
	if err := flock(f, syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, fmt.Errorf("could not lock the desktop settings: %w", err)
	}
	return func() {
		_ = flock(f, syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func flock(f *os.File, how int) error {
	for {
		err := syscall.Flock(int(f.Fd()), how)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

// persist matches the shell daemon's persistLocked: two-space indent, a
// final newline, the .tmp file beside it, then rename.
func persist(path string, full map[string]any, mode os.FileMode) error {
	b, err := json.MarshalIndent(full, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := path + ".tmp"
	// a leftover .tmp from a crash is removed so the open below creates a
	// fresh file and never writes through a hard link to another one
	if info, err := os.Lstat(tmp); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return symlinkError(tmp)
		}
		if err := os.Remove(tmp); err != nil {
			return fmt.Errorf("could not write the desktop settings: %w", err)
		}
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return openError(tmp, err)
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Chmod(mode)
	}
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
		_ = os.Remove(tmp)
		return fmt.Errorf("could not write the desktop settings: %w", err)
	}
	return nil
}

// openError says in a sentence why a fixed name could not be opened. With
// O_DIRECTORY the kernel reports a link as ENOTDIR rather than ELOOP.
func openError(path string, err error) error {
	if errors.Is(err, syscall.ELOOP) {
		return symlinkError(path)
	}
	if info, lerr := os.Lstat(path); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return symlinkError(path)
	}
	return fmt.Errorf("could not open %s: %w", path, err)
}

func symlinkError(path string) error {
	return fmt.Errorf("%s is a symbolic link, so Oni will not write through it; remove it and try again", path)
}

// decodeExact keeps numbers as written, so a large integer elsewhere in the
// file is not rounded through float64 on the way back.
func decodeExact(b []byte) (any, error) {
	if !json.Valid(b) {
		return nil, errors.New("not valid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}
