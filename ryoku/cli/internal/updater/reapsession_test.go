package updater

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// stopShell reaches systemctl and the live shell, so the reap tail is tested on
// its own: a fake pkill on PATH only logs its argv, one tab-separated call per
// line, and never signals a process.
func TestReapSessionInstancesKillsKitHubAndComponents(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "pkill.log")
	script := "#!/bin/sh\nprintf '%s\\t' \"$@\" >> \"$PKILL_LOG\"\nprintf '\\n' >> \"$PKILL_LOG\"\n"
	if err := os.WriteFile(filepath.Join(bin, "pkill"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PKILL_LOG", log)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	reapSessionInstances()

	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		calls = append(calls, strings.Split(strings.TrimSuffix(line, "\t"), "\t"))
	}

	kitPattern := ""
	for _, c := range calls {
		if len(c) == 2 && c[0] == "-f" && strings.Contains(c[1], `kit\.qml`) {
			kitPattern = c[1]
		}
	}
	if kitPattern == "" {
		t.Fatalf("pkill log has no Kit reap, so a shipped Kit tab still needs a relogin: %v", calls)
	}
	// ryoku-kit leaves the instance running as `qs -p <abs path>`; the anchor
	// must spare the daemon, the shell and transient IPC clients.
	re := regexp.MustCompile(kitPattern)
	if !re.MatchString("qs -p /home/u/.config/quickshell/shell/kit.qml") {
		t.Errorf("Kit pattern %q does not match the ryoku-kit instance argv", kitPattern)
	}
	for _, spare := range []string{
		"qs -c shell",
		"qs -p /home/u/.config/quickshell/shell/shell.qml",
		"qs -p /home/u/.config/quickshell/shell/kit.qml ipc call kit open tools",
	} {
		if re.MatchString(spare) {
			t.Errorf("Kit pattern %q must not match %q", kitPattern, spare)
		}
	}

	want := [][]string{
		{"-f", "qs -c pill($| )"},
		{"-f", "qs -c launcher($| )"},
		{"-f", "qs -c visualizer($| )"},
		{"-f", "qs -c widgets($| )"},
		{"-f", "qs -c overview($| )"},
		{"-f", "qs -c plugins($| )"},
		{"-f", "qs -c wallpaper($| )"},
		{"-x", "ryoku-livewall"},
		{"-x", "mpvpaper"},
		{"-x", "phonto"},
		{"-f", "hub/quickshell"},
		{"-f", "qs -c hub($| )"},
		{"-f", `qs -p .*/quickshell/shell/kit\.qml$`},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("pkill calls = %v, want %v", calls, want)
	}
}
