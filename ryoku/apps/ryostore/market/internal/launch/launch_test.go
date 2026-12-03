package launch

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func privateRuntime(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", dir)
	return dir
}

func next(t *testing.T, i *Instance) string {
	t.Helper()
	select {
	case s, ok := <-i.Sections():
		if !ok {
			t.Fatal("sections closed")
		}
		return s
	case <-time.After(2 * time.Second):
		t.Fatal("section delivery timed out")
		return ""
	}
}

func TestDeliveryBeforeConsumerStarts(t *testing.T) {
	privateRuntime(t)
	i, primary, err := Acquire("discover")
	if err != nil || !primary {
		t.Fatalf("primary = %v, err = %v", primary, err)
	}
	defer i.Close()
	for _, section := range []string{"profiles", "barstyles", "rices"} {
		other, primary, err := Acquire(section)
		if err != nil || primary || other != nil {
			t.Fatalf("secondary = %v, %v, %v", other, primary, err)
		}
	}
	for _, want := range []string{"discover", "profiles", "barstyles", "rices"} {
		if got := next(t, i); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestConcurrentStartup(t *testing.T) {
	privateRuntime(t)
	const n = 16
	type result struct {
		i       *Instance
		primary bool
		err     error
	}
	results := make(chan result, n)
	var start sync.WaitGroup
	start.Add(1)
	for j := range n {
		go func(j int) { start.Wait(); i, p, err := Acquire(fmt.Sprint(j)); results <- result{i, p, err} }(j)
	}
	start.Done()
	var inst *Instance
	for range n {
		r := <-results
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.primary {
			if inst != nil {
				t.Fatal("multiple primaries")
			}
			inst = r.i
		}
	}
	if inst == nil {
		t.Fatal("no primary")
	}
	defer inst.Close()
	seen := map[string]bool{}
	for range n {
		seen[next(t, inst)] = true
	}
	for j := range n {
		if !seen[fmt.Sprint(j)] {
			t.Fatalf("request %d lost: %v", j, seen)
		}
	}
}

func TestStaleSocketAndCleanup(t *testing.T) {
	dir := privateRuntime(t)
	folder := filepath.Join(dir, "ryomarket")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "market.sock")
	old, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	old.SetUnlinkOnClose(false)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	i, primary, err := Acquire("library")
	if err != nil || !primary {
		t.Fatalf("primary = %v, err = %v", primary, err)
	}
	if got := next(t, i); got != "library" {
		t.Fatal(got)
	}
	if err := i.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("socket remains: %v", err)
	}
	i, primary, err = Acquire("rices")
	if err != nil || !primary {
		t.Fatalf("reacquire: %v, %v", primary, err)
	}
	defer i.Close()
	if got := next(t, i); got != "rices" {
		t.Fatal(got)
	}
}

func TestDoesNotRemoveNonSocketAtSocketPath(t *testing.T) {
	dir := privateRuntime(t)
	folder := filepath.Join(dir, "ryomarket")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "market.sock")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Acquire("library"); err == nil {
		t.Fatal("accepted a regular file as a stale socket")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "keep" {
		t.Fatalf("socket path modified: %q, %v", data, err)
	}
}

func TestSendFailsWithoutReceiver(t *testing.T) {
	path := filepath.Join(privateRuntime(t), "missing.sock")
	if err := send(path, "library", time.Now().Add(time.Second)); err == nil {
		t.Fatal("delivery succeeded without a receiver")
	}
}

func TestRejectsInsecurePathsAndInvalidSections(t *testing.T) {
	dir := privateRuntime(t)
	for _, s := range []string{strings.Repeat("a", maxSection+1), "bad\x00section", "\xff"} {
		if _, _, err := Acquire(s); err == nil {
			t.Fatalf("accepted invalid section %q", s)
		}
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Acquire("library"); err == nil {
		t.Fatal("accepted public runtime directory")
	}
}

func TestRejectsMalformedSocketRequests(t *testing.T) {
	dir := privateRuntime(t)
	i, primary, err := Acquire("initial")
	if err != nil || !primary {
		t.Fatalf("primary = %v, err = %v", primary, err)
	}
	defer i.Close()
	path := filepath.Join(dir, "ryomarket", "market.sock")
	for _, data := range [][]byte{{0, 0, 0, 1, 0xff}, {0, 0, 0, 1, 0}, {0, 0, 0x20, 0}} {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write(data); err != nil {
			t.Fatal(err)
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		var ack [1]byte
		if _, err := conn.Read(ack[:]); err == nil {
			t.Fatal("malformed request acknowledged")
		}
		conn.Close()
	}
	if got := next(t, i); got != "initial" {
		t.Fatal(got)
	}
	select {
	case s := <-i.Sections():
		t.Fatalf("unexpected request %q", s)
	default:
	}
}
