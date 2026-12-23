package updater

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/godbus/dbus/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"ryoku-cli/internal/host"
	wm "ryoku-wm"
	"strings"
	"testing"
	"time"
)

// wantedSnapperHelpers gates the offer. no btrfs+snapper -> nothing,
// limine-snapper-sync only on Limine.
func TestWantedSnapperHelpers(t *testing.T) {
	ready := snapHelpers{rootBtrfs: true, snapper: true}

	both := ready
	both.limine = true
	if got := wantedSnapperHelpers(both); len(got) != 2 || got[0] != "snap-pac" || got[1] != "limine-snapper-sync" {
		t.Fatalf("both missing + limine: got %v, want [snap-pac limine-snapper-sync]", got)
	}
	if got := wantedSnapperHelpers(ready); len(got) != 1 || got[0] != "snap-pac" {
		t.Fatalf("no limine: got %v, want [snap-pac]", got)
	}

	hasSnapPac := both
	hasSnapPac.snapPac = true
	if got := wantedSnapperHelpers(hasSnapPac); len(got) != 1 || got[0] != "limine-snapper-sync" {
		t.Fatalf("snap-pac present: got %v, want [limine-snapper-sync]", got)
	}

	allPresent := hasSnapPac
	allPresent.limineSync = true
	if got := wantedSnapperHelpers(allPresent); got != nil {
		t.Fatalf("all present: got %v, want nil", got)
	}

	if got := wantedSnapperHelpers(snapHelpers{snapper: true}); got != nil {
		t.Fatalf("non-btrfs root must offer nothing, got %v", got)
	}
	if got := wantedSnapperHelpers(snapHelpers{rootBtrfs: true}); got != nil {
		t.Fatalf("snapper absent must offer nothing (a separate doctor warn), got %v", got)
	}

	voidReady := snapHelpers{
		manager:           host.XBPS,
		rootBtrfs:         true,
		snapper:           true,
		snapperConfigured: true,
		limine:            true,
	}
	if got := wantedSnapperHelpers(voidReady); len(got) != 1 || got[0] != "limine-snapper-sync" {
		t.Fatalf("Void helper offer = %v, want [limine-snapper-sync]", got)
	}
	voidReady.snapperConfigured = false
	if got := wantedSnapperHelpers(voidReady); got != nil {
		t.Fatalf("Void without a configured root store offered helpers: %v", got)
	}
}

func TestResetFailedUserUnitsSkipsUnloadedUnits(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	oldService := service
	var reset []string
	service = func(args ...string) int {
		if len(args) >= 3 && args[1] == "is-failed" {
			switch args[2] {
			case "ryoku-idle.service":
				return host.ExitAbsent
			case "ryoku-clamshell.service":
				return host.ExitFalse
			case "failed.service":
				return host.ExitOK
			}
		}
		if len(args) >= 2 && args[1] == "reset-failed" {
			reset = append([]string(nil), args[2:]...)
		}
		return host.ExitOK
	}
	t.Cleanup(func() { service = oldService })

	resetFailedUserUnits("ryoku-idle.service", "ryoku-clamshell.service", "failed.service")
	if !reflect.DeepEqual(reset, []string{"failed.service"}) {
		t.Fatalf("reset-failed units = %v, want only the loaded failed unit", reset)
	}
}

func TestStartShellClearsStartLimitBeforeRestart(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ryoku-shell"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	oldService := service
	var calls [][]string
	service = func(args ...string) int {
		calls = append(calls, append([]string(nil), args...))
		return host.ExitOK
	}
	t.Cleanup(func() { service = oldService })

	if err := startShell(); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"--user", "daemon-reload"},
		{"--user", "reset-failed", "ryoku-shell.service"},
		{"--user", "restart", "ryoku-shell"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("service calls = %v, want %v", calls, want)
	}
}

func TestRestartWallpaperPreservesStoppedFailure(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ryogami"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	oldService := service
	active := false
	var calls [][]string
	service = func(args ...string) int {
		calls = append(calls, append([]string(nil), args...))
		if len(args) == 3 && args[1] == "is-active" && !active {
			return host.ExitFalse
		}
		return host.ExitOK
	}
	t.Cleanup(func() { service = oldService })

	restartWallpaper(false)
	wantStopped := [][]string{
		{"--user", "daemon-reload"},
		{"--user", "is-active", "ryogami.service"},
		{"--user", "try-restart", "ryogami.service"},
	}
	if !reflect.DeepEqual(calls, wantStopped) {
		t.Fatalf("stopped service calls = %v, want %v", calls, wantStopped)
	}

	active = true
	calls = nil
	restartWallpaper(false)
	wantActive := [][]string{
		{"--user", "daemon-reload"},
		{"--user", "is-active", "ryogami.service"},
		{"--user", "reset-failed", "ryogami.service"},
		{"--user", "try-restart", "ryogami.service"},
	}
	if !reflect.DeepEqual(calls, wantActive) {
		t.Fatalf("active service calls = %v, want %v", calls, wantActive)
	}

	active = false
	calls = nil
	restartWallpaper(true)
	wantForced := [][]string{
		{"--user", "daemon-reload"},
		{"--user", "reset-failed", "ryogami.service"},
		{"--user", "restart", "ryogami.service"},
	}
	if !reflect.DeepEqual(calls, wantForced) {
		t.Fatalf("forced service calls = %v, want %v", calls, wantForced)
	}
}

