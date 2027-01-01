package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestParseProcSwaps(t *testing.T) {
	in := "Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n" +
		"/swap/swapfile                          file\t\t16777212\t1744224\t\t-1\n" +
		"/dev/nvme0n1p3                          partition\t8388604\t0\t\t-2\n" +
		"/var/lib/with\\040space/swapfile         file\t\t1024\t\t0\t\t-3\n"
	got := parseProcSwaps(in)
	if len(got) != 2 {
		t.Fatalf("got %d file swaps, want 2 (partition excluded): %+v", len(got), got)
	}
	if got[0].path != "/swap/swapfile" || got[0].sizeKB != 16777212 {
		t.Errorf("first swap = %+v, want path /swap/swapfile size 16777212", got[0])
	}
	if got[1].path != "/var/lib/with space/swapfile" {
		t.Errorf("escaped path = %q, want the \\040 unescaped to a space", got[1].path)
	}
}

func TestParseProcSwapsHeaderOnly(t *testing.T) {
	if got := parseProcSwaps("Filename Type Size Used Priority\n"); len(got) != 0 {
		t.Errorf("header-only input should yield no swaps, got %+v", got)
	}
}

func TestDirOnlyContains(t *testing.T) {
	dir := t.TempDir()
	if dirOnlyContains(dir, "swapfile") {
		t.Error("empty dir should not report only-contains")
	}
	if err := os.WriteFile(filepath.Join(dir, "swapfile"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !dirOnlyContains(dir, "swapfile") {
		t.Error("dir holding only the swapfile should match")
	}
	// a second file must block the auto-fix; surgery never runs on a shared dir.
	if err := os.WriteFile(filepath.Join(dir, "other"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	if dirOnlyContains(dir, "swapfile") {
		t.Error("dir with an extra file must not match")
	}
}

func TestNonEmptyLines(t *testing.T) {
	got := nonEmptyLines("a\n\n  \nb\n")
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("nonEmptyLines dropped wrong lines: %q", got)
	}
}

func TestStaleInstallMapper(t *testing.T) {
	const node = "/dev/mapper/root"
	cases := []struct {
		name    string
		nodes   []string
		root    string
		mounted map[string]bool
		want    string
	}{
		{"orphan, nothing mounted", []string{node}, "/dev/nvme0n1p2", nil, "root"},
		{"is the live root", []string{node}, node, map[string]bool{node: true}, ""},
		{"mounted as a target", []string{node}, "/dev/sda1", map[string]bool{node: true}, ""},
		{"absent", nil, "/dev/nvme0n1p2", nil, ""},
		{"only a differently named crypt", []string{"/dev/mapper/cr"}, "/dev/sda1", nil, ""},
	}
	for _, c := range cases {
		if got := staleInstallMapper(c.nodes, c.root, c.mounted); got != c.want {
			t.Errorf("%s: staleInstallMapper = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseCryptMapperNodes(t *testing.T) {
	if got := parseCryptMapperNodes("No devices found\n"); got != nil {
		t.Errorf("\"No devices found\" should yield no nodes, got %v", got)
	}
	if got := parseCryptMapperNodes(""); got != nil {
		t.Errorf("empty output should yield no nodes, got %v", got)
	}
	got := parseCryptMapperNodes("root\t(254:0)\nbackup (254:1)\n")
	if len(got) != 2 || got[0] != "/dev/mapper/root" || got[1] != "/dev/mapper/backup" {
		t.Errorf("parseCryptMapperNodes = %v, want the two /dev/mapper paths", got)
	}
}

func TestBaseSource(t *testing.T) {
	if got := baseSource("  /dev/mapper/root[/@home] "); got != "/dev/mapper/root" {
		t.Errorf("baseSource kept the subvolume suffix: %q", got)
	}
	if got := baseSource("/dev/nvme0n1p2"); got != "/dev/nvme0n1p2" {
		t.Errorf("baseSource mangled a plain device: %q", got)
	}
}

func TestTailLines(t *testing.T) {
	if got := tailLines("1\n2\n3\n4\n5", 2); got != "4\n5" {
		t.Errorf("tailLines = %q, want \"4\\n5\"", got)
	}
	if got := tailLines("1\n2", 10); got != "1\n2" {
		t.Errorf("tailLines fewer-than-n = %q, want \"1\\n2\"", got)
	}
}

func TestReportPathOverride(t *testing.T) {
	if got := reportPath("/tmp/x.txt"); got != "/tmp/x.txt" {
		t.Errorf("explicit path = %q, want /tmp/x.txt", got)
	}
	t.Setenv("XDG_STATE_HOME", "/state")
	if got := reportPath(""); got != "/state/ryoku/doctor-report.txt" {
		t.Errorf("default path = %q, want /state/ryoku/doctor-report.txt", got)
	}
}

func TestRecStatusLabels(t *testing.T) {
	for s, want := range map[recStatus]string{recOK: "ok", recFixed: "fixed", recWouldFix: "todo", recWarn: "warn", recFailed: "fail"} {
		if got := s.label(); got != want {
			t.Errorf("label(%d) = %q, want %q", s, got, want)
		}
	}
}

func TestGatherReportIncludesFindings(t *testing.T) {
	fs := []finding{{name: "swap kept out of snapshots", res: warnRes("swapfile in @").withFix("ryoku doctor")}}
	rep := gatherReport(fs)
	for _, want := range []string{"Ryoku diagnostic report", "swap kept out of snapshots", "swapfile in @", "fix: ryoku doctor", "## system", "## memory", "## packages"} {
		if !strings.Contains(rep, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestShellDaemonReachable(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if shellDaemonReachable() {
		t.Fatal("with no socket the daemon must read as unreachable")
	}
	ln, err := net.Listen("unix", filepath.Join(dir, "ryoku-shell.sock"))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			b := make([]byte, 64)
			n, _ := c.Read(b)
			if strings.HasPrefix(strings.TrimSpace(string(b[:n])), "ping") {
				fmt.Fprintln(c, "ok")
			}
			c.Close()
		}
	}()
	if !shellDaemonReachable() {
		t.Fatal("a daemon answering ping with ok must read as reachable")
	}
}

func TestReconcileShellDaemonOutsideSession(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no provider binary resolves, so no live instance
	if r := reconcileShellDaemon(true); r.status != recOK {
		t.Fatalf("outside a live session the daemon check must be ok, got %q: %s", r.status.label(), r.detail)
	}
}

func TestDaemonIsStale(t *testing.T) {
	cases := []struct {
		name      string
		live, sig string
		ok        bool
		want      bool
	}{
		{"bound to a dead instance", "live", "dead", true, true},
		{"bound to the live instance", "live", "live", true, false},
		{"signature unavailable (old daemon)", "live", "", false, false},
	}
	for _, c := range cases {
		if got := daemonIsStale(c.live, c.sig, c.ok); got != c.want {
			t.Errorf("%s: daemonIsStale(%q, %q, %v) = %v, want %v", c.name, c.live, c.sig, c.ok, got, c.want)
		}
	}
}

func TestDaemonBinaryReplaced(t *testing.T) {
	cases := []struct {
		name, cmdline, exe string
		want               bool
	}{
		{"packaged daemon on deleted binary", "/usr/bin/ryoku-shell\x00daemon\x00", "/usr/bin/ryoku-shell (deleted)", true},
		{"bare name on deleted binary", "ryoku-shell\x00daemon\x00", "/home/u/.local/bin/ryoku-shell (deleted)", true},
		{"daemon on live binary", "/usr/bin/ryoku-shell\x00daemon\x00", "/usr/bin/ryoku-shell", false},
		{"other subcommand", "/usr/bin/ryoku-shell\x00quit\x00", "/usr/bin/ryoku-shell (deleted)", false},
		{"other binary", "/usr/bin/other-shell\x00daemon\x00", "/usr/bin/other-shell (deleted)", false},
		{"doctor's own grep-alike shell", "bash\x00-c\x00ryoku-shell daemon\x00", "/usr/bin/bash", false},
	}
	for _, c := range cases {
		if got := daemonBinaryReplaced(c.cmdline, c.exe); got != c.want {
			t.Errorf("%s: daemonBinaryReplaced = %v, want %v", c.name, got, c.want)
		}
	}
}

// A reachable daemon bound to a previous compositor instance must be flagged for
// a restart, not passed as healthy -- the frozen-workspaces / dead-power bug.
func TestReconcileShellDaemonStale(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)

	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ryoku-shell"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A fake provider whose caps report a live instance handle, resolved
	// hermetically through RYOKU_WM so the test needs no session.
	caps := `#!/bin/sh
if [ "$1" = caps ]; then
  echo '{"name":"hyprland","instance":"live-instance","supports":[],"workspaceModel":"fixed"}'
fi
`
	if err := os.WriteFile(filepath.Join(bin, "ryoku-wm-hyprland"), []byte(caps), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("RYOKU_WM", "hyprland")

	ln, err := net.Listen("unix", filepath.Join(dir, "ryoku-shell.sock"))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			b := make([]byte, 64)
			n, _ := c.Read(b)
			switch strings.TrimSpace(string(b[:n])) {
			case "ping":
				fmt.Fprintln(c, "ok")
			case "signature":
				fmt.Fprintln(c, "stale-instance") // a different instance than live
			}
			c.Close()
		}
	}()

	if r := reconcileShellDaemon(true); r.status != recWouldFix { // check-only: detect, don't restart
		t.Fatalf("a reachable-but-stale daemon must be flagged (todo), got %q: %s", r.status.label(), r.detail)
	}
}

func TestHyprLuaSane(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"valid monitor", "hl.monitor({ output = \"\", mode = \"highrr\", scale = 1 })\n", true},
		{"comment only", "-- managed by ryoku-monitor\n", true},
		{"truncated mid-call", "hl.monitor({ output = \"DP-1\", mode = \"hi", false},
		{"empty", "   \n\n", false},
	}
	for _, c := range cases {
		if got := hyprLuaSane(c.in); got != c.want {
			t.Errorf("%s: hyprLuaSane()=%v, want %v", c.name, got, c.want)
		}
	}
}

// torn generated drop-in -> detected and repaired to a parseable safe seed;
// a valid sibling stays untouched, and the fix is idempotent. PATH is wiped
// so the test never touches luac/the provider/ryoku-monitor: just the structural
// check + the safe-seed fallback, deterministically.
func TestReconcileHyprlandConfigRepairsCorruptDropin(t *testing.T) {
	t.Setenv("RYOKU_WM", "hyprland") // this reconciler is Hyprland's; pin the provider
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", "")

	hypr := filepath.Join(home, ".config", "hypr")
	if err := os.MkdirAll(hypr, 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(name, body string) {
		if err := os.WriteFile(filepath.Join(hypr, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	get := func(name string) string {
		b, err := os.ReadFile(filepath.Join(hypr, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	put("hyprland.lua", "pcall(require, \"monitors\")\n")
	put("monitors.lua", "hl.monitor({ output = \"DP-1\", mode = \"hi") // truncated mid-write
	put("gpu.lua", "-- placeholder\n")                                 // valid

	if r := reconcileHyprlandConfig(true); r.status != recWouldFix {
		t.Fatalf("check-only: status=%s detail=%q, want todo", r.status.label(), r.detail)
	}
	if !strings.Contains(get("monitors.lua"), "mode = \"hi") {
		t.Fatal("check-only must not modify the drop-in")
	}

	if r := reconcileHyprlandConfig(false); r.status != recFixed {
		t.Fatalf("fix: status=%s detail=%q, want fixed", r.status.label(), r.detail)
	}
	if got := get("monitors.lua"); !hyprLuaSane(got) {
		t.Fatalf("monitors.lua not parseable after repair: %q", got)
	}
	if got := get("gpu.lua"); got != "-- placeholder\n" {
		t.Fatalf("valid gpu.lua must be left untouched, got %q", got)
	}

	if r := reconcileHyprlandConfig(false); r.status != recOK {
		t.Fatalf("second run: status=%s, want ok", r.status.label())
	}
}

func TestReconcileHyprlandConfigNoConfig(t *testing.T) {
	t.Setenv("RYOKU_WM", "hyprland") // this reconciler is Hyprland's; pin the provider
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", "")
	if r := reconcileHyprlandConfig(false); r.status != recOK {
		t.Fatalf("no hyprland.lua: status=%s, want ok", r.status.label())
	}
}

func TestReconcileThemeLua(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", "")

	hypr := filepath.Join(home, ".config", "hypr")
	if err := os.MkdirAll(hypr, 0o755); err != nil {
		t.Fatal(err)
	}
	themeLua := filepath.Join(hypr, "theme.lua")

	// absent: nothing to prune.
	if r := reconcileThemeLua(false); r.status != recOK {
		t.Fatalf("absent: status=%s, want ok", r.status.label())
	}

	// present: check-only reports the fix without removing the file.
	if err := os.WriteFile(themeLua, []byte("hl.curve(\"x\", {})\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := reconcileThemeLua(true); r.status != recWouldFix {
		t.Fatalf("check-only: status=%s detail=%q, want todo", r.status.label(), r.detail)
	}
	if !sys.Exists(themeLua) {
		t.Fatal("check-only must not remove theme.lua")
	}

	// fix: the orphaned file is pruned.
	if r := reconcileThemeLua(false); r.status != recFixed {
		t.Fatalf("fix: status=%s detail=%q, want fixed", r.status.label(), r.detail)
	}
	if sys.Exists(themeLua) {
		t.Fatal("fix must remove the orphaned theme.lua")
	}

	// idempotent: a second run is a clean ok.
	if r := reconcileThemeLua(false); r.status != recOK {
		t.Fatalf("second run: status=%s, want ok", r.status.label())
	}
}

// the snapper reconciler's decision logic lives in planSnapper, a pure
// function of an observed snapperState. exercising it directly stays
// hermetic: no real /etc, no snapper or btrfs invocation, just the branch
// table reconcileSnapper switches on.
func TestPlanSnapper(t *testing.T) {
	consistent := snapperState{
		rootIsBtrfs:         true,
		configExists:        true,
		snapshotsExists:     true,
		snapshotsIsSubvol:   true,
		snapshotsMode:       0o750,
		confdExists:         true,
		confdContents:       "SNAPPER_CONFIGS=\"root\"\n",
		snapperInstalled:    true,
		snapPacInstalled:    true,
		limineInstalled:     true,
		limineSyncInstalled: true,
		limineSyncEnabled:   true,
	}
	withMode := func(m os.FileMode) snapperState { s := consistent; s.snapshotsMode = m; return s }
	withConfd := func(c string) snapperState { s := consistent; s.confdContents = c; return s }
	plainSnapshotsDir := func() snapperState { s := consistent; s.snapshotsIsSubvol = false; return s }
	noSnapPac := func() snapperState { s := consistent; s.snapPacInstalled = false; return s }
	nonLimine := func() snapperState {
		s := consistent
		s.limineInstalled, s.limineSyncInstalled, s.limineSyncEnabled = false, false, false
		return s
	}
	noLimineSync := func() snapperState {
		s := consistent
		s.limineSyncInstalled = false
		s.limineSyncEnabled = false
		return s
	}
	syncDisabled := func() snapperState { s := consistent; s.limineSyncEnabled = false; return s }

	cases := []struct {
		name        string
		in          snapperState
		want        snapperOutcome
		wantProblem string // substring expected in problems, empty when none
	}{
		{"missing config + btrfs + snapper installed converges with create", snapperState{rootIsBtrfs: true, snapperInstalled: true}, snapperCreate, ""},
		{"missing config + btrfs + snapper not installed recommends install", snapperState{rootIsBtrfs: true}, snapperWarnMissingPkgs, ""},
		{"missing config + non-btrfs root warns honestly", snapperState{rootIsBtrfs: false}, snapperWarnNotBtrfs, ""},
		{"missing config + install-time opt-out marker is respected, not converged", snapperState{rootIsBtrfs: true, snapperInstalled: true, optedOut: true}, snapperOptedOut, ""},
		{"existing config wins over a stale opt-out marker", func() snapperState { s := consistent; s.optedOut = true; return s }(), snapperOK, ""},
		{"present + consistent reads ok", consistent, snapperOK, ""},
		{"/.snapshots wrong mode warns inconsistent", withMode(0o755), snapperWarnInconsistent, "mode 0755"},
		{"conf.d missing root warns inconsistent", withConfd("SNAPPER_CONFIGS=\"home\"\n"), snapperWarnInconsistent, "does not list the root config"},
		{"/.snapshots is plain dir warns inconsistent", plainSnapshotsDir(), snapperWarnInconsistent, "plain directory"},
		{"configured but snap-pac missing recommends it", noSnapPac(), snapperWarnInconsistent, "snap-pac"},
		{"configured but limine-snapper-sync missing recommends it", noLimineSync(), snapperWarnInconsistent, "limine-snapper-sync"},
		{"sync installed but service disabled tells the exact enable", syncDisabled(), snapperWarnInconsistent, "limine-snapper-sync.service is disabled"},
		{"non-limine box is healthy without the sync package", nonLimine(), snapperOK, ""},
		{"a converted or declined box does not nag about snap-pac", func() snapperState { s := noSnapPac(); s.snapPacLeftOut = true; return s }(), snapperOK, ""},
		{"a no to limine-snapper-sync is not nagged about", func() snapperState { s := noLimineSync(); s.limineSyncDeclined = true; return s }(), snapperOK, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, problems := planSnapper(c.in)
			if got != c.want {
				t.Fatalf("planSnapper outcome = %d, want %d (problems=%v)", got, c.want, problems)
			}
			if c.wantProblem == "" {
				if len(problems) != 0 {
					t.Errorf("unexpected problems: %v", problems)
				}
				return
			}
			joined := strings.Join(problems, " | ")
			if !strings.Contains(joined, c.wantProblem) {
				t.Errorf("problems = %q, want one containing %q", joined, c.wantProblem)
			}
		})
	}
}

func TestPlanSnapperVoidUsesHostSnapshotStack(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "xbps")
	base := snapperState{
		manager:             host.XBPS,
		rootIsBtrfs:         true,
		configExists:        true,
		snapshotsExists:     true,
		snapshotsIsSubvol:   true,
		snapshotsMode:       0o750,
		confdExists:         true,
		confdContents:       "SNAPPER_CONFIGS=\"root\"\n",
		snapperInstalled:    true,
		limineInstalled:     true,
		limineSyncInstalled: true,
		limineSyncEnabled:   true,
	}
	if got, problems := planSnapper(base); got != snapperOK || len(problems) != 0 {
		t.Fatalf("Void without snap-pac = %v %v, want healthy", got, problems)
	}

	missingSync := base
	missingSync.limineSyncInstalled = false
	got, problems := planSnapper(missingSync)
	joined := strings.Join(problems, " ")
	if got != snapperWarnInconsistent || !strings.Contains(joined, "limine-snapper-sync") {
		t.Fatalf("missing sync = %v %q", got, joined)
	}
	for _, forbidden := range []string{"pacman", "AUR", "systemctl"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("Void missing-package advice mentions %q: %q", forbidden, joined)
		}
	}

	disabled := base
	disabled.limineSyncEnabled = false
	got, problems = planSnapper(disabled)
	joined = strings.Join(problems, " ")
	if got != snapperWarnInconsistent || !strings.Contains(joined, "ryoku-host svc --system enable --now limine-snapper-sync.service") {
		t.Fatalf("disabled sync = %v %q, want host service advice", got, joined)
	}
	if strings.Contains(joined, "systemctl") {
		t.Fatalf("Void service advice leaked systemctl: %q", joined)
	}
}

// mergedConfdRoot decides how /etc/conf.d/snapper changes when doctor writes
// the snapper root config. it must add "root" without dropping anything a
// human (or another tool) already put in the file.
func TestMergedConfdRoot(t *testing.T) {
	// missing file: doctor writes the canonical snippet.
	out, changed := mergedConfdRoot(false, "")
	if !changed || !strings.Contains(out, `SNAPPER_CONFIGS="root"`) {
		t.Errorf("missing file: changed=%v out=%q, want canonical content with root", changed, out)
	}

	// already lists root: leave the file alone (idempotent doctor).
	in := "SNAPPER_CONFIGS=\"root\"\n"
	if out, changed := mergedConfdRoot(true, in); changed || out != in {
		t.Errorf("present+root: changed=%v out=%q, want unchanged", changed, out)
	}

	// lists another config: append root, keep the existing one.
	in = "SNAPPER_CONFIGS=\"home\"\n"
	out, changed = mergedConfdRoot(true, in)
	if !changed || !strings.Contains(out, `SNAPPER_CONFIGS="home root"`) {
		t.Errorf("present+home: changed=%v out=%q, want root appended after home", changed, out)
	}

	// no SNAPPER_CONFIGS line at all: add one, keep surrounding lines.
	in = "# user comment\n"
	out, changed = mergedConfdRoot(true, in)
	if !changed || !strings.Contains(out, `SNAPPER_CONFIGS="root"`) || !strings.Contains(out, "# user comment") {
		t.Errorf("no SNAPPER_CONFIGS line: changed=%v out=%q, want root line added and comment kept", changed, out)
	}
}

// reconcileDisplayModes gates on a live session and delegates to `ryoku-monitor
// settle`; drive detection and stub ryoku-monitor so the outcomes are deterministic.
func TestReconcileDisplayModes(t *testing.T) {
	bin := t.TempDir()
	mkExec := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// ryoku-monitor stub: `settle --check` exits $CHK, `settle` exits $SET.
	mkExec("ryoku-monitor", "#!/bin/sh\n"+
		"if [ \"$1\" = settle ] && [ \"$2\" = --check ]; then exit ${CHK:-0}; fi\n"+
		"if [ \"$1\" = settle ]; then exit ${SET:-0}; fi\nexit 0\n")
	t.Setenv("PATH", bin)
	t.Setenv("RYOKU_WM", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "hyprland") // a live session for wm.Detect()

	t.Setenv("CHK", "0") // every display at its best available mode
	if r := reconcileDisplayModes(false); r.status != recOK {
		t.Fatalf("settled: got %s (%q), want ok", r.status.label(), r.detail)
	}
	t.Setenv("CHK", "1") // a display is below its available resolution
	if r := reconcileDisplayModes(true); r.status != recWouldFix {
		t.Fatalf("drift check-only: got %s, want todo", r.status.label())
	}
	t.Setenv("SET", "0") // settle recovers it
	if r := reconcileDisplayModes(false); r.status != recFixed {
		t.Fatalf("drift apply: got %s, want fixed", r.status.label())
	}
	t.Setenv("SET", "1") // settle cannot recover it
	if r := reconcileDisplayModes(false); r.status != recWarn {
		t.Fatalf("settle failed: got %s, want warn", r.status.label())
	}
	t.Setenv("RYOKU_WM", "none") // no live session for wm.Detect()
	if r := reconcileDisplayModes(false); r.status != recOK {
		t.Fatalf("no session: got %s, want ok", r.status.label())
	}
}

func TestConfiguredCursor(t *testing.T) {
	if th, sz := configuredCursor(nil); th != defaultCursorTheme || sz != 24 {
		t.Fatalf("no store: got %q/%d, want %s/24", th, sz, defaultCursorTheme)
	}
	if th, sz := configuredCursor([]byte(`{"desktop":{"cursor":{"theme":"phinger-cursors","size":32}}}`)); th != "phinger-cursors" || sz != 32 {
		t.Fatalf("override: got %q/%d, want phinger-cursors/32", th, sz)
	}
	if th, sz := configuredCursor([]byte(`not json`)); th != defaultCursorTheme || sz != 24 {
		t.Fatalf("garbage store must fall back to the default: got %q/%d", th, sz)
	}
	// "Follow the wallpaper" is a role, not a theme name; the check must see the
	// concrete theme it resolves to, or it resets a working pick.
	if th, _ := configuredCursor([]byte(`{"desktop":{"cursor":{"theme":"DYNAMIC"}}}`)); th != wm.CursorThemeMaterial {
		t.Fatalf("DYNAMIC resolved to %q, want %q", th, wm.CursorThemeMaterial)
	}
}

func TestStripCursorMaterial(t *testing.T) {
	raw := []byte(`{"desktop":{"cursor":{"material":true,"size":18}}}`)
	out, changed, err := stripCursorMaterial(raw)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v, want the key dropped", changed, err)
	}
	if _, sz := configuredCursor(out); sz != 18 {
		t.Fatalf("strip lost the size: got %d", sz)
	}
	var cfg map[string]any
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatal(err)
	}
	cur := cfg["desktop"].(map[string]any)["cursor"].(map[string]any)
	if _, ok := cur["material"]; ok {
		t.Fatal("material survived")
	}
	if _, changed, err := stripCursorMaterial([]byte(`{"desktop":{"cursor":{"size":18}}}`)); changed || err != nil {
		t.Fatalf("a clean store must not rewrite: changed=%v err=%v", changed, err)
	}
}

func TestCursorThemeInstalled(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Real-Theme", "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	// a theme dir with no cursors/ subdir is an index-only stub, not usable.
	if err := os.MkdirAll(filepath.Join(root, "Stub-Theme"), 0o755); err != nil {
		t.Fatal(err)
	}
	dirs := []string{root}
	if !cursorThemeInstalled("Real-Theme", dirs) {
		t.Error("Real-Theme with a cursors/ dir must count as installed")
	}
	if cursorThemeInstalled("Stub-Theme", dirs) {
		t.Error("a theme with no cursors/ dir must not count as installed")
	}
	if cursorThemeInstalled("", dirs) || cursorThemeInstalled("Absent", dirs) {
		t.Error("empty or absent theme must not count as installed")
	}
}

func TestResetCursorTheme(t *testing.T) {
	out, err := resetCursorTheme([]byte(`{"desktop":{"cursor":{"theme":"phinger-cursors","size":32},"input":{"sensitivity":0.2}}}`), defaultCursorTheme)
	if err != nil {
		t.Fatal(err)
	}
	th, sz := configuredCursor(out)
	if th != defaultCursorTheme || sz != 32 {
		t.Fatalf("reset kept theme %q size %d, want %s/32 (size preserved)", th, sz, defaultCursorTheme)
	}
	if !strings.Contains(string(out), "sensitivity") {
		t.Error("reset dropped an unrelated key")
	}
}

// the converge path: a Hub-picked theme that is not on disk resets to the
// package-guaranteed default, then a re-run is a no-op.
func TestReconcileCursorThemeConverge(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", t.TempDir()) // no provider on PATH; the live setcursor no-ops
	if err := os.MkdirAll(filepath.Join(home, ".config", "hypr"), 0o755); err != nil {
		t.Fatal(err)
	}
	// the default is present in a per-user icon dir (independent of /usr/share).
	if err := os.MkdirAll(filepath.Join(home, ".local", "share", "icons", defaultCursorTheme, "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(home, ".config", "ryoku", "desktop.json")
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, []byte(`{"desktop":{"cursor":{"theme":"No-Such-Cursor-Theme","size":28}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := reconcileCursorTheme(true); r.status != recWouldFix {
		t.Fatalf("check-only on a missing theme: got %s, want todo", r.status.label())
	}
	r := reconcileCursorTheme(false)
	if r.status != recFixed {
		t.Fatalf("apply on a missing theme: got %s (%s), want fixed", r.status.label(), r.detail)
	}
	// the detail must name both sides so the user understands the reset.
	if !strings.Contains(r.detail, "No-Such-Cursor-Theme") || !strings.Contains(r.detail, defaultCursorTheme) {
		t.Errorf("fixed detail must name the missing theme and the default: %q", r.detail)
	}
	raw, _ := os.ReadFile(store)
	if th, sz := configuredCursor(raw); th != defaultCursorTheme || sz != 28 {
		t.Fatalf("after reset the store has %q/%d, want %s/28 (size kept)", th, sz, defaultCursorTheme)
	}
	if r := reconcileCursorTheme(false); r.status != recOK {
		t.Fatalf("idempotent re-run: got %s (%s), want ok", r.status.label(), r.detail)
	}
}

// The sddm greeter (neither owner nor group member of the theme) reads it only
// through the world bits, and the dir must be root-owned. The broken case the
// reconciler heals is a catalogue skin left 0700 user-owned by an old `cp -a`.
func TestGreeterThemeHealthy(t *testing.T) {
	cases := []struct {
		name     string
		uid      uint32
		dir, qml os.FileMode
		want     bool
	}{
		{"root-owned, world-readable (fresh install)", 0, 0o755, 0o644, true},
		{"user-owned 0700 catalogue skin (the bug)", 1000, 0o700, 0o644, false},
		{"user-owned but world-readable: still wrong owner", 1000, 0o755, 0o644, false},
		{"root-owned but dir not traversable by other", 0, 0o700, 0o644, false},
		{"root-owned but Main.qml not world-readable", 0, 0o755, 0o600, false},
		{"root-owned group-only: sddm is other, not group", 0, 0o750, 0o640, false},
	}
	for _, c := range cases {
		if got := greeterThemeHealthy(c.uid, c.dir, c.qml); got != c.want {
			t.Errorf("%s: greeterThemeHealthy(%d, %o, %o) = %v, want %v", c.name, c.uid, c.dir, c.qml, got, c.want)
		}
	}
}

func TestSDDMWaylandBodyForcesQtWayland(t *testing.T) {
	body := sddmWaylandBody()
	for _, line := range []string{
		"[General]",
		"DisplayServer=wayland",
		"GreeterEnvironment=QT_QPA_PLATFORM=wayland,XCURSOR_THEME=Bibata-Modern-Ice,XCURSOR_SIZE=24,QML_XHR_ALLOW_FILE_READ=1",
		"[Wayland]",
		"CompositorCommand=",
		"SessionCommand=",
		"[Users]",
		"HideShells=/sbin/nologin,/usr/sbin/nologin,/usr/bin/nologin,/bin/false,/usr/bin/false",
	} {
		if !strings.Contains(body, line) {
			t.Errorf("sddmWaylandBody() missing %q:\n%s", line, body)
		}
	}
}

// the greeter compositor fallback must pin weston's software cursor path on
// NVIDIA: the driver accepts the hardware cursor plane without displaying it,
// so the login pointer vanishes (#184).
func TestGreeterCompositorSoftwareCursorOnNVIDIA(t *testing.T) {
	wrapper, vendorGlob := greeterCompositorBin, nvidiaVendorGlob
	defer func() { greeterCompositorBin, nvidiaVendorGlob = wrapper, vendorGlob }()

	dir := t.TempDir()
	vendor := filepath.Join(dir, "card0", "device", "vendor")
	if err := os.MkdirAll(filepath.Dir(vendor), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vendor, []byte("0x8086\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nvidiaVendorGlob = filepath.Join(dir, "card*", "device", "vendor")

	greeterCompositorBin = "/nonexistent/greeter"
	if got := greeterCompositor(); got != "weston --shell=kiosk" {
		t.Errorf("greeterCompositor() on Intel = %q", got)
	}

	if err := os.WriteFile(vendor, []byte("0x10de\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := greeterCompositor(); got != "weston --shell=kiosk --renderer=pixman" {
		t.Errorf("greeterCompositor() on NVIDIA = %q", got)
	}
}

// the login-screen pointer break: the greeter and weston fall back to the cursor
// theme literally named "default", and Ryoku shipped none. The stub must be a
// valid index.theme that inherits the shipped Bibata set so the fallback lands
// on a real cursor.
func TestDefaultCursorIndexInheritsShipped(t *testing.T) {
	body := defaultCursorIndexBody()
	for _, line := range []string{
		"[Icon Theme]",
		"Inherits=" + defaultCursorTheme,
	} {
		if !strings.Contains(body, line) {
			t.Errorf("defaultCursorIndexBody() missing %q:\n%s", line, body)
		}
	}
	if defaultCursorTheme != "Bibata-Modern-Ice" {
		t.Errorf("default cursor theme drifted from the shipped Bibata set: %q", defaultCursorTheme)
	}
}

// the limine layout reconciler's decision logic lives in planLimineLayout, a
// pure function of an observed limineLayoutState: no real /boot, no
// efibootmgr. the config surgery (mergeLimineConf) is exercised on literal
// configs shaped like the old installer's shadow file and like
// limine-mkinitcpio-hook's generated tree.
func TestPlanLimineLayout(t *testing.T) {
	treeConf := "timeout: 3\ndefault_entry: 2\n\n/+Ryoku\n    comment: Ryoku\n//linux\n    protocol: efi\n"
	flatConf := "timeout: 3\ndefault_entry: 1\n\n/Ryoku Linux\n    protocol: linux\n"

	cases := []struct {
		name       string
		in         limineLayoutState
		want       limineLayoutOutcome
		wantAction string // substring expected in the actions, empty when none
	}{
		{"no limine package skips", limineLayoutState{}, limineLayoutSkip, ""},
		{"limine installed but no configs under /boot skips",
			limineLayoutState{limineInstalled: true}, limineLayoutSkip, ""},
		{"healthy tool-managed layout reads ok",
			limineLayoutState{limineInstalled: true, espConfExists: true, espConfReadable: true, espConf: treeConf, toolEFIExists: true},
			limineLayoutOK, ""},
		{"shadow config must merge",
			limineLayoutState{limineInstalled: true, espConfExists: true, espConfReadable: true, espConf: treeConf, shadowExists: true, shadowReadable: true, shadowConf: flatConf},
			limineLayoutMigrate, "shadows the generated boot entries"},
		{"shadow without esp conf still merges (offline box)",
			limineLayoutState{limineInstalled: true, shadowExists: true, shadowReadable: true, shadowConf: flatConf},
			limineLayoutMigrate, "merge"},
		{"tree with default_entry 1 repoints the default",
			limineLayoutState{limineInstalled: true, espConfExists: true, espConfReadable: true, espConf: strings.Replace(treeConf, "default_entry: 2", "default_entry: 1", 1)},
			limineLayoutMigrate, "default_entry"},
		{"legacy hand-copied binary is retired",
			limineLayoutState{limineInstalled: true, espConfExists: true, espConfReadable: true, espConf: treeConf, legacyEFIExists: true},
			limineLayoutMigrate, "stale hand-copied bootloader"},
		{"unreadable configs punt to sudo",
			limineLayoutState{limineInstalled: true, espConfExists: true},
			limineLayoutUnreadable, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, actions := planLimineLayout(c.in)
			if got != c.want {
				t.Fatalf("planLimineLayout = %d, want %d (actions=%v)", got, c.want, actions)
			}
			if c.wantAction == "" {
				if len(actions) != 0 {
					t.Errorf("unexpected actions: %v", actions)
				}
				return
			}
			joined := strings.Join(actions, " | ")
			if !strings.Contains(joined, c.wantAction) {
				t.Errorf("actions = %q, want one containing %q", joined, c.wantAction)
			}
		})
	}
}

// mergeLimineConf must (a) never lose generated entries, (b) put the Ryoku
// branding in charge of the globals, (c) keep foreign globals a user or the
// tool added, and (d) pick a bootable default_entry for the resulting menu
// shape.
func TestMergeLimineConf(t *testing.T) {
	shadow := `# Ryoku limine config = global look + branding only.
timeout: 3
default_entry: 1
interface_branding: Ryoku Bootloader
term_background: 171717

/Ryoku Linux
    protocol: linux
    kernel_path: boot():/vmlinuz-linux

# >>> ryoku-windows-entry (managed) >>>
/Windows
    comment: Boot into Windows
    protocol: efi_chainload
    path: uuid(abc):/EFI/Microsoft/Boot/bootmgfw.efi
# <<< ryoku-windows-entry (managed) <<<
`
	tree := `### Read more at the config document
timeout: 3
default_entry: 2
remember_last_entry: yes

/+Ryoku
    comment: Ryoku
//linux
    protocol: efi
    path: boot():/EFI/Linux/ryoku_linux.efi
//+Snapshots
///ID=42 2026-07-01
    protocol: efi
`

	t.Run("tool tree as base keeps entries and snapshots", func(t *testing.T) {
		got := mergeLimineConf(tree, shadow)
		for _, want := range []string{"/+Ryoku", "//+Snapshots", "interface_branding: Ryoku Bootloader", "remember_last_entry: yes", "default_entry: Ryoku/linux"} {
			if !strings.Contains(got, want) {
				t.Errorf("merged config missing %q:\n%s", want, got)
			}
		}
		if strings.Contains(got, "/Ryoku Linux") {
			t.Errorf("flat shadow entry leaked into the tool-managed merge:\n%s", got)
		}
		if strings.Count(got, "default_entry:") != 1 || strings.Count(got, "timeout:") != 1 {
			t.Errorf("branded globals duplicated:\n%s", got)
		}
	})

	t.Run("flat shadow as base stays bootable with default 1", func(t *testing.T) {
		got := mergeLimineConf("", shadow)
		for _, want := range []string{"/Ryoku Linux", "/Windows", "default_entry: 1", "# >>> ryoku-windows-entry (managed) >>>"} {
			if !strings.Contains(got, want) {
				t.Errorf("merged config missing %q:\n%s", want, got)
			}
		}
		if strings.Contains(got, "default_entry: 2") {
			t.Errorf("flat menu must not default past the first entry (Windows would autoboot):\n%s", got)
		}
	})
}

func TestStaleLimineBootNums(t *testing.T) {
	out := `BootCurrent: 0003
Timeout: 1 seconds
BootOrder: 0003,0001,0000
Boot0000* Windows Boot Manager	HD(1,GPT,aaa)/\EFI\Microsoft\Boot\bootmgfw.efi
Boot0001* Limine	HD(1,GPT,bbb)/\EFI\limine\limine_x64.efi
Boot0003* Ryoku	HD(1,GPT,bbb)/\EFI\limine\limine.efi
`
	got := staleLimineBootNums(out)
	if len(got) != 1 || got[0] != "0003" {
		t.Fatalf("staleLimineBootNums = %v, want [0003] (only the legacy limine.efi, never limine_x64.efi)", got)
	}
	if got := staleLimineBootNums(""); len(got) != 0 {
		t.Fatalf("empty efibootmgr output must yield nothing, got %v", got)
	}
}

func TestLimineConfProbes(t *testing.T) {
	tree := "default_entry: 2\n/+Ryoku\n//linux\n"
	flat := "default_entry: 1\n/Ryoku Linux\n    protocol: linux\n"
	if !limineHasBootTree(tree) || limineHasBootTree(flat) {
		t.Error("boot-tree probe must key on the /+ directory marker only")
	}
	if limineDefaultEntry(tree) != "2" || limineDefaultEntry(flat) != "1" || limineDefaultEntry("") != "" {
		t.Error("default_entry probe misparsed")
	}
}

// fastfetchLogoSource lifts the single logo image path out of the JSONC
// config the reconciler keys on. it must read the value verbatim, skip a
// "source" that only appears inside a // comment, and report absence rather
// than guess -- an absent source is how the reconciler recognizes a box with
// no Ryoku fastfetch logo to defend.
func TestFastfetchLogoSource(t *testing.T) {
	cases := []struct {
		name   string
		cfg    string
		want   string
		wantOK bool
	}{
		{
			name: "logo block source is read verbatim",
			cfg: "{\n" +
				"    \"logo\": {\n" +
				"        \"type\": \"kitty-direct\",\n" +
				"        \"source\": \"~/.config/fastfetch/fastfetch-emblem.png\",\n" +
				"        \"width\": 30\n" +
				"    }\n" +
				"}\n",
			want:   "~/.config/fastfetch/fastfetch-emblem.png",
			wantOK: true,
		},
		{
			name: "commented-out source is skipped",
			cfg: "{\n" +
				"    \"logo\": {\n" +
				"        // \"source\": \"~/.config/fastfetch/fastfetch-emblem.png\",\n" +
				"        \"type\": \"builtin\"\n" +
				"    }\n" +
				"}\n",
			wantOK: false,
		},
		{
			name: "no source line",
			cfg: "{\n" +
				"    \"logo\": {\n" +
				"        \"type\": \"builtin\",\n" +
				"        \"width\": 30\n" +
				"    }\n" +
				"}\n",
			wantOK: false,
		},
		{name: "empty config", cfg: "", wantOK: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := fastfetchLogoSource(c.cfg)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v (got source %q)", ok, c.wantOK, got)
			}
			if ok && got != c.want {
				t.Errorf("source = %q, want %q", got, c.want)
			}
		})
	}
}

// expandTilde must resolve a leading ~ against the home dir the way fastfetch
// does at runtime, and leave an already-absolute path untouched. asserting
// against home() (rather than a literal) keeps it robust to how home() is
// resolved while still pinning the mapping: bare ~ -> home, ~/x/y -> joined,
// absolute -> verbatim.
func TestExpandTilde(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := sys.Home()
	if got := expandTilde("~"); got != h {
		t.Errorf("expandTilde(\"~\") = %q, want %q", got, h)
	}
	if got, want := expandTilde("~/x/y"), filepath.Join(h, "x/y"); got != want {
		t.Errorf("expandTilde(\"~/x/y\") = %q, want %q", got, want)
	}
	if got := expandTilde("/usr/share/x.png"); got != "/usr/share/x.png" {
		t.Errorf("absolute path must pass through unchanged, got %q", got)
	}
}

// reconcileFastfetchEmblem keeps the branded readout off the stock Arch logo.
// exercised end to end through real IO in temp dirs (config + packaged base
// tree), driven entirely by env so it never touches the real HOME or system
// paths. one subtest per branch of the reconciler's decision.
func TestReconcileFastfetchEmblem(t *testing.T) {
	const emblemSrc = "~/.config/fastfetch/fastfetch-emblem.png"
	baseBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 1, 2, 3}

	type dirs struct{ home, base string }
	setup := func(t *testing.T) dirs {
		home, base := t.TempDir(), t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
		t.Setenv("RYOKU_CONFIG_BASE", base)
		return dirs{home: home, base: base}
	}
	writeConfig := func(t *testing.T, home, source string) {
		dir := filepath.Join(home, ".config", "fastfetch")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := "{\n    \"logo\": {\n        \"type\": \"kitty-direct\",\n" +
			"        \"source\": \"" + source + "\"\n    }\n}\n"
		if err := os.WriteFile(filepath.Join(dir, "config.jsonc"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeBlob := func(t *testing.T, path string, b []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	baseEmblem := func(d dirs) string { return filepath.Join(d.base, "fastfetch", fastfetchEmblem) }

	t.Run("no config file is a quiet ok", func(t *testing.T) {
		setup(t)
		if r := reconcileFastfetchEmblem(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
	})

	t.Run("user-customized logo is left alone", func(t *testing.T) {
		d := setup(t)
		writeConfig(t, d.home, "~/.config/fastfetch/my-logo.png")
		writeBlob(t, baseEmblem(d), baseBytes) // present, and must still not be touched
		if r := reconcileFastfetchEmblem(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
		// the reconciler must create nothing: neither the custom logo it does
		// not own, nor the emblem beside the config.
		if p := expandTilde("~/.config/fastfetch/my-logo.png"); sys.Exists(p) {
			t.Errorf("must not create the user's logo at %s", p)
		}
		if p := expandTilde(emblemSrc); sys.Exists(p) {
			t.Errorf("must not drop an emblem into the config dir at %s", p)
		}
	})

	t.Run("emblem already present resolves ok", func(t *testing.T) {
		d := setup(t)
		writeConfig(t, d.home, emblemSrc)
		writeBlob(t, expandTilde(emblemSrc), baseBytes)
		if r := reconcileFastfetchEmblem(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
	})

	t.Run("check-only reports the fix without applying it", func(t *testing.T) {
		d := setup(t)
		writeConfig(t, d.home, emblemSrc)
		writeBlob(t, baseEmblem(d), baseBytes)
		r := reconcileFastfetchEmblem(true)
		if r.status != recWouldFix {
			t.Fatalf("status=%s detail=%q, want todo", r.status.label(), r.detail)
		}
		if r.remedy != "ryoku materialize" {
			t.Errorf("remedy = %q, want \"ryoku materialize\"", r.remedy)
		}
		if dst := expandTilde(emblemSrc); sys.Exists(dst) {
			t.Errorf("check-only must not create the emblem at %s", dst)
		}
	})

	t.Run("missing emblem is restored from the base tree", func(t *testing.T) {
		d := setup(t)
		writeConfig(t, d.home, emblemSrc)
		writeBlob(t, baseEmblem(d), baseBytes)
		if r := reconcileFastfetchEmblem(false); r.status != recFixed {
			t.Fatalf("status=%s detail=%q, want fixed", r.status.label(), r.detail)
		}
		dst := expandTilde(emblemSrc)
		got, err := os.ReadFile(dst)
		if err != nil {
			t.Fatalf("emblem not restored at %s: %v", dst, err)
		}
		if string(got) != string(baseBytes) {
			t.Errorf("restored bytes = %v, want the base copy %v", got, baseBytes)
		}
		// idempotent: with the emblem now present, a second run is a no-op ok.
		if r := reconcileFastfetchEmblem(false); r.status != recOK {
			t.Fatalf("second run status=%s, want ok (idempotent)", r.status.label())
		}
	})

	// The recurring "doctor overwrites my custom fastfetch" report: prove the
	// reconciler only ever restores the emblem PNG and never rewrites config.jsonc.
	t.Run("restoring the emblem never rewrites config.jsonc", func(t *testing.T) {
		d := setup(t)
		writeConfig(t, d.home, emblemSrc)
		writeBlob(t, baseEmblem(d), baseBytes)
		cfgPath := filepath.Join(d.home, ".config", "fastfetch", "config.jsonc")
		before, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if r := reconcileFastfetchEmblem(false); r.status != recFixed {
			t.Fatalf("status=%s, want fixed (emblem restored)", r.status.label())
		}
		after, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(before) != string(after) {
			t.Errorf("config.jsonc was modified by the emblem reconciler:\n before=%q\n after=%q", before, after)
		}
	})

	t.Run("base tree lacking the emblem warns to update", func(t *testing.T) {
		d := setup(t)
		writeConfig(t, d.home, emblemSrc)
		// no base emblem: pre-fix package, cure is to pull it first.
		r := reconcileFastfetchEmblem(false)
		if r.status != recWarn {
			t.Fatalf("status=%s detail=%q, want warn", r.status.label(), r.detail)
		}
		if r.remedy != "ryoku update" {
			t.Errorf("remedy = %q, want \"ryoku update\"", r.remedy)
		}
		if dst := expandTilde(emblemSrc); sys.Exists(dst) {
			t.Errorf("nothing to copy: must not create %s", dst)
		}
	})
}

// hasRyokuBootEntry answers the boot-critical guard: does some ACTIVE NVRAM
// entry already boot the package-refreshed limine, so `ryoku update` may retire
// the legacy entry / the healing reconciler can stand down? "present" means an
// active entry (BootXXXX* ...) either loads \limine_x64.efi or carries the
// limine-install label "Limine" (VenHw, no file path). The legacy \limine.efi
// entry, inactive entries, foreign entries, and empty output must all read NOT
// present. Fixtures mirror real efibootmgr: a header block, then one entry per
// line with a TAB between label and device path.
func TestHasRyokuBootEntry(t *testing.T) {
	const header = "BootCurrent: 0004\nTimeout: 3\nBootOrder: 0004,0002\n"
	const legacy = "Boot0003* Ryoku\tHD(1,GPT,abcd)/File(\\EFI\\limine\\limine.efi)\n"
	cases := []struct {
		name       string
		efibootmgr string
		want       bool
	}{
		{
			"limine-install VenHw entry, label Limine, no file path",
			header + "Boot0004* Limine\tVenHw(99e275e7-75a0-4b37-a2e6-c5385e6c00cb)\n",
			true,
		},
		{
			"installer Ryoku entry loading limine_x64.efi",
			header + "Boot0002* Ryoku\tHD(1,GPT,abcd)/File(\\EFI\\limine\\limine_x64.efi)\n",
			true,
		},
		{
			"only the legacy limine.efi entry: migration owns it, not present",
			header + legacy,
			false,
		},
		{
			"inactive limine entry only (no *): not active, not present",
			header + "Boot0005  Limine\tVenHw(99e275e7-75a0-4b37-a2e6-c5385e6c00cb)\n",
			false,
		},
		{
			"only a foreign Windows Boot Manager entry",
			header + "Boot0000* Windows Boot Manager\tHD(1,GPT,aaa)/File(\\EFI\\Microsoft\\Boot\\bootmgfw.efi)\n",
			false,
		},
		{"empty efibootmgr output", "", false},
	}
	for _, c := range cases {
		if got := hasRyokuBootEntry(c.efibootmgr); got != c.want {
			t.Errorf("%s: hasRyokuBootEntry = %v, want %v", c.name, got, c.want)
		}
	}

	// the legacy-only fixture is exactly what staleLimineBootNums must claim, so
	// the layout migration (not the healing reconciler) converts it.
	if got := staleLimineBootNums(header + legacy); len(got) != 1 || got[0] != "0003" {
		t.Errorf("staleLimineBootNums(legacy) = %v, want [0003]", got)
	}
}

// limineBootLabel extracts the label field of an efibootmgr line: the text
// after BootXXXX and an optional *, up to the first TAB (space-separated
// fallback when there is no tab). A label with spaces must survive intact
// (run to the tab, not the first space), and a non-entry header line must yield
// "" because isHex4(line[4:8]) fails.
func TestLimineBootLabel(t *testing.T) {
	cases := []struct {
		name string
		line string
		want string
	}{
		{"limine-install label", "Boot0004* Limine\tVenHw(99e275e7-75a0-4b37-a2e6-c5385e6c00cb)", "Limine"},
		{"installer label", "Boot0002* Ryoku\tHD(1,GPT,abcd)/File(\\EFI\\limine\\limine_x64.efi)", "Ryoku"},
		{"spaced label runs to the tab", "Boot0000* Windows Boot Manager\tHD(1,GPT,aaa)/File(\\EFI\\Microsoft\\Boot\\bootmgfw.efi)", "Windows Boot Manager"},
		{"space-separated fallback, no tab", "Boot0006* Limine VenHw(x)", "Limine"},
		{"BootOrder header is not an entry", "BootOrder: 0004,0002", ""},
		{"BootCurrent header is not an entry", "BootCurrent: 0004", ""},
	}
	for _, c := range cases {
		if got := limineBootLabel(c.line); got != c.want {
			t.Errorf("%s: limineBootLabel(%q) = %q, want %q", c.name, c.line, got, c.want)
		}
	}
}

// parseEspDiskPart derives the efibootmgr --disk/--part pair the boot-entry
// writer needs. It trims all three inputs and refuses (ok=false) unless the
// mount source is under /dev/ and both the parent-disk name and partition
// number are non-empty; on success the disk is "/dev/"+pkname and the part is
// the trimmed partition number.
func TestParseEspDiskPart(t *testing.T) {
	cases := []struct {
		name                 string
		source, pkname, part string
		wantDisk, wantPart   string
		wantOK               bool
	}{
		{"nvme, part has trailing newline", "/dev/nvme0n1p1", "nvme0n1", "1\n", "/dev/nvme0n1", "1", true},
		{"sata, padded part number", "/dev/sda2", "sda", " 2 ", "/dev/sda", "2", true},
		{"source not under /dev", "mapper/foo", "sda", "1", "", "", false},
		{"empty pkname", "/dev/sda1", "", "1", "", "", false},
		{"empty partition", "/dev/sda1", "sda", "", "", "", false},
	}
	for _, c := range cases {
		disk, part, ok := parseEspDiskPart(c.source, c.pkname, c.part)
		if ok != c.wantOK || disk != c.wantDisk || part != c.wantPart {
			t.Errorf("%s: parseEspDiskPart(%q,%q,%q) = (%q,%q,%v), want (%q,%q,%v)",
				c.name, c.source, c.pkname, c.part, disk, part, ok, c.wantDisk, c.wantPart, c.wantOK)
		}
	}
}

// hyprSetFollowMouse must flip only desktop.input.followMouse and preserve every
// other field.
func TestHyprFollowMouseRewrite(t *testing.T) {
	raw := `{"desktop":{"input":{"kbLayout":"us","followMouse":1,"tapToClick":true},"appearance":{"gapsIn":5}}}`
	if fm, ok := hyprGetFollowMouse(raw); !ok || fm != 1 {
		t.Fatalf("get: got (%d,%v), want (1,true)", fm, ok)
	}
	fixed, err := hyprSetFollowMouse(raw, 2)
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if fm, ok := hyprGetFollowMouse(fixed); !ok || fm != 2 {
		t.Errorf("after set: got (%d,%v), want (2,true)", fm, ok)
	}
	// untouched fields survive (the store is written indented).
	for _, want := range []string{`"kbLayout": "us"`, `"tapToClick": true`, `"gapsIn": 5`} {
		if !strings.Contains(fixed, want) {
			t.Errorf("healed JSON dropped %s: %s", want, fixed)
		}
	}
}

// A config that never held the retired default (or has no followMouse) is a no-op.
func TestHyprFollowMouseNotDefault(t *testing.T) {
	if fm, ok := hyprGetFollowMouse(`{"desktop":{"input":{"followMouse":2}}}`); !ok || fm != 2 {
		t.Errorf("followMouse=2: got (%d,%v)", fm, ok)
	}
	if _, ok := hyprGetFollowMouse(`{"desktop":{"input":{}}}`); ok {
		t.Errorf("missing followMouse should report absent")
	}
}

func TestMigrateShellConfig(t *testing.T) {
	legacy := []byte(`{
        "barEnabled": false, "barPosition": "bottom", "barHeight": 26, "atollVariant": "ryoku",
        "sidebarLeftPanes": ["stash"], "sidebarRightPanes": ["weather", "calendar", "media"], "sidebarWidth": 360,
        "gamebar": {"radius": 14, "snap": true}
    }`)
	out, changes, err := migrateShellConfig(legacy)
	if err != nil || len(changes) == 0 {
		t.Fatalf("legacy file should migrate: changes=%v err=%v", changes, err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("migrated JSON does not parse: %v", err)
	}
	frameBars, ok := cfg["frameBars"].(map[string]any)
	if !ok {
		t.Fatal("legacy settings must seed frameBars")
	}
	rails := frameBars["rails"].(map[string]any)
	if top := rails["top"].(map[string]any); top["enabled"].(bool) {
		t.Error("legacy settings must keep the empty top reference rail disabled")
	}
	if left := rails["left"].(map[string]any); !left["enabled"].(bool) {
		t.Error("legacy settings must seed the left reference rail")
	}
	menus := frameBars["menus"].(map[string]any)
	if _, present := menus["quick-settings"]; present {
		t.Error("frameBars defaults recreated the retired quick-settings menu")
	}
	surfaces := frameBars["surfaces"].(map[string]any)
	if _, present := surfaces["stash"]; present {
		t.Error("frameBars defaults recreated the retired stash surface")
	}
	if _, present := surfaces["system"]; present {
		t.Error("retired system sidebar was recreated")
	}
	if _, present := cfg["sidebars"]; present {
		t.Error("shell config migration seeded the retired global sidebars tree")
	}
	for _, key := range []string{"sidebarLeftPanes", "sidebarRightPanes", "sidebarWidth"} {
		if _, ok := cfg[key]; ok {
			t.Errorf("sidebar-only key %s survived migration", key)
		}
	}
	for _, key := range retiredShellKeys {
		if _, ok := cfg[key]; ok {
			t.Errorf("retired key %s survived migration", key)
		}
	}
	gameBar, ok := cfg["gamebar"].(map[string]any)
	if !ok {
		t.Fatal("gamebar settings must survive migration")
	}
	if _, ok := gameBar["radius"]; ok {
		t.Error("retired gamebar.radius survived migration")
	}
	if _, ok := gameBar["snap"]; !ok {
		t.Error("live gamebar settings must survive migration")
	}
	out, changes, err = migrateShellConfig(out)
	if err != nil || out != nil || changes != nil {
		t.Fatalf("legacy migration must be idempotent: out=%s changes=%v err=%v", out, changes, err)
	}

	malformed := []byte(`{
        "frameBars": {
            "style": "bad",
            "rails": {
                "top": { "size": 2, "start": ["tray", "tray", "dock", "unknown"] },
                "left": { "size": 999, "top": ["clock", "clock", "unknown"] }
            },
            "menus": { "quick-settings": { "anchor": "wrong", "modules": ["media", "future-module", "media"] } },
            "surfaces": { "stash": { "anchor": "wrong" } }
        }
    }`)
	out, changes, err = migrateShellConfig(malformed)
	if err != nil || len(changes) == 0 {
		t.Fatalf("malformed frameBars should normalize: changes=%v err=%v", changes, err)
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("normalized JSON does not parse: %v", err)
	}
	frameBars = cfg["frameBars"].(map[string]any)
	rails = frameBars["rails"].(map[string]any)
	top := rails["top"].(map[string]any)
	left := rails["left"].(map[string]any)
	if top["size"].(float64) != 16 || left["size"].(float64) != 112 {
		t.Errorf("rail sizes were not clamped: top=%v left=%v", top["size"], left["size"])
	}
	if got := top["start"]; !reflect.DeepEqual(got, []any{"tray"}) {
		t.Errorf("horizontal ids were not normalized: %v", got)
	}
	if got := left["top"]; !reflect.DeepEqual(got, []any{"clock"}) {
		t.Errorf("vertical ids were not normalized: %v", got)
	}
	menus = frameBars["menus"].(map[string]any)
	quickSettings := menus["quick-settings"].(map[string]any)
	if quickSettings["anchor"] != "wrong" {
		t.Errorf("retired quick-settings record changed before its reconciler ran: %v", quickSettings)
	}
	if got := quickSettings["modules"]; !reflect.DeepEqual(got, []any{"media", "future-module", "media"}) {
		t.Errorf("retired quick-settings modules changed before their reconcilers ran: %v", got)
	}
	surfaces = frameBars["surfaces"].(map[string]any)
	if got := surfaces["stash"].(map[string]any)["anchor"]; got != "wrong" {
		t.Errorf("retired stash record changed before its reconciler ran: %v", surfaces)
	}

	out, changes, err = migrateShellConfig(out)
	if err != nil || out != nil || changes != nil {
		t.Fatalf("normalized frameBars must be idempotent: out=%s changes=%v err=%v", out, changes, err)
	}
	if _, _, err := migrateShellConfig([]byte("not json")); err == nil {
		t.Fatal("garbage must error, not silently rewrite")
	}
}

// This is the frameBars shape written by the shell and Bar Studio. Its schema
// version is live state, while the nested dock store is retired.
func TestMigrateShellConfigAcceptsLiveFrameBarsSchema(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "shell-live-framebars.json"))
	if err != nil {
		t.Fatal(err)
	}
	var currentConfig map[string]any
	if err := json.Unmarshal(raw, &currentConfig); err != nil {
		t.Fatal(err)
	}
	currentFrameBars := currentConfig["frameBars"]

	if out, changes, err := migrateShellConfig(raw); err != nil || out != nil || changes != nil {
		t.Fatalf("live frameBars must already be current: out=%s changes=%v err=%v", out, changes, err)
	}

	var staleConfig map[string]any
	if err := json.Unmarshal(raw, &staleConfig); err != nil {
		t.Fatal(err)
	}
	delete(staleConfig["frameBars"].(map[string]any), "version")
	stale, err := json.Marshal(staleConfig)
	if err != nil {
		t.Fatal(err)
	}
	migrated, changes, err := migrateShellConfig(stale)
	if err != nil || len(changes) == 0 {
		t.Fatalf("an unversioned frameBars store must migrate: changes=%v err=%v", changes, err)
	}
	var migratedConfig map[string]any
	if err := json.Unmarshal(migrated, &migratedConfig); err != nil {
		t.Fatal(err)
	}
	if got := migratedConfig["frameBars"]; !reflect.DeepEqual(got, currentFrameBars) {
		t.Fatalf("migration changed effective frameBars values:\n got: %#v\nwant: %#v", got, currentFrameBars)
	}
	if out, changes, err := migrateShellConfig(migrated); err != nil || out != nil || changes != nil {
		t.Fatalf("migrated frameBars must be idempotent: out=%s changes=%v err=%v", out, changes, err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	path := filepath.Join(sys.ConfigHome(), "ryoku", "shell.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, stale, 0o644); err != nil {
		t.Fatal(err)
	}
	if result := reconcileShellConfig(false); result.status != recFixed {
		t.Fatalf("first reconcile status = %s, want fixed: %s", result.status.label(), result.detail)
	}
	fixed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if result := reconcileShellConfig(false); result.status != recOK {
		t.Fatalf("second reconcile status = %s, want ok: %s", result.status.label(), result.detail)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(fixed) {
		t.Fatal("second reconcile changed shell.json")
	}
}

// Shell config normalization keeps the retired quick-settings record intact so
// the capture and stage reconcilers can inspect it later in the same doctor run.
// Other unknown menu ids still drop out against the live frame-bars catalog.
func TestMigrateShellConfigConvergesMenus(t *testing.T) {
	before := []byte(`{
        "frameBars": {
            "style": "slate-frame",
            "menus": {
                "launcher": { "anchor": "left", "minWidth": 420, "expansion": "always", "widgets": ["launcher"] },
                "quick-settings": { "anchor": "left", "minWidth": 410, "expansion": "always", "widgets": ["clock", "network", "audio-output"] },
                "clock": { "anchor": "top", "minWidth": 280, "expansion": "never", "widgets": ["clock"] }
            }
        }
    }`)
	out, changes, err := migrateShellConfig(before)
	if err != nil || len(changes) == 0 {
		t.Fatalf("pre-parity menus should converge: changes=%v err=%v", changes, err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("converged JSON does not parse: %v", err)
	}
	menus := cfg["frameBars"].(map[string]any)["menus"].(map[string]any)
	if _, ok := menus["launcher"]; ok {
		t.Errorf("retired launcher menu id survived migration: %v", menus)
	}
	qs, ok := menus["quick-settings"].(map[string]any)
	if !ok {
		t.Fatalf("quick-settings menu was removed before its reconcilers ran: %v", menus)
	}
	if got := qs["widgets"]; !reflect.DeepEqual(got, []any{"clock", "network", "audio-output"}) {
		t.Errorf("quick-settings widgets changed before their reconcilers ran: %v", got)
	}
	if out2, changes2, err := migrateShellConfig(out); err != nil || out2 != nil || changes2 != nil {
		t.Fatalf("menu convergence must be idempotent: out=%s changes=%v err=%v", out2, changes2, err)
	}
}

// A box upgrading from any Atoll-era release carries the whole retired set, not
// just the four geometry keys. Every one of them must go, and the settings the
// shell still reads must survive untouched.
func TestMigrateShellConfigDropsEveryRetiredKey(t *testing.T) {
	cfg := map[string]any{"fontScale": 0.96, "language": "Auto"}
	for _, key := range retiredShellKeys {
		cfg[key] = "carried"
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	out, changes, err := migrateShellConfig(raw)
	if err != nil || len(changes) == 0 {
		t.Fatalf("retired keys should migrate: changes=%v err=%v", changes, err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("migrated JSON does not parse: %v", err)
	}
	for _, key := range retiredShellKeys {
		if _, ok := got[key]; ok {
			t.Errorf("retired key %s survived migration", key)
		}
	}
	for key, want := range map[string]any{"fontScale": 0.96, "language": "Auto"} {
		if got[key] != want {
			t.Errorf("live setting %s = %v, want %v", key, got[key], want)
		}
	}
	if _, ok := got["frameBars"]; !ok {
		t.Error("migration must leave a frame-bars object behind")
	}
	if out, changes, err := migrateShellConfig(out); err != nil || out != nil || changes != nil {
		t.Fatalf("retired-key migration must be idempotent: out=%s changes=%v err=%v", out, changes, err)
	}
}

func TestMigrateOrpheusGain(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		changed  bool
		wantGain float64
	}{
		{"lively", `{"keep":true,"orpheus":{"reaction":"lively","depth":24}}`, true, 1},
		{"calm", `{"keep":true,"orpheus":{"reaction":"calm","depth":24}}`, true, 0.55},
		{"still", `{"keep":true,"orpheus":{"reaction":"still","depth":24}}`, true, 0},
		{"unknown value", `{"keep":true,"orpheus":{"reaction":42,"depth":24}}`, true, 1},
		{"gain already present", `{"orpheus":{"reaction":"still","gain":1.7}}`, false, 0},
		{"no orpheus key", `{"keep":true}`, false, 0},
		{"non-object orpheus", `{"orpheus":"lively"}`, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, changed, err := migrateOrpheusGain([]byte(c.in))
			if err != nil {
				t.Fatalf("migrateOrpheusGain: %v", err)
			}
			if changed != c.changed {
				t.Fatalf("changed = %v, want %v", changed, c.changed)
			}
			if !changed {
				if out != nil {
					t.Fatalf("unchanged migration returned output: %s", out)
				}
				return
			}
			var got map[string]any
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("output does not parse: %v", err)
			}
			if got["keep"] != true {
				t.Errorf("unrelated top-level key changed: keep = %#v", got["keep"])
			}
			orpheus, ok := got["orpheus"].(map[string]any)
			if !ok {
				t.Fatalf("orpheus = %#v, want object", got["orpheus"])
			}
			if gain, ok := orpheus["gain"].(float64); !ok || gain != c.wantGain {
				t.Errorf("gain = %#v, want %v", orpheus["gain"], c.wantGain)
			}
			if _, ok := orpheus["reaction"]; ok {
				t.Error("reaction was not deleted")
			}
			if orpheus["depth"] != float64(24) {
				t.Errorf("unrelated Orpheus key changed: depth = %#v", orpheus["depth"])
			}
		})
	}

	_, changes, err := migrateShellConfig([]byte(`{"orpheus":{"reaction":"calm"}}`))
	if err != nil {
		t.Fatalf("migrateShellConfig: %v", err)
	}
	found := false
	for _, change := range changes {
		if change == "orpheus.reaction became orpheus.gain" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("migration change is not reported: %v", changes)
	}
}

// The pluggable bar-style selector must survive migration and default to the
// shipped Orpheus bar: reconcileShellConfig no longer strips the live barStyle,
// and reconcileSumiBar defaults an absent or retired Atoll-era style to
// "orpheus" (not the old "sumi"). This puts an existing box on the current
// default bar after an update while explicit Sumi and store choices are kept.
func TestBarStyleDefaultsToOrpheus(t *testing.T) {
	barStyleOf := func(raw []byte) string {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("output does not parse: %v", err)
		}
		s, _ := m["barStyle"].(string)
		return s
	}
	// migrateShellConfig must not strip the live selector while shedding Atoll keys.
	out, _, err := migrateShellConfig([]byte(`{"barStyle":"qsbar","atollVariant":"x"}`))
	if err != nil {
		t.Fatalf("migrateShellConfig: %v", err)
	}
	if got := barStyleOf(out); got != "qsbar" {
		t.Errorf("migrateShellConfig dropped the live barStyle: got %q, want qsbar", got)
	}
	cases := []struct{ name, in, want string }{
		{"orpheus kept", `{"barStyle":"orpheus"}`, "orpheus"},
		{"qsbar kept", `{"barStyle":"qsbar"}`, "qsbar"},
		{"sumi kept", `{"barStyle":"sumi"}`, "sumi"},
		{"absent defaults to orpheus", `{"fontScale":1.3}`, "orpheus"},
		{"retired atoll to orpheus", `{"barStyle":"atoll"}`, "orpheus"},
		{"retired washi to orpheus", `{"barStyle":"washi"}`, "orpheus"},
	}
	for _, c := range cases {
		got, changed, err := migrateSumiBar([]byte(c.in))
		if err != nil {
			t.Fatalf("%s: migrateSumiBar: %v", c.name, err)
		}
		result := c.in
		if changed {
			result = string(got)
		}
		if bs := barStyleOf([]byte(result)); bs != c.want {
			t.Errorf("%s: barStyle = %q, want %q", c.name, bs, c.want)
		}
	}
}

func TestMigrateRetiresKairosKeys(t *testing.T) {
	out, changed, err := migrateDockStore([]byte(`{"kairos":{"dateWheel":false,"musicPeek":120,"scale":1.1},"dock":{"pinned":["kitty"]}}`))
	if err != nil || !changed {
		t.Fatalf("migrateDockStore: changed=%v err=%v", changed, err)
	}
	var config map[string]any
	if err := json.Unmarshal(out, &config); err != nil {
		t.Fatal(err)
	}
	kairos := config["kairos"].(map[string]any)
	if _, ok := kairos["dateWheel"]; ok {
		t.Fatalf("kairos.dateWheel survived: %v", kairos)
	}
	if _, ok := kairos["musicPeek"]; ok {
		t.Fatalf("kairos.musicPeek survived: %v", kairos)
	}
	if kairos["scale"] != 1.1 {
		t.Fatalf("kairos.scale changed: %v", kairos)
	}
	if pins := config["dock"].(map[string]any)["pinned"].([]any); len(pins) != 1 || pins[0] != "kitty" {
		t.Fatalf("dock pins changed: %v", pins)
	}
	if _, again, err := migrateDockStore(out); err != nil || again {
		t.Fatalf("migration is not idempotent: changed=%v err=%v", again, err)
	}
}

func TestMigrateAudioBoost(t *testing.T) {
	out, changed, err := migrateDockStore([]byte(`{"qsbar":{"audioBoost":true,"barGapTop":3},"audio":{}}`))
	if err != nil || !changed {
		t.Fatalf("migrateDockStore: changed=%v err=%v", changed, err)
	}
	var config map[string]any
	if err := json.Unmarshal(out, &config); err != nil {
		t.Fatal(err)
	}
	if config["audio"].(map[string]any)["boost"] != true {
		t.Fatalf("audio.boost was not migrated: %v", config)
	}
	if _, exists := config["qsbar"].(map[string]any)["audioBoost"]; exists {
		t.Fatalf("qsbar.audioBoost survived: %v", config)
	}
	if _, again, err := migrateDockStore(out); err != nil || again {
		t.Fatalf("migration is not idempotent: changed=%v err=%v", again, err)
	}

	out, changed, err = migrateDockStore([]byte(`{"qsbar":{"audioBoost":true},"audio":{"boost":false}}`))
	if err != nil || !changed {
		t.Fatalf("existing target migration: changed=%v err=%v", changed, err)
	}
	if err := json.Unmarshal(out, &config); err != nil {
		t.Fatal(err)
	}
	if config["audio"].(map[string]any)["boost"] != false {
		t.Fatalf("existing audio.boost was overwritten: %v", config)
	}
}

// The dock migration converges QS, Python, iRiS and frame-bar stores on the
// universal shell object without changing pin order or overwriting current keys.
func TestMigrateDockStore(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		changed bool
	}{
		{"absent both", `{"barStyle":"qsbar","qsbar":{"barGapTop":3}}`, false},
		{"qsbar keys only", `{"qsbar":{"dockEnabled":true,"dockMagnify":false,"dockPinned":["kitty.desktop"],"dockFrost":true,"dockShadow":false,"barGapTop":3}}`, true},
		{"both present", `{"dock":{"enabled":false,"edge":"top"},"qsbar":{"dockEnabled":true,"dockPinned":["kitty.desktop"],"barGapTop":3}}`, true},
		{"already migrated", `{"dock":{"enabled":true,"pinned":["kitty"]},"qsbar":{"barGapTop":3}}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, changed, err := migrateDockStore([]byte(c.in))
			if err != nil {
				t.Fatalf("migrateDockStore: %v", err)
			}
			if changed != c.changed {
				t.Fatalf("changed = %v, want %v", changed, c.changed)
			}
			if !changed {
				return
			}
			var cfg map[string]any
			if err := json.Unmarshal(out, &cfg); err != nil {
				t.Fatalf("migrated JSON does not parse: %v", err)
			}
			qsbar, _ := cfg["qsbar"].(map[string]any)
			for old := range oldDockKeys {
				if _, present := qsbar[old]; present {
					t.Errorf("retired key %q survived in qsbar", old)
				}
			}
			if qsbar["barGapTop"].(float64) != 3 {
				t.Errorf("qsbar lost an unrelated key: %v", qsbar)
			}
			// idempotent: the migrated store is now a no-op.
			if _, again, err := migrateDockStore(out); err != nil || again {
				t.Errorf("re-migrating must be a no-op: changed=%v err=%v", again, err)
			}
		})
	}

	// qsbar-keys-only: every knob lands in the new dock object under its new name.
	out, _, err := migrateDockStore([]byte(`{"qsbar":{"dockEnabled":true,"dockMagnify":false,"dockPinned":["kitty.desktop"],"dockFrost":true,"dockShadow":false}}`))
	if err != nil {
		t.Fatalf("migrateDockStore: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("migrated JSON does not parse: %v", err)
	}
	dock := cfg["dock"].(map[string]any)
	if dock["enabled"] != true || dock["magnify"] != false || dock["frost"] != true || dock["shadow"] != false {
		t.Errorf("dock knobs did not move correctly: %v", dock)
	}
	if pins, ok := dock["pinned"].([]any); !ok || len(pins) != 1 || pins[0] != "kitty" {
		t.Errorf("dockPinned did not canonicalise into dock.pinned: %v", dock["pinned"])
	}
	// the keys the shell defaults stay absent, so its Config.qml default applies.
	for _, absent := range []string{"edge", "autohide", "labels", "media"} {
		if _, present := dock[absent]; present {
			t.Errorf("migration invented a %q key; the shell default must apply", absent)
		}
	}

	// both-present: a dock object the shell already wrote is never clobbered, but
	// the keys it lacks are still filled from qsbar and the old keys are dropped.
	out, _, err = migrateDockStore([]byte(`{"dock":{"enabled":false,"edge":"top"},"qsbar":{"dockEnabled":true,"dockPinned":["kitty.desktop"]}}`))
	if err != nil {
		t.Fatalf("migrateDockStore: %v", err)
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("migrated JSON does not parse: %v", err)
	}
	dock = cfg["dock"].(map[string]any)
	if dock["enabled"] != false {
		t.Errorf("existing dock.enabled was clobbered: %v", dock["enabled"])
	}
	if dock["edge"] != "top" {
		t.Errorf("existing dock.edge was lost: %v", dock["edge"])
	}
	if pins, ok := dock["pinned"].([]any); !ok || len(pins) != 1 {
		t.Errorf("dock.pinned was not filled from qsbar: %v", dock["pinned"])
	}
	if q := cfg["qsbar"].(map[string]any); q["dockEnabled"] != nil {
		t.Errorf("qsbar dockEnabled was not deleted: %v", q)
	}

	t.Run("all retired stores preserve order", func(t *testing.T) {
		shell := []byte(`{
			"dock":{"pinned":["Firefox.desktop"]},
			"python":{"bar":{"height":40},"dock":{"enabled":true,"position":"left","elementSize":52,"apps":[{"desktop_id":"Kitty.desktop"},{"id":"firefox.desktop"}],"floating":true}},
			"frameBars":{"style":"sumi","dock":{"pinned":["Thunar.desktop"]}}
		}`)
		stage := []byte(`{"dock":{"pinnedApps":["Chromium.desktop","kitty.desktop"],"smartGrouping":true},"other":{"keep":1}}`)
		shellOut, changed, err := migrateDockStore(shell)
		if err != nil || !changed {
			t.Fatalf("migrateDockStore: changed=%v err=%v", changed, err)
		}
		stageOut, stagePins, _, stageChanged, err := migrateStageDockStore(stage)
		if err != nil || !stageChanged {
			t.Fatalf("migrateStageDockStore: changed=%v err=%v", stageChanged, err)
		}
		shellOut, merged, err := mergeDockPins(shellOut, stagePins)
		if err != nil || !merged {
			t.Fatalf("mergeDockPins: changed=%v err=%v", merged, err)
		}

		var got map[string]any
		if err := json.Unmarshal(shellOut, &got); err != nil {
			t.Fatal(err)
		}
		gotDock := got["dock"].(map[string]any)
		pins := gotDock["pinned"].([]any)
		wantPins := []string{"firefox", "kitty", "thunar", "chromium"}
		if len(pins) != len(wantPins) {
			t.Fatalf("pins = %v, want %v", pins, wantPins)
		}
		for i, want := range wantPins {
			if pins[i] != want {
				t.Errorf("pins[%d] = %v, want %q", i, pins[i], want)
			}
		}
		if gotDock["enabled"] != true || gotDock["design"] != "python" ||
			gotDock["edge"] != "left" || gotDock["size"] != float64(52) {
			t.Errorf("shared Python settings did not migrate: %v", gotDock)
		}
		if py := got["python"].(map[string]any); py["dock"] != nil || py["bar"] == nil {
			t.Errorf("Python dock survived or unrelated settings were lost: %v", py)
		}
		if frame := got["frameBars"].(map[string]any); frame["dock"] != nil || frame["style"] != "sumi" {
			t.Errorf("frameBars dock pins survived or style was lost: %v", frame)
		}
		var cleanedStage map[string]any
		if err := json.Unmarshal(stageOut, &cleanedStage); err != nil {
			t.Fatal(err)
		}
		stageDock := cleanedStage["dock"].(map[string]any)
		if stageDock["pinnedApps"] != nil || stageDock["smartGrouping"] != true {
			t.Errorf("Stage pins survived or unrelated dock settings were lost: %v", stageDock)
		}
	})

	// garbage errors rather than silently rewriting.
	if _, _, err := migrateDockStore([]byte("not json")); err == nil {
		t.Fatal("garbage must error, not silently rewrite")
	}
}

func TestMigrateStageDockStoreDropsRetiredEditorKeys(t *testing.T) {
	stage := []byte(`{
		"configVersion": 29,
		"background": {
			"widgets": {
				"at_a_glance": {
					"animateContent": true,
					"enableSports": true,
					"showLocation": true,
					"showSeparators": true,
					"showServiceLabel": false,
					"sportsWindowHours": 12,
					"enableTodo": true
				},
				"circular_media": {"progressShape": "round", "enable": true},
				"clock_cookie": {"aiStylingModel": "gemini", "dateInClock": true, "enable": true},
				"clock_dial": {"expressiveColors": true, "enable": true},
				"compact_media": {"backgroundShape": "Rectangle", "enableInnerShadow": false, "enable": true},
				"nothing_wheel_clock": {"expressiveColors": true, "enable": true},
				"wearos_clock": {"useAlbumColors": true, "enable": true}
			}
		},
		"dock": {"smartGrouping": true},
		"sidebar": {"enableBanner": false}
	}`)

	out, pins, shima, changed, err := migrateStageDockStore(stage)
	if err != nil || !changed {
		t.Fatalf("migrateStageDockStore: changed=%v err=%v", changed, err)
	}
	if len(pins) != 0 {
		t.Fatalf("pins = %v, want none", pins)
	}
	if len(shima) != 0 {
		t.Fatalf("Shima settings = %v, want none", shima)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("migrated JSON does not parse: %v", err)
	}
	for _, path := range retiredStageEditorPaths {
		var node any = got
		for i, key := range path {
			object, ok := node.(map[string]any)
			if !ok {
				t.Fatalf("%v stopped at a non-object before %q", path, key)
			}
			node, ok = object[key]
			if i == len(path)-1 {
				if ok {
					t.Errorf("retired key %v survived", path)
				}
				break
			}
			if !ok {
				t.Fatalf("%v lost its parent %q", path, key)
			}
		}
	}
	widgets := got["background"].(map[string]any)["widgets"].(map[string]any)
	if glance := widgets["at_a_glance"].(map[string]any); glance["enableTodo"] != true {
		t.Errorf("unrelated at-a-glance setting was lost: %v", glance)
	}
	if got["sidebar"].(map[string]any)["enableBanner"] != false {
		t.Errorf("unrelated sidebar setting was lost: %v", got["sidebar"])
	}
	if _, _, _, again, err := migrateStageDockStore(out); err != nil || again {
		t.Errorf("re-migrating must be a no-op: changed=%v err=%v", again, err)
	}
}

func TestMigrateStageDockStoreMovesShimaStyle(t *testing.T) {
	stage := []byte(`{
		"iris": {
			"dock": {
				"enable": true,
				"autoHide": true,
				"reserveSpace": false,
				"blur": true,
				"material": "glass",
				"notch": false,
				"iconSize": 52,
				"magnification": true,
				"magnifySize": 175,
				"badges": false,
				"launcher": false,
				"revealOnEmpty": false,
				"position": "left",
				"shape": "square",
				"arrange": "opened",
				"reorder": false
			}
		},
		"other": {"keep": true}
	}`)
	shell := []byte(`{
		"dock": {
			"enabled": false,
			"autohide": false,
			"size": 44,
			"magnify": true,
			"edge": "auto",
			"shima": {
				"shape": "auto",
				"notch": true,
				"material": "inherit",
				"magnifySize": 150,
				"launcher": true,
				"reserveSpace": true,
				"revealOnEmpty": true,
				"badges": true
			}
		}
	}`)

	stageOut, pins, legacy, stageChanged, err := migrateStageDockStore(stage)
	if err != nil || !stageChanged {
		t.Fatalf("migrateStageDockStore: changed=%v err=%v", stageChanged, err)
	}
	if len(pins) != 0 {
		t.Fatalf("pins = %v, want none", pins)
	}
	shellOut, shellChanged, err := mergeLegacyShimaDock(shell, legacy)
	if err != nil || !shellChanged {
		t.Fatalf("mergeLegacyShimaDock: changed=%v err=%v", shellChanged, err)
	}

	var got map[string]any
	if err := json.Unmarshal(shellOut, &got); err != nil {
		t.Fatal(err)
	}
	dock := got["dock"].(map[string]any)
	if dock["enabled"] != false || dock["autohide"] != true || dock["size"] != float64(52) ||
		dock["magnify"] != true || dock["edge"] != "left" {
		t.Errorf("shared Shima settings did not migrate: %v", dock)
	}
	shima := dock["shima"].(map[string]any)
	for key, want := range map[string]any{
		"shape": "square", "notch": false, "material": "glass",
		"magnifySize": float64(175), "launcher": false, "reserveSpace": false,
		"revealOnEmpty": false, "badges": false, "blur": true,
	} {
		if shima[key] != want {
			t.Errorf("dock.shima.%s = %v, want %v", key, shima[key], want)
		}
	}

	var cleaned map[string]any
	if err := json.Unmarshal(stageOut, &cleaned); err != nil {
		t.Fatal(err)
	}
	remaining := cleaned["iris"].(map[string]any)["dock"].(map[string]any)
	if len(remaining) != 2 || remaining["arrange"] != "opened" || remaining["reorder"] != false {
		t.Errorf("live Shima ordering settings were not preserved alone: %v", remaining)
	}
	if cleaned["other"].(map[string]any)["keep"] != true {
		t.Errorf("unrelated Stage setting was lost: %v", cleaned["other"])
	}

	current, _, err := mergeLegacyShimaDock(
		[]byte(`{"dock":{"shima":{"material":"solid"}}}`), legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(current, &got); err != nil {
		t.Fatal(err)
	}
	if got["dock"].(map[string]any)["shima"].(map[string]any)["material"] != "solid" {
		t.Errorf("current Shima material was overwritten: %v", got["dock"])
	}
}

// Stage's schema writes its own default pins back into stage-editor.json on
// every save, so doctor must not read them as a user's legacy pins.
func TestReconcileDockStoreNeverRepinsStageDefaults(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, "config")
	apps := filepath.Join(root, "share", "applications")
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_DATA_DIRS", filepath.Join(root, "share"))
	for _, dir := range []string{filepath.Join(cfg, "ryoku", "stage"), apps} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"org.gnome.Nautilus.desktop", "kitty.desktop", "firefox.desktop"} {
		if err := os.WriteFile(filepath.Join(apps, id), []byte("[Desktop Entry]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	shellPath := filepath.Join(cfg, "ryoku", "shell.json")
	stagePath := filepath.Join(cfg, "ryoku", "stage", "stage-editor.json")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pins := func() []any {
		t.Helper()
		raw, err := os.ReadFile(shellPath)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		dock, _ := got["dock"].(map[string]any)
		list, _ := dock["pinned"].([]any)
		return list
	}
	stageDefaults := `{"dock":{"enable":false,"pinnedApps":["org.kde.dolphin","kitty"]}}`

	t.Run("stage defaults on a box without dolphin", func(t *testing.T) {
		write(shellPath, `{"dock":{"design":"ryoku"}}`)
		write(stagePath, stageDefaults)
		for run := range 2 {
			if res := reconcileDockStore(false); res.status >= recWarn {
				t.Fatalf("run %d: %s", run, res.detail)
			}
			if got := pins(); len(got) != 0 {
				t.Fatalf("run %d pinned %v from Stage's defaults", run, got)
			}
		}
	})

	t.Run("an unpinned app stays unpinned", func(t *testing.T) {
		write(shellPath, `{"dock":{"pinned":["kitty"],"pinnedConfigured":true}}`)
		write(stagePath, `{"dock":{"pinnedApps":["org.kde.dolphin","firefox"]}}`)
		for run := range 2 {
			if res := reconcileDockStore(false); res.status >= recWarn {
				t.Fatalf("run %d: %s", run, res.detail)
			}
			if got := pins(); len(got) != 1 || got[0] != "kitty" {
				t.Fatalf("run %d pins = %v, want [kitty]", run, got)
			}
			// Stage saves again between updates
			write(stagePath, stageDefaults)
		}
	})

	t.Run("legacy stage pins migrate only installed apps", func(t *testing.T) {
		write(shellPath, `{"dock":{}}`)
		write(stagePath, `{"dock":{"pinnedApps":["org.kde.dolphin","firefox","nautilus"]}}`)
		if res := reconcileDockStore(false); res.status != recFixed {
			t.Fatalf("status = %v: %s", res.status, res.detail)
		}
		got := pins()
		if len(got) != 2 || got[0] != "firefox" || got[1] != "nautilus" {
			t.Fatalf("pins = %v, want [firefox nautilus]", got)
		}
	})
}

// limineDropFlat mirrors the installer's promote surgery: flat placeholder
// entries go (with their indented options), default_entry moves off the tree
// directory, globals and the /+ tree survive untouched.
func TestLimineDropFlat(t *testing.T) {
	conf := "timeout: 3\n" +
		"default_entry: 1\n" +
		"/Ryoku Linux\n" +
		"    protocol: linux\n" +
		"    kernel_path: boot():/vmlinuz-linux\n" +
		"/Ryoku Linux (CachyOS)\n" +
		"    protocol: linux\n" +
		"/+Ryoku\n" +
		"//linux (UKI)\n" +
		"    protocol: efi\n"
	out, changed := limineDropFlat(conf)
	if !changed {
		t.Fatal("flat placeholders present; must report a change")
	}
	if strings.Contains(out, "/Ryoku Linux") {
		t.Errorf("flat entries survived:\n%s", out)
	}
	if strings.Contains(out, "kernel_path: boot():/vmlinuz-linux\n") {
		t.Errorf("flat entry options survived:\n%s", out)
	}
	if !strings.Contains(out, "default_entry: Ryoku/linux (UKI)") {
		t.Errorf("default_entry not promoted past the tree directory:\n%s", out)
	}
	if !strings.Contains(out, "/+Ryoku") || !strings.Contains(out, "//linux (UKI)") || !strings.Contains(out, "timeout: 3") {
		t.Errorf("tree or globals damaged:\n%s", out)
	}

	if _, changed := limineDropFlat(out); changed {
		t.Error("promoted config must be a fixed point")
	}
	if !limineHasUKITree(out) || limineHasUKITree("timeout: 3\n/Ryoku Linux\n") {
		t.Error("limineHasUKITree misreads the tree marker")
	}
}

// 1.37+ limine-entry-tool adopts the flat placeholder as the tree root: the
// entry must survive promotion, only default_entry moves off the directory.
func TestLimineDropFlatAdoptedLayout(t *testing.T) {
	conf := "default_entry: 1\n" +
		"/Ryoku Linux\n" +
		"    kernel_path: boot():/vmlinuz-linux\n" +
		"\n" +
		"  //linux\n" +
		"  protocol: efi\n" +
		"     //Snapshots\n"
	out, changed := limineDropFlat(conf)
	if !changed {
		t.Fatal("default_entry: 1 on a directory must count as a change")
	}
	if !strings.Contains(out, "/Ryoku Linux") || !strings.Contains(out, "kernel_path: boot():/vmlinuz-linux") {
		t.Errorf("adopted tree root must survive:\n%s", out)
	}
	if !strings.Contains(out, "default_entry: Ryoku Linux/linux") {
		t.Errorf("default_entry not moved off the directory:\n%s", out)
	}
	if _, changed := limineDropFlat(out); changed {
		t.Error("promoted adopted layout must be a fixed point")
	}
	if !limineHasUKITree(conf) {
		t.Error("indented //kernel children must count as a tree")
	}
}

// The hijack the portal-routing reconciler heals: a niri-era generic
// portals.conf routing to the gnome backend, which hangs app launches under
// Hyprland. hyprland anywhere in the default list means the file is intent,
// not residue.
func TestPortalRoutesBackend(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"packaged hyprland config", "[preferred]\ndefault=hyprland;gtk\n", true},
		{"niri leftover", "[preferred]\ndefault=gnome;gtk;\n", false},
		{"spaces around the key", "[preferred]\ndefault = hyprland\n", true},
		{"hyprland last still counts", "[preferred]\ndefault=gtk;hyprland\n", true},
		{"per-interface tweak without default", "[preferred]\norg.freedesktop.impl.portal.FileChooser=gtk\n", false},
		{"wildcard is not a route", "[preferred]\ndefault=*\n", false},
		{"default outside preferred", "[other]\ndefault=hyprland\n", false},
		{"substring must not match", "[preferred]\ndefault=hyprland-fork\n", false},
		{"empty file", "", false},
	}
	for _, c := range cases {
		if got := portalRoutesBackend(c.in, "hyprland"); got != c.want {
			t.Errorf("%s: portalRoutesBackend = %v, want %v", c.name, got, c.want)
		}
	}
}

// The precedence claim the reconciler rests on (portals.conf(5)): a user-level
// generic portals.conf outranks the packaged hyprland-portals.conf, and within
// one directory the desktop-specific name is read first.
func TestPortalConfigCandidatesOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CONFIG_DIRS", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_DATA_DIRS", "")
	got := portalConfigCandidates(home, "hyprland")
	idx := func(p string) int {
		for i, c := range got {
			if c == p {
				return i
			}
		}
		t.Fatalf("candidate %s missing from %v", p, got)
		return -1
	}
	userSpecific := filepath.Join(home, ".config/xdg-desktop-portal/hyprland-portals.conf")
	userGeneric := filepath.Join(home, ".config/xdg-desktop-portal/portals.conf")
	if idx(userSpecific) != 0 || idx(userGeneric) != 1 {
		t.Errorf("user config must lead the order, got %v", got[:2])
	}
	if idx(userGeneric) > idx("/usr/share/xdg-desktop-portal/hyprland-portals.conf") {
		t.Error("a user-level generic portals.conf must outrank the packaged hyprland one")
	}
	if idx("/etc/xdg-desktop-portal/portals.conf") > idx("/usr/share/xdg-desktop-portal/hyprland-portals.conf") {
		t.Error("an /etc-level portals.conf must outrank the packaged hyprland one")
	}
}

// The desktop token drives which <desktop>-portals.conf the portal loads: the
// running session's first XDG_CURRENT_DESKTOP entry wins, the provider name is
// the fallback, and the packaged candidate is named for that token (so a niri
// box looks for niri-portals.conf, not hyprland's).
func TestPortalDesktopToken(t *testing.T) {
	// table-driven so the desktop names read as data, not as a branch on which
	// compositor is running (the isolation gate's whole point).
	cases := []struct {
		env, provider, want string
	}{
		{"niri:wayland", "niri", "niri"},
		{"GNOME", "gnome", "gnome"},
		{"", "Niri", "niri"}, // empty session env falls back to the provider
		{"", "", ""},         // neither: nothing desktop-specific to look for
	}
	for _, c := range cases {
		if got := portalDesktopToken(c.env, c.provider); got != c.want {
			t.Errorf("portalDesktopToken(%q, %q) = %q, want %q", c.env, c.provider, got, c.want)
		}
	}
}

// A niri session's packaged candidate is niri-portals.conf, and it outranks the
// generic portals.conf in the same directory (portals.conf(5) order).
func TestPortalConfigCandidatesNiri(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CONFIG_DIRS", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_DATA_DIRS", "")
	got := portalConfigCandidates(home, "niri")
	idx := func(p string) int {
		for i, c := range got {
			if c == p {
				return i
			}
		}
		t.Fatalf("candidate %s missing from %v", p, got)
		return -1
	}
	if idx(filepath.Join(home, ".config/xdg-desktop-portal/niri-portals.conf")) != 0 {
		t.Error("the user niri-portals.conf must lead the order")
	}
	if idx("/usr/share/xdg-desktop-portal/niri-portals.conf") > idx("/usr/share/xdg-desktop-portal/portals.conf") {
		t.Error("the packaged niri-portals.conf must outrank the generic one")
	}
	// an empty token yields only the generic candidate, never a bare -portals.conf.
	for _, c := range portalConfigCandidates(home, "") {
		if strings.HasSuffix(c, "/-portals.conf") {
			t.Fatalf("empty token produced %s", c)
		}
	}
}

// End to end on a temp home: the winning user file routes to gnome, doctor in
// fix mode moves it aside and the packaged-style file behind it wins again.
func TestReconcilePortalRoutingHealsUserHijack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(home, "empty-etc-xdg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	data := filepath.Join(home, "data")
	t.Setenv("XDG_DATA_DIRS", data)
	// A fake provider reports the required portal backend. PATH holds only it,
	// so the best-effort service restart cannot reach a live session.
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	caps := "#!/bin/sh\n[ \"$1\" = caps ] && echo '{\"name\":\"hyprland\",\"portalBackend\":\"hyprland\",\"supports\":[],\"workspaceModel\":\"fixed\"}'\n"
	if err := os.WriteFile(filepath.Join(bin, "ryoku-wm-hyprland"), []byte(caps), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("RYOKU_WM", "hyprland")
	// no session env: the token falls back to the provider name (hyprland).
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	userDir := filepath.Join(home, ".config/xdg-desktop-portal")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hijack := filepath.Join(userDir, "portals.conf")
	if err := os.WriteFile(hijack, []byte("[preferred]\ndefault=gnome;gtk;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	packaged := filepath.Join(data, "xdg-desktop-portal")
	if err := os.MkdirAll(packaged, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packaged, "hyprland-portals.conf"),
		[]byte("[preferred]\ndefault=hyprland;gtk\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if r := reconcilePortalRouting(true); r.status != recWouldFix {
		t.Fatalf("check mode on a hijacked box = %q (%s), want would-fix", r.status.label(), r.detail)
	}
	if r := reconcilePortalRouting(false); r.status != recFixed {
		t.Fatalf("fix mode = %q (%s), want fixed", r.status.label(), r.detail)
	}
	if sys.Exists(hijack) {
		t.Error("hijacking portals.conf still in place after the fix")
	}
	if !sys.Exists(hijack + ".ryoku-bak") {
		t.Error("hijacking portals.conf must be kept as .ryoku-bak, not deleted")
	}
	if r := reconcilePortalRouting(true); r.status != recOK {
		t.Errorf("healed box must be ok, got %q: %s", r.status.label(), r.detail)
	}
}

// A niri box routes portals through the packaged niri-portals.conf (gnome
// backend, FileChooser to gtk). Before the candidate list was desktop-aware the
// doctor only ever looked for hyprland-portals.conf, so it could not see this
// file and falsely warned that nothing routes to gnome. The session env names
// the desktop, so the token is niri and the packaged file reads as healthy.
func TestReconcilePortalRoutingNiriPackaged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(home, "empty-etc-xdg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	data := filepath.Join(home, "data")
	t.Setenv("XDG_DATA_DIRS", data)
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	caps := "#!/bin/sh\n[ \"$1\" = caps ] && echo '{\"name\":\"niri\",\"portalBackend\":\"gnome\",\"supports\":[],\"workspaceModel\":\"dynamic\"}'\n"
	if err := os.WriteFile(filepath.Join(bin, "ryoku-wm-niri"), []byte(caps), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("RYOKU_WM", "niri")
	t.Setenv("XDG_CURRENT_DESKTOP", "niri")
	packaged := filepath.Join(data, "xdg-desktop-portal")
	if err := os.MkdirAll(packaged, 0o755); err != nil {
		t.Fatal(err)
	}
	// the shipped routing: gnome default, FileChooser pinned to gtk.
	if err := os.WriteFile(filepath.Join(packaged, "niri-portals.conf"),
		[]byte("[preferred]\ndefault=gnome;gtk\norg.freedesktop.impl.portal.FileChooser=gtk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := reconcilePortalRouting(true); r.status != recOK {
		t.Fatalf("packaged niri box = %q (%s), want ok", r.status.label(), r.detail)
	}
}

// limineAdoptedDirty mirrors a live /boot/limine.conf after limine-entry-tool
// 1.37+ adopts the flat "/Ryoku Linux" placeholder as the menu directory: the
// placeholder's boot stanza (protocol/kernel_path/cmdline/module_path) is left
// wedged between the directory title and its first "//" sub-entry, where
// Limine allows only a comment. that malformed "directory that is also a boot
// entry" cannot autoboot, so the timeout countdown restarts forever.
const limineAdoptedDirty = `timeout: 3
default_entry: 2
interface_branding: Ryoku Bootloader

/Ryoku Linux
    protocol: linux
    kernel_path: boot():/vmlinuz-linux
    cmdline: root=UUID=x rw quiet splash
    module_path: boot():/initramfs-linux.img

  //linux
  comment: Kernel version: 7.0.12
  protocol: efi
  path: boot():/EFI/Linux/ryoku_linux.efi

     //Snapshots
     comment: 5 / 5 snapshots

/EFI fallback
    protocol: efi
    path: boot():/EFI/BOOT/BOOTX64.EFI
`

func TestStripLiminePlaceholderBody(t *testing.T) {
	out := stripLiminePlaceholderBody(limineAdoptedDirty)
	if strings.Contains(out, "kernel_path:") || strings.Contains(out, "module_path:") {
		t.Fatalf("placeholder boot stanza not stripped from the directory:\n%s", out)
	}
	// the directory title and every sub-entry survive verbatim.
	for _, want := range []string{
		"/Ryoku Linux",
		"  //linux",
		"comment: Kernel version: 7.0.12",
		"path: boot():/EFI/Linux/ryoku_linux.efi",
		"//Snapshots",
		"/EFI fallback",
		"path: boot():/EFI/BOOT/BOOTX64.EFI",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("strip dropped %q:\n%s", want, out)
		}
	}
	if !limineDirtyRoot(limineAdoptedDirty) {
		t.Error("limineDirtyRoot must flag the adopted directory carrying a boot stanza")
	}
	if limineDirtyRoot(out) {
		t.Error("stripped config must be clean (idempotent)")
	}
	if out2 := stripLiminePlaceholderBody(out); out2 != out {
		t.Error("second strip changed the file (not idempotent)")
	}
}

func TestStripLiminePlaceholderBodyLeavesFlatPlaceholder(t *testing.T) {
	// offline install: "/Ryoku Linux" is a bootable leaf, not a directory (no
	// "//" sub-entry). its boot body is legitimate and must not be touched.
	flat := "timeout: 3\ndefault_entry: 1\n\n/Ryoku Linux\n    protocol: linux\n    kernel_path: boot():/vmlinuz-linux\n    module_path: boot():/initramfs-linux.img\n"
	if got := stripLiminePlaceholderBody(flat); got != flat {
		t.Errorf("flat placeholder must be left intact, got:\n%s", got)
	}
	if limineDirtyRoot(flat) {
		t.Error("flat placeholder is not a dirty directory")
	}
}

func TestPlanLimineLayoutHealsDirtyRoot(t *testing.T) {
	st := limineLayoutState{
		limineInstalled: true,
		espConfExists:   true,
		espConfReadable: true,
		espConf:         limineAdoptedDirty,
	}
	outcome, actions := planLimineLayout(st)
	if outcome != limineLayoutMigrate {
		t.Fatalf("outcome = %v, want migrate", outcome)
	}
	if !strings.Contains(strings.Join(actions, "; "), "strip the leftover boot stanza") {
		t.Errorf("plan missing the strip action: %v", actions)
	}
}

func TestMergeLimineConfHealsAdoptedRoot(t *testing.T) {
	merged := mergeLimineConf(limineAdoptedDirty, "")
	if strings.Contains(merged, "kernel_path:") {
		t.Errorf("merge left the placeholder boot stanza:\n%s", merged)
	}
	for _, want := range []string{
		"default_entry: Ryoku Linux/linux", // entry path into the boot directory autoboots the kernel
		"  //linux",
		"interface_branding: Ryoku Bootloader",
		"/EFI fallback",
	} {
		if !strings.Contains(merged, want) {
			t.Errorf("merged config missing %q:\n%s", want, merged)
		}
	}
}

// TestLimineEnsureAutoboot covers the countdown-loop fix on the real adopted
// layout: default_entry: 2 lands on the /EFI fallback (which re-launches Limine),
// so it must become the kernel's entry path, with remember_last_entry enabled.
func TestLimineEnsureAutoboot(t *testing.T) {
	const conf = `timeout: 3
default_entry: 2
remember_last_entry: yes
interface_branding: Ryoku Bootloader

/Ryoku Linux
  //linux
  protocol: efi
  path: boot():/EFI/Linux/ryoku_linux.efi

     //Snapshots
     comment: 5 / 5 snapshots

/EFI fallback
    protocol: efi
    path: boot():/EFI/BOOT/BOOTX64.EFI

/Windows
    protocol: efi_chainload
`
	if !limineRemembersLastEntry(conf) {
		t.Fatal("remember_last_entry: yes was not recognized")
	}
	if p := limineFirstKernelPath(conf); p != "Ryoku Linux/linux" {
		t.Fatalf("first kernel path = %q, want Ryoku Linux/linux", p)
	}
	got, changed := limineEnsureAutoboot(conf)
	if !changed {
		t.Fatal("expected a change: default_entry: 2 loops on the EFI fallback")
	}
	if !strings.Contains(got, "default_entry: Ryoku Linux/linux") {
		t.Errorf("default_entry not repointed at the kernel path:\n%s", got)
	}
	if strings.Contains(got, "default_entry: 2") {
		t.Errorf("the looping default_entry: 2 is still present:\n%s", got)
	}
	if !strings.Contains(got, "remember_last_entry: yes") {
		t.Errorf("remember_last_entry not enabled:\n%s", got)
	}
	if strings.Count(got, "remember_last_entry: yes") != 1 {
		t.Errorf("existing remember_last_entry was not preserved exactly once:\n%s", got)
	}
	if again, changed2 := limineEnsureAutoboot(got); changed2 || again != got {
		t.Error("limineEnsureAutoboot is not idempotent")
	}
	// a flat menu (no nested kernel) keeps default_entry: 1, the bootable placeholder.
	const flat = "timeout: 3\ndefault_entry: 2\n\n/Ryoku Linux\n    protocol: linux\n    path: boot():/vmlinuz-linux\n"
	if p := limineFirstKernelPath(flat); p != "" {
		t.Errorf("flat menu should have no nested kernel path, got %q", p)
	}
	if fg, _ := limineEnsureAutoboot(flat); !strings.Contains(fg, "default_entry: 1") {
		t.Errorf("flat menu should default to entry 1:\n%s", fg)
	}
}

func TestReconcileStaleUpdateRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	path := filepath.Join(dir, "ryoku-update.json")

	// hermetic: a dev box's real `ryoku update` (or a sandbox where process
	// scans stall) must not steer the result.
	prev := runOwnerLive
	runOwnerLive = func(int) bool { return false }
	t.Cleanup(func() { runOwnerLive = prev })

	// no run-state at all: nothing to do.
	if res := reconcileStaleUpdateRun(true); res.status != recOK {
		t.Errorf("missing file = %v (%s), want ok", res.status, res.detail)
	}

	// a settled phase is left alone.
	if err := os.WriteFile(path, []byte(`{"phase":"idle"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := reconcileStaleUpdateRun(true); res.status != recOK {
		t.Errorf("idle phase = %v (%s), want ok", res.status, res.detail)
	}

	// a crashed run (phase running, no live `ryoku update`) is flagged...
	if err := os.WriteFile(path, []byte(`{"phase":"running","label":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := reconcileStaleUpdateRun(true); res.status != recWouldFix {
		t.Errorf("stale running = %v (%s), want would-fix", res.status, res.detail)
	}
	// ...and idled in place by the fix pass.
	if res := reconcileStaleUpdateRun(false); res.status != recFixed {
		t.Errorf("fix pass = %v (%s), want fixed", res.status, res.detail)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Phase string `json:"phase"`
	}
	if json.Unmarshal(b, &st) != nil || st.Phase != "idle" {
		t.Errorf("run-state after fix = %s, want phase idle", b)
	}
}

// reconcileBrandLogo keeps the desktop brand off a broken mark image. driven
// entirely through env so it never touches the real HOME; one subtest per
// branch of the decision: absent file, empty markImage, unparseable file,
// resolvable image (plain path and file:// with ~), check-only, and a dangling
// image cleared in place while the user's other fields survive.
func TestReconcileBrandLogo(t *testing.T) {
	blob := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 1, 2, 3}

	setup := func(t *testing.T) string {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		return home
	}
	brandPath := func() string { return filepath.Join(sys.ConfigHome(), "ryoku", "brand.json") }
	writeBrand := func(t *testing.T, body string) {
		p := brandPath()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeBlob := func(t *testing.T, path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, blob, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("absent brand.json is a quiet ok", func(t *testing.T) {
		setup(t)
		if r := reconcileBrandLogo(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
	})

	t.Run("empty markImage uses the text seal", func(t *testing.T) {
		setup(t)
		writeBrand(t, `{"markText":"力","markImage":"","markTint":true,"name":"Ryoku"}`)
		if r := reconcileBrandLogo(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
	})

	t.Run("unparseable brand.json is a quiet ok", func(t *testing.T) {
		setup(t)
		writeBrand(t, `{not json`)
		if r := reconcileBrandLogo(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
	})

	t.Run("resolvable image resolves ok", func(t *testing.T) {
		home := setup(t)
		img := filepath.Join(home, "logo.png")
		writeBlob(t, img)
		writeBrand(t, `{"markText":"力","markImage":"`+img+`","markTint":false,"name":"Acme"}`)
		if r := reconcileBrandLogo(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
	})

	t.Run("file:// url with tilde resolves ok", func(t *testing.T) {
		home := setup(t)
		writeBlob(t, filepath.Join(home, ".local", "logo.svg"))
		writeBrand(t, `{"markText":"力","markImage":"file://~/.local/logo.svg","markTint":true,"name":"Ryoku"}`)
		if r := reconcileBrandLogo(false); r.status != recOK {
			t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
		}
	})

	t.Run("check-only reports the fix without touching the file", func(t *testing.T) {
		setup(t)
		body := `{"markText":"力","markImage":"~/gone.png","markTint":true,"name":"Ryoku"}`
		writeBrand(t, body)
		r := reconcileBrandLogo(true)
		if r.status != recWouldFix {
			t.Fatalf("status=%s detail=%q, want todo", r.status.label(), r.detail)
		}
		got, err := os.ReadFile(brandPath())
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != body {
			t.Errorf("check-only rewrote brand.json:\n before=%q\n after=%q", body, got)
		}
	})

	t.Run("missing image is cleared in place, other fields preserved", func(t *testing.T) {
		setup(t)
		writeBrand(t, `{"markText":"氣","markImage":"~/gone.png","markTint":false,"name":"Acme"}`)
		if r := reconcileBrandLogo(false); r.status != recFixed {
			t.Fatalf("status=%s detail=%q, want fixed", r.status.label(), r.detail)
		}
		var b struct {
			MarkText  string `json:"markText"`
			MarkImage string `json:"markImage"`
			MarkTint  bool   `json:"markTint"`
			Name      string `json:"name"`
		}
		raw, err := os.ReadFile(brandPath())
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatalf("brand.json no longer parses after fix: %v", err)
		}
		if b.MarkImage != "" {
			t.Errorf("markImage = %q, want cleared", b.MarkImage)
		}
		if b.MarkText != "氣" || b.MarkTint != false || b.Name != "Acme" {
			t.Errorf("fix dropped user fields: markText=%q markTint=%v name=%q", b.MarkText, b.MarkTint, b.Name)
		}
		// idempotent: markImage now empty, a second run is a no-op ok.
		if r := reconcileBrandLogo(false); r.status != recOK {
			t.Fatalf("second run status=%s, want ok (idempotent)", r.status.label())
		}
	})
}

// reconcileFrameBarsStyle converges a store that still names a retired bar style
// onto the current default, leaving every other key untouched, and does nothing
// once the value is current or absent.
func TestMigrateFrameBarsStyle(t *testing.T) {
	// a retired style name migrates, and unrelated keys survive untouched.
	retired := []byte(`{"frameBars":{"style":"retired-frame","rails":{"top":{"size":44}}},"weatherLocation":"Oslo","fontScale":1.3}`)
	out, changed, err := migrateFrameBarsStyle(retired)
	if err != nil || !changed {
		t.Fatalf("retired style must migrate: changed=%v err=%v", changed, err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("migrated JSON does not parse: %v", err)
	}
	frameBars := cfg["frameBars"].(map[string]any)
	if frameBars["style"] != "slate-frame" {
		t.Errorf("style did not converge on the default: %v", frameBars["style"])
	}
	if size := frameBars["rails"].(map[string]any)["top"].(map[string]any)["size"].(float64); size != 44 {
		t.Errorf("unrelated frameBars key was lost: rail size = %v", size)
	}
	if cfg["weatherLocation"] != "Oslo" || cfg["fontScale"].(float64) != 1.3 {
		t.Errorf("unrelated top-level keys were lost: %v", cfg)
	}

	// migrating is idempotent: the default it wrote is now a no-op.
	if _, changed, err := migrateFrameBarsStyle(out); err != nil || changed {
		t.Errorf("re-migrating the current value must be a no-op: changed=%v err=%v", changed, err)
	}

	// both current style names are left alone.
	for _, current := range []string{"slate-frame", "ryoku-frame"} {
		body := []byte(fmt.Sprintf(`{"frameBars":{"style":%q}}`, current))
		if _, changed, err := migrateFrameBarsStyle(body); err != nil || changed {
			t.Errorf("current style %q must be untouched: changed=%v err=%v", current, changed, err)
		}
	}

	// an absent style key, or no frameBars at all, is untouched.
	if _, changed, err := migrateFrameBarsStyle([]byte(`{"frameBars":{"rails":{}},"weatherLocation":"Oslo"}`)); err != nil || changed {
		t.Errorf("absent style must be untouched: changed=%v err=%v", changed, err)
	}
	if _, changed, err := migrateFrameBarsStyle([]byte(`{"weatherLocation":"Oslo"}`)); err != nil || changed {
		t.Errorf("absent frameBars must be untouched: changed=%v err=%v", changed, err)
	}
}

// stripLegacyStyleKnobs drops the retired surfaceColor / roundness / shadow keys,
// leaves every other key (including the live fontFamily) untouched, and does
// nothing once they are gone.
func TestStripLegacyStyleKnobs(t *testing.T) {
	// retired knobs present alongside live keys (fontFamily is live now): the
	// knobs go, the rest stay.
	full := []byte(`{"surfaceColor":"#0f1115","fontFamily":"Space Grotesk","roundness":0,"frameSmoothing":8,"shadowStrength":0.63,"shadowSize":12,"frameRadius":9,"frameBorder":59,"frameEnabled":true,"frameBars":{"style":"slate-frame"},"weatherLocation":"Oslo"}`)
	out, changed, err := stripLegacyStyleKnobs(full)
	if err != nil || !changed {
		t.Fatalf("legacy knobs must be stripped: changed=%v err=%v", changed, err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("stripped JSON does not parse: %v", err)
	}
	for _, key := range legacyStyleKnobs {
		if _, present := cfg[key]; present {
			t.Errorf("retired knob %q survived the strip", key)
		}
	}
	if cfg["frameEnabled"] != true || cfg["weatherLocation"] != "Oslo" {
		t.Errorf("unrelated top-level keys were lost: %v", cfg)
	}
	if cfg["fontFamily"] != "Space Grotesk" {
		t.Errorf("fontFamily is a live key now and must survive the strip: %v", cfg["fontFamily"])
	}
	if frameBars, ok := cfg["frameBars"].(map[string]any); !ok || frameBars["style"] != "slate-frame" {
		t.Errorf("nested frameBars was not preserved: %v", cfg["frameBars"])
	}

	// stripping is idempotent: the cleaned store is now a no-op.
	if _, changed, err := stripLegacyStyleKnobs(out); err != nil || changed {
		t.Errorf("re-stripping a clean store must be a no-op: changed=%v err=%v", changed, err)
	}

	// a store carrying only some of the knobs strips exactly those present.
	partial := []byte(`{"roundness":8,"fontScale":1.3}`)
	out, changed, err = stripLegacyStyleKnobs(partial)
	if err != nil || !changed {
		t.Fatalf("a lone knob must still strip: changed=%v err=%v", changed, err)
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatalf("stripped JSON does not parse: %v", err)
	}
	if _, present := cfg["roundness"]; present {
		t.Error("roundness survived a partial strip")
	}
	if cfg["fontScale"].(float64) != 1.3 {
		t.Errorf("unrelated key lost in a partial strip: %v", cfg)
	}

	// a store with none of the knobs is left untouched.
	if _, changed, err := stripLegacyStyleKnobs([]byte(`{"frameOpacity":1,"weatherUnit":"auto"}`)); err != nil || changed {
		t.Errorf("a store with no retired knobs must be untouched: changed=%v err=%v", changed, err)
	}

	// garbage errors rather than silently rewriting.
	if _, _, err := stripLegacyStyleKnobs([]byte("not json")); err == nil {
		t.Fatal("garbage must error, not silently rewrite")
	}
}

// keyboard.lua is user-owned, so materialize never repairs it, and hyprland.lua
// used to hard-require it: a torn one wedged the whole config into emergency
// mode with no way back (a snapshot restores /, not ~/.config on /home).
// doctor must reseed it like any other drop-in.
func TestReconcileHyprlandConfigRepairsCorruptKeyboard(t *testing.T) {
	t.Setenv("RYOKU_WM", "hyprland") // this reconciler is Hyprland's; pin the provider
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", "")

	hypr := filepath.Join(home, ".config", "hypr")
	if err := os.MkdirAll(hypr, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(hypr, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("hyprland.lua", "pcall(require, \"keyboard\")\n")
	write("keyboard.lua", "hl.config({ input = { kb_layout = \"u") // truncated mid-write

	if r := reconcileHyprlandConfig(false); r.status != recFixed {
		t.Fatalf("fix: status=%s detail=%q, want fixed", r.status.label(), r.detail)
	}
	b, err := os.ReadFile(filepath.Join(hypr, "keyboard.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if !hyprLuaSane(string(b)) {
		t.Fatalf("keyboard.lua not parseable after repair: %q", b)
	}
	if !strings.Contains(string(b), "kb_layout") {
		t.Fatalf("reseeded keyboard.lua must still set a layout, got %q", b)
	}
}

func TestManifestReportsPackagesSatisfiedByProviders(t *testing.T) {
	result := withProvidedManifestPackages(okRes("the box matches the manifest"), []string{"yay-bin"})
	if !strings.Contains(result.detail, "yay-bin") ||
		!strings.Contains(result.detail, "already provided by installed packages") {
		t.Fatalf("result = %+v", result)
	}
}

func TestTransientAppUnitsAreFilteredFromFailedServices(t *testing.T) {
	transient := []string{
		"app-discord-155691.scope",
		"app-firefox-8043.scope",
		"app-org.foo.Bar-1.scope",
		"app-filelight@54a2896b4f0e476bb90019b97b02faed.service",
		"app-org.kde.kate@2d43bb8f.service",
	}
	for _, unit := range transient {
		if !transientAppUnit(unit) {
			t.Errorf("transientAppUnit(%q) = false, want true", unit)
		}
	}
	real := []string{
		"app-daemon.service",
		"app-missing-instance@.service",
		"ryoku-shell.service",
		"session-2.scope",
		"user@1000.service",
		"sshd.service",
	}
	for _, unit := range real {
		if transientAppUnit(unit) {
			t.Errorf("transientAppUnit(%q) = true, want false", unit)
		}
	}
	units := append(append([]string{}, transient...), real...)
	if got := reportableFailedUnits(units); !reflect.DeepEqual(got, real) {
		t.Fatalf("reportable failed units = %v, want %v", got, real)
	}
}

// strayRyokuFiles must return only the deploy-seeded paths pacman does not own:
// removing a package-owned file would break the install, and missing an unowned
// one leaves the -Syu conflict that wedges every update.
func TestStrayRyokuFilesSelectsUnownedOnly(t *testing.T) {
	glob := func(pat string) ([]string, error) {
		switch pat {
		case "/usr/bin/ryoku-*":
			return []string{"/usr/bin/ryoku-dns", "/usr/bin/ryoku-gpu"}, nil
		case "/usr/share/polkit-1/rules.d/*ryoku*.rules":
			return []string{"/usr/share/polkit-1/rules.d/50-ryoku-dns.rules"}, nil
		case "/usr/share/plymouth/themes/ryoku/*":
			return []string{"/usr/share/plymouth/themes/ryoku/bullet.png", "/usr/share/plymouth/themes/ryoku/logo.png"}, nil
		case "/usr/lib/systemd/system/ryoku-*":
			return []string{"/usr/lib/systemd/system/ryoku-network-kill-guard.service"}, nil
		case "/usr/share/ryoku/boot/*":
			return []string{"/usr/share/ryoku/boot/default.conf"}, nil
		case "/etc/systemd/logind.conf.d/10-ryoku-lid.conf":
			return []string{"/etc/systemd/logind.conf.d/10-ryoku-lid.conf"}, nil
		case "/usr/lib/environment.d/*ryoku*":
			return []string{"/usr/lib/environment.d/98-ryoku-dbus.conf", "/usr/lib/environment.d/99-ryoku-session.conf"}, nil
		case "/usr/share/ryoku/xdg/dbus-1/services/*":
			return []string{"/usr/share/ryoku/xdg/dbus-1/services/org.freedesktop.secrets.service"}, nil
		}
		return nil, nil
	}
	// packaged; the rest are seeded unowned by the installer / a dev deploy.
	owned := func(p string) bool {
		return p == "/usr/bin/ryoku-gpu" || p == "/usr/share/plymouth/themes/ryoku/logo.png" ||
			p == "/usr/lib/environment.d/99-ryoku-session.conf"
	}
	got := strayRyokuFiles(ryokuSystemGlobs, glob, owned)
	want := map[string]bool{
		"/usr/bin/ryoku-dns":                                                   true,
		"/usr/share/polkit-1/rules.d/50-ryoku-dns.rules":                       true,
		"/usr/share/plymouth/themes/ryoku/bullet.png":                          true,
		"/usr/lib/systemd/system/ryoku-network-kill-guard.service":             true,
		"/usr/share/ryoku/boot/default.conf":                                   true,
		"/etc/systemd/logind.conf.d/10-ryoku-lid.conf":                         true,
		"/usr/lib/environment.d/98-ryoku-dbus.conf":                            true,
		"/usr/share/ryoku/xdg/dbus-1/services/org.freedesktop.secrets.service": true,
	}
	if len(got) != len(want) {
		t.Fatalf("strayRyokuFiles = %v, want exactly the unowned paths", got)
	}
	for _, g := range got {
		if !want[g] {
			t.Errorf("strayRyokuFiles returned %q; package-owned files must be excluded", g)
		}
	}
}

// resolveGtkThemeName maps the theme.json GTK choice + session mode to the exact
// gsettings gtk-theme name the daemon writes (C3), so the GTK session reconciler
// converges to a name the next repaint will not immediately flip. system means
// Ryoku never owns gtk-theme, so it resolves to the empty name, and an absent
// choice reads as adw.
func TestResolveGtkThemeName(t *testing.T) {
	cases := []struct {
		pref string
		dark bool
		want string
	}{
		{"adw", true, "adw-gtk3-dark"},
		{"adw", false, "adw-gtk3"},
		{"adwaita", true, "Adwaita-dark"},
		{"adwaita", false, "Adwaita"},
		{"system", true, ""},
		{"system", false, ""},
		{"", true, "adw-gtk3-dark"},
	}
	for _, c := range cases {
		if got := resolveGtkThemeName(c.pref, c.dark); got != c.want {
			t.Errorf("resolveGtkThemeName(%q, %v) = %q, want %q", c.pref, c.dark, got, c.want)
		}
	}
}

func TestUpgradeFastfetchOSLine(t *testing.T) {
	old := `{ "type": "command", "key": "OS",     "text": "echo \"Ryoku $(ryoku version 2>/dev/null || echo dev)\"" },
{ "type": "command", "key": "BRANCH", "text": "ryoku version --branch 2>/dev/null || echo main" },`
	got, changed := upgradeFastfetchOSLine(old)
	if !changed {
		t.Fatal("the pre-release OS line must be upgraded")
	}
	if !strings.Contains(got, `ryoku version --pretty 2>/dev/null || echo dev`) {
		t.Fatalf("OS line not moved to --pretty:\n%s", got)
	}
	if !strings.Contains(got, `ryoku version --branch 2>/dev/null || echo main`) {
		t.Fatalf("BRANCH line must be untouched:\n%s", got)
	}
	if again, changed := upgradeFastfetchOSLine(got); changed || again != got {
		t.Fatal("upgrading twice must be a no-op")
	}
	if _, changed := upgradeFastfetchOSLine(`{ "key": "OS", "text": "echo mine" }`); changed {
		t.Fatal("a user-rewritten OS line must be left alone")
	}
	saved := `"text": "echo \"Ryoku $(ryoku version 2\u003e/dev/null || echo dev)\""`
	got, changed = upgradeFastfetchOSLine(saved)
	if !changed || !strings.Contains(got, `ryoku version --pretty 2\u003e/dev/null`) {
		t.Fatalf("a Hub-saved config (JSON-escaped >) must be upgraded too:\n%s", got)
	}
}

// The portal frontend a session needs is the one its compositor declares
// (wm.Caps.PortalBackend): a niri box must not be told to install Hyprland's.
func TestPortalFrontendCheckFollowsTheDeclaredBackend(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
	cases := []struct{ provider, backend, wantPkg string }{
		{"niri", "gnome", "xdg-desktop-portal-gnome"},
		{"hyprland", "hyprland", "xdg-desktop-portal-hyprland"},
	}
	for _, c := range cases {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		bin := filepath.Join(home, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		caps := "#!/bin/sh\n[ \"$1\" = caps ] && echo '{\"name\":\"" + c.provider +
			"\",\"portalBackend\":\"" + c.backend + "\",\"supports\":[],\"workspaceModel\":\"fixed\"}'\nexit 0\n"
		if err := os.WriteFile(filepath.Join(bin, "ryoku-wm-"+c.provider), []byte(caps), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		t.Setenv("RYOKU_WM", c.provider)

		fix, pkgs := portalFrontendCheck()
		if len(pkgs) != 1 || pkgs[0] != c.wantPkg {
			t.Errorf("%s: pkgs=%v, want [%s]", c.provider, pkgs, c.wantPkg)
		}
		if !strings.Contains(fix, c.wantPkg) {
			t.Errorf("%s: fix hint %q should name %s", c.provider, fix, c.wantPkg)
		}
	}

	// Without a provider answer, the check cannot name a portal package without
	// risking a recommendation for a different session.
	t.Setenv("RYOKU_WM", "none")
	t.Setenv("PATH", t.TempDir())
	fix, pkgs := portalFrontendCheck()
	if fix != "" || len(pkgs) != 0 {
		t.Fatalf("no provider: fix=%q pkgs=%v, want neither", fix, pkgs)
	}
}

func TestSnapshotReconcilersAreNeutralWhenUnsupported(t *testing.T) {
	old := doctorSnapshots
	t.Cleanup(func() { doctorSnapshots = old })
	doctorSnapshots = func() (bool, string) {
		return false, "Snapshots are not available on this system."
	}
	for name, reconcile := range map[string]func(bool) recResult{
		"swap":    reconcileSwapSubvolume,
		"snapper": reconcileSnapper,
		"access":  reconcileSnapperAccess,
	} {
		t.Run(name, func(t *testing.T) {
			result := reconcile(true)
			if result.status != recNote || result.detail != "Snapshots are not available on this system." || result.remedy != "" {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestPacmanReconcilersAreNeutralOnXBPS(t *testing.T) {
	oldManager, oldHasPacman := doctorPackageManager, hasPacman
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		hasPacman = oldHasPacman
	})
	doctorPackageManager = func() (host.PackageManager, error) { return host.XBPS, nil }
	hasPacman = func() bool { return false }
	for name, reconcile := range map[string]func(bool) recResult{
		"lock":      reconcilePacmanLock,
		"ownership": reconcileConflictingRyokuFiles,
	} {
		t.Run(name, func(t *testing.T) {
			result := reconcile(true)
			if result.status != recNote || result.remedy != "" || strings.Contains(result.detail, "sudo pacman") {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestVoidPackageChannelUsesXBPSRepository(t *testing.T) {
	oldManager, oldInstalled := doctorPackageManager, doctorPackageInstalled
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
	})
	doctorPackageManager = func() (host.PackageManager, error) { return host.XBPS, nil }
	doctorPackageInstalled = func(string) bool { return true }
	t.Setenv("RYOKU_HOST_PKGMGR", "xbps")
	configDir := t.TempDir()
	t.Setenv("RYOKU_XBPS_CONFIG_DIR", configDir)
	if err := os.WriteFile(filepath.Join(configDir, "20-ryoku.conf"), []byte("repository="+sys.VoidChannelURL(sys.ChannelStable)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := reconcileRyokuChannel(true)
	if result.status != recOK || strings.Contains(result.detail, "pacman") {
		t.Fatalf("result = %+v", result)
	}
}

func TestVoidBootGuardUsesHostServiceSeam(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldService := doctorService
	oldCheckout := bootGuardCheckout
	oldShipped := bootGuardShipped
	oldWritable := bootGuardWritable
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		doctorService = oldService
		bootGuardCheckout = oldCheckout
		bootGuardShipped = oldShipped
		bootGuardWritable = oldWritable
	})
	t.Setenv("RYOKU_HOST_PKGMGR", "xbps")
	doctorPackageManager = func() (host.PackageManager, error) { return host.XBPS, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	bootGuardCheckout = func() bool { return false }
	bootGuardShipped = func(manager host.PackageManager) bool { return manager == host.XBPS }
	bootGuardWritable = func() bool { return true }
	var serviceArgs []string
	doctorService = func(args ...string) int {
		serviceArgs = append([]string(nil), args...)
		return host.ExitFalse
	}

	result := reconcileBootGuard(true)
	if result.status != recWouldFix || !strings.Contains(result.remedy, "ryoku-host svc --system enable ryoku-boot-guard.service") {
		t.Fatalf("result = %+v", result)
	}
	if strings.Contains(result.remedy, "systemctl") || strings.Contains(result.remedy, "pacman") {
		t.Fatalf("Void remedy leaked an Arch command: %q", result.remedy)
	}
	wantArgs := []string{"--system", "is-enabled", "ryoku-boot-guard.service"}
	if !reflect.DeepEqual(serviceArgs, wantArgs) {
		t.Fatalf("service args = %q, want %q", serviceArgs, wantArgs)
	}
}

func TestPendingXBPSConfigUpdates(t *testing.T) {
	oldManager, oldFind := doctorPackageManager, doctorFindPendingConfig
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorFindPendingConfig = oldFind
	})
	doctorPackageManager = func() (host.PackageManager, error) { return host.XBPS, nil }
	doctorFindPendingConfig = func(pattern string) []string {
		if pattern != "*.new-*" {
			t.Fatalf("pattern = %q", pattern)
		}
		return []string{"/etc/example.conf.new-2.0_1"}
	}
	result := reconcilePacnew(true)
	if result.status != recWarn || !strings.Contains(result.detail, "/etc/example.conf.new-2.0_1") {
		t.Fatalf("result = %+v", result)
	}
	if strings.Contains(result.remedy, "pacdiff") || !strings.Contains(result.remedy, "sudo rm -f") {
		t.Fatalf("remedy = %q", result.remedy)
	}
}

func TestOrphanRemedyUsesXBPS(t *testing.T) {
	oldManager, oldOrphans := doctorPackageManager, doctorOrphans
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorOrphans = oldOrphans
	})
	doctorPackageManager = func() (host.PackageManager, error) { return host.XBPS, nil }
	doctorOrphans = func() ([]string, error) { return []string{"unused-1.0_1"}, nil }
	result := reconcileOrphans(true)
	if result.status != recNote || !strings.Contains(result.remedy, "xbps-query -O") || strings.Contains(result.remedy, "pacman") {
		t.Fatalf("result = %+v", result)
	}
}

func TestSessionComponentUsesPackageAndServiceSeams(t *testing.T) {
	oldInstalled, oldService := doctorPackageInstalled, doctorService
	t.Cleanup(func() {
		doctorPackageInstalled = oldInstalled
		doctorService = oldService
	})
	doctorPackageInstalled = func(name string) bool { return name == "installed" }
	doctorService = func(args ...string) int {
		if strings.Join(args, " ") == "--user is-active running" {
			return host.ExitOK
		}
		return host.ExitFalse
	}
	if !sessionComponentPresent([]string{"installed"}) {
		t.Fatal("installed package was not accepted")
	}
	if !sessionComponentPresent([]string{"missing"}, sessionService{"--user", "running"}) {
		t.Fatal("running service was not accepted")
	}
	if sessionComponentPresent([]string{"missing"}, sessionService{"--user", "down"}) {
		t.Fatal("missing package and down service were accepted")
	}
}

func TestSessionComponentsRecogniseTheShellPolkitAgent(t *testing.T) {
	oldInstalled, oldService := doctorPackageInstalled, doctorService
	t.Cleanup(func() { doctorPackageInstalled, doctorService = oldInstalled, oldService })
	doctorPackageInstalled = func(name string) bool { return name == "pipewire" || name == "networkmanager" }
	t.Setenv("RYOKU_WM", "")
	t.Setenv("XDG_CURRENT_DESKTOP", wm.ProviderNiri)
	t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	t.Setenv("RYOKU_POLKIT_AGENT", "1")
	stubPath(t, map[string]string{
		"systemctl": `case "$*" in *" -p Environment --value ryoku-shell.service") echo "RYOKU_POLKIT_AGENT=$TEST_ENABLED";; *) exit 1;; esac`,
	})
	for _, tc := range []struct {
		active  bool
		enabled string
		want    bool
	}{{true, "1", true}, {false, "1", false}, {true, "0", false}} {
		t.Setenv("TEST_ENABLED", tc.enabled)
		doctorService = func(args ...string) int {
			if tc.active && strings.Join(args, " ") == "--user is-active ryoku-shell" {
				return host.ExitOK
			}
			return host.ExitFalse
		}
		r := reconcileSessionComponents(true)
		if tc.want && r.status != recOK || !tc.want && (r.status != recWarn || !strings.Contains(r.detail, "authentication agent")) {
			t.Fatalf("active=%t enabled=%s: %+v", tc.active, tc.enabled, r)
		}
	}
}

func TestIconFontAcceptsFontconfigVisibleCopy(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	provider := filepath.Join(bin, "ryoku-wm-test")
	if err := os.WriteFile(provider, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Setenv("RYOKU_WM", "test")
	oldVisible, oldInstall := doctorMaterialSymbolsVisible, doctorPackageInstall
	t.Cleanup(func() {
		doctorMaterialSymbolsVisible = oldVisible
		doctorPackageInstall = oldInstall
	})
	doctorMaterialSymbolsVisible = func() bool { return true }
	doctorPackageInstall = func(names ...string) int {
		t.Fatal("visible font triggered an install")
		return host.ExitFailure
	}
	result := reconcileIconFont(true)
	if result.status != recOK {
		t.Fatalf("result = %+v", result)
	}
}

func TestFailedServicesHaveRunitMeaning(t *testing.T) {
	oldInit, oldFailures := doctorInitSystem, doctorFailedServices
	t.Cleanup(func() {
		doctorInitSystem = oldInit
		doctorFailedServices = oldFailures
	})
	doctorInitSystem = func() (host.InitSystem, error) { return host.Runit, nil }
	doctorFailedServices = func() ([]host.ServiceFailure, error) {
		return []host.ServiceFailure{
			{Scope: "--system", Name: "NetworkManager"},
			{Scope: "--user", Name: "pipewire"},
		}, nil
	}
	result := reconcileFailedUnits(true)
	if result.status != recWarn || strings.Contains(result.remedy, "systemctl") {
		t.Fatalf("result = %+v", result)
	}
	for _, text := range []string{"NetworkManager (system)", "pipewire (user)"} {
		if !strings.Contains(result.detail, text) {
			t.Fatalf("detail %q misses %q", result.detail, text)
		}
	}
	if !strings.Contains(result.remedy, "sv status") || !strings.Contains(result.remedy, "service log") {
		t.Fatalf("remedy = %q", result.remedy)
	}

	doctorFailedServices = func() ([]host.ServiceFailure, error) { return nil, nil }
	result = reconcileFailedUnits(true)
	if result.status != recOK || strings.Contains(result.detail, "could not be determined") {
		t.Fatalf("healthy result = %+v", result)
	}

	doctorFailedServices = func() ([]host.ServiceFailure, error) {
		return nil, errSystemServiceHealthUnavailable
	}
	result = reconcileFailedUnits(true)
	if result.status != recNote || !strings.Contains(result.detail, "without passwordless sudo") ||
		strings.Contains(result.detail, "permission denied") {
		t.Fatalf("unprivileged system result = %+v", result)
	}

	doctorFailedServices = func() ([]host.ServiceFailure, error) {
		return []host.ServiceFailure{{Scope: "--user", Name: "crashing"}}, errSystemServiceHealthUnavailable
	}
	result = reconcileFailedUnits(true)
	if result.status != recWarn || !strings.Contains(result.detail, "crashing (user)") ||
		!strings.Contains(result.detail, "without passwordless sudo") {
		t.Fatalf("partial service result = %+v", result)
	}
}

func TestUncommentedConfigDropsHeadingLikeComments(t *testing.T) {
	got := uncommentedConfig("## Path: System/Snapper\n# explanation\nSNAPPER_CONFIGS=\"root\"\n")
	if got != "SNAPPER_CONFIGS=\"root\"" {
		t.Fatalf("config = %q", got)
	}
}

func TestVoidReportUsesHostCommandsWithSnapshotsSupported(t *testing.T) {
	oldManager, oldInit := doctorPackageManager, doctorInitSystem
	oldVersion, oldService := reportPackageVersion, doctorService
	oldOrphans, oldPending, oldSnapshots := doctorOrphans, doctorFindPendingConfig, doctorSnapshots
	t.Cleanup(func() {
		doctorPackageManager, doctorInitSystem = oldManager, oldInit
		reportPackageVersion, doctorService = oldVersion, oldService
		doctorOrphans, doctorFindPendingConfig, doctorSnapshots = oldOrphans, oldPending, oldSnapshots
	})
	doctorPackageManager = func() (host.PackageManager, error) { return host.XBPS, nil }
	doctorInitSystem = func() (host.InitSystem, error) { return host.Runit, nil }
	reportPackageVersion = func(string) (string, bool) { return "", false }
	doctorService = func(args ...string) int { return host.ExitAbsent }
	doctorOrphans = func() ([]string, error) { return nil, nil }
	doctorFindPendingConfig = func(pattern string) []string {
		if pattern != "*.new-*" {
			t.Fatalf("pattern = %q", pattern)
		}
		return nil
	}
	doctorSnapshots = func() (bool, string) { return true, "" }
	report := gatherReport(nil)
	for _, forbidden := range []string{"$ pacman ", "$ systemctl "} {
		if strings.Contains(report, forbidden) {
			t.Fatalf("report contains %q", forbidden)
		}
	}
	for _, want := range []string{"package manager: xbps", "service manager: runit", "pending config files: (none)"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q", want)
		}
	}
}

func TestVoidReportSaysUnreadableOnlyForSupervisedSystemServices(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read runit's system supervise state")
	}

	oldManager, oldInit := doctorPackageManager, doctorInitSystem
	oldVersion, oldService := reportPackageVersion, doctorService
	oldOrphans, oldPending, oldSnapshots := doctorOrphans, doctorFindPendingConfig, doctorSnapshots
	t.Cleanup(func() {
		doctorPackageManager, doctorInitSystem = oldManager, oldInit
		reportPackageVersion, doctorService = oldVersion, oldService
		doctorOrphans, doctorFindPendingConfig, doctorSnapshots = oldOrphans, oldPending, oldSnapshots
	})
	doctorPackageManager = func() (host.PackageManager, error) { return host.XBPS, nil }
	doctorInitSystem = func() (host.InitSystem, error) { return host.Runit, nil }
	reportPackageVersion = func(string) (string, bool) { return "", false }
	doctorService = func(args ...string) int {
		if len(args) == 3 && args[0] == "--system" && args[1] == "is-enabled" && args[2] == "sddm" {
			return host.ExitOK
		}
		return host.ExitAbsent
	}
	doctorOrphans = func() ([]string, error) { return nil, nil }
	doctorFindPendingConfig = func(string) []string { return nil }
	doctorSnapshots = func() (bool, string) { return true, "" }

	report := gatherReport(nil)
	for _, want := range []string{
		"system sddm: active=unreadable without root enabled=yes",
		"system bluetooth: active=absent enabled=absent",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("runit report missing %q", want)
		}
	}

	doctorInitSystem = func() (host.InitSystem, error) { return host.Systemd, nil }
	report = gatherReport(nil)
	want := "system sddm: active=absent enabled=yes"
	if !strings.Contains(report, want) {
		t.Fatalf("systemd report missing %q", want)
	}
}

func TestMissingIconFamiliesNamesEveryAbsentCut(t *testing.T) {
	onlyRounded := "Noto Sans,Noto Sans Regular\nMaterial Symbols Rounded\n"
	got := missingIconFamilies(onlyRounded)
	want := []string{"Material Symbols Sharp", "Material Symbols Outlined"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("missing = %v, want %v", got, want)
	}
	all := "Material Symbols Sharp\nMaterial Symbols Outlined\nMaterial Symbols Rounded,Material Symbols Rounded Light\n"
	if got := missingIconFamilies(all); len(got) != 0 {
		t.Fatalf("missing = %v, want none", got)
	}
}

func TestAPacmanLockAProgramHoldsIsLeftAndNamed(t *testing.T) {
	oldManager, oldHas, oldLock, oldProc := doctorPackageManager, hasPacman, sys.PacmanLock, sys.ProcDir
	t.Cleanup(func() {
		doctorPackageManager, hasPacman, sys.PacmanLock, sys.ProcDir = oldManager, oldHas, oldLock, oldProc
	})
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	hasPacman = func() bool { return true }
	dir := t.TempDir()
	sys.PacmanLock, sys.ProcDir = filepath.Join(dir, "db.lck"), filepath.Join(dir, "proc")
	if err := os.MkdirAll(filepath.Join(sys.ProcDir, "7"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		sys.PacmanLock:                          "",
		filepath.Join(dir, "sudo"):              "#!/bin/sh\nexec \"$@\"\n",
		filepath.Join(sys.ProcDir, "7", "comm"): "packagekitd\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fd := filepath.Join(sys.ProcDir, "7", "fd")
	if err := errors.Join(os.Mkdir(fd, 0o755), os.Symlink(sys.PacmanLock, filepath.Join(fd, "5"))); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	for _, checkOnly := range []bool{true, false} {
		got := reconcilePacmanLock(checkOnly)
		if got.status != recWarn || !strings.Contains(got.detail, "packagekitd") || !sys.Exists(sys.PacmanLock) {
			t.Fatalf("checkOnly %v: %+v, lock kept %v", checkOnly, got, sys.Exists(sys.PacmanLock))
		}
	}
	// it is done now: a check only looks, the repair takes the lock away
	if err := os.Remove(filepath.Join(fd, "5")); err != nil {
		t.Fatal(err)
	}
	if got := reconcilePacmanLock(true); got.status != recWouldFix || !sys.Exists(sys.PacmanLock) || strings.Contains(got.remedy, "rm ") {
		t.Fatalf("a check: %+v, lock kept %v", got, sys.Exists(sys.PacmanLock))
	}
	if got := reconcilePacmanLock(false); got.status != recFixed || sys.Exists(sys.PacmanLock) {
		t.Fatalf("the repair: %+v, lock kept %v", got, sys.Exists(sys.PacmanLock))
	}
}
