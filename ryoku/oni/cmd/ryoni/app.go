package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const appName = "ryoni-app"

// appVerb opens the Oni app, on a page when one is named. It runs while Oni
// is off, because the app is where Oni is set up and switched on.
func appVerb(c *cli, args []string) error {
	usage := "app [page]"
	if len(args) > 1 {
		return usagef(usage, "Name at most one page.")
	}
	var argv []string
	if len(args) == 1 {
		page := strings.TrimSpace(args[0])
		if page == "" || strings.HasPrefix(page, "-") {
			return usagef(usage, "%q is not a page.", args[0])
		}
		argv = []string{"--open", page}
	}
	path, err := appBinary()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, argv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("Could not open the Oni app: %w", err)
	}
	return cmd.Process.Release()
}

// appBinary prefers the app installed beside this ryoni, so a dev build
// opens its own app, then the one on PATH.
func appBinary() (string, error) {
	if exe, err := os.Executable(); err == nil {
		path := filepath.Join(filepath.Dir(exe), appName)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return path, nil
		}
	}
	if path, err := exec.LookPath(appName); err == nil {
		return path, nil
	}
	return "", errors.New("The Oni app is not installed.")
}
