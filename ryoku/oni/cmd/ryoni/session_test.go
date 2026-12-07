package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/wire"
)

const shieldedOnly = "This command is for the person at the desktop. Inside a shielded session only the agent commands work: context, ask, tool, http, run, fill, kura, saved, bot."

// TestUserVerbsInsideAShieldFailAtOnce plays a shield: a session token in
// the environment and only the agent socket in the runtime directory.
func TestUserVerbsInsideAShieldFailAtOnce(t *testing.T) {
	isolate(t)
	writeSettings(t, map[string]any{"on": true})
	t.Setenv("ONI_SESSION", "oni-session-token")
	f := newFakeOniOn(t, answer(map[string]any{wire.OpKuraNames: wire.KuraNamesResult{Items: []wire.NameEntry{}}}), wire.SideAgent)
	knocks := fakeStart(t, "ok")
	settingsFile := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "shell.json")
	before, _ := os.ReadFile(settingsFile)
	for _, args := range [][]string{
		{"status"},
		{"on"},
		{"off"},
		{"app"},
		{"harness", "list"},
		{"gate", "status"},
		{"approvals"},
		{"kura", "status"},
		{"kura", "lock"},
	} {
		start := time.Now()
		code, stdout, stderr := ryoni(t, "", args...)
		if code != 1 || stdout != "" || stderr != "ryoni: "+shieldedOnly+"\n" {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("%v took %s to refuse", args, elapsed)
		}
	}
	if after, _ := os.ReadFile(settingsFile); string(after) != string(before) {
		t.Fatal("a refused verb changed the settings")
	}
	if knocks.Load() != 0 || f.dialled(wire.SideAgent) != 0 {
		t.Fatal("a refused verb knocked on the shell or dialled onid")
	}
	if code, _, stderr := ryoni(t, "", "kura"); code != 0 {
		t.Fatalf("an agent verb failed inside the shield: %s", stderr)
	}
}

func TestOutsideASessionAMissingAdminSocketStillAsksTheShell(t *testing.T) {
	isolate(t)
	knocks := fakeStart(t, "error")
	code, _, stderr := ryoni(t, "", "harness", "list")
	if code != 1 || stderr != "ryoni: The Ryoku shell could not start Oni.\n" || knocks.Load() == 0 {
		t.Fatalf("exit %d, stderr %q, knocks %d", code, stderr, knocks.Load())
	}
}

func TestStartFailuresArePlainSentences(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{wire.NewError(wire.CodeUnavailable, "could not start Oni through the Ryoku shell: dial unix /run/user/1000/onid/start.sock: connect: no such file or directory"), "Oni could not be started: the Ryoku shell is not running."},
		{wire.NewError(wire.CodeUnavailable, "could not start Oni through the Ryoku shell: dial unix /run/user/1000/onid/start.sock: connect: connection refused"), "Oni could not be started: the Ryoku shell is not running."},
		{wire.NewError(wire.CodeUnavailable, "could not start Oni through the Ryoku shell: the Ryoku shell sent an invalid startup response"), "Oni could not be started: the Ryoku shell did not answer."},
		{wire.NewError(wire.CodeUnavailable, "the Ryoku shell could not start Oni"), "The Ryoku shell could not start Oni."},
		{wire.NewError(wire.CodeUnavailable, "Oni did not start in time"), "Oni did not start in time."},
		{wire.NewError(wire.CodeUnavailable, "Codex is not installed or not on PATH."), "Codex is not installed or not on PATH."},
	} {
		if got := sentence(tc.err); got != tc.want {
			t.Errorf("sentence(%q) = %q, want %q", tc.err, got, tc.want)
		}
		if got := sentence(tc.err); strings.Contains(got, "dial unix") {
			t.Errorf("sentence(%q) leaks the socket error", tc.err)
		}
	}
}
