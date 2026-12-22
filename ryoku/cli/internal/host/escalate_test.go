package host

import (
	"path/filepath"
	"strings"
	"testing"
)

// pkexec resolves a bare name through the caller's PATH, and this machine has a
// writable ~/.local/bin/ryoku-host. Every polkit rule that grants an action
// matches the packaged path, so the prompt must name that one file.
func TestEscalateNamesThePackagedHost(t *testing.T) {
	runner := &fakeRunner{}
	a, _, _ := testApp(runner, nil)
	if !filepath.IsAbs(hostProgram) {
		t.Fatalf("host program %q is not an absolute path", hostProgram)
	}
	for _, args := range [][]string{{"initramfs", "rebuild"}, {"keymap", "apply", "fr"}} {
		if code := commandExit(a.escalate(args...)); code != ExitOK {
			t.Fatalf("escalate %v code = %d", args, code)
		}
		got := argv(runner.commands[len(runner.commands)-1])
		if want := "pkexec " + hostProgram + " " + strings.Join(args, " "); got != want {
			t.Fatalf("argv = %q, want %q", got, want)
		}
	}
}
