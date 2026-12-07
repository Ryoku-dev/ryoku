package client

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// revealRole is set when this test binary runs as a child whose dumpable
// flag may be changed for good.
const revealRole = "ONI_CLIENT_TEST_REVEAL"

func dumpableNow() uintptr {
	d, _, _ := syscall.RawSyscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0)
	return d
}

// TestRevealChild prints the dumpable flag after each step of two
// overlapping reveals, the second hide called twice.
func TestRevealChild(t *testing.T) {
	role := os.Getenv(revealRole)
	if role == "" {
		t.Skip("runs only as the child of TestRevealCountsOverlappingDials")
	}
	if role == "hidden" {
		if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); errno != 0 {
			t.Fatal(errno)
		}
	}
	steps := []int{int(dumpableNow())}
	first := Reveal()
	steps = append(steps, int(dumpableNow()))
	second := Reveal()
	steps = append(steps, int(dumpableNow()))
	first()
	steps = append(steps, int(dumpableNow()))
	first()
	steps = append(steps, int(dumpableNow()))
	second()
	steps = append(steps, int(dumpableNow()))
	fmt.Printf("steps %v\n", steps)
}

func TestRevealCountsOverlappingDials(t *testing.T) {
	for _, tc := range []struct {
		role, want string
	}{
		// hidden until the first reveal, revealed until the last hide
		{"hidden", "[0 1 1 1 1 0]"},
		// a process that never hid itself is left as it is
		{"open", "[1 1 1 1 1 1]"},
	} {
		t.Run(tc.role, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRevealChild$", "-test.v")
			cmd.Env = append(os.Environ(), revealRole+"="+tc.role)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("the child failed: %v\n%s", err, out)
			}
			for _, line := range strings.Split(string(out), "\n") {
				if got, ok := strings.CutPrefix(line, "steps "); ok {
					if got != tc.want {
						t.Fatalf("dumpable went %s, want %s", got, tc.want)
					}
					return
				}
			}
			t.Fatalf("the child printed no steps:\n%s", out)
		})
	}
}

// A server's refusal ends the dial at once with the server's sentence; the
// client neither knocks on start.sock nor waits out the start time.
func TestDialStopsAtARefusal(t *testing.T) {
	dir := runtimeDir(t)
	setStartWait(t, 3*time.Second)
	knocks := fakeStart(t, dir, func(int64) string { return "ok" })
	const sentence = "Oni cannot tell which program this is."
	path, err := SocketPath(wire.SideAdmin)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			_ = wire.NewConn(nc).WriteRefusal(wire.NewError(wire.CodeDenied, sentence))
			nc.Close()
		}
	}()
	began := time.Now()
	_, err = Dial(context.Background(), wire.SideAdmin)
	if wire.CodeOf(err) != wire.CodeDenied || err.Error() != sentence {
		t.Fatalf("Dial = %v, want the refusal", err)
	}
	if took := time.Since(began); took > time.Second {
		t.Fatalf("the refusal took %s", took)
	}
	if n := knocks.Load(); n != 0 {
		t.Fatalf("the client knocked %d times after a refusal", n)
	}
}
