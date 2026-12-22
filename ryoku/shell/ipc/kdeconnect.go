package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// kdeconnect.go starts kdeconnectd for the Phone tab. QML asks the daemon so
// the user-manager probe stays in userScopeCommand instead of a second copy
// in the shell UI.

const kdeConnectFallback = "/usr/lib/kdeconnectd"

// kdeConnectAlive reports whether org.kde.kdeconnect already answers on the
// session bus. Tests replace it.
var kdeConnectAlive = busKdeConnectAlive

// kdeConnectStart launches kdeconnectd. Tests replace it.
var kdeConnectStart = startKdeConnectDaemon

func busKdeConnectAlive() bool {
	busctl, err := scopeLookPath("busctl")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, busctl, "--user", "--timeout=2", "call",
		"org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "NameHasOwner", "s", "org.kde.kdeconnect").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "true") {
		return false
	}
	return exec.CommandContext(ctx, busctl, "--user", "--timeout=2", "call",
		"org.kde.kdeconnect", "/modules/kdeconnect",
		"org.freedesktop.DBus.Peer", "Ping").Run() == nil
}

func findKdeConnectd() (string, error) {
	if path, err := scopeLookPath("kdeconnectd"); err == nil {
		return path, nil
	}
	st, err := os.Stat(kdeConnectFallback)
	if err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
		return "", errors.New("kdeconnectd not found")
	}
	return kdeConnectFallback, nil
}

func startKdeConnectDaemon(bin string) error {
	name, args := userScopeCommand(bin)
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		if name == bin {
			return err
		}
		cmd = exec.Command(bin)
		if err := cmd.Start(); err != nil {
			return err
		}
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func ensureKdeConnect() error {
	if kdeConnectAlive() {
		return nil
	}
	bin, err := findKdeConnectd()
	if err != nil {
		return err
	}
	return kdeConnectStart(bin)
}

func (d *daemon) startKdeConnect() {
	d.registerCall("kdeconnect.ensure", func(json.RawMessage) (any, error) {
		return nil, ensureKdeConnect()
	})
}