func TestVoidSnapshotHelperUsesPackageAndServiceSeams(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "xbps")
	var calls [][]string
	oldPrivileged := privileged
	privileged = func(args ...string) error {
		calls = append(calls, append([]string(nil), args...))
		return nil
	}
	t.Cleanup(func() { privileged = oldPrivileged })

	if err := installSnapshotHelper("limine-snapper-sync"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"ryoku-host", "pkg", "install", "limine-snapper-sync"},
		{"ryoku-host", "svc", "--system", "enable", "--now", "limine-snapper-sync.service"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

// publishPrompt/awaitAnswer = the Hub consent back-channel. publish clears
// stale answers, run-state carries the prompt, awaitAnswer reads + consumes.
func TestPromptAnswerRoundTrip(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	progress.begin(pkgSteps) // a prompt is only ever raised inside a run
	t.Cleanup(progress.idle)

	// stale answer from a previous prompt must not satisfy this one.
	if err := os.WriteFile(answerPath(), []byte("Install"), 0o644); err != nil {
		t.Fatal(err)
	}
	publishPrompt("snapper-helpers", "Enable snapshot helpers?", "detail", []string{"Install", "Skip"})
	if _, err := os.Stat(answerPath()); !os.IsNotExist(err) {
		t.Fatal("publishPrompt must clear a stale answer")
	}

	b, err := os.ReadFile(runStatePath())
	if err != nil || !strings.Contains(string(b), `"phase":"prompt"`) || !strings.Contains(string(b), "snapper-helpers") {
		t.Fatalf("run-state missing the prompt: %s (err %v)", b, err)
	}

	// no answer in the window = decline.
	if choice, ok := awaitAnswer(150 * time.Millisecond); ok {
		t.Fatalf("awaitAnswer should time out with no answer, got %q", choice)
	}

	// written answer: read, then consume.
	if err := os.WriteFile(answerPath(), []byte("Install\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if choice, ok := awaitAnswer(2 * time.Second); !ok || choice != "Install" {
		t.Fatalf("awaitAnswer = %q, %v; want Install, true", choice, ok)
	}
	if _, err := os.Stat(answerPath()); !os.IsNotExist(err) {
		t.Fatal("awaitAnswer must consume the answer file")
	}
}

func TestPackagedBuildVersionComparison(t *testing.T) {
	tests := []struct {
		name      string
		installed string
		latest    string
		wantSame  bool
	}{
		{
			name:      "reporter stable package matches channel build",
			installed: "1.0.6.r5626.ge24972a-3",
			latest:    "1.0.6.r5626.ge24972a",
			wantSame:  true,
		},
		{
			name:      "fresh stable box",
			installed: "1.0.6.r5626.ge24972a-3",
			latest:    "1.0.6.r5626.ge24972a-3",
			wantSame:  true,
		},
		{
			name:      "new channel build",
			installed: "1.0.6.r5626.ge24972a-3",
			latest:    "1.0.7.r5639.g4042923-1",
			wantSame:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSame := shortCommit(tt.installed) == shortCommit(tt.latest)
			if gotSame != tt.wantSame {
				t.Errorf("builds match = %v, want %v (%q vs %q)",
					gotSame, tt.wantSame, tt.installed, tt.latest)
			}
		})
	}
}

// An up-to-date packaged box (installed == latest) reports nothing pending but
// lists the recent history the installed commit contains, so the Hub's Updates
// page still has content. packagedStatus is the pure core of buildStatus, so
// this exercises the sha branching and the recent lookup without pacman.
func TestPackagedStatusUpToDatePopulatesRecent(t *testing.T) {
	srv, _ := stubRecent(t, [][2]string{
		{"latest work", "86a91f4aaaa"},
		{"earlier work", "1184abcdddd"},
	})
	t.Setenv("RYOKU_GITHUB_API", srv.URL)
	t.Setenv("RYOKU_REPO_SLUG", "owner/repo")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	ver := "0.12.6.r1184.g86a91f4-1" // installed == latest: shortCommit -> 86a91f4
	r := packagedStatus(ver, ver)

	if r.Behind != 0 {
		t.Errorf("pendingUpdates = %d, want 0 when up to date", r.Behind)
	}
	if r.Available {
		t.Error("available = true, want false when up to date")
	}
	if len(r.Updates) != 0 {
		t.Errorf("updates = %d, want 0 (nothing incoming)", len(r.Updates))
	}
	if len(r.Recent) != 2 {
		t.Fatalf("recent = %d, want 2 (from the stub)", len(r.Recent))
	}
	if r.Recent[0].Name != "latest work" || r.Recent[0].New != "86a91f4" {
		t.Errorf("recent[0] = %+v, want {latest work, 86a91f4}", r.Recent[0])
	}
	// The Hub reads these JSON keys off `ryoku status --json`; pin them.
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if js := string(b); !strings.Contains(js, `"pendingUpdates":0`) || !strings.Contains(js, `"recent":[{`) {
		t.Errorf("status JSON = %s, want pendingUpdates:0 and a non-empty recent[]", js)
	}
}

// Offline / rate-limited: the recent lookup fails, so the up-to-date report
// degrades to an empty (non-nil) recent list with no error or hang, keeping the
// JSON shape stable.
func TestPackagedStatusUpToDateOfflineEmptyRecent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RYOKU_GITHUB_API", srv.URL)
	t.Setenv("RYOKU_REPO_SLUG", "owner/repo")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	ver := "0.12.6.r1184.g86a91f4-1"
	r := packagedStatus(ver, ver)

	if r.Behind != 0 {
		t.Errorf("pendingUpdates = %d, want 0 when up to date", r.Behind)
	}
	if r.Recent == nil {
		t.Error("recent = nil, want a non-nil empty slice so the JSON stays stable")
	}
	if len(r.Recent) != 0 {
		t.Errorf("recent = %d, want 0 on a failed lookup", len(r.Recent))
	}
}

