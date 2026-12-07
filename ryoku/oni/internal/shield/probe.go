package shield

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The levels Probe reports.
const (
	LevelFull    = "full"
	LevelPartial = "partial"
	LevelNone    = "none"
)

// Level is what this machine can enforce.
type Level struct {
	// Name is LevelFull, LevelPartial or LevelNone.
	Name string
	// Reasons say in plain sentences what is missing, one each.
	Reasons []string

	bwrap         string
	disableUserns bool
}

// BwrapPath is the bubblewrap program the shield runs. It is a fixed path,
// never a PATH search: the keeper runs with no PATH, and a directory early
// in the user's PATH could supply another program the probe would still
// trust. A build for a system that keeps it elsewhere sets it with
// -ldflags "-X ryoku/oni/internal/shield.BwrapPath=<path>".
var BwrapPath = "/usr/bin/bwrap"

// trialTimeout bounds one trial sandbox; a working bubblewrap exits in
// milliseconds.
const trialTimeout = 5 * time.Second

// system is what Probe asks of the machine; tests stand in for it.
type system struct {
	bwrap       string
	trial       func(bwrap string, args []string) error
	landlockABI func() int
}

// probed keeps a level that can shield, and the bubblewrap it was found
// for. A machine that cannot is asked again each time, so installing
// bubblewrap takes effect without restarting onid.
var probed struct {
	sync.Mutex
	bwrap string
	level *Level
}

// Probe reports what this machine can enforce: none without a working
// bubblewrap at BwrapPath and user namespaces, partial when the kernel
// cannot scope abstract unix sockets and signals or bubblewrap cannot
// disable further user namespaces, full otherwise.
func Probe() Level {
	probed.Lock()
	defer probed.Unlock()
	if probed.level != nil && probed.bwrap == BwrapPath {
		return *probed.level
	}
	probed.level = nil
	level := system{bwrap: BwrapPath, trial: runTrial, landlockABI: landlockABI}.probe()
	if level.Name != LevelNone {
		probed.bwrap, probed.level = BwrapPath, &level
	}
	return level
}

func (s system) probe() Level {
	bwrap := s.bwrap
	if !filepath.IsAbs(bwrap) || filepath.Clean(bwrap) != bwrap {
		return Level{Name: LevelNone, Reasons: []string{fmt.Sprintf("Oni was built to run bubblewrap from %q, which is not an absolute path, so a harness cannot be shielded.", bwrap)}}
	}
	if info, err := os.Stat(bwrap); err != nil || info.IsDir() {
		return Level{Name: LevelNone, Reasons: []string{fmt.Sprintf("Bubblewrap is not installed at %s, so a harness cannot be shielded. Install the bubblewrap package.", bwrap)}}
	}
	// The trial runs bubblewrap itself inside, by its real path, because
	// that is one program every machine that passes here has and the
	// read-only root shows wherever it lives.
	inner := bwrap
	if real, err := filepath.EvalSymlinks(bwrap); err == nil {
		inner = real
	}
	base := append(namespaceArgs(false), filesystemArgs(realHost.run)...)
	if err := s.trial(bwrap, append(base, "--", inner, "--version")); err != nil {
		return Level{Name: LevelNone, Reasons: []string{"Bubblewrap cannot create a sandbox here, most likely because unprivileged user namespaces are turned off, so a harness cannot be shielded."}, bwrap: bwrap}
	}
	level := Level{Name: LevelFull, bwrap: bwrap, disableUserns: true}
	full := append(namespaceArgs(true), filesystemArgs(realHost.run)...)
	if err := s.trial(bwrap, append(full, "--", inner, "--version")); err != nil {
		level.disableUserns = false
		level.Reasons = append(level.Reasons, "This bubblewrap cannot stop a shielded program from making its own user namespaces; bubblewrap 0.8 or newer can.")
	}
	if s.landlockABI() < scopeABI {
		level.Reasons = append(level.Reasons, "This kernel cannot keep a shielded program from abstract sockets, such as an X server's, or from signalling programs outside; Linux 6.12 or newer with Landlock turned on can.")
	}
	if len(level.Reasons) > 0 {
		level.Name = LevelPartial
	}
	return level
}

// runTrial runs bubblewrap with args and an empty environment.
func runTrial(bwrap string, args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), trialTimeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bwrap, args...)
	cmd.Env = []string{}
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
