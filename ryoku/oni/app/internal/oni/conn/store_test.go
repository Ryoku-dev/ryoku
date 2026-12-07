package conn

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// pair is a store linked to a demo daemon in a runtime directory of its own.
type pair struct {
	t     *testing.T
	demo  *demo.Daemon
	store *Store
}

func newPair(t *testing.T, options demo.Options) *pair {
	t.Helper()
	// short: a unix socket path is capped
	dir, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	options.Dir = dir
	d, err := demo.Start(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	store := New(Options{
		TurnOn: d.TurnOn, TurnOff: d.TurnOff,
		RetryMin: 5 * time.Millisecond, RetryMax: 20 * time.Millisecond, OffPoll: 20 * time.Millisecond,
	})
	store.Start()
	t.Cleanup(store.Close)
	return &pair{t: t, demo: d, store: store}
}

// until runs posted results, as a window's frames do, until the state fits.
func (p *pair) until(what string, fits func(Snapshot) bool) Snapshot {
	p.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		p.store.Drain()
		snap := p.store.Snapshot()
		if fits(snap) {
			return snap
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("never happened: %s (phase %d, problem %q)", what, snap.Phase, snap.Problem)
		}
		time.Sleep(time.Millisecond)
	}
}

func (p *pair) ready() Snapshot {
	p.t.Helper()
	return p.until("the store is ready", func(s Snapshot) bool { return s.Phase == Ready })
}

// answer waits for a call's result, which arrives through Drain.
func answer[R any](p *pair, call func(done func(R, error))) (R, error) {
	p.t.Helper()
	var result R
	var failure error
	arrived := false
	call(func(r R, err error) { result, failure, arrived = r, err, true })
	p.until("the call answers", func(Snapshot) bool { return arrived })
	return result, failure
}

// outcome is answer for a call that returns only whether it worked.
func outcome(p *pair, call func(done func(error))) error {
	p.t.Helper()
	_, err := answer(p, func(done func(struct{}, error)) { call(func(err error) { done(struct{}{}, err) }) })
	return err
}

func TestTheStoreFillsFromTheDaemonOnceReady(t *testing.T) {
	p := newPair(t, demo.Options{})
	snap := p.ready()
	if !snap.Loaded || snap.Problem != "" {
		t.Fatalf("a ready store is loaded %v with problem %q", snap.Loaded, snap.Problem)
	}
	if len(snap.Harnesses) != 5 || snap.Selected != "omp" || snap.Status.Harness.ID != "omp" {
		t.Fatalf("harnesses: %d listed, %q selected, %q in the status", len(snap.Harnesses), snap.Selected, snap.Status.Harness.ID)
	}
	if !snap.Gate.On || snap.Gate.Port != 4102 {
		t.Fatalf("the Gate reads on %v at port %d", snap.Gate.On, snap.Gate.Port)
	}
	if !snap.Kura.Exists || !snap.Kura.Locked || snap.KuraOpen {
		t.Fatalf("Kura reads %+v, open %v", snap.Kura, snap.KuraOpen)
	}
	if len(snap.Pending) != 6 || len(snap.Activity) == 0 || len(snap.Requests) == 0 {
		t.Fatalf("%d approvals wait, %d activity entries, %d requests", len(snap.Pending), len(snap.Activity), len(snap.Requests))
	}
	for i := 1; i < len(snap.Activity); i++ {
		if snap.Activity[i].Time > snap.Activity[i-1].Time {
			t.Fatalf("the activity is not newest first at entry %d", i)
		}
	}
}

func TestEventsKeepTheStoreCurrent(t *testing.T) {
	p := newPair(t, demo.Options{})
	snap := p.ready()
	target := snap.Pending[0].ID
	if err := outcome(p, func(done func(error)) { p.store.ApprovalsAnswer(target, wire.VerdictDeny, done) }); err != nil {
		t.Fatal(err)
	}
	// nobody fetched the list again: the daemon's event is what removes it
	after := p.until("the answered approval leaves", func(s Snapshot) bool { return len(s.Pending) == len(snap.Pending)-1 })
	for _, approval := range after.Pending {
		if approval.ID == target {
			t.Fatal("the answered approval still waits")
		}
	}

	if err := outcome(p, func(done func(error)) { p.store.HarnessSelect("claude", func(_ wire.Harness, err error) { done(err) }) }); err != nil {
		t.Fatal(err)
	}
	p.until("the selection follows", func(s Snapshot) bool { return s.Selected == "claude" && s.Status.Harness.ID == "claude" })
}