func TestFilteredDNSUpdateError(t *testing.T) {
	oldCheck := updaterFilteredRyokuDNS
	t.Cleanup(func() { updaterFilteredRyokuDNS = oldCheck })

	updaterFilteredRyokuDNS = func(repository string) bool {
		return repository == "https://repo.ryoku.dev/stable/$arch"
	}
	err := filteredDNSUpdateError("https://repo.ryoku.dev/stable/$arch")
	if err == nil || !strings.Contains(err.Error(), "DNS for ryoku.dev is being filtered") ||
		!strings.Contains(err.Error(), "docs/updates.md#filtered-dns") {
		t.Fatalf("filtered DNS error = %v", err)
	}
	if err := filteredDNSUpdateError("https://mirror.example.org/ryoku/$arch"); err != nil {
		t.Fatalf("custom mirror error = %v", err)
	}
}

// The Ryoku lane must never be a sysupgrade: the kernel and the base come from
// the distribution the box was installed from, on the user's schedule. It must
// also --overwrite the Ryoku system paths the ISO installer and deploy.sh seed
// unowned (ryoku-dns / ryoku-wifi-powersave + their polkit rules, the Plymouth
// splash theme, the initcpio hook, the logind lid drop-in). Once a package owns
// one of those paths a
// file conflict otherwise aborts the whole transaction and blocks every user
// update, so pin them here.
func TestRyokuInstallArgsStayInTheRyokuLane(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
	set := []string{"ryoku/ryoku-desktop", "ryoku/ryogami"}
	args := ryokuInstallArgs(set)
	joined := strings.Join(args, " ")
	for _, want := range []string{"pacman -S", "--needed", "--noconfirm", "--overwrite",
		"RYOKU_MANAGED_UPDATE=1", "ryoku/ryoku-desktop", "ryoku/ryogami"} {
		if !strings.Contains(joined, want) {
			t.Errorf("ryokuInstallArgs missing %q: %v", want, args)
		}
	}
	// -Su/-Syu here would upgrade the whole system, kernel included, which is
	// exactly what this lane exists not to do.
	for _, banned := range []string{"-Su", "-Syu", "-Syyu", "-u"} {
		for _, a := range args {
			if a == banned {
				t.Errorf("ryokuInstallArgs runs %q: that is a system upgrade, not the Ryoku set", banned)
			}
		}
	}
	// The database refresh is its own step, and a channel move forces it: pacman
	// skips a db that is not newer than its cache, and a frozen release is older
	if got := strings.Join(refreshDBArgs(false), " "); got != "sudo ryoku-host repo sync" {
		t.Errorf("refreshDBArgs = %q, want host repository sync", got)
	}
	if got := strings.Join(refreshDBArgs(true), " "); got != "sudo ryoku-host repo sync --force" {
		t.Errorf("refreshDBArgs(force) = %q, want forced host repository sync", got)
	}

	var glob string
	for i, a := range args {
		if a == "--overwrite" && i+1 < len(args) {
			glob = args[i+1]
		}
	}
	if glob == "" {
		t.Fatalf("no --overwrite glob in %v", args)
	}
	for _, p := range []string{
		"/usr/bin/ryoku-dns",
		"/usr/bin/ryoku-wifi-powersave",
		"/usr/bin/ryoku-hub",
		"/usr/share/polkit-1/rules.d/50-ryoku-dns.rules",
		"/usr/share/polkit-1/rules.d/49-ryoku-wifi-powersave.rules",
		"/usr/share/plymouth/themes/ryoku/bullet.png",
		"/usr/share/plymouth/themes/ryoku/logo.png",
		"/usr/lib/systemd/system/ryoku-network-kill-guard.service",
		"/usr/lib/initcpio/install/ryoku-gpu-trim",
		"/usr/share/ryoku/boot/default.conf",
		"/usr/share/ryoku/lockscreen/ryoku-greeter",
		"/etc/systemd/logind.conf.d/10-ryoku-lid.conf",
		"/etc/boot/hooks/post.d/45-ryoku-windows",
		"/etc/modules-load.d/99-ryoku-uinput.conf",
		"/usr/lib/udev/rules.d/90-ryoku-backlight.rules",
		"/usr/local/share/applications/mimeapps.list",
		"/usr/lib/environment.d/98-ryoku-dbus.conf",
		"/usr/share/ryoku/xdg/dbus-1/services/org.freedesktop.secrets.service",
		// #1151: what a 1.1.0 checkout box carried unowned into the 2.0 upgrade
		"/usr/bin/ryoku-pkg-blackarch",
		"/usr/share/polkit-1/actions/dev.ryoku.profiles.policy",
		"/usr/lib/systemd/user/ryoku-profile-scope.service",
		"/usr/lib/systemd/user/default.target.wants/ryoku-profile-session.service",
		"/usr/lib/systemd/user/paths.target.wants/ryoku-profile-scope.path",
		"/usr/lib/ryoku/dictation/libggml.so.0",
		"/usr/lib/systemd/user/ryoku-dictate.service",
		"/usr/share/doc/ryoku-dictation/README.md",
		"/usr/share/licenses/ryoku-dictation/NOTICE.md",
		"/usr/lib/initcpio/hooks/ryoku-console-keys",
		"/usr/share/ryoku/services.tsv",
	} {
		covered := false
		for _, g := range strings.Split(glob, ",") {
			if ok, _ := filepath.Match(g, p); ok {
				covered = true
				break
			}
		}
		if !covered {
			t.Errorf("--overwrite %q does not cover deploy.sh-seeded path %q", glob, p)
		}
	}

	// The opt-in lane is the only place a sysupgrade may appear.
	if got := strings.Join(systemUpgradeArgs(), " "); !strings.Contains(got, "pacman -Syu") {
		t.Errorf("systemUpgradeArgs = %q, want the full -Syu it exists for", got)
	} else if !strings.Contains(got, "RYOKU_MANAGED_UPDATE=1") {
		t.Errorf("systemUpgradeArgs = %q, want first-rollout scheduling owned by stage2", got)
	}
}

