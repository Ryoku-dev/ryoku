package tools

import (
	"os"
	"path/filepath"
)

// helperPath is one of the programs that ship with the daemon. The copy
// beside the daemon's own executable is used first: on an edition whose
// packages do not share one bin directory on PATH, that directory is the
// only place they are. Without one there, the name is left to PATH.
func helperPath(name string) string {
	self, err := os.Executable()
	if err != nil {
		return name
	}
	beside := filepath.Join(filepath.Dir(self), name)
	if info, err := os.Stat(beside); err == nil && info.Mode().IsRegular() && info.Mode()&0111 != 0 {
		return beside
	}
	return name
}