func TestACallFailsWithTheDaemonsOwnCode(t *testing.T) {
	p := newPair(t, demo.Options{})
	p.ready()
	err := outcome(p, func(done func(error)) { p.store.HarnessSelect("nobody", func(_ wire.Harness, err error) { done(err) }) })
	if wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("selecting a harness that is not registered answered %v", err)
	}
}

func TestSwitchingOffAndOnFollowsTheDaemon(t *testing.T) {
	p := newPair(t, demo.Options{})
	first := p.ready()
	if first.Link != 1 {
		t.Fatalf("the first connection counts as %d", first.Link)
	}
	if err := outcome(p, func(done func(error)) { p.store.SetOn(false, done) }); err != nil {
		t.Fatal(err)
	}
	off := p.until("the store reads off", func(s Snapshot) bool { return s.Phase == Off && !s.Switching })
	if off.Loaded || off.KuraOpen {
		t.Fatalf("an off store still claims data (loaded %v, Kura open %v)", off.Loaded, off.KuraOpen)
	}
	// off holds: it is a state the store rests in, not a loss it retries out of
	time.Sleep(100 * time.Millisecond)
	if snap := p.store.Snapshot(); snap.Phase != Off || snap.Problem != "" {
		t.Fatalf("an off Oni became phase %d with problem %q", snap.Phase, snap.Problem)
	}
	if err := outcome(p, func(done func(error)) { p.store.SetOn(true, done) }); err != nil {
		t.Fatal(err)
	}
	on := p.until("the store is ready again", func(s Snapshot) bool { return s.Phase == Ready && !s.Switching })
	if on.Link != first.Link+1 {
		t.Fatalf("the connection count went from %d to %d over one off and on", first.Link, on.Link)
	}
	if !on.Loaded || len(on.Harnesses) != 5 {
		t.Fatalf("the store came back loaded %v with %d harnesses", on.Loaded, len(on.Harnesses))
	}
}

func TestStartingAgainstAnOffOniIsAStateNotAFault(t *testing.T) {
	p := newPair(t, demo.Options{Off: true})
	snap := p.until("the store reads off", func(s Snapshot) bool { return s.Phase == Off })
	if snap.Problem != "" || snap.Loaded {
		t.Fatalf("off reads as problem %q, loaded %v", snap.Problem, snap.Loaded)
	}
	if err := outcome(p, func(done func(error)) { p.store.SetOn(true, done) }); err != nil {
		t.Fatal(err)
	}
	p.ready()
}

func TestALostDaemonKeepsTheDataAndTheLinkReturns(t *testing.T) {
	p := newPair(t, demo.Options{})
	before := p.ready()
	p.demo.Crash()
	lost := p.until("the link is lost", func(s Snapshot) bool { return s.Phase == Lost })
	if lost.Problem == "" {
		t.Fatal("a lost link has nothing to say")
	}
	if !lost.Loaded || len(lost.Harnesses) != len(before.Harnesses) || len(lost.Activity) != len(before.Activity) {
		t.Fatal("the pages lost their data with the link")
	}
	err := outcome(p, func(done func(error)) { p.store.HarnessSelect("claude", func(_ wire.Harness, err error) { done(err) }) })
	if wire.CodeOf(err) != wire.CodeUnavailable || err.Error() != "Oni is not connected right now." {
		t.Fatalf("a call across a lost link answered %v", err)
	}
	// an op with a connection of its own, and one for the keeper, would wait out a dial; they are told at once too
	began := time.Now()
	_, err = answer(p, func(done func(wire.HarnessTestResult, error)) { p.store.HarnessTest("omp", nil, done) })
	if err == nil || err.Error() != "Oni is not connected right now." {
		t.Fatalf("a streamed op across a lost link answered %v", err)
	}
	_, err = answer(p, func(done func(wire.KuraItemsResult, error)) { p.store.KuraItems(wire.KuraItemsArgs{}, done) })
	if err == nil || err.Error() != "Oni is not connected right now." {
		t.Fatalf("a Kura op across a lost link answered %v", err)
	}
	if waited := time.Since(began); waited > time.Second {
		t.Fatalf("ops across a lost link took %v to fail", waited)
	}
	if err := p.demo.TurnOn(context.Background()); err != nil {
		t.Fatal(err)
	}
	back := p.ready()
	if back.Link != before.Link+1 {
		t.Fatalf("the connection count went from %d to %d over one loss", before.Link, back.Link)
	}
	if back.Problem != "" {
		t.Fatalf("the problem %q outlived the loss", back.Problem)
	}
	if err := outcome(p, func(done func(error)) { p.store.HarnessSelect("claude", func(_ wire.Harness, err error) { done(err) }) }); err != nil {
		t.Fatalf("a call after the link returned: %v", err)
	}
}

