package agentdesktop

import (
	"os"
	"os/exec"
	"slices"
	"strings"

	wm "ryoku-wm"
)

// A user service started at login (Ryoni's engine) can start before the compositor
// publishes its display to systemd, and keeps the empty environment for good. Then every
// screenshot, click and window call fails until it restarts. The agent takes the session's
// own values from the user manager instead, and only those it is missing.
var sessionVars = append([]string{"WAYLAND_DISPLAY", "DISPLAY", "XDG_CURRENT_DESKTOP"}, wm.SessionHandles()...)

var userManagerEnv = func() []byte {
	out, _ := exec.Command("systemctl", "--user", "show-environment").Output()
	return out
}

func adoptSessionEnv() {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return
	}
	for _, line := range strings.Split(string(userManagerEnv()), "\n") {
		name, value, ok := strings.Cut(line, "=")
		if ok && value != "" && os.Getenv(name) == "" && slices.Contains(sessionVars, name) {
			os.Setenv(name, value)
		}
	}
}
