package mobile

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestDisplayOptions(t *testing.T) {
	caps := options{"AvailableSourceTypes": dbus.MakeVariant(uint32(0))}
	if _, err := displayOptions(caps); !errors.Is(err, errNoDisplays) {
		t.Fatal("empty source mask after a picker crash")
	}
	caps["AvailableSourceTypes"] = dbus.MakeVariant(uint32(7))
	for _, modes := range []uint32{0, 1, 2, 5, 7} {
		caps["AvailableCursorModes"] = dbus.MakeVariant(modes)
		options, err := displayOptions(caps)
		if err != nil || options["types"].Value() != uint32(1) || options["multiple"].Value() != false {
			t.Fatal("must request a single display", options, err)
		}
		if got := options["cursor_mode"].Value() == uint32(2); got != (modes&2 != 0) {
			t.Fatal("asked for an unsupported cursor", modes)
		}
	}
	if screenProblem(errNoDisplays) == screenProblem(errChooserCancelled) || screenProblem(errChooserCancelled) == screenProblem(context.DeadlineExceeded) {
		t.Fatal("a broken picker, cancellation and timeout need different instructions")
	}
}

func screenFixture(t *testing.T) *fixture {
	t.Helper()
	f := setup(t)
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "ryoku-hub-stream"), []byte(`#!/bin/sh
printf '\005\000\002\320\000\000\000\005\000\000\000\001\145'
exec /usr/bin/sleep 10
`), 0700); err != nil {
		t.Fatal(err)
	}
	f.server.Close()
	f.view = &screenBridge{Service: f.Service}
	listener, err := f.view.listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	f.server = httptest.NewTLSServer(f.handler())
	t.Cleanup(f.server.Close)
	return f
}

func TestDesktopChooser(t *testing.T) {
	f := screenFixture(t)
	token, id := f.pair()
	other, otherID := f.pair()
	wait := make(chan struct{})
	closed := make(chan struct{})
	var requests atomic.Int32
	f.view.open = func(ctx context.Context, cancel context.CancelFunc) (uint32, *os.File, func(), error) {
		requests.Add(1)
		select {
		case <-ctx.Done():
			return 0, nil, nil, ctx.Err()
		case <-wait:
		}
		file, err := os.Open(os.DevNull)
		return 13, file, func() { close(closed) }, err
	}
	f.command("allow", "screen", "off")
	if err := f.Run([]string{"screen", "choose", id}, io.Discard); err == nil {
		t.Fatal("disabled screen access opened the picker")
	}
	f.command("allow", "screen", "on")
	t.Setenv("LOCK", "locked")
	if err := f.Run([]string{"screen", "choose", id}, io.Discard); err == nil {
		t.Fatal("locked desktop opened the picker")
	}
	t.Setenv("LOCK", "unlocked")
	f.command("screen", "choose", id)
	t.Cleanup(func() { f.view.stop(id) })
	check := func(phase string) {
		t.Helper()
		status := f.command("status", "--kit")["screenSession"].(map[string]any)
		if status["phoneId"] != id || status["phase"] != phase {
			t.Fatalf("wrong session: %v", status)
		}
		if !strings.Contains(f.expect(200, token, "GET", "status", ""), `"screenPhase":"`+phase+`"`) || strings.Contains(f.expect(200, other, "GET", "status", ""), "screenPhase") {
			t.Fatal("phone status was not scoped to the selected device")
		}
	}
	check("choosing")
	f.expect(409, other, "GET", "screen", "")
	f.command("screen", "stop", otherID)
	close(wait)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if v := f.view.status(); v != nil && v.Phase == "ready" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	check("ready")
	req, _ := http.NewRequest("GET", f.server.URL+"/v1/screen", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := f.server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || requests.Load() != 1 || !f.view.active(id) || f.view.active(otherID) {
		t.Fatal("wrong viewer or second chooser", res.StatusCode)
	}
	check("streaming")
	f.expect(409, token, "GET", "screen", "")
	f.command("screen", "stop", id)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("desktop stop did not close the portal")
	}
	if f.view.status() != nil || f.view.active(id) {
		t.Fatal("stale selection")
	}
}

func TestPhoneChooser(t *testing.T) {
	f := screenFixture(t)
	token, id := f.pair()
	f.command("allow", "screen", "on")
	f.view.open = func(context.Context, context.CancelFunc) (uint32, *os.File, func(), error) {
		return 0, nil, nil, errNoDisplays
	}
	msg := f.expect(409, token, "GET", "screen", "")
	if !strings.Contains(msg, screenProblem(errNoDisplays)) {
		t.Fatal(msg)
	}
	info := f.command("status", "--kit")["screenSession"].(map[string]any)
	if info["phoneId"] != id || info["phase"] != "failed" || info["error"] != screenProblem(errNoDisplays) {
		t.Fatalf("failed chooser status: %v", info)
	}
}

func TestPickerRevoked(t *testing.T) {
	f := screenFixture(t)
	_, id := f.pair()
	f.command("allow", "screen", "on")
	done := make(chan struct{})
	f.view.open = func(ctx context.Context, _ context.CancelFunc) (uint32, *os.File, func(), error) {
		defer close(done)
		<-ctx.Done()
		return 0, nil, nil, ctx.Err()
	}
	f.command("screen", "choose", id)
	f.command("revoke", id)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("picker survived unpair")
	}
}
