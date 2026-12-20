package main

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

type studioConflict string

func (studioConflict) Error() string { return "conflict" }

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
		if b, err := hex.DecodeString(args[3]); err != nil || len(b) != md5.Size {
			return nil, errors.New("--base needs a project.json md5")
		}
		base = strings.ToLower(args[3])
	case (len(args) == 3 || len(args) == 5 && args[3] == "--name") && args[2] == "--copy":
		draft = true
		if len(args) == 5 {
			name = args[4]
		}
	default:
		return nil, errors.New("usage: studio save <id> [--base md5 | --copy [--name N]]")
	}
	dir, err := studioDir(args[1])
	if err != nil {
		return nil, err
	}
	raw, err := readBounded(stdin, studioProjectLimit)
	if err != nil {
		return nil, err
	}
	if args[0] == "save" {
		lock, err := studioLock(dir)
		if err != nil {
			return nil, err
		}
		defer lock.Close()
	}
	if base != "" {
		disk, err := studioMD5(dir)
		if err != nil {
			return nil, err
		}
		if disk != base {
			return nil, studioConflict(disk)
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
	if draft {
		if name != "" {
			p.Name = name
		}
		var digest string
		id, dst, err := studioInstall(func(tmp string) error {
			if err := studioCopyFiles(dir, tmp); err != nil {
				return err
			}
			var err error
			digest, err = studioWriteDigest(tmp, p)
			return err
		})
		return map[string]string{"id": id, "dir": dst, "md5": digest}, err
	}
	digest, err := studioWriteDigest(dir, p)
	return map[string]any{"ok": true, "md5": digest}, err
}