func TestKuraAnswersOnlyTheConnectionThatProvedThePassphrase(t *testing.T) {
	p := newPair(t, demo.Options{})
	p.ready()
	items := func() (wire.KuraItemsResult, error) {
		return answer(p, func(done func(wire.KuraItemsResult, error)) { p.store.KuraItems(wire.KuraItemsArgs{}, done) })
	}
	if _, err := items(); wire.CodeOf(err) != wire.CodeLocked && wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("an unproved connection was answered: %v", err)
	}
	// the state is the one thing anyone may ask
	if state, err := answer(p, p.store.KuraState); err != nil || !state.Locked {
		t.Fatalf("kura.state on an unproved connection: %+v, %v", state, err)
	}

	if err := outcome(p, func(done func(error)) { p.store.KuraUnlock("not the passphrase", "", done) }); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a wrong passphrase answered %v", err)
	}
	if p.store.Snapshot().KuraOpen {
		t.Fatal("a wrong passphrase left the connection proved")
	}

	if err := outcome(p, func(done func(error)) { p.store.KuraUnlock(demo.Passphrase, "", done) }); err != nil {
		t.Fatal(err)
	}
	p.until("the unlock shows", func(s Snapshot) bool { return s.KuraOpen && !s.Kura.Locked })
	listed, err := items()
	if err != nil || len(listed.Items) == 0 {
		t.Fatalf("a proved connection lists %d items, %v", len(listed.Items), err)
	}

	if err := outcome(p, p.store.KuraLock); err != nil {
		t.Fatal(err)
	}
	p.until("the lock shows", func(s Snapshot) bool { return !s.KuraOpen && s.Kura.Locked })
	if _, err := items(); wire.CodeOf(err) != wire.CodeLocked && wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a locked Kura still answered: %v", err)
	}
}

func TestProofDiesWithTheDaemon(t *testing.T) {
	p := newPair(t, demo.Options{})
	p.ready()
	if err := outcome(p, func(done func(error)) { p.store.KuraUnlock(demo.Passphrase, "", done) }); err != nil {
		t.Fatal(err)
	}
	p.until("the unlock shows", func(s Snapshot) bool { return s.KuraOpen })
	if err := outcome(p, func(done func(error)) { p.store.SetOn(false, done) }); err != nil {
		t.Fatal(err)
	}
	p.until("the store reads off", func(s Snapshot) bool { return s.Phase == Off && !s.KuraOpen })
	if err := outcome(p, func(done func(error)) { p.store.SetOn(true, done) }); err != nil {
		t.Fatal(err)
	}
	back := p.ready()
	if back.KuraOpen || !back.Kura.Locked {
		t.Fatalf("Kura came back open %v, locked %v", back.KuraOpen, back.Kura.Locked)
	}
}

func TestAStreamedCallHandsOverItsStepsThenItsResult(t *testing.T) {
	p := newPair(t, demo.Options{})
	p.ready()
	var steps []string
	result, err := answer(p, func(done func(wire.HarnessTestResult, error)) {
		p.store.HarnessTest("omp", func(step string) { steps = append(steps, step) }, done)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) == 0 {
		t.Fatal("the test reported no step before its result")
	}
	if !result.OK {
		t.Fatalf("the demo's selected harness failed its test: %+v", result)
	}
}

// frames counts the frames a store asks for once it has come to a state.
func frames(t *testing.T, options Options, rest Phase) int32 {
	t.Helper()
	var asked atomic.Int32
	options.Invalidate = func() { asked.Add(1) }
	options.RetryMin, options.RetryMax, options.OffPoll = 2*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond
	store := New(options)
	store.Start()
	defer store.Close()
	deadline := time.Now().Add(8 * time.Second)
	for store.Snapshot().Phase != rest {
		if time.Now().After(deadline) {
			t.Fatalf("the store never reached phase %d", rest)
		}
		time.Sleep(time.Millisecond)
	}
	before := asked.Load()
	// dozens of polls and retries pass in this time
	time.Sleep(250 * time.Millisecond)
	return asked.Load() - before
}

func TestARestingStoreAsksForNoFrames(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		p := newPair(t, demo.Options{Off: true})
		if n := frames(t, Options{TurnOn: p.demo.TurnOn, TurnOff: p.demo.TurnOff}, Off); n != 0 {
			t.Fatalf("an off Oni asked for %d frames while nothing changed", n)
		}
	})
	t.Run("nothing to reach", func(t *testing.T) {
		// a runtime directory with no shell and no daemon in it
		dir, err := os.MkdirTemp("", "oni")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		t.Setenv("XDG_RUNTIME_DIR", dir)
		if n := frames(t, Options{}, Lost); n != 0 {
			t.Fatalf("a store that keeps failing to reach Oni asked for %d frames", n)
		}
	})
}
