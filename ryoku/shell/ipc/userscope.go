package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// userscope.go places a long-lived helper the daemon spawns in its own transient
// user scope instead of the shell service's cgroup. A helper started without one
// inherits ryoku-shell.service: it dies with a shell restart, its memory counts
// against the shell, and doctor's memory pressure check reports it as a user app
// that has no business inside the service. `systemd-run --user --scope` gives it
// app.slice and the caller's environment, and --collect reaps it when it ends.
// Boxes without a reachable user manager keep the direct spawn: losing the helper
// is worse than the cgroup it lands in.

// scopeLookPath finds the helper and the systemd tools; tests replace it.
var scopeLookPath = exec.LookPath

// scopeProbeTimeout bounds the synchronous user-manager probe: a wedged
// systemctl must never stall a caller. A var so tests shorten the wait instead
// of sitting through the deadline.
var scopeProbeTimeout = 1500 * time.Millisecond

// scopeProbe runs the user-manager probe with the caller's deadline. It is a
// seam so tests can simulate a session whose manager has gone away (or hangs)
// without needing to stop one.
var scopeProbe = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// userManagerReachable reports whether the session has a user systemd manager to
// scope into. `systemd-run --user` finds the user bus through XDG_RUNTIME_DIR on
// its own, so a missing DBUS_SESSION_BUS_ADDRESS does not rule a manager out;
// only the manager's own answer is proof. The probe is bounded by
// scopeProbeTimeout: a timeout or a failed probe means the manager is
// unavailable and the helper must be spawned directly instead of being lost. A
// known state is accepted even when is-system-running exits nonzero, as it does
// for degraded and starting managers.
func userManagerReachable() bool {
	systemctl, err := scopeLookPath("systemctl")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), scopeProbeTimeout)
	defer cancel()
	out, err := scopeProbe(ctx, systemctl, "--user", "is-system-running")
	if ctx.Err() != nil {
		return false
	}
	switch strings.TrimSpace(string(out)) {
	case "running", "degraded", "starting":
		// is-system-running exits nonzero for degraded and starting even
		// though the manager can still run a scope. A command that ran and
		// reported one of those states answered the probe; only a failure
		// before the command ran (or a deadline) rules the manager out.
		var exitErr *exec.ExitError
		return err == nil || errors.As(err, &exitErr)
	}
	return false
}

// userScopeCommand returns the command line that runs bin in a transient user
// scope, or bin itself when systemd cannot provide one.
func userScopeCommand(bin string, args ...string) (string, []string) {
	runner, err := scopeLookPath("systemd-run")
	if err != nil || !userManagerReachable() {
		return bin, args
	}
	scoped := []string{
		"--user",
		"--scope",
		"--collect",
		"--quiet",
		"--slice=app.slice",
		"--",
		bin,
	}
	return runner, append(scoped, args...)
}