func TestVoidUpdateTransactionsCarryManagedMarker(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "xbps")
	set := []string{"ryoku-desktop", "ryogami"}
	if got := strings.Join(ryokuInstallArgs(set), " "); got != "sudo env RYOKU_MANAGED_UPDATE=1 xbps-install -Syu ryoku-desktop ryogami" {
		t.Fatalf("Ryoku transaction = %q", got)
	}
	if got := strings.Join(systemUpgradeArgs(), " "); got != "sudo env RYOKU_MANAGED_UPDATE=1 xbps-install -Syu" {
		t.Fatalf("system transaction = %q", got)
	}
	if got := strings.Join(ryokuMoveArgs(set), " "); got != "env RYOKU_MANAGED_UPDATE=1 xbps-install -Sfy ryoku-desktop ryogami" {
		t.Fatalf("channel move = %q", got)
	}
}

func TestSnapshotSkipMessageDistinguishesNonBtrfsRoot(t *testing.T) {
	nonBtrfs := snapshotSkipMessage(false, true, false)
	if !strings.Contains(nonBtrfs, "root filesystem is not btrfs") ||
		!strings.Contains(nonBtrfs, "unavailable") ||
		strings.Contains(nonBtrfs, "doctor") {
		t.Fatalf("non-btrfs note = %q", nonBtrfs)
	}
	missingConfig := snapshotSkipMessage(true, true, false)
	if !strings.Contains(missingConfig, "root config missing") ||
		!strings.Contains(missingConfig, "ryoku doctor") {
		t.Fatalf("btrfs missing-config note = %q", missingConfig)
	}
	if got := snapshotSkipMessage(true, false, false); !strings.Contains(got, "snapper not installed") {
		t.Fatalf("missing-snapper note = %q", got)
	}
	if got := snapshotSkipMessage(true, true, true); got != "" {
		t.Fatalf("ready snapshot stack returned note %q", got)
	}
}

func TestPrimeSudoSkipsValidationWhenNonInteractiveSudoWorks(t *testing.T) {
	t.Setenv("RYOKU_UPDATE_UI", "")
	oldRun, oldTTY := primeSudoRun, primeSudoTTY
	defer func() {
		primeSudoRun, primeSudoTTY = oldRun, oldTTY
	}()
	primeSudoTTY = func() bool { return true }
	var calls [][]string
	primeSudoRun = func(name string, args ...string) error {
		calls = append(calls, append([]string{name}, args...))
		return nil
	}

	primeSudo()

	want := [][]string{{"sudo", "-n", "true"}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("sudo calls = %v, want %v", calls, want)
	}
}

func TestPrimeSudoPromptsAfterNonInteractiveSudoFails(t *testing.T) {
	t.Setenv("RYOKU_UPDATE_UI", "")
	oldRun, oldTTY := primeSudoRun, primeSudoTTY
	defer func() {
		primeSudoRun, primeSudoTTY = oldRun, oldTTY
	}()
	primeSudoTTY = func() bool { return true }
	var calls [][]string
	primeSudoRun = func(name string, args ...string) error {
		calls = append(calls, append([]string{name}, args...))
		if len(args) > 0 && args[0] == "-n" {
			return errors.New("password required")
		}
		return nil
	}

	primeSudo()

	want := [][]string{{"sudo", "-n", "true"}, {"sudo", "-v"}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("sudo calls = %v, want %v", calls, want)
	}
}

