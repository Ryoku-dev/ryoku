package main

import (
	"os"
	"testing"
)

// The package's tests pin the optional-program lookup, so a runner missing an
// optional app cannot change what the fixtures expect, and an apply
// publishes the greeter's numlock into a private folder instead of the real
// /var/lib/ryoku. The compositor is hidden too: an apply from a fixture store
// otherwise unloads the plugins of the desktop the tests run on.
func TestMain(m *testing.M) {
	hasProgram = func(string) bool { return true }
	dir, err := os.MkdirTemp("", "ryoku-greeter-")
	if err != nil {
		panic(err)
	}
	os.Setenv("RYOKU_GREETER_STATE_DIR", dir)
	os.Unsetenv("RYOKU_GREETER_NUMLOCK_FILE")
	os.Setenv("XDG_RUNTIME_DIR", dir)
	os.Unsetenv("HYPRLAND_INSTANCE_SIGNATURE")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
