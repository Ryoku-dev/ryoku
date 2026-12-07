package tools

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

func TestDesktopActionApprovalClassification(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		mutates bool
	}{
		{nil, true}, {[]string{"status"}, false}, {[]string{"list"}, false}, {[]string{"tree", "0", "Editor"}, false},
		{[]string{"action"}, true}, {[]string{"text"}, true}, {[]string{"screenshot"}, true}, {[]string{"click"}, true}, {[]string{"future"}, true},
	} {
		if got := desktopActionMutates(tc.args); got != tc.mutates {
			t.Errorf("%v: got %v", tc.args, got)
		}
	}
}

func TestDesktopDispatchRequiresApprovalForCaptureAndInput(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	for _, args := range [][]string{{"desktop", "screenshot"}, {"desktop", "click", "left"}, {"desktop", "type", "hello"}, {"desktop", "action", "0", "Editor", "1", "button", "Save", "click"}} {
		if _, err := Execute(context.Background(), args, Env{}); err == nil || !strings.Contains(err.Error(), "approval") {
			t.Fatalf("unapproved desktop operation %q: %v", args, err)
		}
	}
	if _, err := Execute(context.Background(), []string{"desktop", "status"}, allowAll); err != nil {
		t.Fatalf("read-only desktop status required approval: %v", err)
	}
}

func TestDesktopActionRejectsUnsafePaths(t *testing.T) {
	for _, path := range []string{"", "-1", "1..2", "1/2", strings.Repeat("1.", 16) + "1"} {
		_, err := desktopAction(context.Background(), []string{"tree", "0", "Editor", path})
		if err == nil {
			t.Errorf("accepted path %q", path)
		}
	}
	if _, err := desktopAction(context.Background(), []string{"tree", "-1", "Editor"}); err == nil {
		t.Fatal("accepted negative application index")
	}
}

func TestDesktopActionPassesTextViaStdin(t *testing.T) {
	dir := t.TempDir()
	capture := filepath.Join(dir, "request")
	python := filepath.Join(dir, "python3")
	if err := os.WriteFile(python, []byte("#!/bin/sh\ncat > \"$DESKTOP_TEST_REQUEST\"\nprintf '{\"ok\":true}'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DESKTOP_TEST_REQUEST", capture)
	args := []string{"text", "0", "Editor", "2.1", "text", "Search", "hello 'world'\nnext"}
	result, err := desktopAction(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result, map[string]any{"ok": true}) {
		t.Fatalf("result: %#v", result)
	}
	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, args) {
		t.Fatalf("request: %#v", got)
	}
}

func TestDesktopActionCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := desktopAction(ctx, []string{"list"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestDesktopActionReportsBackendFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	helper := func(stderr string) error {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "python3"), []byte("#!/bin/sh\nprintf '%s\\n' '"+stderr+"' >&2\nexit 1\n"), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := desktopAction(context.Background(), []string{"action", "0", "Editor", "1", "button", "Play", "click"})
		return err
	}
	if err := helper("action unavailable or ambiguous"); err == nil || err.Error() != "action unavailable or ambiguous" {
		t.Fatalf("the helper's own message was lost: %v", err)
	}
	var log strings.Builder
	diagnostics = &log
	t.Cleanup(func() { diagnostics = io.Discard })
	err := helper("[Errno 13] Permission denied: /home/someone/.cache/at-spi/bus")
	if err == nil || strings.Contains(err.Error(), "/home/someone") || wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("raw helper text reached the caller: %v", err)
	}
	if !strings.Contains(log.String(), "/home/someone/.cache/at-spi/bus") {
		t.Fatalf("raw helper text is missing from the log: %q", log.String())
	}
}

// libatspi aborts the interpreter when its bus refuses, so the real helper
// has to notice first: a refusal must come back as a sentence, not a crash.
func TestDesktopActionSaysWhenTheAccessibilityBusRefuses(t *testing.T) {
	probe := exec.Command(desktopPython, "-c", "import gi\ngi.require_version('Atspi', '2.0')\nfrom gi.repository import Atspi, Gio")
	if probe.Run() != nil {
		t.Skip("needs Python with PyGObject and AT-SPI 2")
	}
	t.Setenv("AT_SPI_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "no-bus"))
	_, err := desktopAction(context.Background(), []string{"list"})
	if err == nil || err.Error() != desktopBusDown || wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("a refusing accessibility bus gave %v", err)
	}
}
