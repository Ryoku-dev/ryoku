package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The launcher must not run before the move into its own scope is done: a
// child it forked first would stay in the shell's cgroup and die with it.
func TestSpawnLockerHoldsLauncherUntilDetached(t *testing.T) {
	home := t.TempDir()
	run := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", run)
	spawned := filepath.Join(run, "spawned")
	fakeLocker(t, home, ": > \""+spawned+"\"\n")

	var detached int
	old := lockerDetach
	t.Cleanup(func() { lockerDetach = old })
	lockerDetach = func(pid int) error {
		detached = pid
		if _, err := os.Stat("/proc/" + strconv.Itoa(pid)); err != nil {
			t.Errorf("detach got pid %d, which is not running", pid)
		}
		if _, err := os.Stat(spawned); err == nil {
			t.Error("launcher ran before the scope move finished")
		}
		return nil
	}

	if err := spawnLocker(0); err != nil {
		t.Fatal(err)
	}
	if detached == 0 {
		t.Fatal("spawnLocker never asked to move the locker into its own scope")
	}
	waitFor(t, spawned)
}

// A failed move must still start the locker: an unlocked screen is worse than
// a lock that shares the shell's cgroup.
func TestSpawnLockerStartsWhenDetachFails(t *testing.T) {
	home := t.TempDir()
	run := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", run)
	spawned := filepath.Join(run, "spawned")
	fakeLocker(t, home, ": > \""+spawned+"\"\n")

	oldDetach, oldFailed := lockerDetach, lockerDetachFailed
	t.Cleanup(func() { lockerDetach, lockerDetachFailed = oldDetach, oldFailed })
	lockerDetach = func(int) error { return errors.New("no user manager") }
	var reported error
	lockerDetachFailed = func(err error) { reported = err }

	if err := spawnLocker(0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, spawned)
	if reported == nil || !strings.Contains(reported.Error(), "no user manager") {
		t.Fatalf("detach failure not reported: %v", reported)
	}
}

func TestCgroupInUnit(t *testing.T) {
	unit := lockerScopeName(42)
	for _, tc := range []struct {
		cgroup string
		want   bool
	}{
		{"0::/user.slice/user-1000.slice/user@1000.service/app.slice/" + unit + "\n", true},
		{"0::/user.slice/user-1000.slice/user@1000.service/session.slice/ryoku-shell.service\n", false},
		{"0::/user.slice/user-1000.slice/user@1000.service/app.slice/ryoku-qylock-421.scope\n", false},
		{"1:name=systemd:/" + unit + "\n", false},
		{"", false},
	} {
		if got := cgroupInUnit(tc.cgroup, unit); got != tc.want {
			t.Errorf("cgroupInUnit(%q) = %v, want %v", tc.cgroup, got, tc.want)
		}
	}
}
