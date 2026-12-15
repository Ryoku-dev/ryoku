package apprelease

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// packageOwners streams the installed database once. Starting pacman -Qo for
// each file can take minutes for an app that bundles a runtime.
func packageOwners(ctx context.Context, files []string) (map[string][]string, error) {
	wanted := make(map[string][]string)
	dirs := make(map[string]string)
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if strings.HasSuffix(file, "/") {
			continue
		}
		wanted[file] = append(wanted[file], file)
		// Like pacman -Qo, resolve directory aliases such as /bin, never the
		// final file (which might itself be a packaged symlink or be missing).
		dir := filepath.Dir(file)
		real, err := ownerDirectory(dir, dirs)
		if err != nil {
			return nil, err
		}
		if real != dir {
			path := filepath.Join(real, filepath.Base(file))
			wanted[path] = append(wanted[path], file)
		}
	}

	cmd := exec.CommandContext(ctx, "pacman", "-Ql")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("pacman -Ql: %w", err)
	}
	owners := make(map[string][]string)
	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		owner, path, ok := bytes.Cut(scanner.Bytes(), []byte(" "))
		if !ok || len(owner) == 0 || len(path) == 0 || path[0] != '/' {
			err = errors.New("invalid ownership listing")
			break
		}
		for _, file := range wanted[string(bytes.TrimSuffix(path, []byte("/")))] {
			owners[file] = append(owners[file], string(owner))
		}
	}
	out.Close()
	if err := errors.Join(err, scanner.Err(), cmd.Wait(), ctx.Err()); err != nil {
		return nil, fmt.Errorf("pacman -Ql: %w", err)
	}
	return owners, nil
}

// A missing subtree can still sit under a directory alias and have an owner
// in the package database. Resolve through the nearest existing ancestor.
func ownerDirectory(dir string, cache map[string]string) (string, error) {
	if real, ok := cache[dir]; ok {
		return real, nil
	}
	real, err := filepath.EvalSymlinks(dir)
	if os.IsNotExist(err) && filepath.Dir(dir) != dir {
		real, err = ownerDirectory(filepath.Dir(dir), cache)
		real = filepath.Join(real, filepath.Base(dir))
	}
	if err != nil {
		return "", err
	}
	cache[dir] = real
	return real, nil
}
