package keeper

import (
	"testing"
	"time"

	"ryoku/oni/wire"
)

func (h *harness) locked(link *client) bool {
	h.t.Helper()
	var st wire.KuraState
	link.call(wire.OpLinkState, wire.Empty{}, nil).decode(h.t, &st)
	return st.Locked
}

func TestEveryLockTrigger(t *testing.T) {
	h := newHarness(t)
	link := h.mustDial(wire.SideLink)

	admin := h.unlock()
	link.call(wire.OpLinkLock, wire.Empty{}, nil)
	if !h.locked(link) {
		t.Fatal("link.lock left Kura open")
	}

	admin = h.unlock()
	admin.call(wire.OpKuraLock, wire.Empty{}, nil)
	if !h.locked(link) {
		t.Fatal("kura.lock left Kura open")
	}

	h.unlock()
	link.call(wire.OpLinkSession, wire.LinkSessionArgs{State: wire.SessionLocked}, nil)
	if !h.locked(link) {
		t.Fatal("a locked screen left Kura open")
	}

	admin = h.unlock()
	opts := wire.KuraOptions{LockOnScreen: false, LockOnSuspend: true}
	admin.call(wire.OpKuraOptionsSet, wire.KuraOptionsSetArgs{Options: opts}, nil).decode(t, &opts)
	link.call(wire.OpLinkSession, wire.LinkSessionArgs{State: wire.SessionLocked}, nil)
	if h.locked(link) {
		t.Fatal("a locked screen locked Kura with that option off")
	}
	link.call(wire.OpLinkSession, wire.LinkSessionArgs{State: wire.SessionSuspending}, nil)
	if !h.locked(link) {
		t.Fatal("a suspend left Kura open")
	}

	admin = h.unlock()
	opts = wire.KuraOptions{LockOnScreen: true, LockOnSuspend: true, IdleMinutes: 5}
	admin.call(wire.OpKuraOptionsSet, wire.KuraOptionsSetArgs{Options: opts}, nil).decode(t, &opts)
	h.clock.Add(4 * time.Minute)
	time.Sleep(50 * time.Millisecond)
	if h.locked(link) {
		t.Fatal("Kura locked before its idle minutes passed")
	}
	h.clock.Add(2 * time.Minute)
	h.waitFor("the idle lock", func() bool { return h.locked(link) })
}

func TestClosingTheControlChannelLocksAndEndsTheKeeper(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	h.ctlConn.Close()
	select {
	case <-h.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the keeper outlived its control channel")
	}
	if v, _ := h.k.current(); v != nil {
		t.Fatal("the keeper ended with Kura open")
	}
}

func TestTheKeeperExitsWhenLockedAndIdle(t *testing.T) {
	h := newHarness(t)
	admin := h.mustDial(wire.SideKuraAdmin)
	h.clock.Add(2 * time.Minute)
	time.Sleep(100 * time.Millisecond)
	h.clock.Add(2 * time.Minute)
	time.Sleep(100 * time.Millisecond)
	select {
	case <-h.done:
		t.Fatal("the keeper exited with an admin connection open")
	default:
	}
	admin.wc.Close()
	h.waitFor("the idle exit", func() bool {
		h.clock.Add(30 * time.Second)
		select {
		case <-h.done:
			return true
		default:
			return false
		}
	})
}
