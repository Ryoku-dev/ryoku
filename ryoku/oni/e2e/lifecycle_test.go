package e2e

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// TestLifecycle proves when onid runs: only with the shell's lifeline, on
// the client's knock, until Oni is switched off, until it has been idle for
// its idle time, and until the lifeline closes, which also ends its keeper.
func TestLifecycle(t *testing.T) {
	h := newHome(t, map[string]any{"on": true})

	t.Run("refuses without the lifeline", func(t *testing.T) {
		r := h.run(runOpts{}, filepath.Join(h.bin, "onid"))
		if r.code != 1 || !strings.Contains(r.stderr, "Oni must be started by the Ryoku shell.") {
			t.Fatalf("onid without a lifeline: %s", r)
		}
		r = h.run(runOpts{env: []string{"ONID_LIFELINE_FD=3"}}, filepath.Join(h.bin, "onid"))
		if r.code != 1 || !strings.Contains(r.stderr, "lifeline") {
			t.Fatalf("onid told of a lifeline it does not have: %s", r)
		}
	})

	sh := newShell(t, h)
	sh.startBroker()

	status := func() wire.Status {
		t.Helper()
		r := h.ryoni(runOpts{}, "status")
		if r.code != 0 {
			t.Fatalf("ryoni status: %s", r)
		}
		var st wire.Status
		if err := json.Unmarshal([]byte(r.stdout), &st); err != nil {
			t.Fatalf("ryoni status printed %q: %v", r.stdout, err)
		}
		return st
	}

	t.Run("the client's knock starts onid and status reports it", func(t *testing.T) {
		st := status()
		cmd, _ := sh.running()
		if cmd == nil {
			t.Fatal("ryoni status did not start onid through start.sock")
		}
		if !st.On || st.Version == "" {
			t.Fatalf("status from the running daemon: %+v", st)
		}
		waitFor(t, 5*time.Second, "the link hello", func() bool {
			sh.mu.Lock()
			defer sh.mu.Unlock()
			return len(sh.hellos) == 1
		})
		if sh.hellos[0].Pid != cmd.Process.Pid {
			t.Fatalf("the link hello names pid %d, the shell started %d", sh.hellos[0].Pid, cmd.Process.Pid)
		}
		if sh.starts != 1 {
			t.Fatalf("the shell started onid %d times for one status", sh.starts)
		}
	})

	t.Run("another settings key leaves it running; oni.on false ends it", func(t *testing.T) {
		cmd, _ := sh.running()
		s := h.settings()
		s["oni"].(map[string]any)["voiceCommand"] = false
		s["unrelated"] = map[string]any{"x": 1}
		h.writeSettings(s)
		if _, ended := sh.waitExit(3 * time.Second); ended {
			t.Fatal("onid ended when a key other than oni.on changed")
		}
		r := h.ryoni(runOpts{}, "off")
		if r.code != 0 || strings.TrimSpace(r.stdout) != `{"on":false}` {
			t.Fatalf("ryoni off: %s", r)
		}
		err, ended := sh.waitExit(10 * time.Second)
		if !ended {
			t.Fatal("onid kept running after oni.on turned false")
		}
		if err != nil {
			t.Fatalf("onid ended with %v after Oni was switched off", err)
		}
		if h.alive(cmd.Process.Pid) {
			t.Fatal("onid's process is still there")
		}
		r = h.ryoni(runOpts{}, "status")
		if r.code != 0 || strings.TrimSpace(r.stdout) != `{"on":false}` {
			t.Fatalf("ryoni status with Oni off: %s", r)
		}
	})

	t.Run("with nothing to do it exits after the idle time", func(t *testing.T) {
		if r := h.ryoni(runOpts{}, "on"); r.code != 0 {
			t.Fatalf("ryoni on: %s", r)
		}
		status()
		last := time.Now()
		if cmd, _ := sh.running(); cmd == nil {
			t.Fatal("no onid after ryoni on and status")
		}
		// control.Options.Idle is a seam for in-process tests only; the
		// binary has none, so the full minute is waited out once.
		err, ended := sh.waitExit(90 * time.Second)
		idle := time.Since(last)
		if !ended {
			t.Fatal("onid did not exit within 90 s of its last request")
		}
		if err != nil {
			t.Fatalf("onid ended idle with %v", err)
		}
		if idle < 55*time.Second || idle > 75*time.Second {
			t.Fatalf("onid exited %s after its last request; the idle time is 60 s", idle.Round(time.Second))
		}
		t.Logf("idle exit after %s", idle.Round(time.Second))
	})

	t.Run("closing the lifeline ends onid and its keeper", func(t *testing.T) {
		admin := h.dial(t, wire.SideAdmin)
		var st wire.KuraState
		mustCall(t, admin, wire.OpKuraState, wire.Empty{}, &st)
		cmd, _ := sh.running()
		if !st.Running || st.Pid == 0 || procParent(st.Pid) != cmd.Process.Pid {
			t.Fatalf("Kura's keeper is not a running child of onid %d: %+v", cmd.Process.Pid, st)
		}
		h.track(st.Pid)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		kura, err := client.DialWith(ctx, wire.SideKuraAdmin, nil)
		cancel()
		if err != nil {
			t.Errorf("step failed: the Kura admin side is not reachable while its keeper %d runs: %v", st.Pid, err)
		} else {
			defer kura.Close()
		}
		sh.closeLifeline()
		if _, ended := sh.waitExit(10 * time.Second); !ended {
			t.Fatal("onid kept running after its lifeline closed")
		}
		waitFor(t, 10*time.Second, "the keeper to exit", func() bool { return !h.alive(st.Pid) })
	})
}
