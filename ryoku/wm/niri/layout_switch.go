package main

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"

	wm "ryoku-wm"
)

const releaseProbe = "binds {\n Alt+Shift { release { switch-layout \"next\"; }; }\n}\n"

// Distribution builds may backport release bindings. Probe the parser rather
// than the version and never write a live file to discover its capabilities.
var niriReleaseBinds = sync.OnceValue(func() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "niri", "validate", "-c", "/dev/stdin")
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

func addLayoutSwitchBind(options string, out []outBind, report []wm.Unhonored) ([]outBind, []wm.Unhonored) {
	_, selected := splitLayoutToggle(options)
	if !selected {
		return out, report
	}
	const field = "desktop.input.kbOptions"
	if !niriReleaseBinds() {
		return out, append(report, wm.Unhonored{Key: field, Reason: "This niri cannot switch layouts on release. Alt+Shift keeps its native XKB behaviour."})
	}
	for _, b := range out {
		if strings.EqualFold(b.chord, "Alt+Shift") || strings.EqualFold(b.chord, "Shift+Alt") {
			return out, append(report, wm.Unhonored{Key: field, Reason: "Another shortcut already owns Alt+Shift; it will not switch the layout."})
		}
	}
	return append(out, outBind{chord: "Alt+Shift", action: `release { switch-layout "next"; }`}), report
}
