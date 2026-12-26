package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/testenv"
)

// TestMain runs the package's tests off this machine (see testenv.Run).
func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}

// The usage line is where a person looks for the verbs, and a Zen that carries a
// Ryoku policy needs a documented way back out of it.
func TestUsageNamesEveryBrowserVerb(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = writer
	usage()
	os.Stdout = stdout
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	line := ""
	for _, row := range strings.Split(string(body), "\n") {
		if strings.Contains(row, "firefox|zen") {
			line = strings.TrimSpace(row)
		}
	}
	if !strings.Contains(line, "status|install|remove firefox|zen") {
		t.Fatalf("browser usage line = %q", line)
	}
}

// deploy.sh calls `ryoku apps update` by name when an older ryoku runs it: it is
// the only way a PC gets its apps that has never moved them.
func TestAppsUpdateFetchesTheListAndMovesTheApps(t *testing.T) {
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	for name, body := range map[string]string{
		"pacman":     "#!/bin/sh\necho \"$*\" >>" + calls + "\n[ \"$1\" != -Q ]\n",
		"ryoku-host": "#!/bin/sh\necho \"$*\" >>" + calls + "\n",
		"sudo":       "#!/bin/sh\nexec \"$@\"\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
	args := os.Args
	defer func() { os.Args = args }()
	os.Args = []string{"ryoku", "apps", "update"}
	main()
	if ran, _ := os.ReadFile(calls); !strings.Contains(string(ran), "repo sync") || !strings.Contains(string(ran), "-Q ryofiles") {
		t.Fatalf("`ryoku apps update` ran:\n%s", ran)
	}
}
