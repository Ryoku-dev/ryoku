package main

import (
	"io"
	"os"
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
