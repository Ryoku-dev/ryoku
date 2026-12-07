package tools

import (
	"context"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

func TestPlanIsCheckedBeforeAnythingRuns(t *testing.T) {
	f := newFakeDesktop(t)
	for _, plan := range []string{
		``, `{}`, `[]`, `[{"op":"exec","target":{"app":"gedit"}}]`,
		`[{"op":"click","target":{"app":"gedit","element":1}},{"op":"click","target":{"app":"gedit"}}]`,
		`[{"op":"click","target":{"app":"gedit","element":1},"bogus":1}]`,
		`[{"op":"key","target":{"app":"gedit"},"key":"super+l"}]`,
		`[{"op":"type","target":{"app":"Bitwarden"},"text":"x"}]`,
		`[{"op":"type","target":{"app":"gedit"}}]`,
		`[{"op":"click","target":{"app":""},"x":1}]`,
		`[{"op":"state","target":{"app":"gedit"},"expect":{"text":"a"}}]`,
		`[{"op":"click","target":{"app":"gedit","element":1},"expect":{"text":"a","changed":true}}]`,
		`[{"op":"wait","target":{"app":"gedit"}}]`,
		`[{"op":"click","target":{"app":"gedit","element":1},"until":{"text":"a"}}]`,
		`[{"op":"state","target":{"app":"gedit"}}] trailing`,
		"[" + strings.Repeat(`{"op":"state","target":{"app":"gedit"}},`, planStepLimit) + `{"op":"state","target":{"app":"gedit"}}]`,
	} {
		auth := &recorder{}
		if _, err := Execute(context.Background(), []string{"plan", plan}, Env{Authorizer: auth}); wire.CodeOf(err) != wire.CodeInvalid {
			t.Errorf("%s: %v", plan, err)
		}
		if len(auth.taken()) != 0 {
			t.Errorf("%s: asked before the plan was checked", plan)
		}
	}
	if f.read("requests") != "" || f.read("input") != "" {
		t.Fatal("an invalid plan ran something")
	}
}

func TestPlanAsksOnceListingEveryStep(t *testing.T) {
	plan := `[{"op":"click","target":{"app":"gedit","element":1}},{"op":"type","target":{"app":"gedit","element":3},"text":"two\nlines"},{"op":"key","target":{"app":"Files"},"key":"ctrl+s"}]`
	ask, ok := planApprovalFor([]string{plan})
	if !ok || ask.Class != wire.ClassInput || ask.Title != "Oni wants to run a plan of 3 steps in gedit, Files." {
		t.Fatalf("ask %+v", ask)
	}
	want := []string{
		"1. Click element 1 in gedit.",
		`2. Type $'two\nlines' into element 3 in gedit.`,
		"3. Press ctrl+s in Files.",
	}
	for i, line := range want {
		if ask.Detail[i] != line {
			t.Fatalf("detail %d: %q want %q", i, ask.Detail[i], line)
		}
	}
	for _, line := range ask.Detail {
		if strings.Contains(line, "\n") {
			t.Fatalf("a step broke the approval into lines: %q", line)
		}
	}
	same, _ := planApprovalFor([]string{plan})
	other, _ := planApprovalFor([]string{strings.Replace(plan, `"element":1`, `"element":2`, 1)})
	if same.Key != ask.Key || other.Key == ask.Key {
		t.Fatal("plan keys do not follow the steps")
	}
	read, _ := planApprovalFor([]string{`[{"op":"state","target":{"app":"gedit"}},{"op":"wait","target":{"app":"gedit"},"until":{"text":"Saved"}}]`})
	if read.Class != wire.ClassScreenshot {
		t.Fatalf("a reading plan asks as %s", read.Class)
	}
}

func TestPlanRunsStepsAndReadsTheWindowBack(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("state", editorState(true, "Save"))
	f.reply("focus", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true})
	runDesktop(t, "state", "--app", "gedit")
	f.reply("state", editorState(true, "Saved"))
	f.reply("click", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true, Action: &helperDone{Path: "accessibility", ActionName: "click", Verification: desktopVerification{State: "unverified", Reason: "accessibility_action_unasserted"}, Delivery: "background"}, State: new(editorState(true, "Saved"))})
	var asks int
	env := Env{Authorizer: authorizerFunc(func(context.Context, Ask) error { asks++; return nil })}
	value, err := Execute(context.Background(), []string{"plan", `[{"op":"click","target":{"app":"gedit","element":1},"expect":{"text":"saved"}},{"op":"key","target":{"app":"gedit"},"key":"ctrl+s"}]`}, env)
	if err != nil {
		t.Fatal(err)
	}
	reply := value.(planReply)
	if !reply.OK || len(reply.Steps) != 2 || reply.StoppedAt != 0 || asks != 1 {
		t.Fatalf("reply %+v, asks %d", reply, asks)
	}
	if reply.State == nil || reply.State.Changes || !strings.Contains(reply.State.Tree, "1 push button Saved") {
		t.Fatalf("final state %+v", reply.State)
	}
	if got := f.read("input"); got != "onid-keyboard key s ctrl\n" {
		t.Fatalf("input %q", got)
	}
}

func TestPlanStopsOnAStaleElementWithTheWindowAsItIs(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("state", editorState(true, "Save"))
	f.reply("focus", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true})
	value, err := Execute(context.Background(), []string{"plan", `[{"op":"click","target":{"app":"gedit","element":7}},{"op":"key","target":{"app":"gedit"},"key":"Return"}]`}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	reply := value.(planReply)
	if reply.OK || reply.StoppedAt != 1 || reply.Error.Code != desktopElementNotFound || reply.State == nil || len(reply.Steps) != 1 {
		t.Fatalf("reply %+v", reply)
	}
	if f.read("input") != "" {
		t.Fatal("steps after the stop ran")
	}
}

func TestPlanStopsWhenStepsChangeNothing(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("state", editorState(true, "Save"))
	f.reply("focus", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true})
	plan := `[{"op":"key","target":{"app":"gedit"},"key":"Tab"},{"op":"key","target":{"app":"gedit"},"key":"Tab"},{"op":"key","target":{"app":"gedit"},"key":"Return"}]`
	value, err := Execute(context.Background(), []string{"plan", plan}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	reply := value.(planReply)
	if reply.OK || reply.StoppedAt != 2 || reply.Error.Code != desktopStalled {
		t.Fatalf("reply %+v", reply)
	}
	if got := f.read("input"); got != "onid-keyboard key Tab\nonid-keyboard key Tab\n" {
		t.Fatalf("input %q", got)
	}
}

func TestPlanExpectFailureStops(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("state", editorState(true, "Save"))
	f.reply("focus", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true})
	plan := `[{"op":"key","target":{"app":"gedit"},"key":"ctrl+s","expect":{"changed":true}},{"op":"key","target":{"app":"gedit"},"key":"Return"}]`
	value, err := Execute(context.Background(), []string{"plan", plan}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	reply := value.(planReply)
	if reply.OK || reply.StoppedAt != 1 || reply.Error.Code != desktopVerificationFailed || reply.Steps[0].Action == nil {
		t.Fatalf("reply %+v", reply)
	}
	if got := f.read("input"); got != "onid-keyboard key s ctrl\n" {
		t.Fatalf("input %q", got)
	}
}
