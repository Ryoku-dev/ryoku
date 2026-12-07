package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// layout is where browser use keeps its files. dir is Oni's data folder for
// the browser; run is a private runtime folder.
type layout struct{ dir, run string }

func (l layout) profile() string   { return filepath.Join(l.dir, "profile") }
func (l layout) home() string      { return filepath.Join(l.dir, "home") }
func (l layout) config() string    { return filepath.Join(l.dir, "agent-browser.json") }
func (l layout) downloads() string { return filepath.Join(l.dir, "downloads") }
func (l layout) shots() string     { return filepath.Join(l.run, "shots") }

// light is the light engine's working folder and home. It holds nothing
// between runs: Obscura keeps its cookies in memory.
func (l layout) light() string { return filepath.Join(l.run, "light") }

// maxSocketPath is the longest socket path agent-browser accepts.
const maxSocketPath = 103

// sockets is where agent-browser keeps its socket and pid file: in the
// runtime folder, or in a private folder in /tmp when that path would be
// too long for a socket.
func (l layout) sockets() string {
	dir := filepath.Join(l.run, "s")
	if len(filepath.Join(dir, session+".sock")) <= maxSocketPath {
		return dir
	}
	return filepath.Join("/tmp", "onid-browser-"+strconv.Itoa(os.Getuid()))
}

// privateDir makes dir a folder only this user can use, refusing one that
// is a link, someone else's or open to others.
func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || st.Uid != uint32(os.Getuid()) || info.Mode().Perm() != 0o700 {
		return fmt.Errorf("%s is not a private folder of this user", dir)
	}
	return nil
}
