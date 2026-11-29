package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	wm "ryoku-wm"
)

// wmActExit owns the stderr contract: exit 4 is a handled outcome and must be
// silent, while anything else still reaches the caller's log.
func TestWmActExitClassification(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		wantLog  bool
	}{
		{
			name:     "unsupported is quiet",
			err:      fmt.Errorf("%w: %s", wm.ErrUnsupported, wm.ActionConfigReload),
			wantCode: 4,
			wantLog:  false,
		},
		{
			name:     "no provider is still reported",
			err:      wm.ErrNoProvider,
			wantCode: 3,
			wantLog:  true,
		},
		{
			name:     "a real failure is still reported",
			err:      errors.New("provider exploded"),
			wantCode: 1,
			wantLog:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if got := wmActExit(tc.err, &stderr); got != tc.wantCode {
				t.Fatalf("exit = %d, want %d", got, tc.wantCode)
			}
			logged := stderr.String()
			if tc.wantLog && !strings.Contains(logged, tc.err.Error()) {
				t.Errorf("stderr = %q, want it to contain %q", logged, tc.err.Error())
			}
			if !tc.wantLog && logged != "" {
				t.Errorf("stderr = %q, want empty", logged)
			}
		})
	}
}

// TestWmActErrorStreams drives the real cmdWmAct (which os.Exit s) through a
// helper process. The fake provider advertises no configReload, like niri, so
// the action returns the same handled ErrUnsupported that leaks into session
// logs today. A second case fails the caps probe to prove real errors stay.
func TestWmActErrorStreams(t *testing.T) {
	if action := os.Getenv("RYOKU_TEST_WM_ACT"); action != "" {
		cmdWmAct([]string{action})
		return
	}

	const noReload = `#!/bin/sh
if [ "${1:-}" = caps ]; then
  printf '%s' '{"name":"testwm","supports":[]}'
  exit 0
fi
exit 0
`
	const brokenCaps = `#!/bin/sh
if [ "${1:-}" = caps ]; then
  echo "provider down" >&2
  exit 1
fi
exit 0
`
	tests := []struct {
		name       string
		provider   string
		wantCode   int
		wantErrSub string
	}{
		{name: "unsupported is silent", provider: noReload, wantCode: 4, wantErrSub: ""},
		{name: "real failure is reported", provider: brokenCaps, wantCode: 1, wantErrSub: "provider down"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			prov := filepath.Join(dir, "ryoku-wm-testwm")
			if err := os.WriteFile(prov, []byte(tc.provider), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestWmActErrorStreams$")
			cmd.Env = append(os.Environ(),
				"RYOKU_TEST_WM_ACT=config.reload",
				"RYOKU_WM=testwm",
				"RYOKU_WM_CALL_TIMEOUT=",
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("run = %v (stderr %q), want an exit error", err, stderr.String())
			}
			if got := exitErr.ExitCode(); got != tc.wantCode {
				t.Errorf("exit = %d, want %d (stderr %q)", got, tc.wantCode, stderr.String())
			}
			if tc.wantErrSub == "" {
				if got := stderr.String(); got != "" {
					t.Errorf("stderr = %q, want empty", got)
				}
			} else if got := stderr.String(); !strings.Contains(got, tc.wantErrSub) {
				t.Errorf("stderr = %q, want it to contain %q", got, tc.wantErrSub)
			}
			if got := stdout.String(); got != "" {
				t.Errorf("stdout = %q, want empty", got)
			}
		})
	}
}
