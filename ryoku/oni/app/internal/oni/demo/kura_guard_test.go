package demo

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// waitOf is the seconds a refusal says to wait, 0 when it is not a wait.
func waitOf(err error) int {
	var refusal *wire.Error
	if errors.As(err, &refusal) {
		return refusal.Wait
	}
	return 0
}

func TestWrongPassphrasesCountTogetherAndTheWaitDoubles(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC).UnixMilli())
	startDemo(t, Options{Now: func() time.Time { return time.UnixMilli(clock.Load()) }})
	pass := func(d time.Duration) { clock.Add(d.Milliseconds()) }
	wrong := wire.KuraUnlockArgs{Passphrase: "not the passphrase"}
	right := wire.KuraUnlockArgs{Passphrase: Passphrase}

	// three wrong tries on three connections count as one run of three
	for i := range 3 {
		err := dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, wrong, nil)
		if wire.CodeOf(err) != wire.CodeDenied || waitOf(err) != 0 {
			t.Fatalf("wrong try %d answered %v", i+1, err)
		}
	}
	// the wait has begun: even the right passphrase is refused, with the time left
	err := dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, right, nil)
	if wire.CodeOf(err) != wire.CodeDenied || waitOf(err) != 30 {
		t.Fatalf("during the first wait the right passphrase answered %v", err)
	}
	pass(10 * time.Second)
	err = dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, right, nil)
	if wire.CodeOf(err) != wire.CodeDenied || waitOf(err) != 20 {
		t.Fatalf("ten seconds into the wait the keeper said %v", err)
	}
	pass(21 * time.Second)

	// one more wrong try doubles it
	if err := dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, wrong, nil); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a wrong try after the wait answered %v", err)
	}
	err = dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, right, nil)
	if waitOf(err) != 60 {
		t.Fatalf("the second wait is %v, not a minute", err)
	}

	// each further wrong try doubles it again, up to the ceiling
	for range 8 {
		pass(kuraLongestWait)
		_ = dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, wrong, nil)
	}
	err = dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, right, nil)
	if waitOf(err) != 900 {
		t.Fatalf("the longest wait is %v, not fifteen minutes", err)
	}

	// a right passphrase after the wait clears the count
	pass(kuraLongestWait + time.Second)
	if err := dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, right, nil); err != nil {
		t.Fatalf("the right passphrase after the wait answered %v", err)
	}
	if err := dial(t, wire.SideAdmin).Call(bg, wire.OpKuraLock, wire.Empty{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := dial(t, wire.SideKuraAdmin).Call(bg, wire.OpKuraUnlock, wrong, nil); wire.CodeOf(err) != wire.CodeDenied || waitOf(err) != 0 {
		t.Fatalf("one wrong try after a clear count answered %v", err)
	}
}

func TestKuraFileFactsShowWhileLockedAndChangedClearsOnUnlock(t *testing.T) {
	for _, test := range []struct {
		start       string
		fromBackup  bool
		changed     string
		stillBackup bool
	}{
		{KuraBackup, true, "", true},
		{KuraOther, false, wire.KuraChangedOther, false},
		{KuraOlder, false, wire.KuraChangedOlder, false},
	} {
		t.Run(test.start, func(t *testing.T) {
			startDemo(t, Options{Kura: test.start})
			c := dial(t, wire.SideKuraAdmin)
			var state wire.KuraState
			if err := c.Call(bg, wire.OpKuraState, wire.Empty{}, &state); err != nil {
				t.Fatal(err)
			}
			if !state.Locked || state.FromBackup != test.fromBackup || state.Changed != test.changed {
				t.Fatalf("Kura starts as %+v", state)
			}
			// a field the reply leaves out must not keep the earlier reading
			state = wire.KuraState{}
			if err := c.Call(bg, wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: Passphrase}, &state); err != nil {
				t.Fatal(err)
			}
			if state.Locked || state.Changed != "" || state.FromBackup != test.stillBackup {
				t.Fatalf("Kura opens as %+v", state)
			}
		})
	}
}
