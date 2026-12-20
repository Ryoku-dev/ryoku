package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	wm "ryoku-wm"
)

const releaseProbe = "binds {\n Alt+Shift allow-inhibiting=false allow-when-locked=true { release { switch-layout \"next\"; }; }\n}\n"

// After an upgrade the installed parser may be newer than the running
// compositor. Its socket is named niri.<display>.<pid>.sock.
func sameNiriBinary(socket, binary string) bool {
	name := filepath.Base(socket)
	parts := strings.Split(name, ".")
	if len(parts) < 4 || parts[0] != "niri" || parts[len(parts)-1] != "sock" {
		return false
	}
	pid := parts[len(parts)-2]
	if _, err := strconv.ParseUint(pid, 10, 32); err != nil {
		return false
	}
	running, err := os.Stat(filepath.Join("/proc", pid, "exe"))
	if err != nil {
		return false
	}
	installed, err := os.Stat(binary)
	return err == nil && os.SameFile(running, installed)
}

// Distribution builds may backport release bindings. Probe the parser rather
// than the version and never write a live file to discover its capabilities.
var niriReleaseBinds = sync.OnceValue(func() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "niri", "validate", "-c", "/dev/stdin")
	if socket := socketPath(); socket != "" && !sameNiriBinary(socket, cmd.Path) {
		return false
	}
	cmd.Stdin = strings.NewReader(releaseProbe)
	return cmd.Run() == nil
})

func splitLayoutToggle(options string) (string, bool) {
	var kept []string
	enabled := false
	for _, part := range strings.Split(options, ",") {
		if strings.TrimSpace(part) == "grp:alt_shift_toggle" {
			enabled = true
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, ","), enabled
}

func layoutSwitchClaims(options string) map[string]bool {
	claims := map[string]bool{}
	if _, selected := splitLayoutToggle(options); selected && niriReleaseBinds() {
		claims[wm.NormChord("Alt+Shift")] = true
	}
	return claims
}

func addLayoutSwitchBind(options string, out []outBind, report []wm.Unhonored) ([]outBind, []wm.Unhonored) {
	_, selected := splitLayoutToggle(options)
	if !selected {
		return out, report
	}
	const field = "desktop.input.kbOptions"
	if !niriReleaseBinds() {
		return out, append(report, wm.Unhonored{Key: field, Reason: "This niri cannot switch layouts on release. Alt+Shift keeps its native XKB behaviour."})
	}
	return append(out, outBind{chord: "Alt+Shift", action: `release { switch-layout "next"; }`, locked: true, ignoreInhibitor: true}), report
}
