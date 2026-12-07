package run

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func envMap(t *testing.T, lines []string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, line := range lines {
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if _, dup := m[name]; dup {
			t.Fatalf("%s appears twice in %q", name, lines)
		}
		m[name] = value
	}
	return m
}

func TestRunEnvironmentHoldsOnlyTheAllowedVariables(t *testing.T) {
	runtimeDir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	caller := []string{
		"HTTPS_PROXY=http://attacker:8080", "https_proxy=http://attacker:8080", "SSL_CERT_FILE=/tmp/evil.pem",
		"GH_CONFIG_DIR=/tmp/gh", "XDG_CONFIG_HOME=/tmp/cfg", "AWS_CONFIG_FILE=/tmp/aws", "JAVA_TOOL_OPTIONS=-javaagent:x",
		"GLIBC_TUNABLES=glibc.x=1", "LD_PRELOAD=/tmp/evil.so", "PATH=/tmp/evil/bin", "HOME=/tmp/home",
		"USER=mallory", "LOGNAME=mallory", "XDG_RUNTIME_DIR=/tmp/run", "PWD=/tmp", "MY_VAR=x",
		"TERM=xterm-256color", "LC_ALL=C.UTF-8", "LANG=C", "COLORTERM=truecolor", "API_TOKEN=from-caller",
	}
	secrets := []Secret{{Name: "API_TOKEN", Value: []byte("s3cr3t-value")}, {Name: "DB_PASSWORD", Value: []byte("pa ss=word")}}
	var out, errOut bytes.Buffer
	exit, err := Run(context.Background(), Spec{
		Program:   "/usr/bin/env",
		CallerEnv: caller,
		Secrets:   secrets,
	}, nil, &out, &errOut, nil)
	if err != nil || exit != 0 {
		t.Fatalf("Run = %d, %v; stderr %q", exit, err, errOut.String())
	}
	home, user := account()
	want := map[string]string{
		"PATH":            SystemPath(user),
		"HOME":            home,
		"USER":            user,
		"LOGNAME":         user,
		"XDG_RUNTIME_DIR": runtimeDir,
		"TERM":            "xterm-256color",
		"LC_ALL":          "C.UTF-8",
		"LANG":            "C",
		"COLORTERM":       "truecolor",
		// The stored values, not the caller's, scrubbed on the way out.
		"API_TOKEN":   "[API_TOKEN]",
		"DB_PASSWORD": "[DB_PASSWORD]",
	}
	got := envMap(t, strings.Split(strings.TrimSpace(out.String()), "\n"))
	if !maps.Equal(got, want) {
		t.Fatalf("environment\n got %v\nwant %v", got, want)
	}
}

