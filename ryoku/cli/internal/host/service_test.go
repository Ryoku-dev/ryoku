package host

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDetectionAndOverrides(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{paths: map[string]bool{"pacman": true, "xbps-install": true}}
	app, _, _ := testApp(runner, map[string]string{})
	app.cfg.SystemdRuntimeDir = filepath.Join(dir, "missing")
	if got, _ := app.Init(); got != Runit {
		t.Fatalf("Init = %q", got)
	}
	if err := os.Mkdir(app.cfg.SystemdRuntimeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, _ := app.Init(); got != Systemd {
		t.Fatalf("Init = %q", got)
	}
	if got, _ := app.PackageManager(); got != Pacman {
		t.Fatalf("PackageManager = %q", got)
	}

	override, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit", "RYOKU_HOST_PKGMGR": "xbps"})
	if got, _ := override.Init(); got != Runit {
		t.Fatalf("override Init = %q", got)
	}
	if got, _ := override.PackageManager(); got != XBPS {
		t.Fatalf("override PackageManager = %q", got)
	}
}

func TestSystemdServiceArgv(t *testing.T) {
	verbs := []string{"start", "stop", "restart", "try-restart", "reload", "is-active", "is-enabled", "is-failed", "enable", "disable", "kill", "reset-failed"}
	for _, verb := range verbs {
		t.Run(verb, func(t *testing.T) {
			runner := &fakeRunner{}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "systemd"})
			args := []string{"--user", verb}
			if verb == "enable" {
				args = append(args, "--now")
			}
			args = append(args, "pipewire", "libvirtd.socket")
			if code := app.Service(args); code != ExitOK {
				t.Fatalf("exit = %d", code)
			}
			want := "systemctl --user " + verb
			if verb == "enable" {
				want += " --now"
			}
			if verb == "is-active" || verb == "is-enabled" || verb == "is-failed" {
				want += " --quiet"
			}
			want += " pipewire.service libvirtd.socket"
			if got := argv(runner.commands[0]); got != want {
				t.Fatalf("argv = %q, want %q", got, want)
			}
		})
	}
	runner := &fakeRunner{}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "systemd"})
	if code := app.Service([]string{"--system", "daemon-reload"}); code != ExitOK {
		t.Fatal(code)
	}
	if got := argv(runner.commands[0]); got != "systemctl daemon-reload" {
		t.Fatalf("argv = %q", got)
	}
}

func TestSystemdIsFailedExitCodes(t *testing.T) {
	runner := &fakeRunner{results: []Result{{Code: 1}, {Code: 4}}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "systemd"})
	if code := app.Service([]string{"--user", "is-failed", "idle"}); code != ExitFalse {
		t.Fatalf("inactive unit exit = %d, want false", code)
	}
	if code := app.Service([]string{"--user", "is-failed", "missing"}); code != ExitAbsent {
		t.Fatalf("unloaded unit exit = %d, want absent", code)
	}
}

