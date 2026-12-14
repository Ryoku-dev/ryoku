package main

import "testing"

func TestPortalOpensOncePerSignIn(t *testing.T) {
	var p portalWatch
	for i, step := range []struct {
		connectivity string
		open         bool
	}{
		{"none", false},
		{"limited", false},
		{"portal", true},
		{"portal", false},
		{"limited", false}, // a failed check while signing in
		{"portal", false},
		{"full", false},
		{"portal", true}, // the session ran out
		{"none", false},
		{"portal", true}, // another network
	} {
		if got := p.arrived(step.connectivity); got != step.open {
			t.Errorf("step %d %q: open = %v, want %v", i, step.connectivity, got, step.open)
		}
	}
}

func TestPortalURLIsPlainHTTP(t *testing.T) {
	for in, want := range map[string]string{
		"http://ping.archlinux.org/nm-check.txt": "http://ping.archlinux.org/nm-check.txt",
		"https://example.org/check":              "http://neverssl.com/",
		"":                                       "http://neverssl.com/",
	} {
		if got := portalURL(in); got != want {
			t.Errorf("portalURL(%q) = %q, want %q", in, got, want)
		}
	}
}
