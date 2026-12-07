package keeper

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	oniclient "ryoku/oni/client"
	"ryoku/oni/wire"
)

// hiddenRole names what a child copy of this test binary does once it has
// made itself undumpable the way the Oni app does.
const hiddenRole = "ONI_KEEPER_TEST_HIDDEN"

func dumpable() uintptr {
	d, _, _ := syscall.RawSyscall(syscall.SYS_PRCTL, 3, 0, 0)
	return d
}

// hiddenChild hides as app/internal/harden does, runs one role and prints
// "ok" or what went wrong.
func hiddenChild(role string) int {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		fmt.Println("could not drop the core limit:", err)
		return 0
	}
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, 4, 0, 0); errno != 0 {
		fmt.Println("could not hide:", errno)
		return 0
	}
	switch role {
	case "reveal":
		fmt.Println(revealedAdmin())
	case "bare":
		fmt.Println(bareAdmin())
	default:
		fmt.Println("unknown role", role)
	}
	return 0
}

func adminConn() (*wire.Conn, error) {
	nc, err := net.Dial("unix", filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "onid", "kura-admin.sock"))
	if err != nil {
		return nil, err
	}
	wc := wire.NewConn(nc)
	_ = wc.SetReadDeadline(time.Now().Add(5 * time.Second))
	return wc, nil
}

// revealedAdmin dials with the client's Reveal around the handshake, then
// asks for the state once hidden again.
func revealedAdmin() string {
	hide := oniclient.Reveal()
	if d := dumpable(); d != 1 {
		hide()
		return fmt.Sprintf("dumpable is %d while revealed", d)
	}
	wc, err := adminConn()
	if err == nil {
		err = wc.ReadReady()
	}
	hide()
	if err != nil {
		return fmt.Sprintf("not admitted: %v", err)
	}
	defer wc.Close()
	if d := dumpable(); d != 0 {
		return fmt.Sprintf("dumpable is %d after the handshake", d)
	}
	req, err := wire.NewRequest(1, wire.OpKuraState, wire.Empty{})
	if err != nil {
		return err.Error()
	}
	if err := wc.WriteMessage(req); err != nil {
		return err.Error()
	}
	m, err := wc.ReadMessage()
	if err != nil {
		return fmt.Sprintf("no reply: %v", err)
	}
	var st wire.KuraState
	if reply, ok := m.(*wire.Reply); !ok || !reply.OK || wire.DecodeArgs(reply.Result, &st) != nil || !st.Running {
		return fmt.Sprintf("reply %+v", m)
	}
	return "ok"
}

// bareAdmin dials without Reveal, as an app built before it did.
func bareAdmin() string {
	wc, err := adminConn()
	if err != nil {
		return err.Error()
	}
	defer wc.Close()
	err = wc.ReadReady()
	var refused *wire.Refusal
	if !errors.As(err, &refused) {
		return fmt.Sprintf("no refusal but %v", err)
	}
	if refused.Err.Code != wire.CodeDenied || refused.Err.Message != hiddenSentence {
		return fmt.Sprintf("refusal %+v", refused.Err)
	}
	return "ok"
}

// The keeper names a hidden program while it reveals itself for the
// handshake and serves it once hidden again; one that dials hidden is told
// why it is refused.
func TestHiddenAdminIsNamedAtAccept(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every process's /proc entry, so nothing is hidden from it")
	}
	h := newHarness(t)
	for _, role := range []string{"reveal", "bare"} {
		t.Run(role, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Env = append(os.Environ(), hiddenRole+"="+role)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("the child failed: %v", err)
			}
			if got := strings.TrimSpace(string(out)); got != "ok" {
				t.Fatalf("the hidden child says %q; the keeper logged %s", got, h.log)
			}
		})
	}
}
