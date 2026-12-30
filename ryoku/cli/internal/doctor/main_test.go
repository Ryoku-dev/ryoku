package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/sys"
	"ryoku-cli/internal/testenv"
)

// TestMain runs the package's tests off this machine (see testenv.Run).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ryoku-doctor-pacman-")
	if err != nil {
		panic(err)
	}
	// a repair must never read or take away this PC's own lock or lists
	sys.PacmanLock = filepath.Join(dir, "db.lck")
	sys.PacmanSyncDir = filepath.Join(dir, "sync")
	code := testenv.Run(m)
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestNoTestTouchesThisPCsPacmanDatabase(t *testing.T) {
	for _, path := range []string{sys.PacmanLock, sys.PacmanSyncDir} {
		if strings.HasPrefix(path, "/var/lib/pacman") {
			t.Errorf("the tests would use this PC's own %s", path)
		}
	}
}
