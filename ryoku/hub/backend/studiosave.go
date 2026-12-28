package main

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type studioConflict struct {
	code string
	md5  string
}

func (c studioConflict) Error() string { return c.code }

func studioBase(value string) (string, error) {
	if b, err := hex.DecodeString(value); err != nil || len(b) != md5.Size {
		return "", errors.New("--base needs a project.json md5")
	}
	return strings.ToLower(value), nil
}

func studioMD5(dir string) (string, error) {
	raw, err := readBoundedFile(filepath.Join(dir, "project.json"), studioProjectLimit)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", md5.Sum(raw)), nil
}

func studioSave(args []string, stdin io.Reader) (any, error) {
	var base, name string
	draft := false
	switch {
	case len(args) == 2:
	case args[0] == "validate":
		return nil, errors.New("usage: studio validate <id>")
	case len(args) == 4 && args[2] == "--base":
		var err error
		base, err = studioBase(args[3])
		if err != nil {
			return nil, err
		}
	case (len(args) == 3 || len(args) == 5 && args[3] == "--name") && args[2] == "--copy":
		draft = true
		if len(args) == 5 {
			name = args[4]
		}
	default:
		return nil, errors.New("usage: studio save <id> [--base md5 | --copy [--name N]]")
	}
	dir, err := studioDir(args[1])
	if err != nil && !(draft && errors.Is(err, errStudioGone)) {
		return nil, err
	}
	raw, err := readBounded(stdin, studioProjectLimit)
	if err != nil {
		return nil, err
	}
	if args[0] == "save" && dir != "" {
		lock, err := studioLock(dir)
		if err == nil {
			defer lock.Close()
		} else if draft && (errors.Is(err, errStudioGone) || errors.Is(err, os.ErrNotExist)) {
			dir = ""
		} else {
			return nil, err
		}
	}
	if draft {
		return studioRecover(raw, dir, name)
	}
	if base != "" {
		disk, err := studioMD5(dir)
		if err != nil {
			return nil, err
		}
		if disk != base {
			return nil, studioConflict{"conflict", disk}
		}
	}
	p, err := studioDecode(raw, dir)
	if err != nil {
		return nil, err
	}
	if args[0] == "validate" {
		doc, err := studioDoc(p)
		if err != nil {
			return nil, err
		}
		return p, studioKnownSources(doc)
	}
	digest, err := studioWriteDigest(dir, p)
	return map[string]any{"ok": true, "md5": digest}, err
}

type studioRecovery struct {
	ID      string   `json:"id"`
	Dir     string   `json:"dir"`
	MD5     string   `json:"md5"`
	Dropped []string `json:"dropped"`
}

// studioRescue opens a way into a design that lost a file: a copy of what is on disk without the
// layers that need it. The damaged one stays.
func studioRescue(id, name string) (studioRecovery, error) {
	dir, err := studioDir(id)
	if err != nil {
		return studioRecovery{}, err
	}
	lock, err := studioLock(dir)
	if err != nil {
		return studioRecovery{}, err
	}
	defer lock.Close()
	raw, err := readBoundedFile(filepath.Join(dir, "project.json"), studioProjectLimit)
	if err != nil {
		return studioRecovery{}, err
	}
	return studioRecover(raw, dir, name)
}

func studioRecover(raw []byte, dir, name string) (studioRecovery, error) {
	result := studioRecovery{Dropped: []string{}}
	p, err := studioParse(raw)
	if err != nil {
		return result, err
	}
	if name != "" {
		p.Name = name
	}
	result.ID, result.Dir, err = studioInstall(func(tmp string) error {
		if dir != "" {
			lost := func(name string) { result.Dropped = append(result.Dropped, name) }
			if err := studioCopyFiles(dir, tmp, lost); err != nil {
				return err
			}
		}
		// Check the files that survived the copy. Invalid names still
		// go through normal validation and never become paths here.
		missing := func(src string) bool {
			return studioAssetPattern.MatchString(src) && !studioHasAsset(tmp, src)
		}
		missingQML := func(src string) bool {
			return studioQMLPattern.MatchString(src) && !studioHasQML(tmp, src)
		}
		for key := range p.Assets {
			if missing(key) {
				result.Dropped = append(result.Dropped, key)
				delete(p.Assets, key)
			}
		}
		for key := range p.QML {
			if missingQML(key) {
				result.Dropped = append(result.Dropped, key)
				delete(p.QML, key)
			}
		}
		if missingQML(p.Face) {
			result.Dropped = append(result.Dropped, p.Face)
			p.Face = ""
		}
		removed := map[string]bool{}
		p.Layers = slices.DeleteFunc(p.Layers, func(l studioLayer) bool {
			if l.Kind == "image" && missing(l.Src) || l.Kind == "qml" && missingQML(l.Src) {
				result.Dropped = append(result.Dropped, l.ID)
				removed[l.ID] = true
				return true
			}
			return false
		})
		for i, l := range p.Layers {
			if removed[l.ParentPart] {
				p.Layers[i].ParentPart = ""
			}
		}
		slices.Sort(result.Dropped)
		result.Dropped = slices.Compact(result.Dropped)
		result.MD5, err = studioWriteDigest(tmp, p)
		return err
	})
	return result, err
}
