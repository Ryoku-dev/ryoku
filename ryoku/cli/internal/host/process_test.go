package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServiceEnvironmentBackends(t *testing.T) {
	runner := &fakeRunner{}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "systemd"})
	if code := app.Service([]string{"env", "DISPLAY=:1", "WAYLAND_DISPLAY"}); code != ExitOK {
		t.Fatal(code)
	}
	if got := argv(runner.commands[0]); got != "dbus-update-activation-environment --systemd DISPLAY=:1 WAYLAND_DISPLAY" {
		t.Fatalf("argv = %q", got)
	}

	dir := t.TempDir()
	runner = &fakeRunner{}
	app, _, _ = testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit", "WAYLAND_DISPLAY": "wayland-2"})
	app.cfg.TurnstileEnvDir = dir
	if code := app.Service([]string{"env", "DISPLAY=:2", "WAYLAND_DISPLAY"}); code != ExitOK {
		t.Fatal(code)
	}
	for path, want := range map[string]string{"DISPLAY": ":2", "WAYLAND_DISPLAY": "wayland-2"} {
		body, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != want {
			t.Fatalf("%s = %q", path, body)
		}
	}
	if got := argv(runner.commands[0]); got != "dbus-update-activation-environment DISPLAY=:2 WAYLAND_DISPLAY" {
		t.Fatalf("argv = %q", got)
	}
}

func TestInhibitPreferenceAndAbsence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths map[string]bool
		want  string
		code  int
	}{
		{"systemd preferred", map[string]bool{"systemd-inhibit": true, "elogind-inhibit": true}, "systemd-inhibit --what=sleep cat", ExitOK},
		{"elogind fallback", map[string]bool{"elogind-inhibit": true}, "elogind-inhibit --what=sleep cat", ExitOK},
		{"neither", map[string]bool{}, "", ExitAbsent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{paths: tc.paths}
			app, _, _ := testApp(runner, nil)
			if code := app.Inhibit([]string{"--what=sleep", "cat"}); code != tc.code {
				t.Fatal(code)
			}
			if tc.want != "" && argv(runner.commands[0]) != tc.want {
				t.Fatalf("argv = %q", argv(runner.commands[0]))
			}
			if tc.code == ExitOK && !runner.commands[0].Replace {
				t.Fatal("inhibit must replace the host process, not fork the inhibitor as a child")
			}
		})
	}
}

func TestSystemdTransientAllFlags(t *testing.T) {
	runner := &fakeRunner{}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "systemd"})
	args := []string{"start", "job", "--slice", "background.slice", "--prop", "Type=exec", "--prop", "TimeoutStopSec=5s", "--env", "A=B", "--", "echo", "ok"}
	if code := app.Transient(args); code != ExitOK {
		t.Fatal(code)
	}
	want := "systemd-run --user --unit=job --slice=background.slice -p Type=exec -p TimeoutStopSec=5s -E A=B --collect --quiet -- echo ok"
	if got := argv(runner.commands[0]); got != want {
		t.Fatalf("argv = %q, want %q", got, want)
	}

	runner.commands = nil
	app.cfg.RuntimeDir = t.TempDir()
	if code := app.Transient([]string{"start", "foreground", "--scope", "--prop", "P=V", "--", "sleep", "1"}); code != ExitOK {
		t.Fatal(code)
	}
	if got := argv(runner.commands[0]); got != "systemd-run --user --unit=foreground --scope -p P=V --quiet -- sleep 1" {
		t.Fatalf("scope argv = %q", got)
	}
	runner.commands = nil
	if code := app.Transient([]string{"is-active", "foreground"}); code != ExitOK {
		t.Fatal(code)
	}
	if got := argv(runner.commands[0]); got != "systemctl --user is-active --quiet foreground.scope" {
		t.Fatalf("state argv = %q", got)
	}
}

