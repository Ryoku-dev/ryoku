package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// hiddenRole names what a child copy of this test binary does once it has
// made itself undumpable the way the Oni app does.
const hiddenRole = "ONID_CONTROL_TEST_HIDDEN"

// hideLikeTheApp is what app/internal/harden does first thing: no core,
// not dumpable.
func hideLikeTheApp() error {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		return err
	}
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, 4, 0, 0); errno != 0 {
		return errno
	}
	return nil
}

func dumpable() uintptr {
	d, _, _ := syscall.RawSyscall(syscall.SYS_PRCTL, 3, 0, 0)
	return d
}

// hiddenChild runs one role and prints a line the parent reads: "ok", or
// what went wrong.
func hiddenChild(role string) int {
	if err := hideLikeTheApp(); err != nil {
		fmt.Println("could not hide:", err)
		return 0
	}
	client.DaemonPath = os.Executable
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	switch role {
	case "reveal":
		fmt.Println(revealAndAct(ctx))
	case "bare":
		fmt.Println(dialBare())
	default:
		fmt.Println("unknown role", role)
	}
	return 0
}

// revealAndAct dials the admin side twice at once, as the app's link and
// command connections do, then acts as the person on each while hidden.
func revealAndAct(ctx context.Context) string {
	conns := make([]*client.Conn, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range conns {
		wg.Go(func() { conns[i], errs[i] = client.Dial(ctx, wire.SideAdmin) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return fmt.Sprintf("dial %d: %v", i, err)
		}
		defer conns[i].Close()
	}
	if d := dumpable(); d != 0 {
		return fmt.Sprintf("dumpable is %d after the dials", d)
	}
	for i, c := range conns {
		args := wire.SettingsPatchArgs{Key: wire.SettingFullAccess, Value: json.RawMessage("true")}
		if err := c.Call(ctx, wire.OpSettingsPatch, args, nil); err != nil {
			return fmt.Sprintf("person op on connection %d: %v", i, err)
		}
	}
	if d := dumpable(); d != 0 {
		return fmt.Sprintf("dumpable is %d after the calls", d)
	}
	return "ok"
}

// dialBare connects without client.Reveal, as an app built before it did.
func dialBare() string {
	path, err := client.SocketPath(wire.SideAdmin)
	if err != nil {
		return err.Error()
	}
	nc, err := net.Dial("unix", path)
	if err != nil {
		return err.Error()
	}
	defer nc.Close()
	wc := wire.NewConn(nc)
	_ = wc.SetReadDeadline(time.Now().Add(5 * time.Second))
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

// A process hidden as the Oni app hides itself is named at accept while it
// reveals itself for the dial, keeps its standing as the app once hidden
// again, and is refused with a sentence when it dials without revealing.
func TestHiddenAppIsNamedAtAccept(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every process's /proc entry, so nothing is hidden from it")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		role, logged string
	}{
		{"reveal", ""},
		{"bare", "whose program it cannot read"},
	} {
		t.Run(tc.role, func(t *testing.T) {
			home(t, nil)
			r := start(t, func(o *Options) { o.AppPath = self })
			cmd := exec.Command(self, "-test.run=^$")
			cmd.Env = append(os.Environ(), hiddenRole+"="+tc.role)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("the child failed: %v", err)
			}
			if got := strings.TrimSpace(string(out)); got != "ok" {
				t.Fatalf("the hidden child says %q", got)
			}
			log := r.opts.Log.(*testLog).String()
			if tc.logged == "" && strings.Contains(log, "refused process") || tc.logged != "" && !strings.Contains(log, tc.logged) {
				t.Fatalf("onid logged %q", log)
			}
		})
	}
}
