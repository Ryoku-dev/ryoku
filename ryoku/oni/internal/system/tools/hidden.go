package tools

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"

	"ryoku/oni/wire"
)

// hiddenForms prepares the shield's hidden list for underHidden: relative
// entries are dropped, and each entry is kept both as written and with its
// symbolic links resolved, since the disk walk itself never follows one.
func hiddenForms(hidden []string) []string {
	var forms []string
	for _, entry := range hidden {
		if !filepath.IsAbs(entry) {
			continue
		}
		clean := filepath.Clean(entry)
		forms = append(forms, clean)
		if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved != clean {
			forms = append(forms, resolved)
		}
	}
	return forms
}

// underHidden reports whether path is one of the prepared hidden paths or
// inside one. An entry may be a glob such as /work/.env.*, matched against
// path and each of its parents.
func underHidden(path string, forms []string) bool {
	if len(forms) == 0 {
		return false
	}
	path = filepath.Clean(path)
	for _, h := range forms {
		if strings.ContainsAny(h, "*?[") {
			for p := path; ; p = filepath.Dir(p) {
				if ok, _ := filepath.Match(h, p); ok {
					return true
				}
				if p == filepath.Dir(p) {
					break
				}
			}
			continue
		}
		if path == h || h == "/" || strings.HasPrefix(path, h+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// diskPathError says in a fixed sentence why the folder to measure could not
// be opened; the system text, which names the path, goes to the log.
func diskPathError(err error) error {
	fmt.Fprintf(diagnostics, "onid: tool system disk-usage: %v\n", err)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return notFound("The folder was not found.")
	case errors.Is(err, fs.ErrPermission):
		return wire.NewError(wire.CodeDenied, "Oni is not allowed to read this folder.")
	case errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR):
		return invalid("The path must be a folder reached without symbolic links.")
	}
	return unavailable("The folder could not be opened.")
}

// partialReason is the fixed sentence a partial measurement carries.
func partialReason(err error) string {
	fmt.Fprintf(diagnostics, "onid: tool system disk-usage: %v\n", err)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "Some entries could not be read because access was denied."
	case errors.Is(err, fs.ErrNotExist):
		return "Some entries disappeared while they were measured."
	}
	return "Some entries could not be read."
}
