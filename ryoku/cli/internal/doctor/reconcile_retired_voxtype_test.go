package doctor

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"
)

// Once the voxtype binary is gone the unit is dead and Ryoku's drop-in would
// restart it forever: the fix turns it off and removes the drop-in and the
// leftover unit. A second run has nothing to do.
func TestReconcileRetiredVoxtype(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", filepath.Join(home, "empty-bin"))

	oldService := doctorService
	t.Cleanup(func() { doctorService = oldService })
	var calls []string
	enabled := true
	doctorService = func(args ...string) int {
		call := strings.Join(args, " ")
		calls = append(calls, call)
		switch call {
		case "--user is-enabled voxtype.service":
			if enabled {
				return host.ExitOK
			}
			return host.ExitFalse
		case "--user disable --now voxtype.service":
			enabled = false
		}
		return host.ExitOK
	}

	if result := reconcileRetiredVoxtype(false); result.status != recOK {
		t.Fatalf("clean box status = %v: %s", result.status, result.detail)
	}

	unit := filepath.Join(home, ".config", "systemd", "user", "voxtype.service")
	dropIn := retiredVoxtypeDropIn()
	seedFile(t, unit)
	seedFile(t, dropIn)

	calls = nil
	if result := reconcileRetiredVoxtype(true); result.status != recWouldFix {
		t.Fatalf("check status = %v: %s", result.status, result.detail)
	}
	if len(calls) != 0 || !sys.Exists(dropIn) {
		t.Fatalf("check run changed something: calls %q", calls)
	}

	result := reconcileRetiredVoxtype(false)
	if result.status != recFixed {
		t.Fatalf("fix result = %+v", result)
	}
	want := []string{
		"--user is-enabled voxtype.service",
		"--user disable --now voxtype.service",
		"--user daemon-reload",
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("service calls = %q, want %q", calls, want)
	}
	if sys.Exists(dropIn) || sys.Exists(filepath.Dir(dropIn)) || sys.Exists(unit) {
		t.Fatal("the drop-in or the dead unit survived")
	}

	if result := reconcileRetiredVoxtype(false); result.status != recOK {
		t.Fatalf("second run status = %v: %s", result.status, result.detail)
	}
}

// The drop-in's presence proves Ryoku created it, not that the user stopped
// wanting Voxtype. While the binary is there the service keeps running; only
// our restart drop-in goes, and the report says voxtype-bin can be removed.
func TestReconcileRetiredVoxtypeKeepsAVoxtypeStillInUse(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	bin := filepath.Join(home, "bin")
	t.Setenv("PATH", bin)
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "voxtype"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	oldService := doctorService
	t.Cleanup(func() { doctorService = oldService })
	var calls []string
	doctorService = func(args ...string) int {
		calls = append(calls, strings.Join(args, " "))
		return host.ExitOK
	}

	unit := filepath.Join(home, ".config", "systemd", "user", "voxtype.service")
	dropIn := retiredVoxtypeDropIn()
	seedFile(t, unit)
	seedFile(t, dropIn)

	result := reconcileRetiredVoxtype(false)
	if result.status != recFixed || !strings.Contains(result.detail, "voxtype-bin") {
		t.Fatalf("fix result = %+v", result)
	}
	if want := []string{"--user daemon-reload"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("service calls = %q, want the running service left alone", calls)
	}
	if sys.Exists(dropIn) {
		t.Fatal("Ryoku's restart drop-in survived")
	}
	if !sys.Exists(unit) {
		t.Fatal("the unit of a Voxtype still in use was removed")
	}
}

// A failed disable keeps the drop-in, so the next run tries again.
func TestReconcileRetiredVoxtypeKeepsDropInOnFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PATH", filepath.Join(home, "empty-bin"))
	oldService := doctorService
	t.Cleanup(func() { doctorService = oldService })
	doctorService = func(args ...string) int {
		if args[1] == "disable" {
			return host.ExitFailure
		}
		return host.ExitOK
	}
	seedFile(t, retiredVoxtypeDropIn())
	if result := reconcileRetiredVoxtype(false); result.status != recFailed {
		t.Fatalf("status = %v: %s", result.status, result.detail)
	}
	if !sys.Exists(retiredVoxtypeDropIn()) {
		t.Fatal("drop-in removed after a failed disable")
	}
}
