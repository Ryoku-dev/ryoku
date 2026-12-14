package main

import (
	"os"
	"testing"
)

// An apply publishes the greeter's numlock; tests keep it out of the real
// /var/lib/ryoku.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ryoku-greeter-")
	if err != nil {
		panic(err)
	}
	os.Setenv("RYOKU_GREETER_STATE_DIR", dir)
	os.Unsetenv("RYOKU_GREETER_NUMLOCK_FILE")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
