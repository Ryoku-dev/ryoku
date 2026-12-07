// Package git is onid's view of the person's Git projects: the
// repositories they added, their checkouts, branches and changes. It runs
// the person's own git program with a fixed argument list and no shell,
// with repository hooks, external diff drivers, text conversion, file
// system monitors, pagers, credential helpers and signature checks off, a
// time limit and an output cap on every call, and only in folders that
// belong to a project the person added.
package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Time limits and output caps of one git call.
const (
	readTimeout  = 30 * time.Second
	writeTimeout = 120 * time.Second
	readCap      = 8 << 20
)

// Program is the git program run; empty finds git on PATH.
var Program = ""

// safety are the global options every call carries: nothing in a
// repository's own configuration may start another program or ask for
// anything.
var safety = []string{
	"--no-pager",
	"--no-optional-locks",
	"-c", "core.hooksPath=/dev/null",
	"-c", "core.fsmonitor=false",
	"-c", "core.pager=cat",
	"-c", "core.editor=false",
	"-c", "core.askPass=",
	"-c", "credential.helper=",
	"-c", "diff.external=",
	"-c", "color.ui=false",
	"-c", "log.showSignature=false",
	"-c", "submodule.recurse=false",
	"-c", "protocol.ext.allow=never",
	"-c", "advice.detachedHead=false",
}

// errTruncated says git's output went past the cap and was cut.
var errTruncated = errors.New("output cut at the cap")

// runError is a git call that failed: it ran and exited non-zero, or ran
// out of time.
type runError struct {
	args     []string
	exit     int
	stderr   string
	timedOut bool
}

func (e *runError) Error() string {
	if e.timedOut {
		return "git " + strings.Join(e.args, " ") + " took too long"
	}
	return "git " + strings.Join(e.args, " ") + ": " + e.stderr
}

// call is one git invocation.
type call struct {
	dir     string
	args    []string
	timeout time.Duration
	cap     int
	// okExits are exit statuses that are not failures (git diff
	// --no-index exits 1 when the files differ).
	okExits []int
	// write marks a call that changes the repository; reads also set
	// GIT_OPTIONAL_LOCKS=0.
	write bool
	// magic lets pathspecs carry magic; without it every pathspec is
	// taken literally. Only commands that refuse --literal-pathspecs set
	// it, and give paths that start with ./ .
	magic bool
}

// env is the environment git runs with: the person's, without anything
// that redirects git or answers prompts, in the C locale, never asking on
// a terminal.
func env(write bool) []string {
	var out []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch {
		case strings.HasPrefix(name, "GIT_"), name == "SSH_ASKPASS", name == "LC_ALL", name == "LANGUAGE", name == "EDITOR", name == "VISUAL", name == "PAGER":
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	if !write {
		out = append(out, "GIT_OPTIONAL_LOCKS=0")
	}
	return out
}

// capped keeps at most limit bytes and remembers it dropped more.
type capped struct {
	buf   bytes.Buffer
	limit int
	over  bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.limit - c.buf.Len(); room < len(p) {
		c.over = true
		if room > 0 {
			c.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return c.buf.Write(p)
}

// run executes the call and returns its standard output; output past the
// cap comes back cut together with errTruncated.
func (c call) run(ctx context.Context) ([]byte, error) {
	program := Program
	if program == "" {
		path, err := exec.LookPath("git")
		if err != nil {
			return nil, errNoGit
		}
		program = path
	}
	timeout, limit := c.timeout, c.cap
	if timeout == 0 {
		timeout = readTimeout
		if c.write {
			timeout = writeTimeout
		}
	}
	if limit == 0 {
		limit = readCap
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	argv := append([]string(nil), safety...)
	if !c.magic {
		argv = append(argv, "--literal-pathspecs")
	}
	cmd := exec.CommandContext(ctx, program, append(argv, c.args...)...)
	cmd.Dir = c.dir
	cmd.Env = env(c.write)
	cmd.WaitDelay = 2 * time.Second
	stdout := &capped{limit: limit}
	stderr := &capped{limit: 16 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, &runError{args: c.args, timedOut: true}
	}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return nil, err
		}
		code := exit.ExitCode()
		ok := false
		for _, e := range c.okExits {
			ok = ok || e == code
		}
		if !ok {
			return nil, &runError{args: c.args, exit: code, stderr: strings.TrimSpace(stderr.buf.String())}
		}
	}
	if stdout.over {
		return stdout.buf.Bytes(), errTruncated
	}
	return stdout.buf.Bytes(), nil
}

// read runs a read-only git call in dir.
func read(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return call{dir: dir, args: args}.run(ctx)
}

// readLine runs a read and returns its output's first line, trimmed.
func readLine(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := read(ctx, dir, args...)
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line), nil
}

// write runs a git call that changes the repository in dir.
func write(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return call{dir: dir, args: args, write: true}.run(ctx)
}
