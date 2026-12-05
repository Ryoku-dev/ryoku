package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_RUNTIME_DIR", root)
	toolTestFile(t, filepath.Join(root, "ryoku", "shell.json"), `{"oni":{"fullAccess":false}}`, 0600)
	for _, args := range [][]string{{"desktop", "screenshot"}, {"desktop", "click", "left"}, {"desktop", "type", "hello"}, {"desktop", "action", "0", "Editor", "1", "button", "Save", "click"}} {
		if _, err := executeTool(context.Background(), args); err == nil || !strings.Contains(err.Error(), "approval") {
			t.Fatalf("unapproved desktop operation %q: %v", args, err)
		}
	}
	if _, err := executeTool(context.Background(), []string{"desktop", "status"}); err != nil {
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
	if err := os.WriteFile(filepath.Join(dir, "python3"), []byte("#!/bin/sh\necho 'action unavailable' >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, err := desktopAction(context.Background(), []string{"action", "0", "Editor", "1", "button", "Play", "click"})
	if err == nil || !strings.Contains(err.Error(), "action unavailable") {
		t.Fatalf("expected backend error, got %v", err)
	}
}