func TestFedoraUpdateTransactionsUseExactDNFTargets(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "dnf")
	bin := t.TempDir()
	writeExec(t, filepath.Join(bin, "dnf5"), "#!/bin/sh\nexit 0\n")
	t.Setenv("PATH", bin)

	set := []string{"ryoku-desktop-0:1.2.3-1.fc44", "ryogami-0:1.2.3-1.fc44"}
	if got := strings.Join(ryokuInstallArgs(set), " "); got != "sudo env RYOKU_MANAGED_UPDATE=1 dnf5 distro-sync -y ryoku-desktop-0:1.2.3-1.fc44 ryogami-0:1.2.3-1.fc44" {
		t.Fatalf("Ryoku transaction = %q", got)
	}
	if got := strings.Join(systemUpgradeArgs(), " "); got != "sudo env RYOKU_MANAGED_UPDATE=1 dnf5 upgrade -y --refresh" {
		t.Fatalf("system transaction = %q", got)
	}
	if got := strings.Join(ryokuMoveArgs(set), " "); got != "env RYOKU_MANAGED_UPDATE=1 dnf5 distro-sync -y ryoku-desktop-0:1.2.3-1.fc44 ryogami-0:1.2.3-1.fc44" {
		t.Fatalf("channel move = %q", got)
	}
}

func TestDNFPendingUpdatesAcceptsExit100(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "dnf")
	bin := t.TempDir()
	writeExec(t, filepath.Join(bin, "dnf5"), "#!/bin/sh\n[ \"$*\" = 'check-upgrade -y' ] || exit 2\nprintf 'Last metadata expiration check: 0:00:02 ago\\nryoku-desktop.x86_64 0:1.2.4-1.fc44 ryoku\\nkernel.x86_64 0:6.17.0-1.fc44 updates\\n'\nexit 100\n")
	t.Setenv("PATH", bin)

	out, code, err := runDNFCheckUpdate(context.Background())
	if err != nil || code != 100 || !strings.Contains(out, "kernel.x86_64") {
		t.Fatalf("check-update = code %d, err %v, output %q", code, err, out)
	}

	oldCheck, oldVersions := runDNFCheckUpdate, dnfInstalledVersions
	dnfInstalledVersions = func() map[string]string {
		return map[string]string{
			"ryoku-desktop": "0:1.2.3-1.fc44",
			"kernel":        "0:6.16.0-1.fc44",
		}
	}
	t.Cleanup(func() {
		runDNFCheckUpdate, dnfInstalledVersions = oldCheck, oldVersions
	})
	got := dnfPendingUpdates(map[string]bool{"ryoku-desktop": true})
	want := []updateItem{{Name: "kernel", Old: "0:6.16.0-1.fc44", New: "0:6.17.0-1.fc44"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pending = %#v, want %#v", got, want)
	}

	runDNFCheckUpdate = func(context.Context) (string, int, error) {
		return "", 1, errors.New("metadata unavailable")
	}
	if got := dnfPendingUpdates(nil); got != nil {
		t.Fatalf("failed check-update returned %#v, want nil", got)
	}
}

