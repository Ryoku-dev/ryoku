// Package e2e runs the real onid, ryoni and harness programs together the
// way the desktop does, each scenario in a throwaway home under the
// directory ONI_E2E names. Without ONI_E2E every test is skipped.
package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// scratch is this run's directory under ONI_E2E; bin holds the programs
// built for it.
var scratch, bin string

func TestMain(m *testing.M) {
	root := os.Getenv("ONI_E2E")
	if root == "" {
		os.Exit(m.Run())
	}
	code, err := prepare(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e:", err)
		os.Exit(1)
	}
	if code == 0 {
		code = m.Run()
	}
	os.Exit(code)
}

// prepare makes the run directory and builds onid, ryoni, the prompt
// stand-in as ryoni-app and, when the compilers are there, the input
// helpers.
func prepare(root string) (int, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return 1, err
	}
	dir, err := os.MkdirTemp(root, "run-")
	if err != nil {
		return 1, err
	}
	scratch = dir
	bin = filepath.Join(dir, "bin")
	module, err := filepath.Abs("..")
	if err != nil {
		return 1, err
	}
	builds := [][]string{
		{"go", "build", "-o", filepath.Join(bin, "onid"), "./cmd/onid"},
		{"go", "build", "-o", filepath.Join(bin, "ryoni"), "./cmd/ryoni"},
		{"go", "build", "-o", filepath.Join(bin, "ryoni-app"), "./e2e/standin"},
	}
	for _, args := range builds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = module
		if out, err := cmd.CombinedOutput(); err != nil {
			return 1, fmt.Errorf("%v: %v\n%s", args, err, out)
		}
	}
	helpers := exec.Command("sh", filepath.Join(module, "wayland", "build.sh"), bin)
	if out, err := helpers.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "e2e: the input helpers were not built, which no scenario here needs: %v\n%s", err, out)
	}
	return 0, nil
}

// needRun skips a test when ONI_E2E is not set.
func needRun(t *testing.T) {
	t.Helper()
	if scratch == "" {
		t.Skip("set ONI_E2E to a scratch directory to run the end-to-end tests")
	}
}
