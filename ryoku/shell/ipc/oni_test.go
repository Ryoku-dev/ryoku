package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOniCancelInterruptsAction(t *testing.T) {
	started := make(chan struct{})
	service := &oniService{enabled: true, run: func(ctx context.Context, input json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	done := make(chan error, 1)
	go func() { _, err := service.action(json.RawMessage(`{"action":"rewrite","text":"sample"}`)); done <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("action did not start")
	}
	service.cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel result: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("action was not cancelled")
	}
}

func TestOniMasterSwitchStopsRequests(t *testing.T) {
	started := make(chan struct{})
	s := &oniService{enabled: true, run: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	d := &daemon{oni: s}
	d.startOni()
	done := make(chan error, 1)
	go func() {
		_, err := d.callHandler("oni.action")(json.RawMessage(`{"action":"rewrite","text":"test"}`))
		done <- err
	}()
	<-started
	d.syncOniHold([]byte(`{"oni":{"on":false}}`))
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("in-flight action completed after disabling")
		}
	case <-time.After(time.Second):
		t.Fatal("in-flight action was not cancelled")
	}
	for _, name := range []string{"oni.action", "oni.selection", "oni.image.read", "oni.screen.capture", "oni.voice.start", "oni.replace", "oni.copy"} {
		if _, err := d.callHandler(name)(json.RawMessage(`{}`)); err == nil || err.Error() != "Turn on Oni in Settings" {
			t.Fatalf("%s was not disabled: %v", name, err)
		}
	}
	d.syncOniHold([]byte(`{"oni":{"on":true}}`))
	if !s.isEnabled() {
		t.Fatal("Oni did not turn back on")
	}
}

func TestOniOffOnDiscardsOldResult(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	s := &oniService{enabled: true, run: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-release
		return json.RawMessage(`{"result":"old"}`), nil
	}}
	d := &daemon{oni: s}
	d.startOni()
	done := make(chan error, 1)
	go func() {
		_, err := d.callHandler("oni.action")(json.RawMessage(`{"action":"rewrite","text":"test"}`))
		done <- err
	}()
	<-started
	d.syncOniHold([]byte(`{"oni":{"on":false}}`))
	d.syncOniHold([]byte(`{"oni":{"on":true}}`))
	close(release)
	if err := <-done; err == nil {
		t.Fatal("delivered result from before kill switch")
	}
}

func TestOniSelectionDoesNotInvokeInference(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "inference")
	if err := os.WriteFile(filepath.Join(dir, "wl-paste"), []byte("#!/bin/sh\nprintf 'selected text'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ryoku-hub"), []byte("#!/bin/sh\n: > '"+marker+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	d := &daemon{oni: &oniService{enabled: true, run: oniRunBackend}}
	d.startOni()
	result, err := d.callHandler("oni.selection")(json.RawMessage(`{"primary":true}`))
	if err != nil || result.(map[string]string)["text"] != "selected text" {
		t.Fatalf("selection: %v, %v", result, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("inference started when selection opened: %v", err)
	}
}

func TestOniCopyReportsClipboardFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wl-copy"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	d := &daemon{oni: &oniService{enabled: true, run: oniRunBackend}}
	d.startOni()
	if _, err := d.callHandler("oni.copy")(json.RawMessage(`{"text":"generated result"}`)); err == nil || err.Error() != "Could not copy the result" {
		t.Fatalf("clipboard failure: %v", err)
	}
}

func TestOniDoesNotReadOldPrimaryWhenFocusedContextIsUnavailable(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "read-primary")
	if err := os.WriteFile(filepath.Join(dir, "wl-paste"), []byte("#!/bin/sh\n: > '"+marker+"'\nprintf 'old selection'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	d := &daemon{oni: &oniService{enabled: true, run: oniRunBackend}}
	d.startOni()
	_, err := d.callHandler("oni.selection")(json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("unavailable context should be reported")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("read old primary automatically: %v", err)
	}
}

func TestOniBusCancelRunsDuringAction(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "started")
	if err := os.WriteFile(filepath.Join(dir, "ryoku-hub"), []byte("#!/bin/sh\n: > '"+marker+"'\nexec /bin/sleep 10\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	d := &daemon{oni: &oniService{enabled: true, run: oniRunBackend}}
	d.startOni()
	c := shellHello(t, d, map[string]any{"op": "call", "id": 1, "method": "oni.action", "args": map[string]string{"action": "rewrite", "text": "sample"}})
	busWaitFor(t, "Oni action", func() bool { _, err := os.Stat(marker); return err == nil })
	c.send(map[string]any{"op": "call", "id": 2, "method": "oni.cancel"})
	seenCancel, seenAction := false, false
	for range 2 {
		m := c.next()
		switch string(m.ID) {
		case "1":
			seenAction = !m.OK
		case "2":
			seenCancel = m.OK
		}
	}
	if !seenCancel || !seenAction {
		t.Fatalf("cancel=%t, action=%t", seenCancel, seenAction)
	}
}