func TestLogin1GraphicalUserProperties(t *testing.T) {
	properties := func(sessionType, sessionClass, desktop string) map[string]dbus.Variant {
		return map[string]dbus.Variant{
			"Type":    dbus.MakeVariant(sessionType),
			"Class":   dbus.MakeVariant(sessionClass),
			"Desktop": dbus.MakeVariant(desktop),
		}
	}
	for _, tc := range []struct {
		name       string
		properties map[string]dbus.Variant
		want       bool
	}{
		{"wayland Hyprland user", properties("wayland", "user", "Hyprland"), true},
		{"wayland Umbriel user", properties("wayland", "user", "umbriel"), true},
		{"x11 niri early user", properties("x11", "user-early", "niri"), false},
		{"tty user", properties("tty", "user", "Hyprland"), false},
		{"wayland greeter", properties("wayland", "greeter", "Hyprland"), false},
		{"wayland lock screen", properties("wayland", "lock-screen", "Hyprland"), false},
		{"other desktop", properties("wayland", "user", "GNOME"), false},
		{"unnamed desktop", properties("wayland", "user", ""), false},
		{"missing class", map[string]dbus.Variant{
			"Type": dbus.MakeVariant("wayland"), "Desktop": dbus.MakeVariant("Hyprland"),
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := login1GraphicalUserProperties(tc.properties); got != tc.want {
				t.Fatalf("login1GraphicalUserProperties() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRestartsShell(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		named, active, local, running bool
		want                          bool
	}{
		{"active Ryoku session", true, true, true, true, true},
		{"active Ryoku session, shell crashed", true, true, true, false, true},
		{"GDM session with no desktop name", false, false, true, true, true},
		{"another desktop, no Ryoku shell", false, false, true, false, false},
		{"inactive Ryoku session is secured", true, false, true, true, false},
		{"over SSH", false, false, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := restartsShell(tc.named, tc.active, tc.local, tc.running); got != tc.want {
				t.Fatalf("restartsShell() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLogin1LocalGraphicalUserProperties(t *testing.T) {
	properties := func(sessionType, sessionClass string, remote bool) map[string]dbus.Variant {
		return map[string]dbus.Variant{
			"Type":   dbus.MakeVariant(sessionType),
			"Class":  dbus.MakeVariant(sessionClass),
			"Remote": dbus.MakeVariant(remote),
		}
	}
	for _, tc := range []struct {
		name       string
		properties map[string]dbus.Variant
		want       bool
	}{
		{"local wayland user", properties("wayland", "user", false), true},
		{"local x11 early user", properties("x11", "user-early", false), true},
		{"remote wayland user", properties("wayland", "user", true), false},
		{"local tty user", properties("tty", "user", false), false},
		{"local wayland greeter", properties("wayland", "greeter", false), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := login1LocalGraphicalUserProperties(tc.properties); got != tc.want {
				t.Fatalf("login1LocalGraphicalUserProperties() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNeedsUpdateSleepGuard(t *testing.T) {
	for _, tc := range []struct {
		name             string
		manager          host.PackageManager
		init             host.InitSystem
		graphicalPresent bool
		localPresent     bool
		want             bool
	}{
		{"runit SSH only", host.XBPS, host.Runit, false, false, false},
		{"runit unnamed local desktop", host.XBPS, host.Runit, false, true, true},
		{"runit known desktop", host.XBPS, host.Runit, true, true, true},
		{"Fedora SSH only", host.DNF, host.Systemd, false, false, false},
		{"Fedora local desktop", host.DNF, host.Systemd, false, true, true},
		{"Arch SSH only", host.Pacman, host.Systemd, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsUpdateSleepGuard(
				tc.manager, tc.init, tc.graphicalPresent, tc.localPresent,
			); got != tc.want {
				t.Fatalf("needsUpdateSleepGuard() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRunitUpdateSleepGuardSkippedWithoutGraphicalSession(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "runit")
	t.Setenv("PATH", t.TempDir())

	guard, err := acquireUpdateSleepGuard(false)
	if err != nil {
		t.Fatalf("SSH-only guard acquisition failed: %v", err)
	}
	if guard == nil || guard.conn != nil || guard.transient {
		t.Fatalf("SSH-only guard = %#v, want inert guard", guard)
	}
	if err := guard.Release(); err != nil {
		t.Fatalf("release inert guard: %v", err)
	}
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	if _, err := acquireUpdateSleepGuard(false); err == nil ||
		!strings.Contains(err.Error(), "systemctl is required") {
		t.Fatalf("systemd SSH guard error = %v, want missing systemctl", err)
	}
}

func TestDNFUpdateSleepGuardSkippedWithoutGraphicalSession(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "dnf")
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	t.Setenv("PATH", t.TempDir())

	guard, err := acquireUpdateSleepGuard(false)
	if err != nil {
		t.Fatalf("SSH-only Fedora guard acquisition failed: %v", err)
	}
	if guard == nil || guard.conn != nil || guard.transient {
		t.Fatalf("SSH-only Fedora guard = %#v, want inert guard", guard)
	}
	if err := guard.Release(); err != nil {
		t.Fatalf("release inert Fedora guard: %v", err)
	}
}

func TestHasUpdateSleepGuardRequiresOwnedBlock(t *testing.T) {
	const uid = 1000
	for _, tc := range []struct {
		name       string
		inhibitors []login1Inhibitor
		want       bool
	}{
		{"owned sleep block", []login1Inhibitor{{
			What: "sleep:shutdown", Who: "ryoku-session-cutover", Mode: "block", UID: uid,
		}}, true},
		{"wrong user", []login1Inhibitor{{
			What: "sleep", Who: "ryoku-session-cutover", Mode: "block", UID: 1001,
		}}, false},
		{"delay is not a block", []login1Inhibitor{{
			What: "sleep", Who: "ryoku-session-cutover", Mode: "delay", UID: uid,
		}}, false},
		{"lid-only block", []login1Inhibitor{{
			What: "handle-lid-switch", Who: "ryoku-session-cutover", Mode: "block", UID: uid,
		}}, false},
		{"foreign owner", []login1Inhibitor{{
			What: "sleep", Who: "other", Mode: "block", UID: uid,
		}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasUpdateSleepGuard(tc.inhibitors, uid); got != tc.want {
				t.Fatalf("hasUpdateSleepGuard() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPackagePowerCutoverRetriesIncompleteAdoption(t *testing.T) {
	for _, tc := range []struct {
		name            string
		markerPresent   bool
		rootGuardActive bool
		want            bool
	}{
		{"first rollout", false, false, true},
		{"completed hook", true, false, false},
		{"stale marker with emergency guard", true, true, true},
		{"failed unmarked adoption", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsPackagePowerCutover(tc.markerPresent, tc.rootGuardActive); got != tc.want {
				t.Fatalf("needsPackagePowerCutover(%v, %v) = %v, want %v",
					tc.markerPresent, tc.rootGuardActive, got, tc.want)
			}
		})
	}
}

func TestPackagePowerCutoverRecoveryUsesInstalledHelper(t *testing.T) {
	bin := t.TempDir()
	systemctl := filepath.Join(bin, "systemctl")
	if err := os.WriteFile(systemctl, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(bin, "ryoku-power-cutover")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("RYOKU_HOST_INIT", "systemd")

	oldMarker := packagePowerCutoverMarker
	oldHelper := packagePowerCutoverHelper
	oldSudo := sudoPackagePowerCutover
	t.Cleanup(func() {
		packagePowerCutoverMarker = oldMarker
		packagePowerCutoverHelper = oldHelper
		sudoPackagePowerCutover = oldSudo
	})
	packagePowerCutoverMarker = filepath.Join(bin, "missing-marker")
	packagePowerCutoverHelper = helper

	var got []string
	sudoPackagePowerCutover = func(args ...string) error {
		got = append([]string(nil), args...)
		return nil
	}
	if err := ensurePackagePowerCutover(); err != nil {
		t.Fatalf("ensure package power cutover: %v", err)
	}
	want := []string{"env", "RYOKU_CUTOVER_STAGED=1", helper, "package"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("package power cutover recovery argv = %q, want %q", got, want)
	}
}

func TestConfigReloadResultAcceptsProviderWithoutReload(t *testing.T) {
	if err := configReloadResult(wm.ErrUnsupported); err != nil {
		t.Fatalf("unsupported reload should defer to provider file watching: %v", err)
	}
	providerErr := errors.New("provider unavailable")
	if err := configReloadResult(providerErr); !errors.Is(err, providerErr) {
		t.Fatalf("live provider error was suppressed: %v", err)
	}
}

// A drifted /var/lib/ryoku mode (0700) hides the cutover marker from the
// update's unprivileged stat. That must fall back to asking root, never
// abort the update with "inspect package power cutover state: permission
// denied".
func TestCutoverMarkerFallsBackToRootWhenUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions; EACCES is not reproducible")
	}
	closed := t.TempDir()
	if err := os.Chmod(closed, 0o000); err != nil {
		t.Fatalf("chmod 000: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	marker := filepath.Join(closed, "power-cutover-hook-active")

	oldMarker, oldProbe := packagePowerCutoverMarker, cutoverMarkerExistsAsRoot
	t.Cleanup(func() { packagePowerCutoverMarker, cutoverMarkerExistsAsRoot = oldMarker, oldProbe })
	packagePowerCutoverMarker = marker

	probed := 0
	cutoverMarkerExistsAsRoot = func(path string) bool {
		probed++
		if path != marker {
			t.Errorf("root probe asked for %q, want %q", path, marker)
		}
		return true
	}
	if !packageCutoverMarkerPresent() {
		t.Fatal("EACCES on the marker's parent must defer to the root probe")
	}
	if probed != 1 {
		t.Fatalf("root probe ran %d times, want 1", probed)
	}

	// A box that cannot ask root (no cached credential: the stub returns
	// false) reads as absent, erring toward re-adoption, not a hard failure.
	cutoverMarkerExistsAsRoot = func(string) bool { return false }
	if packageCutoverMarkerPresent() {
		t.Fatal("a failed root probe must read as absent")
	}

	// ENOENT must not wake the root probe at all.
	missing := t.TempDir()
	packagePowerCutoverMarker = filepath.Join(missing, "power-cutover-hook-active")
	probed = 0
	cutoverMarkerExistsAsRoot = func(string) bool {
		probed++
		return true
	}
	if packageCutoverMarkerPresent() {
		t.Fatal("a genuinely absent marker is absent")
	}
	if probed != 0 {
		t.Fatalf("ENOENT woke the root probe %d times, want 0", probed)
	}
}

func TestDbRejection(t *testing.T) {
	cases := map[string]bool{
		"error: failed to commit transaction (conflicting files)": false,
		"could not satisfy dependencies":                          false,
		"target not found: ryoku-desktop":                         false,
		"ryoku.db: invalid or corrupted package":                  true,
		"signature from repository is unknown":                    true,
		"could not read db file":                                  true,
	}
	for msg, want := range cases {
		if got := dbRejection(errors.New(msg)); got != want {
			t.Fatalf("dbRejection(%q) = %v, want %v", msg, got, want)
		}
	}
	if dbRejection(nil) {
		t.Fatal("a nil error is not a database rejection")
	}
}

func TestDropSplitMetasNotServed(t *testing.T) {
	installed := map[string]bool{"ryoku-desktop-hyprland": true, "ryoku-desktop-niri": false}
	var removed []string
	oldI, oldR := splitMetaInstalled, splitMetaRemove
	splitMetaInstalled = func(n string) bool { return installed[n] }
	splitMetaRemove = func(n string) error { removed = append(removed, n); return nil }
	t.Cleanup(func() { splitMetaInstalled, splitMetaRemove = oldI, oldR })

	// A release that predates the split serves neither meta: the installed one
	// goes, the absent one is untouched.
	if got := dropSplitMetasNotServed(map[string]bool{"ryoku-desktop": true}); len(got) != 1 || got[0] != "ryoku-desktop-hyprland" {
		t.Fatalf("across the split the installed meta must be dropped, got %v", got)
	}
	// A release that serves the metas keeps them.
	removed = nil
	if got := dropSplitMetasNotServed(map[string]bool{"ryoku-desktop-hyprland": true}); len(got) != 0 || len(removed) != 0 {
		t.Fatalf("a served meta must stay, got %v removed %v", got, removed)
	}
}

func TestPrepareRetiredWayfireVariantForOrdinaryUpdate(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
	t.Setenv(wm.RetiredCompositors()[0].SessionHandle, "")
	t.Setenv(wm.RetiredCompositors()[1].SessionHandle, "")
	legacy := wm.RetiredCompositors()[1]
	oldInstalled, oldRemove := splitMetaInstalled, splitMetaRemove
	oldServed, oldPrefetch := retiredVariantServed, retiredVariantPrefetch
	oldDetect, oldPkg := detectCompositorForMove, pkgInstalledForMove
	t.Cleanup(func() {
		splitMetaInstalled, splitMetaRemove = oldInstalled, oldRemove
		retiredVariantServed, retiredVariantPrefetch = oldServed, oldPrefetch
		detectCompositorForMove, pkgInstalledForMove = oldDetect, oldPkg
	})
	installed := map[string]bool{legacy.VariantPackage: true}
	splitMetaInstalled = func(name string) bool { return installed[name] }
	pkgInstalledForMove = func(name string) bool { return installed[name] }
	detectCompositorForMove = func() string { return legacy.ConfigDir }
	var calls []string
	retiredVariantPrefetch = func(pkg string) error {
		calls = append(calls, "download "+pkg)
		return nil
	}
	splitMetaRemove = func(pkg string) error {
		calls = append(calls, "remove "+pkg)
		installed[pkg] = false
		return nil
	}
	target := "ryoku-desktop-" + wm.ProviderHyprland
	retiredVariantServed = func() map[string]bool { return map[string]bool{target: true} }
	set, err := prepareRetiredVariantUpdate([]string{"ryoku/ryoku-desktop"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ryoku/" + target, "ryoku/ryoku-desktop"}
	if !reflect.DeepEqual(set, want) {
		t.Fatalf("upgrade targets = %v, want %v", set, want)
	}
	wantCalls := []string{"download ryoku/" + target, "remove " + legacy.VariantPackage}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("migration calls = %v, want %v", calls, wantCalls)
	}
	installed[legacy.VariantPackage] = true
	installed[target] = true
	calls = nil
	if _, err := prepareRetiredVariantUpdate(nil); err != nil || !reflect.DeepEqual(calls, []string{"remove " + legacy.VariantPackage}) {
		t.Fatalf("installed replacement should not download again: calls=%v err=%v", calls, err)
	}
	installed[target] = false
	installed[legacy.VariantPackage] = true
	calls = nil
	retiredVariantPrefetch = func(pkg string) error {
		calls = append(calls, "download "+pkg)
		return errors.New("download failed")
	}
	if _, err := prepareRetiredVariantUpdate(nil); err == nil || !reflect.DeepEqual(calls, []string{"download ryoku/" + target}) || !installed[legacy.VariantPackage] {
		t.Fatalf("download failure must preserve old variant: calls=%v installed=%v err=%v", calls, installed, err)
	}
	retiredVariantPrefetch = func(string) error { return nil }
	splitMetaRemove = func(string) error { return errors.New("remove failed") }
	if _, err := prepareRetiredVariantUpdate(nil); err == nil || !installed[legacy.VariantPackage] {
		t.Fatalf("remove failure must preserve old variant: installed=%v err=%v", installed, err)
	}
	installed[legacy.VariantPackage] = false
	if set, err := prepareRetiredVariantUpdate(nil); err != nil || len(set) != 0 {
		t.Fatalf("no retired variant must do nothing: set=%v err=%v", set, err)
	}
	installed[legacy.VariantPackage] = true
	retiredVariantServed = func() map[string]bool {
		return map[string]bool{target: true, legacy.VariantPackage: true}
	}
	if set, err := prepareRetiredVariantUpdate(nil); err != nil || len(set) != 0 {
		t.Fatalf("still-served variant must stay installed: set=%v err=%v", set, err)
	}
	installed[legacy.VariantPackage] = true
	calls = nil
	retiredVariantServed = func() map[string]bool { return nil }
	if _, err := prepareRetiredVariantUpdate(nil); err == nil || len(calls) != 0 || !installed[legacy.VariantPackage] {
		t.Fatalf("missing replacement must preserve old variant: calls=%v installed=%v err=%v", calls, installed, err)
	}
	installed[legacy.VariantPackage] = true
	calls = nil
	t.Setenv(legacy.SessionHandle, "/tmp/retired-compositor-test")
	if _, err := prepareRetiredVariantUpdate(nil); err == nil || len(calls) != 0 || !installed[legacy.VariantPackage] {
		t.Fatalf("live retired session must keep its variant: calls=%v installed=%v err=%v", calls, installed, err)
	}
}

// The doctor an update runs is the CLI that update just moved: the home build
// deploy.sh laid down on a checkout, never a home build on a packaged box.
func TestDoctorBinFollowsWhatTheUpdateMoved(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	built := filepath.Join(home, ".local", "bin", "ryoku")
	if err := os.MkdirAll(filepath.Dir(built), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(built, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := doctorBin(true); got != built {
		t.Errorf("checkout: doctorBin = %q, want the deployed %q", got, built)
	}
	if got := doctorBin(false); got == built {
		t.Errorf("packaged: doctorBin ran the stale home build %q", got)
	}
}

// #1151: a checkout box told to run a plain `sudo pacman -Syu` while an unowned
// copy of a pending Ryoku package's file sits in /usr gets an aborted upgrade;
// it is sent to the --system lane, which passes the overwrite glob.
func TestSystemLaneCommandAvoidsPlainSyuOverUnownedSeeds(t *testing.T) {
	t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
	seeded := true
	old := unownedRyokuSeeds
	unownedRyokuSeeds = func() bool { return seeded }
	t.Cleanup(func() { unownedRyokuSeeds = old })

	ryoku := []updateItem{{Name: "linux"}, {Name: "ryoku-desktop"}}
	if got := systemLaneCommand(ryoku); got != "ryoku update --system" {
		t.Errorf("with an unowned seeded copy, command = %q, want the --system lane", got)
	}
	if got := systemLaneCommand([]updateItem{{Name: "linux"}}); got != "sudo pacman -Syu" {
		t.Errorf("no Ryoku package pending, command = %q, want plain -Syu", got)
	}
	seeded = false
	if got := systemLaneCommand(ryoku); got != "sudo pacman -Syu" {
		t.Errorf("nothing seeded, command = %q, want plain -Syu", got)
	}
}
