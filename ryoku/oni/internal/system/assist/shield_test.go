package assist

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/shield"
	"ryoku/oni/wire"
)

// withBubblewrap points the shield at bwrap, found on the real PATH, or
// skips when this machine cannot shield at all. The shield runs bubblewrap
// from one fixed path and never looks it up, so a test names that path.
func withBubblewrap(t *testing.T, bwrap string) {
	t.Helper()
	if bwrap == "" {
		t.Skip("bubblewrap is not installed")
	}
	saved := shield.BwrapPath
	shield.BwrapPath = bwrap
	t.Cleanup(func() { shield.BwrapPath = saved })
	if level := shield.Probe(); level.Name == shield.LevelNone {
		t.Skipf("the shield cannot work on this machine: %s", strings.Join(level.Reasons, " "))
	}
}

func TestShieldedAskRunsInsideTheShield(t *testing.T) {
	bwrap, _ := exec.LookPath("bwrap")
	home, _ := probeFixture(t)
	withBubblewrap(t, bwrap)
	var ended []Session
	sessions := NewSessions(SessionDeps{Ended: func(s Session) { ended = append(ended, s) }})
	r := probe(t, New(Deps{Sessions: sessions}))
	want := probeReport{
		WorkspaceWrite: "done",
		HomeWrite:      "refused",
		Canary:         "hidden",
		Secret:         "absent",
		Agent:          "connected",
		Control:        "failed",
	}
	got := r
	got.Session, got.Prompt, got.Image = "", "", ""
	if got != want {
		t.Fatalf("inside the shield:\n got %+v\nwant %+v", got, want)
	}
	if !strings.HasPrefix(r.Session, "oni-") {
		t.Fatalf("ONI_SESSION inside the shield is %q", r.Session)
	}
	if !strings.Contains(r.Prompt, shieldedNote) {
		t.Fatal("a shielded run was not told what it may change")
	}
	if _, err := os.Stat(filepath.Join(home, "escaped")); err == nil {
		t.Fatal("the shielded harness wrote into the home")
	}
	if len(ended) != 1 || !ended[0].Shielded || ended[0].Token != r.Session || sessions.Len() != 0 {
		t.Fatalf("the ask's session did not end with it: %+v, %d left", ended, sessions.Len())
	}
	if p := ended[0].Shield; p == nil || p.Workspace != ended[0].Workspace || !slices.Contains(p.ReadWrite, filepath.Join(home, ".omp")) {
		t.Fatalf("a shielded session keeps its profile for Kura runs: %+v", p)
	}
	if _, ok := sessions.Lookup(r.Session); ok {
		t.Fatal("the ended session's token still names it")
	}
}

func TestUnshieldedRecordRunsOpen(t *testing.T) {
	home, plan := probeFixture(t)
	off := false
	if _, err := harness.Update(wire.HarnessUpdateArgs{ID: "omp", Shield: &off}); err != nil {
		t.Fatal(err)
	}
	r := probe(t, New(Deps{}))
	if r.HomeWrite != "done" || r.Canary != "readable" || r.Control != "connected" || !strings.HasPrefix(r.Session, "oni-") {
		t.Fatalf("an unshielded harness runs as the user: %+v", r)
	}
	if strings.Contains(r.Prompt, shieldedNote) {
		t.Fatal("an unshielded run was told it is shielded")
	}
	if _, err := os.Stat(filepath.Join(home, "escaped")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(plan.Canary); err != nil {
		t.Fatal(err)
	}
}

// TestShieldedAskRefusedWithoutShield runs in a process of its own, where
// no earlier test can have found a working bubblewrap: the shield keeps
// the level of a machine that can shield for the life of the process.
func TestShieldedAskRefusedWithoutShield(t *testing.T) {
	if os.Getenv("ASSIST_SHIELD_NONE") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestShieldedAskRefusedWithoutShield$", "-test.count=1", "-test.v")
		cmd.Env = append(os.Environ(), "ASSIST_SHIELD_NONE=1")
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil || !strings.Contains(out.String(), "--- PASS: TestShieldedAskRefusedWithoutShield") {
			t.Fatalf("%v\n%s", err, out.String())
		}
		return
	}
	home := fixture(t, "omp", ": > \"$HOME/ran\"\n")
	// a machine without bubblewrap: nothing is installed at the fixed path
	shield.BwrapPath = filepath.Join(home, "no-bwrap")
	_, err := New(Deps{}).Ask(context.Background(), "hello")
	if wire.CodeOf(failure(err)) != wire.CodeUnavailable || !strings.Contains(err.Error(), "The shield cannot work on this machine") {
		t.Fatalf("a shielded ask without a shield: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "ran")); err == nil {
		t.Fatal("the harness ran open")
	}
}

// A chat's shield shows its own work folder and nothing of another chat's:
// every chat's folder is hidden and only the workspace is bound back.
func TestChatShieldHidesOtherChats(t *testing.T) {
	bwrap, _ := exec.LookPath("bwrap")
	harnesstest.Home(t)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	withBubblewrap(t, bwrap)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mine, theirs := paths.ChatWork("ask-mine"), paths.ChatWork("ask-theirs")
	for _, dir := range []string{mine, theirs} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(theirs, "note.txt"), []byte("their words"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mine, "note.txt"), []byte("my words"), 0o600); err != nil {
		t.Fatal(err)
	}
	sessions := NewSessions(SessionDeps{Self: self})
	script := `/bin/ls -A "$1"; echo "--"; /bin/ls -A "$1/ask-theirs" 2>&1 || echo "no listing"; /bin/cat "$1/ask-theirs/work/note.txt" 2>&1 || echo "no reading"; echo "--"; /bin/cat note.txt; echo; echo written > out.txt && echo "wrote"`
	s, err := sessions.Open("omp", OpenOptions{Argv: []string{"/bin/sh", "-c", script, "sh", paths.ChatFolders()}, Workspace: mine})
	if err != nil {
		t.Fatal(err)
	}
	defer sessions.Close(s.ID)
	if !s.Shielded {
		t.Fatal("the chat's session runs open")
	}
	out, err := s.Cmd().CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	text := string(out)
	listed, _, _ := strings.Cut(text, "--")
	if strings.TrimSpace(listed) != "ask-mine" || strings.Contains(text, "their words") || !strings.Contains(text, "no listing") || !strings.Contains(text, "no reading") {
		t.Fatalf("the chat saw another chat's folder:\n%s", text)
	}
	if !strings.Contains(text, "my words") || !strings.Contains(text, "wrote") {
		t.Fatalf("the chat lost its own folder:\n%s", text)
	}
	if data, err := os.ReadFile(filepath.Join(mine, "out.txt")); err != nil || string(data) != "written\n" {
		t.Fatalf("the chat's write did not reach its folder: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(theirs, "out.txt")); err == nil {
		t.Fatal("the write reached another chat")
	}
}
