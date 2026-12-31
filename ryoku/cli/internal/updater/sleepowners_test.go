package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ryoku-cli/internal/host"
)

// sleepOwnerBox stands fakes in for every program the restore runs. ready says
// whether the shell daemon answers, so whether anything can lock.
func sleepOwnerBox(t *testing.T, ready bool) (ran func() string, restarted *[]string) {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "ran")
	answer := "1"
	if ready {
		answer = "0"
	}
	for name, body := range map[string]string{
		"ryoku-shell":     `exit ` + answer, // ping and sleep-ready
		"ryoku-idle":      `echo idle=inactive`,
		"ryoku-clamshell": `exit 1`, // is-laptop: a desktop
		"systemd-run":     `echo "systemd-run $*" >>"` + log + `"`,
		"systemctl":       `exit 3`, // no hold from an earlier run
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	t.Setenv("XDG_RUNTIME_DIR", bin)
	t.Setenv("XDG_STATE_HOME", bin)

	oldService, oldDir, oldWait := service, pkgBinDir, shellReadyWait
	calls := &[]string{}
	service = func(args ...string) int {
		if len(args) == 3 && args[1] == "restart" {
			*calls = append(*calls, args[2])
		}
		return host.ExitOK
	}
	pkgBinDir, shellReadyWait = bin+"/", 200*time.Millisecond
	t.Cleanup(func() { service, pkgBinDir, shellReadyWait = oldService, oldDir, oldWait })
	return func() string { body, _ := os.ReadFile(log); return string(body) }, calls
}

// A failed reload has to keep the lock before sleep.
func TestNothingCanLockSoTheLidAndSleepAreHeld(t *testing.T) {
	ran, _ := sleepOwnerBox(t, false)
	if restoreSleepOwners() {
		t.Fatal("reported a lock before sleep with no daemon to lock")
	}
	got := ran()
	for _, want := range []string{"--unit=ryoku-sleep-hold ", "--what=sleep:handle-lid-switch", "--mode=block"} {
		if !strings.Contains(got, want) {
			t.Fatalf("no hold with %s: %q", want, got)
		}
	}
}

func TestTheIdleAndLidOwnersComeBackWhenTheDaemonCanLock(t *testing.T) {
	ran, restarted := sleepOwnerBox(t, true)
	if !restoreSleepOwners() {
		t.Fatal("did not bring the owners back")
	}
	if want := []string{"ryoku-idle.service", "ryoku-clamshell.service"}; !reflect.DeepEqual(*restarted, want) {
		t.Fatalf("restarted %v, want %v", *restarted, want)
	}
	if got := ran(); got != "" {
		t.Fatalf("held sleep although the daemon locks: %q", got)
	}
}

// The hold is named once: a unit asked about as ...service.service is never
// found, so it was never let go.
func TestAnEarlierHoldIsLetGoByItsOwnName(t *testing.T) {
	sleepOwnerBox(t, true)
	log := filepath.Join(pkgBinDir, "asked")
	body := "#!/bin/sh\necho \"$*\" >>\"" + log + "\"\nfor last; do :; done\n[ \"$last\" = ryoku-sleep-hold.service ]\n"
	if err := os.WriteFile(filepath.Join(pkgBinDir, "systemctl"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	releaseSleepHold()
	asked, _ := os.ReadFile(log)
	if !strings.Contains(string(asked), "--user stop ryoku-sleep-hold.service\n") {
		t.Fatalf("the hold was not stopped: %q", asked)
	}
}

// The stop handler exits the process when its hooks return, so it must not get
// past a restore the update itself has begun.
func TestTheStopHandlerWaitsForARestoreUnderWay(t *testing.T) {
	began, finish := make(chan struct{}), make(chan struct{})
	ran := 0
	owners := &sleepOwners{down: true, restore: func() bool {
		ran++
		close(began)
		<-finish
		return true
	}}
	go owners.giveBack() // the update, after a failed reload
	<-began
	handler := make(chan struct{})
	go func() { owners.giveBack(); close(handler) }()
	select {
	case <-handler:
		t.Fatal("the second caller returned with the restore half done")
	case <-time.After(100 * time.Millisecond):
	}
	close(finish)
	<-handler
	if ran != 1 {
		t.Fatalf("restored %d times", ran)
	}
}

// The restore must run before the sleep guard is let go, and on every early
// way out. The path needs a live login1, so this reads it.
func TestTheUpdateRestoresTheOwnersBeforeItLetsSleepBack(t *testing.T) {
	body, err := os.ReadFile("update.go")
	if err != nil {
		t.Fatal(err)
	}
	_, stage, ok := strings.Cut(string(body), "func updateStage2(")
	if !ok {
		t.Fatal("no updateStage2")
	}
	stage, _, _ = strings.Cut(stage, "\n}\n")
	release, deferred := strings.Index(stage, "defer func() {\n\t\tif rerr := cutoverGuard.Release()"), strings.Index(stage, "defer owners.giveBack()")
	if release < 0 || deferred < release {
		t.Fatal("the restore must be deferred after the guard release, so that it runs before it")
	}
	failed, last := strings.Index(stage, "held := !owners.giveBack()"), strings.Index(stage, "if err := cutoverGuard.Release()")
	if failed < 0 || last < failed {
		t.Fatal("a failed reload must restore the owners before the guard is released")
	}
}

// The hold is for a desktop that cannot lock. A user manager that outlives a
// log out would carry it into the next login, so it ends by itself.
func TestTheHoldEndsOnceSomethingCanLock(t *testing.T) {
	sleepOwnerBox(t, false)
	argv := filepath.Join(pkgBinDir, "argv")
	canLock := filepath.Join(pkgBinDir, "can-lock")
	for name, body := range map[string]string{
		"systemd-run": `printf '%s\n' "$@" >"` + argv + `"`,
		"ryoku-shell": `[ -e "` + canLock + `" ]`,
		"sleep":       `/usr/bin/sleep 0.05`,
	} {
		if err := os.WriteFile(filepath.Join(pkgBinDir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	restoreSleepOwners()
	body, err := os.ReadFile(argv)
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(body), "\n--why=")
	_, held, more := strings.Cut(after, "\n")
	if !found || !more {
		t.Fatalf("no held command: %q", body)
	}
	command := strings.Split(strings.TrimSuffix(held, "\n"), "\n")
	cmd := exec.Command(command[0], command[1:]...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer cmd.Process.Kill()
	select {
	case <-done:
		t.Fatal("let go while nothing could lock")
	case <-time.After(300 * time.Millisecond):
	}
	if err := os.WriteFile(canLock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("still holding the lid and sleep although the daemon can lock")
	}
}

// The shell locks before sleep by itself, so an idle or lid service that will
// not come back is no reason to hold the lid or to say the screen cannot lock.
func TestAFailedIdleServiceDoesNotHoldTheLid(t *testing.T) {
	ran, _ := sleepOwnerBox(t, true)
	service = func(args ...string) int {
		if len(args) == 3 && args[1] == "restart" {
			return host.ExitFailure
		}
		return host.ExitOK
	}
	if !restoreSleepOwners() {
		t.Fatal("reported no lock before sleep although the daemon locks")
	}
	if got := ran(); got != "" {
		t.Fatalf("held sleep although the daemon locks: %q", got)
	}
}
