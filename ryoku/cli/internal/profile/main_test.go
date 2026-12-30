package profile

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
	dir, err := os.MkdirTemp("", "ryoku-profile-pacman-")
	if err != nil {
		panic(err)
	}
	// a plan must never look at the age of this PC's own package lists
	sys.PacmanSyncDir = filepath.Join(dir, "sync")
	code := testenv.Run(m)
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestNoTestTouchesThisPCsPacmanDatabase(t *testing.T) {
	if strings.HasPrefix(sys.PacmanSyncDir, "/var/lib/pacman") {
		t.Errorf("the tests would use this PC's own %s", sys.PacmanSyncDir)
	}
}
