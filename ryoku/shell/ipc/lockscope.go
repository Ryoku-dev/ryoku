package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// lockerScopeWait bounds the whole move, so a missing or slow user manager
// delays a lock request by at most this long.
const lockerScopeWait = time.Second

// lockerDetach moves a just-started locker into its own transient scope. A
// seam so tests never create real units.
var lockerDetach = detachLockerScope

// lockerDetachFailed reports a move that did not happen. A seam so tests can
// see it.
var lockerDetachFailed = func(err error) {
	log.Printf("ryoku-shell: qylock stays in the shell's cgroup: %v", err)
}

type scopeProperty struct {
	Name  string
	Value dbus.Variant
}

type scopeAux struct {
	Name  string
	Props []scopeProperty
}

// detachLockerScope asks the user manager for a scope that holds pid, the way
// systemd-run --scope does, and waits until the kernel shows pid inside it.
// The scope outlives ryoku-shell.service, so stopping the shell (an OOM kill,
// a crash with the default OOMPolicy=stop, a restart) leaves the lock up.
func detachLockerScope(pid int) error {
	ctx, cancel := context.WithTimeout(context.Background(), lockerScopeWait)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("session bus: %w", err)
	}
	defer conn.Close()

	unit := lockerScopeName(pid)
	props := []scopeProperty{
		{"Description", dbus.MakeVariant("Ryoku lock screen")},
		{"PIDs", dbus.MakeVariant([]uint32{uint32(pid)})},
		{"CollectMode", dbus.MakeVariant("inactive-or-failed")},
	}
	var job dbus.ObjectPath
	call := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1").CallWithContext(ctx,
		"org.freedesktop.systemd1.Manager.StartTransientUnit", 0,
		unit, "fail", props, []scopeAux{})
	if err := call.Store(&job); err != nil {
		return fmt.Errorf("start %s: %w", unit, err)
	}
	for {
		if processInUnit(pid, unit) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s did not take pid %d in time", unit, pid)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func lockerScopeName(pid int) string {
	return "ryoku-qylock-" + strconv.Itoa(pid) + ".scope"
}

// processInUnit reports whether /proc says pid's cgroup is the named unit.
func processInUnit(pid int, unit string) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup")
	if err != nil {
		return false
	}
	return cgroupInUnit(string(data), unit)
}

// cgroupInUnit reads a /proc/<pid>/cgroup body: the unified (0::) path must
// end in the unit's own directory.
func cgroupInUnit(cgroup, unit string) bool {
	for _, line := range strings.Split(cgroup, "\n") {
		if path, ok := strings.CutPrefix(line, "0::"); ok {
			return strings.HasSuffix(path, "/"+unit)
		}
	}
	return false
}