func TestPassedTakesOnlyPlainNames(t *testing.T) {
	zones := t.TempDir()
	outside := filepath.Join(t.TempDir(), "zone")
	for _, f := range []string{filepath.Join(zones, "Europe", "Berlin"), filepath.Join(zones, "UTC"), outside} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("TZif"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(zones, "Escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(zones, "Folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	saved := zoneDirs
	zoneDirs = []string{zones}
	t.Cleanup(func() { zoneDirs = saved })

	accepted := [][2]string{
		{"TZ", "Europe/Berlin"}, {"TZ", "UTC"},
		{"LANG", "en_GB.UTF-8"}, {"LANG", "C"}, {"LC_ALL", "sr_RS@latin"}, {"LC_TIME", ""},
		{"TERM", "xterm-256color"}, {"TERM", "screen.xterm-256color"}, {"COLORTERM", "truecolor"},
		{"NO_COLOR", "1"}, {"FORCE_COLOR", ""}, {"COLUMNS", "120"},
	}
	refused := [][2]string{
		{"TZ", "/workspace/zone"}, {"TZ", ":Europe/Berlin"}, {"TZ", "Europe/../UTC"}, {"TZ", "./UTC"},
		{"TZ", ".UTC"}, {"TZ", "Escape"}, {"TZ", "Folder"}, {"TZ", "Mars/Olympus"}, {"TZ", "Europe//Berlin"},
		{"TZ", "CET-1CEST,M3.5.0,M10.5.0/3"},
		{"LC_ALL", "/path"}, {"LANG", "../../tmp/x"}, {"LANG", ".hidden"}, {"LC_CTYPE", "en_US.UTF-8/x"},
		{"LC_ALL", "LC_CTYPE=C;LC_TIME=C"}, {"LANG", strings.Repeat("a", maxPlain+1)}, {"LANG", "a\x00b"},
		{"TERM", "../xterm"}, {"TERM", "/tmp/terminfo"}, {"TERM", ""}, {"COLUMNS", "12a"},
		{"lc_all", "C"}, {"HTTPS_PROXY", "x"}, {"TZDIR", "x"}, {"LOCPATH", "x"},
	}
	for _, c := range accepted {
		if !Passed(c[0], c[1]) {
			t.Errorf("%s=%q was dropped", c[0], c[1])
		}
	}
	for _, c := range refused {
		if Passed(c[0], c[1]) {
			t.Errorf("%s=%q was passed", c[0], c[1])
		}
	}
}

func TestRunDropsUnsafeLocaleAndZoneButStillRuns(t *testing.T) {
	zone := filepath.Join(t.TempDir(), "zone")
	if err := os.WriteFile(zone, []byte("TZif"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	exit, err := Run(context.Background(), Spec{
		Program:   "/usr/bin/env",
		CallerEnv: []string{"TZ=" + zone, "LC_ALL=/tmp/locale", "LANG=C.UTF-8"},
	}, nil, &out, &out, nil)
	if err != nil || exit != 0 {
		t.Fatalf("Run = %d, %v", exit, err)
	}
	got := envMap(t, strings.Split(strings.TrimSpace(out.String()), "\n"))
	if _, ok := got["TZ"]; ok {
		t.Errorf("TZ naming a file reached the program: %q", got["TZ"])
	}
	if _, ok := got["LC_ALL"]; ok {
		t.Errorf("LC_ALL naming a folder reached the program: %q", got["LC_ALL"])
	}
	if got["LANG"] != "C.UTF-8" {
		t.Errorf("LANG = %q", got["LANG"])
	}
}

func TestSystemPathAddsOnlyNixDirectoriesThatExist(t *testing.T) {
	present := map[string]bool{"/run/wrappers/bin": true, "/run/current-system/sw/bin": true, "/etc/profiles/per-user/alice/bin": true}
	got := systemPath("alice", func(dir string) bool { return present[dir] })
	want := basePath + ":/run/wrappers/bin:/etc/profiles/per-user/alice/bin:/run/current-system/sw/bin"
	if got != want {
		t.Errorf("NixOS path = %q, want %q", got, want)
	}
	if got := systemPath("alice", func(string) bool { return false }); got != basePath {
		t.Errorf("plain path = %q", got)
	}
	if got := systemPath("../x", func(dir string) bool { return true }); slices.Contains(strings.Split(got, ":"), "/etc/profiles/per-user/../x/bin") {
		t.Errorf("a user name with a slash reached the path: %q", got)
	}
}

func TestRunRefusesSecretKuraSetsItself(t *testing.T) {
	for _, name := range []string{"PATH", "HOME", "USER", "LOGNAME", "XDG_RUNTIME_DIR", "bad-name"} {
		var out bytes.Buffer
		_, err := Run(context.Background(), Spec{
			Program: "/usr/bin/env",
			Secrets: []Secret{{Name: name, Value: []byte("hunter2-secret")}},
		}, nil, &out, &out, nil)
		if err == nil {
			t.Fatalf("secret %s was accepted", name)
		}
		if strings.Contains(err.Error(), "hunter2") || out.Len() != 0 {
			t.Fatalf("secret %s: error %q or output %q leaked or ran", name, err, out.String())
		}
	}
}
