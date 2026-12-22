package main

import (
	"testing"
)

func TestEnsureKdeConnectSkipsWhenAlive(t *testing.T) {
	oldAlive, oldStart := kdeConnectAlive, kdeConnectStart
	t.Cleanup(func() {
		kdeConnectAlive = oldAlive
		kdeConnectStart = oldStart
	})
	kdeConnectAlive = func() bool { return true }
	started := false
	kdeConnectStart = func(string) error {
		started = true
		return nil
	}
	if err := ensureKdeConnect(); err != nil {
		t.Fatal(err)
	}
	if started {
		t.Fatal("started kdeconnectd while the bus name was already owned")
	}
}

func TestEnsureKdeConnectUsesUserScope(t *testing.T) {
	stubNLLookPath(t, map[string]string{
		"kdeconnectd": "/usr/bin/kdeconnectd",
		"systemd-run": "/usr/bin/systemd-run",
		"systemctl":   "/usr/bin/systemctl",
	})
	stubNLProbe(t, fixedNLProbe("running\n", nil))
	name, args := userScopeCommand("/usr/bin/kdeconnectd")
	if name != "/usr/bin/systemd-run" {
		t.Fatalf("name = %q, want systemd-run", name)
	}
	if len(args) < 2 || args[len(args)-1] != "/usr/bin/kdeconnectd" {
		t.Fatalf("args = %q, want kdeconnectd after --", args)
	}
}

func TestEnsureKdeConnectFallsBackWithoutManager(t *testing.T) {
	stubNLLookPath(t, map[string]string{
		"kdeconnectd": "/usr/bin/kdeconnectd",
		"systemd-run": "/usr/bin/systemd-run",
		"systemctl":   "/usr/bin/systemctl",
	})
	stubNLProbe(t, fixedNLProbe("offline\n", nil))
	name, args := userScopeCommand("/usr/bin/kdeconnectd")
	if name != "/usr/bin/kdeconnectd" {
		t.Fatalf("name = %q, want direct kdeconnectd", name)
	}
	if len(args) != 0 {
		t.Fatalf("args = %q, want none", args)
	}
}

func TestEnsureKdeConnectStartsWhenMissing(t *testing.T) {
	oldAlive, oldStart := kdeConnectAlive, kdeConnectStart
	t.Cleanup(func() {
		kdeConnectAlive = oldAlive
		kdeConnectStart = oldStart
	})
	stubNLLookPath(t, map[string]string{"kdeconnectd": "/usr/bin/kdeconnectd"})
	kdeConnectAlive = func() bool { return false }
	var got string
	kdeConnectStart = func(bin string) error {
		got = bin
		return nil
	}
	if err := ensureKdeConnect(); err != nil {
		t.Fatal(err)
	}
	if got != "/usr/bin/kdeconnectd" {
		t.Fatalf("started %q", got)
	}
}
