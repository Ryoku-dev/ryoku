package agentdesktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Text went into the admin password card: a layer has the keys while the
// compositor still names the window behind it.
func TestNothingMovesWhileAPasswordSurfaceIsOpen(t *testing.T) {
	allowedBox(t)
	began := slowKeyboard(t)
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	dir, _ := agentRuntime()
	mark, lock := filepath.Join(dir, "secure-polkit"), filepath.Join(runtime, "qylock.3.expected")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	held := func(want bool, what string) {
		t.Helper()
		if got := errors.Is(inputBlocked(), errSecure); got != want {
			t.Errorf("%s: input held is %v", what, got)
		}
	}
	held(false, "nothing open")
	write(mark, strconv.Itoa(os.Getpid()))
	held(true, "a card is open")
	if err := typeText(context.Background(), "hunter2"); !errors.Is(err, errSecure) {
		t.Errorf("typed: %v", err)
	}
	if err := pressKey(context.Background(), "enter", 1); !errors.Is(err, errSecure) {
		t.Errorf("pressed: %v", err)
	}
	if _, err := os.Stat(began); err == nil {
		t.Error("the keyboard ran")
	}
	write(mark, "")
	held(true, "a card is just opening")
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	write(mark, strconv.Itoa(dead.Process.Pid))
	held(false, "the shell that opened it died")
	_ = os.Remove(mark)

	token := "0123456789abcdef-test"
	write(lock, token+"\n")
	held(true, "the screen is being locked")
	old := time.Now().Add(-time.Minute)
	_ = os.Chtimes(lock, old, old)
	held(false, "the lock screen died")
	locker := exec.Command("sleep", "20")
	locker.Env = append(os.Environ(), "QYLOCK_PROOF_TOKEN="+token)
	if err := locker.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = locker.Process.Kill(); _ = locker.Wait() })
	held(true, "the screen is locked")
}

// A card that opens halfway ends the typing.
func TestACardThatOpensStopsTheTyping(t *testing.T) {
	allowedBox(t)
	began := slowKeyboard(t)
	dir, _ := agentRuntime()
	go func() {
		for range 100 {
			if _, err := os.Stat(began); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_ = os.WriteFile(filepath.Join(dir, "secure-keyring"), []byte(strconv.Itoa(os.Getpid())), 0o600)
	}()
	if err := typeText(context.Background(), "a long text"); !errors.Is(err, errSecure) {
		t.Errorf("the typing went on: %v", err)
	}
}
