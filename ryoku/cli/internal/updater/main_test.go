package updater

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/sys"
	"ryoku-cli/internal/testenv"
)

// Every test in this package runs off this machine (see testenv.Run): the
// run-state, the answer and secret channels and the update log all live in its
// throwaway runtime and state dirs, and a test reaching the developer's real
// ones leaves the Hub showing a phantom update.
func TestMain(m *testing.M) {
	os.Setenv("RYOKU_UPDATE_UI", "")
	// Materialize also seeds the account: its sources stay off the machine too.
	share, err := os.MkdirTemp("", "ryoku-updater-share-")
	if err != nil {
		panic(err)
	}
	os.Setenv("RYOKU_SHARE_ROOT", share)
	os.Unsetenv("RYOKU_SYSTEM_RICES_DIR")
	// pacman may hold this PC's own lock while the tests run, and as root they
	// would take a leftover one away.
	sys.PacmanLock = filepath.Join(share, "db.lck")
	sys.PacmanSyncDir = filepath.Join(share, "sync")
	sleepInhibitOK = func() bool { return false } // never ask this PC's logind
	accountRepo = func() string { return "" }
	// the real hook would run the installed ryoku-hub against the session
	reapplyIconTheme = func(string) error { return nil }
	code := testenv.Run(m)
	os.RemoveAll(share)
	os.Exit(code)
}

func TestNoTestTouchesThisPCsPacmanDatabase(t *testing.T) {
	for _, path := range []string{sys.PacmanLock, sys.PacmanSyncDir} {
		if strings.HasPrefix(path, "/var/lib/pacman") {
			t.Errorf("the tests would use this PC's own %s", path)
		}
	}
}
