package updater

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ryoku-cli/internal/ryokumanifest"
)

// A box ryoku-shell-install converted keeps its own boot setup: the first
// update after the install must not bring in what the installer left out. It
// did: limine, linux-firmware, plymouth, snap-pac and the toolchain landed on a
// GRUB box.
func TestConvertedBoxKeepsItsBootSetup(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	served := ryokumanifest.Manifest{
		Base:       []string{"limine", "linux-firmware", "plymouth", "snap-pac", "fish"},
		Dev:        []string{"go"},
		FirstParty: []string{"ryofiles"},
	}
	plan := func() Plan {
		return PlanManifest(&ryokumanifest.Manifest{}, map[string]bool{}, &served, map[string]bool{})
	}
	if got, want := plan().Install, []string{"fish", "go", "limine", "linux-firmware", "plymouth", "ryofiles", "snap-pac"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a Ryoku install gets %v, want %v", got, want)
	}

	// the mark every conversion leaves, old ones included.
	if err := os.MkdirAll(filepath.Join(state, "ryoku", "shell-install", "backup-20260101-000000"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := plan().Install, []string{"fish", "ryofiles"}; !reflect.DeepEqual(got, want) {
		t.Errorf("a converted box gets %v, want %v", got, want)
	}
	// what an earlier run already put there stays, and is not called retired.
	later := PlanManifest(&served, map[string]bool{}, &served, map[string]bool{"limine": true, "go": true, "fish": true, "ryofiles": true})
	if len(later.Install)+len(later.Retired)+len(later.UserGone) != 0 {
		t.Errorf("a converted box with the packages already there is told %+v", later)
	}
}
