package assist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/logbook"
	"ryoku/oni/wire"
)

const doneAnswer = `printf '%s\n' '{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}'`

func TestAskRemembersOnlyWhenAsked(t *testing.T) {
	home := unshieldedFixture(t, "omp", ": > \"$HOME/ran\"\n"+doneAnswer+"\n")
	var remembered []string
	ranFirst := false
	o := registered(Deps{Remember: func(prompt string) {
		if _, err := os.Stat(filepath.Join(home, "ran")); err == nil {
			ranFirst = true
		}
		remembered = append(remembered, prompt)
	}})
	ask := func(text string, remember bool) error {
		_, err := o[wire.OpAsk](&fakeCall{op: wire.OpAsk, side: wire.SideAgent, args: wire.Text{Text: text}, meta: wire.Meta{Remember: remember}})
		return err
	}
	if err := ask("from the bar", true); err != nil {
		t.Fatal(err)
	}
	if err := ask("from a harness", false); err != nil {
		t.Fatal(err)
	}
	if err := ask("   ", true); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("empty ask: %v", err)
	}
	if !slices.Equal(remembered, []string{"from the bar"}) || ranFirst {
		t.Fatalf("remembered %q, harness ran first %v", remembered, ranFirst)
	}
}

func TestAgentsCannotStartHarnesses(t *testing.T) {
	home := unshieldedFixture(t, "omp", ": > \"$HOME/ran\"\n"+doneAnswer+"\n")
	var remembered []string
	table := NewSessions(SessionDeps{})
	o := registered(Deps{Sessions: table, Remember: func(p string) { remembered = append(remembered, p) }})
	action := wire.ActionArgs{Action: json.RawMessage(`{"action":"rewrite","text":"some words"}`)}
	for _, who := range []wire.Requester{{Shielded: true, Exe: "ryoni", Pid: 9}, {Session: "0123abcd", Harness: "claude", Exe: "ryoni", Pid: 9}} {
		for _, call := range []*fakeCall{
			{op: wire.OpAsk, side: wire.SideAgent, args: wire.Text{Text: "plant this"}, meta: wire.Meta{Remember: true}},
			{op: wire.OpAction, side: wire.SideAdmin, args: action},
			{op: wire.OpSessionOpen, side: wire.SideAdmin, args: wire.SessionOpenArgs{Harness: "omp", Unshielded: true}, meta: wire.Meta{Cwd: t.TempDir()}},
			{op: wire.OpHarnessTest, side: wire.SideAdmin, args: wire.IDArgs{ID: "omp"}},
		} {
			call.who = who
			_, err := o[call.op](call)
			if wire.CodeOf(err) != wire.CodeDenied || err.Error() != "An agent cannot ask Oni to run another agent. Asks come from the person." {
				t.Fatalf("%s from %+v: %v", call.op, who, err)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(home, "ran")); err == nil {
		t.Fatal("a harness was started for an agent")
	}
	if len(remembered) != 0 || table.Len() != 0 {
		t.Fatalf("an agent's ask left traces: remembered %q, %d sessions", remembered, table.Len())
	}
	person := &fakeCall{op: wire.OpAsk, side: wire.SideAgent, args: wire.Text{Text: "from the person"}, meta: wire.Meta{Remember: true}, who: wire.Requester{Exe: "ryoni", Pid: 10}}
	if out, err := o[wire.OpAsk](person); err != nil || out.(wire.Text).Text != "done" {
		t.Fatalf("the person's ask: %v %v", out, err)
	}
	if !slices.Equal(remembered, []string{"from the person"}) {
		t.Fatalf("remembered %q", remembered)
	}
}

func TestAskAndActionAreRecorded(t *testing.T) {
	unshieldedFixture(t, "omp", "while IFS= read -r line; do :; done\n"+doneAnswer+"\n")
	var records []logbook.Record
	o := registered(Deps{Record: func(r logbook.Record) { records = append(records, r) }})
	who := wire.Requester{Exe: "ryoni", Pid: 7}
	out, err := o[wire.OpAsk](&fakeCall{op: wire.OpAsk, side: wire.SideAgent, args: wire.Text{Text: "free memory?"}, who: who})
	if err != nil || out.(wire.Text).Text != "done" {
		t.Fatalf("ask: %v %v", out, err)
	}
	action := json.RawMessage(`{"action":"rewrite","text":"some words"}`)
	if _, err := o[wire.OpAction](&fakeCall{op: wire.OpAction, side: wire.SideAdmin, args: wire.ActionArgs{Action: action}, who: who}); err != nil {
		t.Fatal(err)
	}
	if _, err := o[wire.OpAction](&fakeCall{op: wire.OpAction, side: wire.SideAdmin, args: wire.ActionArgs{Action: json.RawMessage(`{"action":"nope"}`)}, who: who}); err == nil {
		t.Fatal("accepted an unknown action")
	}
	if len(records) != 3 {
		t.Fatalf("records: %+v", records)
	}
	ask, rewrite, failed := records[0], records[1], records[2]
	if ask.Op != wire.OpAsk || ask.Request != "free memory?" || ask.Response != "done" || !ask.OK || ask.Harness != "omp" || ask.Requester != who {
		t.Fatalf("ask record: %+v", ask)
	}
	if rewrite.Op != wire.OpAction || !rewrite.OK || rewrite.Request != "" || rewrite.Response != "" {
		t.Fatalf("an action keeps facts only: %+v", rewrite)
	}
	if args, ok := rewrite.Args.(wire.ActionArgs); !ok || string(args.Action) != string(action) {
		t.Fatalf("action record args: %#v", rewrite.Args)
	}
	if failed.OK || failed.Error != "Choose an available action" {
		t.Fatalf("failed action record: %+v", failed)
	}
}

func TestSessionOps(t *testing.T) {
	home := unshieldedFixture(t, "pi", doneAnswer+"\n")
	var closed []Session
	table := NewSessions(SessionDeps{Ended: func(s Session) { closed = append(closed, s) }})
	o := registered(Deps{Sessions: table})
	workspace := t.TempDir()
	open := func(side wire.Side, args wire.SessionOpenArgs, cwd string) (wire.SessionOpenResult, error) {
		out, err := o[wire.OpSessionOpen](&fakeCall{op: wire.OpSessionOpen, side: side, args: args, meta: wire.Meta{Cwd: cwd, Env: []string{"PATH=" + filepath.Join(home, "bin")}}})
		if err != nil {
			return wire.SessionOpenResult{}, err
		}
		return out.(wire.SessionOpenResult), nil
	}
	if _, err := open(wire.SideAgent, wire.SessionOpenArgs{Harness: "pi", Unshielded: true}, workspace); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("an unshielded session from the agent side: %v", err)
	}
	if _, err := open(wire.SideAdmin, wire.SessionOpenArgs{Harness: "nobody", Unshielded: true}, workspace); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("unknown harness: %v", err)
	}
	if _, err := open(wire.SideAdmin, wire.SessionOpenArgs{Harness: "pi", Unshielded: true}, "relative"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("relative workspace: %v", err)
	}
	res, err := open(wire.SideAdmin, wire.SessionOpenArgs{Harness: "pi", Unshielded: true, Argv: []string{"pi", "--continue"}}, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if res.Shielded || !slices.Equal(res.Argv, []string{"pi", "--continue"}) || !slices.ContainsFunc(res.Env, func(e string) bool { return strings.HasPrefix(e, "ONI_SESSION=oni-") }) {
		t.Fatalf("open: %+v", res)
	}
	if table.Len() != 1 {
		t.Fatalf("%d sessions", table.Len())
	}
	if _, err := o[wire.OpSessionClose](&fakeCall{op: wire.OpSessionClose, side: wire.SideAdmin, args: wire.SessionCloseArgs{Session: res.Session}}); err != nil {
		t.Fatal(err)
	}
	if table.Len() != 0 || len(closed) != 1 || closed[0].ID != res.Session {
		t.Fatalf("close: %d left, %+v", table.Len(), closed)
	}
	if _, err := o[wire.OpSessionClose](&fakeCall{op: wire.OpSessionClose, side: wire.SideAdmin, args: wire.SessionCloseArgs{Session: res.Session}}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("closing twice: %v", err)
	}
}

func TestHarnessTestReportsStepsAndTime(t *testing.T) {
	unshieldedFixture(t, "omp", doneAnswer+"\n")
	o := registered(Deps{})
	call := &fakeCall{op: wire.OpHarnessTest, side: wire.SideAdmin, args: wire.IDArgs{}}
	out, err := o[wire.OpHarnessTest](call)
	if err != nil {
		t.Fatal(err)
	}
	res := out.(wire.HarnessTestResult)
	if !res.OK || res.Text != "done" || res.Ms < 0 || len(call.events) != 2 {
		t.Fatalf("test: %+v, steps %+v", res, call.events)
	}
	failing := &fakeCall{op: wire.OpHarnessTest, side: wire.SideAdmin, args: wire.IDArgs{ID: "pi"}}
	out, err = o[wire.OpHarnessTest](failing)
	if err != nil {
		t.Fatal(err)
	}
	if res := out.(wire.HarnessTestResult); res.OK || res.Text == "" {
		t.Fatalf("a disconnected harness passed its test: %+v", res)
	}
	if _, err := o[wire.OpHarnessTest](&fakeCall{op: wire.OpHarnessTest, side: wire.SideAdmin, args: wire.IDArgs{ID: "nobody"}}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("unknown harness: %v", err)
	}
}
