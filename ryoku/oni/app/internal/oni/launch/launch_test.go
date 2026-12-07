package launch

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runtimeFor points the launch at a runtime directory of its own. It is
// short, because a unix socket path is capped.
func runtimeFor(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	return dir
}

func next(t *testing.T, instance *Instance) string {
	t.Helper()
	select {
	case route := <-instance.Routes():
		return route
	case <-time.After(5 * time.Second):
		t.Fatal("the running instance heard no route")
		return ""
	}
}

func TestALaterLaunchHandsItsRouteToTheFirst(t *testing.T) {
	runtimeFor(t)
	first, primary, err := Acquire("overview")
	if err != nil || !primary {
		t.Fatalf("the first launch: primary %v, %v", primary, err)
	}
	defer first.Close()
	for _, route := range []string{"kura/logins", "", "models"} {
		second, primary, err := Acquire(route)
		if err != nil || primary || second != nil {
			t.Fatalf("a later launch with %q: primary %v, %v", route, primary, err)
		}
		if got := next(t, first); got != route {
			t.Fatalf("the first launch heard %q, want %q", got, route)
		}
	}
}

func TestTheNextLaunchIsFirstOnceTheWindowClosed(t *testing.T) {
	dir := runtimeFor(t)
	first, _, err := Acquire("")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	// a window that died left its socket behind; the lock, not the socket, says who is first
	stale, err := net.Listen("unix", filepath.Join(dir, "ryoni-app", "app.sock"))
	if err != nil {
		t.Fatal(err)
	}
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	stale.Close()
	again, primary, err := Acquire("")
	if err != nil || !primary {
		t.Fatalf("the launch after a close: primary %v, %v", primary, err)
	}
	again.Close()
}

func TestARouteThatIsNotALineOfTextIsRefused(t *testing.T) {
	runtimeFor(t)
	for _, route := range []string{"kura\nmodels", "kura\x00", strings.Repeat("a", maxRoute+1), string([]byte{0xff, 0xfe})} {
		if instance, _, err := Acquire(route); err == nil {
			instance.Close()
			t.Fatalf("the route %q was taken", route)
		}
	}
}

func TestTheRunningInstanceIgnoresWhatIsNotARoute(t *testing.T) {
	dir := runtimeFor(t)
	first, _, err := Acquire("")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	conn, err := net.Dial("unix", filepath.Join(dir, "ryoni-app", "app.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("kura\x1b[2J\n")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, _ := conn.Read(make([]byte, 8)); n != 0 {
		t.Fatal("the instance acknowledged a line with control characters")
	}
	select {
	case route := <-first.Routes():
		t.Fatalf("the instance passed on %q", route)
	default:
	}
}

func TestADirectorySomeoneElseCanReachIsRefused(t *testing.T) {
	dir := runtimeFor(t)
	if err := os.Mkdir(filepath.Join(dir, "ryoni-app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if instance, _, err := Acquire(""); err == nil {
		instance.Close()
		t.Fatal("a launch used an instance directory open to other users")
	}
}

func TestWithoutARuntimeDirectoryTheLaunchSaysSo(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	if instance, _, err := Acquire(""); err == nil {
		instance.Close()
		t.Fatal("a launch found an instance directory without XDG_RUNTIME_DIR")
	}
}