func TestRunitUserServiceStateAndReload(t *testing.T) {
	dir := t.TempDir()
	service := filepath.Join(dir, "service", "bluetoothd")
	if err := os.MkdirAll(filepath.Join(service, "supervise"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service, "supervise", "stat"), []byte("run\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{answer: func(command Command) Result {
		if len(command.Args) > 0 && command.Args[0] == "status" {
			return Result{Output: "run: bluetoothd: (pid 12) 10s\n"}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.UserServiceDir = filepath.Join(dir, "service")
	if code := app.Service([]string{"--user", "is-active", "bluetooth"}); code != ExitOK {
		t.Fatal(code)
	}
	if code := app.Service([]string{"--user", "disable", "--now", "bluetooth"}); code != ExitOK {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(service, "down")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(service, runitUserDisabledMarker)); err != nil {
		t.Fatal(err)
	}
	if code := app.Service([]string{"--user", "is-enabled", "bluetooth"}); code != ExitFalse {
		t.Fatalf("disabled exit = %d", code)
	}
	if code := app.Service([]string{"--user", "enable", "bluetooth"}); code != ExitOK {
		t.Fatal(code)
	}
	for _, name := range []string{"down", runitUserDisabledMarker} {
		if _, err := os.Stat(filepath.Join(service, name)); !os.IsNotExist(err) {
			t.Fatalf("%s remained after enable: %v", name, err)
		}
	}
	if code := app.Service([]string{"--user", "is-enabled", "bluetooth"}); code != ExitOK {
		t.Fatalf("enabled exit = %d", code)
	}
	if err := os.WriteFile(filepath.Join(service, "down"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Service([]string{"--user", "is-enabled", "bluetooth"}); code != ExitOK {
		t.Fatalf("committed down marker reported disabled: %d", code)
	}
	if code := app.Service([]string{"--user", "reload", "bluetooth"}); code != ExitOK {
		t.Fatal(code)
	}
	if got := argv(runner.commands[len(runner.commands)-1]); got != "sv hup "+service {
		t.Fatalf("reload argv = %q", got)
	}
	if code := app.Service([]string{"--user", "start", "missing"}); code != ExitAbsent {
		t.Fatalf("missing exit = %d", code)
	}
}

func TestRunitSystemEnableAndInactive(t *testing.T) {
	dir := t.TempDir()
	definition := filepath.Join(dir, "sv", "docker")
	if err := os.MkdirAll(filepath.Join(definition, "supervise"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(definition, "supervise", "stat"), []byte("down\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{answer: func(command Command) Result {
		if len(command.Args) > 0 && command.Args[0] == "status" {
			return Result{Output: "down: docker: 1s\n"}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.SystemServiceDir = filepath.Join(dir, "sv")
	app.cfg.SystemBootDir = filepath.Join(dir, "boot")
	app.cfg.SystemLiveDir = filepath.Join(dir, "live")
	if code := app.Service([]string{"--system", "enable", "--now", "docker"}); code != ExitOK {
		t.Fatal(code)
	}
	if _, err := os.Lstat(filepath.Join(app.cfg.SystemBootDir, "docker")); err != nil {
		t.Fatal(err)
	}
	if code := app.Service([]string{"--system", "is-active", "docker"}); code != ExitFalse {
		t.Fatalf("inactive exit = %d", code)
	}
	if code := app.Service([]string{"--system", "start", "missing"}); code != ExitAbsent {
		t.Fatalf("missing exit = %d", code)
	}
}

// runsvdir picks a new service up seconds after its link appears, and sv fails until then,
// also when an earlier run left its supervise folder behind.
func TestRunitSystemEnableNowWaitsForRunsv(t *testing.T) {
	dir := t.TempDir()
	supervise := filepath.Join(dir, "sv", "tailscaled", "supervise")
	if err := os.MkdirAll(supervise, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(supervise, "stat"), []byte("down\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	asked := 0
	runner := &fakeRunner{answer: func(command Command) Result {
		if command.Args[0] == "status" {
			asked++
		}
		if asked < 3 {
			return Result{Code: 1}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.SystemServiceDir = filepath.Join(dir, "sv")
	app.cfg.SystemBootDir = filepath.Join(dir, "boot")
	app.cfg.SystemLiveDir = filepath.Join(dir, "live")
	if code := app.Service([]string{"--system", "enable", "--now", "tailscaled"}); code != ExitOK {
		t.Fatalf("enable --now exit = %d", code)
	}
}

func TestRunitFailedServicesFromSuperviseState(t *testing.T) {
	root := t.TempDir()
	system := filepath.Join(root, "system")
	user := filepath.Join(root, "user")
	now := time.Unix(1_800_000_000, 0)

	writeSuperviseState(t, filepath.Join(system, "healthy"), "run", 'u', now.Add(-time.Minute), 10)
	writeSuperviseState(t, filepath.Join(system, "recent-healthy"), "run", 'u', now.Add(-time.Second), 11)
	writeSuperviseState(t, filepath.Join(system, "wants-up-down"), "down", 'u', now.Add(-time.Minute), 0)
	writeSuperviseState(t, filepath.Join(system, "parked"), "down", 'd', now.Add(-time.Minute), 0)
	crashing := filepath.Join(user, "crashing")
	writeSuperviseState(t, crashing, "run", 'u', now.Add(-time.Second), 20)
	if err := os.WriteFile(filepath.Join(crashing, "down"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	neverStarted := filepath.Join(user, "never-started")
	if err := os.MkdirAll(neverStarted, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(neverStarted, "down"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	failures, err := runitFailedServicesIn(
		[]runitServiceSource{{scope: "--system", dir: system}, {scope: "--user", dir: user}},
		func() time.Time { return now },
		func(delay time.Duration) {
			if delay >= 3*time.Second {
				t.Fatalf("resample delay = %s", delay)
			}
			writeSuperviseState(t, crashing, "run", 'u', now.Add(time.Second), 21)
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []ServiceFailure{
		{Scope: "--system", Name: "wants-up-down"},
		{Scope: "--user", Name: "crashing"},
	}
	if len(failures) != len(want) {
		t.Fatalf("failures = %+v, want %+v", failures, want)
	}
	for i := range want {
		if failures[i] != want[i] {
			t.Fatalf("failures = %+v, want %+v", failures, want)
		}
	}
}

func TestRunitFailedServiceVerbKeepsScopesSeparate(t *testing.T) {
	root := t.TempDir()
	system := filepath.Join(root, "system")
	user := filepath.Join(root, "user")
	now := time.Now().Add(-time.Minute)
	writeSuperviseState(t, filepath.Join(system, "system-broken"), "down", 'u', now, 0)
	writeSuperviseState(t, filepath.Join(user, "user-broken"), "down", 'u', now, 0)

	app, stdout, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.SystemLiveDir = system
	app.cfg.UserServiceDir = user
	if code := app.Service([]string{"--system", "failed"}); code != ExitOK {
		t.Fatalf("system failed exit = %d", code)
	}
	if got := stdout.String(); got != "system-broken\n" {
		t.Fatalf("system failed output = %q", got)
	}
	stdout.Reset()
	if code := app.Service([]string{"--user", "failed"}); code != ExitOK {
		t.Fatalf("user failed exit = %d", code)
	}
	if got := stdout.String(); got != "user-broken\n" {
		t.Fatalf("user failed output = %q", got)
	}
	if code := app.Service([]string{"--system", "failed", "extra"}); code != ExitUsage {
		t.Fatalf("failed with arguments exit = %d", code)
	}

	systemd, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_INIT": "systemd"})
	if code := systemd.Service([]string{"--system", "failed"}); code != ExitNotProvided {
		t.Fatalf("systemd failed exit = %d", code)
	}
}

func writeSuperviseState(t *testing.T, service, state string, want byte, changed time.Time, pid uint32) {
	t.Helper()
	supervise := filepath.Join(service, "supervise")
	if err := os.MkdirAll(supervise, 0o755); err != nil {
		t.Fatal(err)
	}
	status := make([]byte, 20)
	binary.BigEndian.PutUint64(status[:8], uint64(changed.Unix())+runitTAI64Offset)
	binary.BigEndian.PutUint32(status[8:12], uint32(changed.Nanosecond()))
	binary.LittleEndian.PutUint32(status[12:16], pid)
	status[17] = want
	if state == "run" {
		status[19] = 1
	}
	if err := os.WriteFile(filepath.Join(supervise, "stat"), []byte(state+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(supervise, "status"), status, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A policy with nothing to do (the idle and lid services on a desktop PC) exits 0
// and its finish script parks it. sv waits for "run:" and reports a timeout,
// which stopped `ryoku update` on Void at "Reloading the desktop".
func TestRunitRestartOfAServiceThatParkedItself(t *testing.T) {
	dir := t.TempDir()
	service := filepath.Join(dir, "service", "ryoku-idle")
	if err := os.MkdirAll(filepath.Join(service, "supervise"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service, "supervise", "stat"), []byte("down\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status string
		want   int
	}{
		{"down: ryoku-idle: 7s\n", ExitOK},
		{"down: ryoku-idle: 1s, normally up, want up\n", ExitFailure},
		{"run: ryoku-idle: (pid 12) 0s\n", ExitFailure},
	} {
		for _, verb := range []string{"start", "restart"} {
			runner := &fakeRunner{answer: func(command Command) Result {
				if command.Args[0] == "status" {
					return Result{Output: tc.status}
				}
				return Result{Code: 1}
			}}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit"})
			app.cfg.UserServiceDir = filepath.Join(dir, "service")
			if code := app.Service([]string{"--user", verb, "ryoku-idle.service"}); code != tc.want {
				t.Errorf("%s with %q: exit = %d, want %d", verb, tc.status, code, tc.want)
			}
		}
	}
}
