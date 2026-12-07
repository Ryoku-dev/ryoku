package client

import (
	"bufio"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// silent listens on side's socket, sends the ready byte, and reports how
// many bytes the client wrote before it hung up.
func silent(t *testing.T, side wire.Side) <-chan int {
	t.Helper()
	path, err := SocketPath(side)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got := make(chan int, 1)
	go func() {
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		defer nc.Close()
		_, _ = nc.Write([]byte{wire.Ready})
		_ = nc.SetReadDeadline(time.Now().Add(5 * time.Second))
		b, _ := io.ReadAll(nc)
		got <- len(b)
	}()
	return got
}

func wantNothingSent(t *testing.T, got <-chan int) {
	t.Helper()
	select {
	case n := <-got:
		if n != 0 {
			t.Fatalf("the listener received %d bytes", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the client never hung up")
	}
}

func otherFile(t *testing.T) func() (string, error) {
	path := filepath.Join(t.TempDir(), "onid")
	if err := os.WriteFile(path, []byte("not the daemon"), 0o755); err != nil {
		t.Fatal(err)
	}
	return func() (string, error) { return path, nil }
}

func TestAdminRefusesListenerThatIsNotOnid(t *testing.T) {
	dir := runtimeDir(t)
	expectDaemon(t, otherFile(t))
	starts := fakeStart(t, dir, func(int64) string { return "ok" })
	got := silent(t, wire.SideAdmin)
	_, err := Dial(t.Context(), wire.SideAdmin)
	if wire.CodeOf(err) != wire.CodeDenied || err.Error() != impostor {
		t.Fatalf("got %v", err)
	}
	wantNothingSent(t, got)
	if starts.Load() != 0 {
		t.Fatalf("%d start requests after a refusal, want 0", starts.Load())
	}
}

func TestAgentChecksOnlyTheUser(t *testing.T) {
	runtimeDir(t)
	expectDaemon(t, otherFile(t))
	serve(t, wire.SideAgent, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
		return ok(req.ID, wire.Text{Text: "ok"})
	}))
	conn, err := Dial(t.Context(), wire.SideAgent)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Call(t.Context(), wire.OpAsk, wire.Text{Text: "hi"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestDialWithRefusingAdmitSendsNothing(t *testing.T) {
	runtimeDir(t)
	got := silent(t, wire.SideAgent)
	no := errors.New("not this one")
	_, err := DialWith(t.Context(), wire.SideAgent, func(*net.UnixConn) error { return no })
	if !errors.Is(err, no) {
		t.Fatalf("got %v", err)
	}
	wantNothingSent(t, got)
}

func TestKeeperPidAdmit(t *testing.T) {
	for name, pid := range map[string]int{"other": os.Getpid() + 1, "none": 0} {
		t.Run(name, func(t *testing.T) {
			runtimeDir(t)
			serve(t, wire.SideAdmin, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
				return ok(req.ID, wire.KuraState{Exists: true, Running: true, Pid: pid})
			}))
			got := silent(t, wire.SideKuraAdmin)
			_, err := Dial(t.Context(), wire.SideKuraAdmin)
			if wire.CodeOf(err) != wire.CodeDenied || err.Error() != impostor {
				t.Fatalf("got %v", err)
			}
			wantNothingSent(t, got)
		})
	}
}

// TestHelperDaemon is the body of a separate onid process for the test
// below; it does nothing in a normal run.
func TestHelperDaemon(t *testing.T) {
	path := os.Getenv("ONI_CLIENT_TEST_SOCKET")
	if path == "" {
		return
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		os.Exit(2)
	}
	os.Stdout.WriteString("listening\n")
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}()
	for {
		nc, err := ln.Accept()
		if err != nil {
			os.Exit(0)
		}
		c := wire.NewConn(nc)
		if c.WriteReady() == nil {
			go requests(statusServer)(c)
		}
	}
}

// An update replaces onid's file while the old daemon keeps running; the
// old daemon's link then names the path marked deleted.
func TestAdminAdmitsDaemonWhoseFileWasReplaced(t *testing.T) {
	runtimeDir(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	onid := filepath.Join(t.TempDir(), "onid")
	if err := os.WriteFile(onid, data, 0o755); err != nil {
		t.Fatal(err)
	}
	socket, err := SocketPath(wire.SideAdmin)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(onid, "-test.run=^TestHelperDaemon$")
	cmd.Env = append(os.Environ(), "ONI_CLIENT_TEST_SOCKET="+socket)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stdin.Close()
		_ = cmd.Wait()
	})
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "listening\n" {
		t.Fatalf("helper said %q, %v", line, err)
	}

	expectDaemon(t, func() (string, error) { return onid, nil })
	dialStatus := func() error {
		conn, err := Dial(t.Context(), wire.SideAdmin)
		if err != nil {
			return err
		}
		defer conn.Close()
		return conn.Call(t.Context(), wire.OpStatus, nil, nil)
	}
	if err := dialStatus(); err != nil {
		t.Fatalf("the daemon started from the expected file: %v", err)
	}

	if err := os.Remove(onid); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(onid, []byte("the updated daemon"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := dialStatus(); err != nil {
		t.Fatalf("the daemon whose file was replaced: %v", err)
	}

	expectDaemon(t, otherFile(t))
	if err := dialStatus(); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a daemon started from another file: got %v", err)
	}
}
