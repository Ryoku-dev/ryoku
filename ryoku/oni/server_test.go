package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testListener(t *testing.T, enabled func() bool, idle time.Duration, changes <-chan struct{}) (string, <-chan error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "oni.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { done <- serveListener(ctx, listener, enabled, idle, changes) }()
	return path, done
}

func awaitStop(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("service did not stop")
	}
}
func sendRequest(t *testing.T, conn net.Conn, req request) {
	t.Helper()
	var ready [1]byte
	if _, err := io.ReadFull(conn, ready[:]); err != nil || ready[0] != 1 {
		t.Fatalf("service did not accept connection: %v", err)
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := conn.Write(append(header[:], data...)); err != nil {
		t.Fatal(err)
	}
}

func TestIdleShutdown(t *testing.T) {
	_, done := testListener(t, func() bool { return true }, 100*time.Millisecond, nil)
	awaitStop(t, done)
}

func TestAtomicSettingsReplacementStopsService(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	dir := filepath.Join(config, "ryoku")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "shell.json")
	if err := os.WriteFile(path, []byte(`{"oni":{"on":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	changes, closeWatch, err := watchSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer closeWatch()
	_, done := testListener(t, oniEnabled, time.Minute, changes)
	temp := filepath.Join(dir, "replacement")
	if err := os.WriteFile(temp, []byte(`{"oni":{"on":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temp, path); err != nil {
		t.Fatal(err)
	}
	awaitStop(t, done)
}

func TestLostSettingsWatchStopsService(t *testing.T) {
	changes := make(chan struct{})
	_, done := testListener(t, func() bool { return true }, time.Minute, changes)
	close(changes)
	awaitStop(t, done)
}

func TestDisableClosesIncompleteRequest(t *testing.T) {
	var on atomic.Bool
	on.Store(true)
	changes := make(chan struct{}, 1)
	path, done := testListener(t, on.Load, time.Minute, changes)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var ready [1]byte
	if _, err := io.ReadFull(conn, ready[:]); err != nil || ready[0] != 1 {
		t.Fatalf("service did not become ready: %v", err)
	}
	if _, err := io.WriteString(conn, `{`); err != nil {
		t.Fatal(err)
	}
	on.Store(false)
	changes <- struct{}{}
	awaitStop(t, done)
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("request remained open")
	}
}

func TestDisableCancelsClassification(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "started")
	helper := filepath.Join(dir, "ryoku-hub")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nprintf x > \"$ONI_TEST_MARKER\"\nexec /bin/sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ONI_TEST_MARKER", marker)
	var on atomic.Bool
	on.Store(true)
	changes := make(chan struct{}, 1)
	path, done := testListener(t, on.Load, time.Minute, changes)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sendRequest(t, conn, request{Op: "context", Text: "find settings"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("classification did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	on.Store(false)
	changes <- struct{}{}
	awaitStop(t, done)
}

func TestDisabledContextFailsBeforeStartingService(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out strings.Builder
	err := run([]string{"context"}, failingReader{}, &out)
	if !errors.Is(err, errDisabled) {
		t.Fatalf("got %v", err)
	}
}

func TestIdleConnectionHandoff(t *testing.T) {
	path, done := testListener(t, func() bool { return true }, 100*time.Millisecond, nil)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var ready [1]byte
	if _, err := io.ReadFull(conn, ready[:]); err != nil || ready[0] != 1 {
		t.Fatalf("connection not accepted: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	data := []byte(`{"op":"unknown"}`)
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := conn.Write(append(header[:], data...)); err != nil {
		t.Fatal(err)
	}
	var reply response
	if err := decodeBounded(conn, maxOutput, &reply); err != nil || reply.Error != "unknown Oni operation" {
		t.Fatalf("request lost during idle handoff: %#v, %v", reply, err)
	}
	conn.Close()
	awaitStop(t, done)
}

func TestDisconnectCancelsHelperGroup(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	finished := filepath.Join(dir, "finished")
	helper := "#!/bin/sh\n(/bin/sleep 0.5; printf x > \"$ONI_TEST_FINISHED\") &\nprintf x > \"$ONI_TEST_STARTED\"\nwait\n"
	if err := os.WriteFile(filepath.Join(dir, "ryoku-hub"), []byte(helper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ONI_TEST_STARTED", started)
	t.Setenv("ONI_TEST_FINISHED", finished)
	path, _ := testListener(t, func() bool { return true }, time.Minute, nil)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	sendRequest(t, conn, request{Op: "context", Text: "settings"})
	waitForFile(t, started)
	conn.Close()
	time.Sleep(800 * time.Millisecond)
	if _, err := os.Stat(finished); !os.IsNotExist(err) {
		t.Fatal("helper child survived client disconnect")
	}
}

func TestCancellationFinishesTokenRotation(t *testing.T) {
	for _, mode := range []string{"disable", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			started := filepath.Join(dir, "started")
			terminated := filepath.Join(dir, "terminated")
			release := filepath.Join(dir, "release")
			rotated := filepath.Join(dir, "rotated")
			childReady := filepath.Join(dir, "child-ready")
			childTerminated := filepath.Join(dir, "child-terminated")
			aiFinished := filepath.Join(dir, "ai-finished")
			helper := `#!/bin/sh
trap 'printf x > "$ONI_TEST_TERMINATED"; wait "$child"; exit 0' TERM
(
	trap 'printf x > "$ONI_TEST_CHILD_TERMINATED"; exit 1' TERM
	printf x > "$ONI_TEST_CHILD_READY"
	while [ ! -f "$ONI_TEST_RELEASE" ]; do /bin/sleep 0.01; done
	printf rotated > "$ONI_TEST_ROTATED"
) &
child=$!
while [ ! -f "$ONI_TEST_CHILD_READY" ]; do /bin/sleep 0.01; done
printf x > "$ONI_TEST_STARTED"
wait "$child"
printf x > "$ONI_TEST_AI_FINISHED"
`
			if err := os.WriteFile(filepath.Join(dir, "ryoku-hub"), []byte(helper), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			t.Setenv("ONI_TEST_STARTED", started)
			t.Setenv("ONI_TEST_TERMINATED", terminated)
			t.Setenv("ONI_TEST_RELEASE", release)
			t.Setenv("ONI_TEST_ROTATED", rotated)
			t.Setenv("ONI_TEST_AI_FINISHED", aiFinished)
			t.Setenv("ONI_TEST_CHILD_READY", childReady)
			t.Setenv("ONI_TEST_CHILD_TERMINATED", childTerminated)
			t.Cleanup(func() { _ = os.WriteFile(release, nil, 0600) })
			var on atomic.Bool
			on.Store(true)
			changes := make(chan struct{}, 1)
			path, done := testListener(t, on.Load, time.Minute, changes)
			conn, err := net.Dial("unix", path)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			sendRequest(t, conn, request{Op: "context", Text: "settings"})
			waitForFile(t, started)
			if mode == "disable" {
				on.Store(false)
				changes <- struct{}{}
			} else {
				conn.Close()
			}
			waitForFile(t, terminated)
			if _, err := os.Stat(rotated); !os.IsNotExist(err) {
				t.Fatal("rotation completed before refresh was released")
			}
			if mode == "disable" {
				select {
				case <-done:
					t.Fatal("service exited before token rotation completed")
				default:
				}
			}
			if err := os.WriteFile(release, nil, 0600); err != nil {
				t.Fatal(err)
			}
			waitForFile(t, rotated)
			if mode == "disconnect" {
				changes <- struct{}{}
			}
			awaitStop(t, done)
			if _, err := os.Stat(childTerminated); !os.IsNotExist(err) {
				t.Fatal("token persistence child received SIGTERM")
			}
			if _, err := os.Stat(aiFinished); !os.IsNotExist(err) {
				t.Fatal("classification continued after cancellation")
			}
		})
	}
}

func TestSettingsReplacementCancelsEvenWhenEnabled(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "started")
	helper := "#!/bin/sh\nprintf x > \"$ONI_TEST_MARKER\"\nexec /bin/sleep 30\n"
	if err := os.WriteFile(filepath.Join(dir, "ryoku-hub"), []byte(helper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("ONI_TEST_MARKER", marker)
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	settingsDir := filepath.Join(config, "ryoku")
	if err := os.Mkdir(settingsDir, 0700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(settingsDir, "shell.json")
	if err := os.WriteFile(settings, []byte(`{"oni":{"on":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	changes, closeWatch, err := watchSettings(settingsDir)
	if err != nil {
		t.Fatal(err)
	}
	defer closeWatch()
	path, done := testListener(t, oniEnabled, time.Minute, changes)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sendRequest(t, conn, request{Op: "context", Text: "settings"})
	waitForFile(t, marker)
	for _, on := range []bool{false, true} {
		temp := filepath.Join(settingsDir, "replacement")
		data := []byte(`{"oni":{"on":false}}`)
		if on {
			data = []byte(`{"oni":{"on":true}}`)
		}
		if err := os.WriteFile(temp, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(temp, settings); err != nil {
			t.Fatal(err)
		}
	}
	awaitStop(t, done)
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("helper did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHookDisabledDoesNotReadInput(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out strings.Builder
	if err := run([]string{"harness-hook"}, failingReader{}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("unexpected hook output: %s", out.String())
	}
}

func TestHookRequiresConnectedIntactSkill(t *testing.T) {
	home := t.TempDir()
	config := t.TempDir()
	codex := filepath.Join(home, "custom-codex")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("CODEX_HOME", codex)
	if err := os.MkdirAll(filepath.Join(config, "ryoku"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "ryoku", "shell.json"), []byte(`{"oni":{"on":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := run([]string{"harness-hook"}, failingReader{}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatal("disconnected hook provided context")
	}
	if err := setCodexIntegration(home, true); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{"harness-hook"}, failingReader{}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), filepath.Join(codex, "ryoku-oni", "skill", "SKILL.md")) {
		t.Fatal("connected hook omitted private skill")
	}
	if err := os.Remove(codexSkillFile(home).path); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{"harness-hook"}, failingReader{}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatal("hook provided context without its skill")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { panic("hook read private input") }
func TestBoundedJSON(t *testing.T) {
	for _, input := range []string{`{"text":"a","extra":true}`, `{"text":"a"} {}`, strings.Repeat(" ", maxInput+1), "\xff"} {
		var v struct {
			Text string `json:"text"`
		}
		if err := decodeBounded(strings.NewReader(input), maxInput, &v); err == nil {
			t.Fatalf("accepted invalid input")
		}
	}
}
