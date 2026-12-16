package agentdesktop

import (
	"os"
	"testing"
)

// Ryoni's engine starts at login before niri publishes its display, so the agent it runs
// had no WAYLAND_DISPLAY or NIRI_SOCKET and every computer task failed after a reboot.
func TestAgentTakesTheSessionDisplayFromTheUserManager(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("NIRI_SOCKET", "")
	t.Setenv("DISPLAY", ":7")
	t.Setenv("PATH_SECRET", "")
	saved := userManagerEnv
	defer func() { userManagerEnv = saved }()
	userManagerEnv = func() []byte {
		return []byte("DISPLAY=:0\nNIRI_SOCKET=/run/user/1000/niri.sock\nWAYLAND_DISPLAY=wayland-1\nPATH_SECRET=x\n")
	}
	adoptSessionEnv()
	for name, want := range map[string]string{"WAYLAND_DISPLAY": "wayland-1", "NIRI_SOCKET": "/run/user/1000/niri.sock", "DISPLAY": ":7", "PATH_SECRET": ""} {
		if got := os.Getenv(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
