package shield

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func stubSystem(t *testing.T, found bool, abi int, fails func(args []string) bool) system {
	t.Helper()
	bwrap := filepath.Join(t.TempDir(), "bwrap")
	if found {
		writeFile(t, bwrap, "")
	}
	return system{
		bwrap: bwrap,
		trial: func(_ string, args []string) error {
			if fails(args) {
				return errors.New("bwrap: setting up uid map: Permission denied")
			}
			return nil
		},
		landlockABI: func() int { return abi },
	}
}

func never([]string) bool  { return false }
func always([]string) bool { return true }
func disablesUserns(args []string) bool {
	return slices.Contains(args, "--disable-userns")
}

func TestProbe(t *testing.T) {
	relative := stubSystem(t, true, 6, never)
	relative.bwrap = "bwrap"
	for name, tc := range map[string]struct {
		sys           system
		level         string
		reasons       int
		mention       string
		disableUserns bool
	}{
		"no bubblewrap":           {stubSystem(t, false, 6, never), LevelNone, 1, "Bubblewrap is not installed", false},
		"relative bubblewrap":     {relative, LevelNone, 1, "not an absolute path", false},
		"no user namespaces":      {stubSystem(t, true, 6, always), LevelNone, 1, "user namespaces", false},
		"old bubblewrap":          {stubSystem(t, true, 6, disablesUserns), LevelPartial, 1, "bubblewrap 0.8", false},
		"no landlock scopes":      {stubSystem(t, true, 5, never), LevelPartial, 1, "Linux 6.12", true},
		"landlock off, old bwrap": {stubSystem(t, true, 0, disablesUserns), LevelPartial, 2, "", false},
		"everything":              {stubSystem(t, true, 6, never), LevelFull, 0, "", true},
	} {
		got := tc.sys.probe()
		if got.Name != tc.level || len(got.Reasons) != tc.reasons || got.disableUserns != tc.disableUserns {
			t.Errorf("%s: got %s with %q, disable userns %v", name, got.Name, got.Reasons, got.disableUserns)
			continue
		}
		if tc.mention != "" && !strings.Contains(got.Reasons[0], tc.mention) {
			t.Errorf("%s: reason %q does not say %q", name, got.Reasons[0], tc.mention)
		}
		for _, reason := range got.Reasons {
			if !strings.HasSuffix(reason, ".") || strings.Contains(reason, "bwrap:") {
				t.Errorf("%s: reason %q is not a plain sentence", name, reason)
			}
		}
	}
}

// The trials run the very sandbox Command builds, so a pass means the real
// run's namespaces work too.
func TestProbeTrialsTheRealNamespaces(t *testing.T) {
	var trials [][]string
	sys := stubSystem(t, true, 6, never)
	sys.trial = func(_ string, args []string) error { trials = append(trials, args); return nil }
	sys.probe()
	if len(trials) != 2 {
		t.Fatalf("%d trials, want 2", len(trials))
	}
	for i, disable := range []bool{false, true} {
		base := append(namespaceArgs(disable), filesystemArgs("/run")...)
		if !slices.Equal(trials[i][:len(base)], base) {
			t.Errorf("trial %d = %q, want it to start with %q", i, trials[i], base)
		}
	}
}

// useBwrap points the shield at path and forgets any earlier probe until the
// test ends.
func useBwrap(t *testing.T, path string) {
	t.Helper()
	saved := BwrapPath
	reset := func() {
		probed.Lock()
		probed.level, probed.bwrap = nil, ""
		probed.Unlock()
	}
	BwrapPath = path
	reset()
	t.Cleanup(func() { BwrapPath = saved; reset() })
}

// fakeBwrapOnPath puts a bwrap first on PATH that leaves a mark when run.
func fakeBwrapOnPath(t *testing.T) (mark string) {
	t.Helper()
	dir := t.TempDir()
	mark = filepath.Join(dir, "ran")
	writeFile(t, filepath.Join(dir, "bwrap"), "#!/bin/sh\ntouch '"+mark+"'\nexit 0\n")
	if err := os.Chmod(filepath.Join(dir, "bwrap"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return mark
}

// A relative BwrapPath is refused outright, and no bubblewrap is looked up
// on PATH in its place.
func TestARelativeBwrapIsRefused(t *testing.T) {
	isolate(t)
	mark := fakeBwrapOnPath(t)
	useBwrap(t, "bwrap")
	level := Probe()
	if level.Name != LevelNone || !strings.Contains(strings.Join(level.Reasons, " "), "not an absolute path") {
		t.Fatalf("level %s, reasons %q", level.Name, level.Reasons)
	}
	f := newFixture(t)
	if _, err := Command(f.profile, f.self, []string{"true"}); err == nil {
		t.Fatal("Command ran with a relative bubblewrap")
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("the bubblewrap on PATH was run")
	}
}

// With bubblewrap at its fixed path, the probe and the command use that one
// even when another bwrap comes first on PATH.
func TestTheBwrapOnPathIsNeverRun(t *testing.T) {
	isolate(t)
	if _, err := os.Stat("/usr/bin/bwrap"); err != nil {
		t.Skip("no bubblewrap at /usr/bin/bwrap here")
	}
	mark := fakeBwrapOnPath(t)
	useBwrap(t, "/usr/bin/bwrap")
	level := Probe()
	if level.Name == LevelNone {
		t.Skipf("the shield cannot work here: %q", level.Reasons)
	}
	f := newFixture(t)
	cmd, err := Command(f.profile, f.self, []string{"true"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != "/usr/bin/bwrap" {
		t.Fatalf("the command runs %s", cmd.Path)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("the bubblewrap on PATH was run by the probe")
	}
}
