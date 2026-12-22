package main

import (
	"os"
	"strings"
	"testing"
)

// The polkit policy for ryoku-host's actions names /usr/bin/ryoku-host, and
// pkexec resolves a bare name through the caller's PATH, which any account can
// fill with ~/.local/bin/ryoku-host.
func TestPhonePrivilegedNamesThePackagedHost(t *testing.T) {
	asked := stubPkexec(t, 0, "")
	if err := privileged("phone", "enable"); err != nil {
		t.Fatalf("enable: %v", err)
	}
	body, err := os.ReadFile(asked)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(body)); got != "/usr/bin/ryoku-host phone enable" {
		t.Fatalf("pkexec was asked for %q, want the packaged host", got)
	}
}
