package conn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"ryoku/oni/wire"
)

func registry() *Store {
	s := New(Options{})
	s.snap.Selected = "omp"
	s.snap.Harnesses = []wire.Harness{
		{HarnessRecord: wire.HarnessRecord{ID: "omp", Name: "Oh My Pi"}, Selected: true, Model: "oni/smart", Connected: wire.ConnectedYes},
		{HarnessRecord: wire.HarnessRecord{ID: "claude", Name: "Claude Code"}, Connected: wire.ConnectedNo},
	}
	return s
}

func reply(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := wire.Raw(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAHarnessOpsReplyIsInTheSnapshotBeforeAnyTopic(t *testing.T) {
	s := registry()
	held := s.Snapshot().Harnesses

	connected := wire.Harness{
		HarnessRecord: wire.HarnessRecord{ID: "claude", Name: "Claude Code", Wired: true}, Connected: wire.ConnectedYes,
		Files: []wire.HarnessFile{{Path: "~/.claude/skills/oni/SKILL.md", State: "ok"}},
	}
	s.mergeHarness(wire.OpHarnessConnect, wire.IDArgs{ID: "claude"}, reply(t, connected))
	snap := s.Snapshot()
	if got := snap.Harnesses[1]; got.Connected != wire.ConnectedYes || !got.Wired || len(got.Files) != 1 {
		t.Fatalf("the connected harness reads %+v", got)
	}
	if snap.Selected != "omp" || !snap.Harnesses[0].Selected {
		t.Fatal("connecting one harness changed which one answers")
	}
	if held[1].Connected != wire.ConnectedNo {
		t.Fatal("the list a page still held was changed under it")
	}

	chosen := connected
	chosen.Selected, chosen.Model = true, "claude-sonnet-4-5"
	s.mergeHarness(wire.OpHarnessModelSet, wire.HarnessModelSetArgs{ID: "claude", Model: "claude-sonnet-4-5"}, reply(t, chosen))
	snap = s.Snapshot()
	if snap.Selected != "claude" || snap.Harnesses[0].Selected || snap.Harnesses[0].Model != "" || !snap.Harnesses[1].Selected {
		t.Fatalf("after choosing claude: selected %q, list %+v", snap.Selected, snap.Harnesses)
	}
	if brief := snap.Status.Harness; brief.ID != "claude" || brief.Model != "claude-sonnet-4-5" || !brief.Connected {
		t.Fatalf("the status still names %+v", brief)
	}

	added := wire.Harness{HarnessRecord: wire.HarnessRecord{ID: "aider", Name: "Aider"}, Installed: true}
	s.mergeHarness(wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: added.HarnessRecord}, reply(t, added))
	if snap = s.Snapshot(); len(snap.Harnesses) != 3 || snap.Harnesses[2].ID != "aider" {
		t.Fatalf("a registered harness is not listed: %+v", snap.Harnesses)
	}

	// a check of one harness answers with that one; the others stay
	checked := added
	checked.Version = "0.86.1"
	s.mergeHarness(wire.OpHarnessRefresh, wire.IDArgs{ID: "aider"}, reply(t, wire.HarnessRefreshResult{Harnesses: []wire.Harness{checked}}))
	if snap = s.Snapshot(); len(snap.Harnesses) != 3 || snap.Harnesses[2].Version != "0.86.1" {
		t.Fatalf("a check of one harness left %+v", snap.Harnesses)
	}
	// a check of all of them is the registry
	s.mergeHarness(wire.OpHarnessRefresh, wire.IDArgs{}, reply(t, wire.HarnessRefreshResult{Harnesses: []wire.Harness{chosen}}))
	if snap = s.Snapshot(); len(snap.Harnesses) != 1 || snap.Harnesses[0].ID != "claude" {
		t.Fatalf("a check of every harness left %+v", snap.Harnesses)
	}

	s.mergeHarness(wire.OpHarnessUnregister, wire.IDArgs{ID: "claude"}, reply(t, wire.Empty{}))
	if snap = s.Snapshot(); len(snap.Harnesses) != 0 {
		t.Fatalf("an unregistered harness is still listed: %+v", snap.Harnesses)
	}
}

func TestEveryFailureAPageShowsIsASentenceWithACode(t *testing.T) {
	for _, c := range []struct {
		err        error
		code, text string
	}{
		{wire.NewError(wire.CodeNotFound, "There is no harness named \"x\"."), wire.CodeNotFound, "There is no harness named \"x\"."},
		{wire.NewError(wire.CodeUnavailable, "could not start Oni through the Ryoku shell: dial unix /run/user/1000/onid/start.sock: connect: no such file or directory"), wire.CodeUnavailable, "Oni could not be started: the Ryoku shell is not running."},
		{wire.NewError(wire.CodeUnavailable, "could not start Oni through the Ryoku shell: dial unix /run/user/1000/onid/start.sock: connect: connection refused"), wire.CodeUnavailable, "Oni could not be started: the Ryoku shell is not running."},
		{wire.NewError(wire.CodeUnavailable, "could not start Oni through the Ryoku shell: the Ryoku shell sent an invalid startup response"), wire.CodeUnavailable, "Oni could not be started: the Ryoku shell did not answer."},
		{wire.NewError(wire.CodeUnavailable, "the Ryoku shell could not start Oni"), wire.CodeUnavailable, "The Ryoku shell could not start Oni."},
		{wire.NewError(wire.CodeUnavailable, "Oni did not start in time"), wire.CodeUnavailable, "Oni did not start in time."},
		{fmt.Errorf("read: %w", context.DeadlineExceeded), wire.CodeTimeout, "Oni did not answer in time."},
		{context.Canceled, wire.CodeCancelled, "The request was cancelled."},
		{io.ErrUnexpectedEOF, wire.CodeUnavailable, "Oni closed the connection before it answered."},
		{errors.New("write unix @->/run/user/1000/onid/control.sock: write: broken pipe"), wire.CodeUnavailable, "The connection to Oni was lost."},
	} {
		got := say(c.err)
		if wire.CodeOf(got) != c.code || got.Error() != c.text {
			t.Errorf("%v became %q with code %q; want %q with %q", c.err, got, wire.CodeOf(got), c.text, c.code)
		}
	}
	if say(nil) != nil {
		t.Error("no failure became one")
	}
}

// The banner adds that the store keeps trying; the reason, which a render
// that gives up prints, does not.
func TestTheBannerSaysWhatStoppedTheDialWhenTheClientCouldTell(t *testing.T) {
	const refused = "Oni cannot tell which program this is, because the program has made itself unreadable to other programs, so it refused the connection."
	for _, c := range []struct {
		err            error
		banner, reason string
	}{
		{wire.NewError(wire.CodeUnavailable, "Oni did not start in time"), "Oni did not start in time. Trying again.", "Oni did not start in time."},
		{wire.NewError(wire.CodeUnavailable, "the Ryoku shell could not start Oni"), "The Ryoku shell could not start Oni. Trying again.", "The Ryoku shell could not start Oni."},
		{wire.NewError(wire.CodeDenied, "Something else is answering on Oni's socket, so nothing was sent."), "Something else is answering on Oni's socket, so nothing was sent.", "Something else is answering on Oni's socket, so nothing was sent."},
		{wire.NewError(wire.CodeDenied, refused), refused, refused},
		{errors.New("dial unix: no route"), "Oni is not answering. Trying again.", "Oni is not answering."},
	} {
		if got := problem(c.err); got != c.banner {
			t.Errorf("%v reads %q in the banner, want %q", c.err, got, c.banner)
		}
		if got := reason(c.err); got != c.reason {
			t.Errorf("%v gives the reason %q, want %q", c.err, got, c.reason)
		}
	}
}
