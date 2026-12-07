package approve

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"ryoku/oni/wire"
)

type resolution struct {
	id       string
	verdict  string
	answered bool
}

func parkBroker(t *testing.T, sc *screen) (*Broker, chan resolution) {
	t.Helper()
	got := make(chan resolution, 8)
	b, err := New(Options{Presenter: sc, RulesPath: filepath.Join(t.TempDir(), "rules.json"),
		Resolved: func(a wire.Approval, verdict string, answered bool) { got <- resolution{a.ID, verdict, answered} }})
	if err != nil {
		t.Fatal(err)
	}
	return b, got
}

func nextResolution(t *testing.T, got chan resolution) resolution {
	t.Helper()
	select {
	case r := <-got:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("the parked approval never ended")
		return resolution{}
	}
}

// A bot's question waits with nobody holding it, is never put on the
// desktop, and its answer reaches Resolved as the option chosen.
func TestParkedQuestionAnswersWithAChoice(t *testing.T) {
	sc := newScreen()
	b, got := parkBroker(t, sc)
	a, err := b.Park(Request{Kind: KindBot, Title: "Ship it?", Choices: []string{"Yes", "Not yet"}}, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Options, []string{"choice:1", "choice:2", wire.VerdictDeny}) || !slices.Equal(a.Choices, []string{"Yes", "Not yet"}) {
		t.Fatalf("approval = %+v", a)
	}
	if len(sc.shown) != 0 {
		t.Fatal("a bot's approval was shown on the desktop")
	}
	if p := b.Pending(); len(p) != 1 || p[0].ID != a.ID {
		t.Fatalf("pending = %+v", p)
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an answer the question does not offer: %v", err)
	}
	if err := b.Answer(a.ID, ChoiceVerdict(2)); err != nil {
		t.Fatal(err)
	}
	r := nextResolution(t, got)
	if n, ok := ChoiceOf(r.verdict); r.id != a.ID || !r.answered || !ok || n != 2 {
		t.Fatalf("resolution = %+v", r)
	}
	if len(b.Pending()) != 0 {
		t.Fatal("the answered question still waits")
	}
}

// A parked approval that nobody answers ends as no when its time runs
// out, and Resolved hears it was not answered.
func TestParkedApprovalExpiresAsNo(t *testing.T) {
	b, got := parkBroker(t, newScreen())
	a, err := b.Park(Request{Kind: KindBot, Class: wire.ClassExec, Title: "Run make"}, time.Now().Add(50*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	r := nextResolution(t, got)
	if r.id != a.ID || r.answered || r.verdict != wire.VerdictDeny {
		t.Fatalf("resolution = %+v", r)
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("answer after expiry: %v", err)
	}
}

// A bot's approval is only ever parked, and choices are a bot question's.
func TestBotApprovalRules(t *testing.T) {
	b, _ := parkBroker(t, newScreen())
	if _, _, err := b.Wait(context.Background(), Request{Kind: KindBot, Title: "x"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("waiting on a bot approval: %v", err)
	}
	if _, err := b.Park(Request{Kind: KindTool, Class: wire.ClassExec, Title: "x"}, time.Now().Add(time.Hour)); err == nil {
		t.Fatal("a tool approval was parked")
	}
	if _, err := b.Park(Request{Kind: KindBot, Title: "x"}, time.Now().Add(-time.Second)); err == nil {
		t.Fatal("an approval was parked in the past")
	}
	for _, choices := range [][]string{{"only"}, {"a", "a"}, {"a", "b\nc"}, {"1", "2", "3", "4", "5", "6", "7"}} {
		if _, err := b.Park(Request{Kind: KindBot, Title: "x", Choices: choices}, time.Now().Add(time.Hour)); err == nil {
			t.Fatalf("choices %q were taken", choices)
		}
	}
	if b.Withdraw("nothing") {
		t.Fatal("withdrew an approval that was not waiting")
	}
}