func TestRunitTransientLifecycle(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{results: []Result{{PID: 42}, {PID: 43}}, alive: map[int]bool{42: true, 43: true}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.RuntimeDir = dir
	if code := app.Transient([]string{"start", "job", "--env", "A=B", "--", "worker", "x"}); code != ExitOK {
		t.Fatal(code)
	}
	if !runner.commands[0].Detached || runner.commands[0].AppendPath == "" {
		t.Fatal("job was not detached with a log")
	}
	if code := app.Transient([]string{"is-active", "job"}); code != ExitOK {
		t.Fatal(code)
	}
	if code := app.Transient([]string{"start", "job", "--env", "A=C", "--", "worker", "new"}); code != ExitOK {
		t.Fatal(code)
	}
	if len(runner.signals) != 1 || runner.signals[0].pid != 42 {
		t.Fatalf("replaced job was left running: %#v", runner.signals)
	}
	if code := app.Transient([]string{"stop", "job"}); code != ExitOK {
		t.Fatal(code)
	}
	if len(runner.signals) != 2 || runner.signals[1].pid != 43 {
		t.Fatalf("signals = %#v", runner.signals)
	}
}

func TestRunitSupervisedTransientLifecycle(t *testing.T) {
	dir := t.TempDir()
	serviceRoot := filepath.Join(dir, "service")
	service := filepath.Join(serviceRoot, "job")
	running := false
	runner := &fakeRunner{
		paths: map[string]bool{"sv": true},
		alive: map[int]bool{314: true},
	}
	runner.answer = func(command Command) Result {
		if command.Name != "sv" || len(command.Args) == 0 {
			return Result{Code: 1}
		}
		switch command.Args[0] {
		case "status":
			if running {
				return Result{Output: "run: job: (pid 314) 1s\n"}
			}
			return Result{Output: "down: job: 1s\n"}
		case "-w":
			if len(command.Args) != 4 {
				return Result{Code: 1}
			}
			switch command.Args[2] {
			case "up":
				if err := os.MkdirAll(filepath.Join(service, "supervise"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(service, "supervise", "pid"), []byte("314\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				running = true
			case "down":
				running = false
			default:
				return Result{Code: 1}
			}
			return Result{}
		default:
			return Result{Code: 1}
		}
	}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.RuntimeDir = filepath.Join(dir, "run")
	app.cfg.UserServiceDir = serviceRoot
	if code := app.Transient([]string{"start", "job", "--env", "QUOTE=a'b", "--", "worker", "x y"}); code != ExitOK {
		t.Fatalf("start exit = %d", code)
	}

	run, err := os.ReadFile(filepath.Join(service, "run"))
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"cd " + shellQuote(cwd),
		"exec chpst -P env -i --",
		"'QUOTE=a'\\''b' 'worker' 'x y' 2>&1",
	} {
		if !strings.Contains(string(run), want) {
			t.Fatalf("run script missing %q:\n%s", want, run)
		}
	}
	for _, path := range []string{
		filepath.Join(service, "finish"),
		filepath.Join(service, "log", "run"),
		app.pidPath("job"),
		app.runsvPath("job"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing transient artifact %s: %v", path, err)
		}
	}
	if code := app.Transient([]string{"is-active", "job"}); code != ExitOK {
		t.Fatalf("is-active exit = %d", code)
	}
	if code := app.Transient([]string{"stop", "job"}); code != ExitOK {
		t.Fatalf("stop exit = %d", code)
	}
	if _, err := os.Stat(service); !os.IsNotExist(err) {
		t.Fatalf("service directory remained after stop: %v", err)
	}
	if len(runner.signals) != 1 || runner.signals[0].pid != 314 {
		t.Fatalf("signals = %#v", runner.signals)
	}
}

// A job name is used again and again: the lock's sleep guard once per unlock.
func TestRunitTransientNameIsFreeAgain(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "service")
	service := filepath.Join(root, "job")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	running, stuck := false, false
	var exited []string
	runner := &fakeRunner{paths: map[string]bool{"sv": true}, alive: map[int]bool{314: true}}
	runner.answer = func(command Command) Result {
		target := command.Args[len(command.Args)-1]
		switch {
		case command.Args[0] == "status" && target == service:
			if running {
				return Result{Output: "run: job: (pid 314) 1s\n"}
			}
			return Result{Output: "down: job: 1s\n"}
		case command.Args[0] == "status": // a retired folder: is its runsv still there?
			if stuck {
				return Result{Output: "down: job: 1s\n"}
			}
			return Result{Code: 1}
		case command.Args[2] == "up":
			write(filepath.Join(service, "supervise", "pid"), "314\n")
			running = true
		case command.Args[2] == "down":
			running = false
		case command.Args[2] == "exit":
			if _, err := os.Stat(target); err != nil {
				t.Fatalf("folder was removed before its runsv left: %v", err)
			}
			exited = append(exited, target)
		}
		return Result{}
	}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.RuntimeDir = filepath.Join(dir, "run")
	app.cfg.UserServiceDir = root
	start := func() int { return app.Transient([]string{"start", "job", "--", "worker"}) }
	stop := func() {
		t.Helper()
		if code := app.Transient([]string{"stop", "job"}); code != ExitOK {
			t.Fatalf("stop exit = %d", code)
		}
	}
	entries := func() int {
		list, _ := os.ReadDir(root)
		return len(list)
	}

	// what a removal under a live runsv left behind
	write(filepath.Join(service, "supervise", "stat"), "down\n")
	if code := start(); code != ExitOK {
		t.Fatalf("start over a removal's remains = %d", code)
	}
	stop()
	if entries() != 0 {
		t.Fatalf("stop left %d entries", entries())
	}
	if len(exited) == 0 || !strings.HasPrefix(filepath.Base(exited[len(exited)-1]), ".job.gone.") {
		t.Fatalf("runsv was not asked to exit from a folder out of runsvdir's sight: %q", exited)
	}

	// a folder with no run script that holds somebody's own files is not remains
	write(filepath.Join(service, "conf"), "mine\n")
	if code := start(); code != ExitFailure {
		t.Fatalf("start over a folder with somebody's files = %d", code)
	}
	if _, err := os.Stat(filepath.Join(service, "conf")); err != nil {
		t.Fatalf("somebody's file was removed: %v", err)
	}
	if err := os.RemoveAll(service); err != nil {
		t.Fatal(err)
	}

	// a job from an earlier boot: whole folder, no marker, maybe still running
	write(filepath.Join(service, "run"), "#!/bin/sh\nold\n")
	write(filepath.Join(service, "log", "run"), app.transientLogRun("job"))
	running = true
	signals := len(runner.signals)
	if err := os.MkdirAll(filepath.Join(service, "supervise"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(service, "supervise", "pid"), "314\n")
	if code := start(); code != ExitOK {
		t.Fatalf("start over an earlier boot's job = %d", code)
	}
	if len(runner.signals) != signals+1 || runner.signals[signals].pid != 314 {
		t.Fatalf("the old job's group was not signalled: %#v", runner.signals[signals:])
	}

	// a runsv that will not leave keeps its folder, and the name is free anyway
	stuck = true
	stop()
	if _, err := os.Stat(service); !os.IsNotExist(err) {
		t.Fatalf("name still taken: %v", err)
	}
	if entries() != 1 {
		t.Fatalf("the folder of a live runsv was removed (%d entries)", entries())
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".job.gone.*", "[rf]*")); len(left) != 0 {
		t.Fatalf("a retired folder kept its run or finish script: %q", left)
	}
	stuck = false
	if code := start(); code != ExitOK {
		t.Fatalf("second start = %d", code)
	}
	stop()

	// a service somebody wrote under that name stays as it is
	write(filepath.Join(service, "run"), "#!/bin/sh\nmine\n")
	if code := start(); code != ExitFailure {
		t.Fatalf("start over a foreign service = %d", code)
	}
	if body, err := os.ReadFile(filepath.Join(service, "run")); err != nil || string(body) != "#!/bin/sh\nmine\n" {
		t.Fatalf("foreign service touched: %q %v", body, err)
	}
}

func TestRunitTransientOneAtATimePerName(t *testing.T) {
	app, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_INIT": "runit"})
	app.cfg.RuntimeDir = t.TempDir()
	unlock, err := app.lockTransient("job")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() { done <- app.Transient([]string{"stop", "job"}) }()
	select {
	case code := <-done:
		t.Fatalf("stop ran beside another start or stop of the name (exit %d)", code)
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not run once the name was free")
	}
}

func TestSessionStartChainAndFailureSemantics(t *testing.T) {
	runner := &fakeRunner{results: []Result{{Code: 1}, {Code: 1}, {}, {}}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "systemd"})
	if code := app.Session([]string{"start", "xdg-desktop-portal-gtk.service"}); code != ExitOK {
		t.Fatal(code)
	}
	want := []string{
		"dbus-update-activation-environment --systemd --all",
		"ryoku-reload-cover begin boot",
		"ryoku-power-cutover session-start-logged",
		"systemctl --user try-restart xdg-desktop-portal.service xdg-desktop-portal-gtk.service",
	}
	for index := range want {
		if got := argv(runner.commands[index]); got != want[index] {
			t.Fatalf("call %d = %q", index, got)
		}
	}
	runner = &fakeRunner{results: []Result{{}, {}, {Code: 1}}}
	app, _, _ = testApp(runner, map[string]string{"RYOKU_HOST_INIT": "systemd"})
	if code := app.Session([]string{"start"}); code != ExitFailure {
		t.Fatalf("cutover exit = %d", code)
	}
	if len(runner.commands) != 3 {
		t.Fatalf("portal restart ran after failed cutover")
	}
}

func TestRunitSessionExecsTranslatedEntrypoint(t *testing.T) {
	runner := &fakeRunner{}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_INIT": "runit", "RYOKU_INIT_LIB": "/test/runit"})
	if code := app.Session([]string{"start", "ignored-portal.service"}); code != ExitOK {
		t.Fatal(code)
	}
	command := runner.commands[0]
	if command.Name != "/test/runit/session-start" || !command.Replace || len(command.Args) != 0 {
		t.Fatalf("session command = %#v", command)
	}
}
