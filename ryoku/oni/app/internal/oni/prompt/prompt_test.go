package prompt

import (
	"image"
	"net"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

var approval = Request{
	Kind: KindApprove, Title: "Allow a use outside its binding",
	Lines:     []string{"Nothing binds this variable to this program."},
	Requester: "omp, shielded", Item: "STRIPE_SECRET_KEY", Target: "/usr/bin/node",
	Choices: []string{ChoiceOnce, ChoiceBind, ChoiceDeny}, Attempt: 1,
}

// stage is the prompt with a real input router and no window, and the test
// holding the keeper's end of the channel.
type stage struct {
	t       *testing.T
	keeper  *Link
	session *Session
	view    *view
	theme   *theme.Theme
	router  input.Router
	ops     op.Ops
	now     time.Time
	start   time.Time
}

func newStage(t *testing.T, request Request) *stage {
	t.Helper()
	window, keeper := net.Pipe()
	t.Cleanup(func() { window.Close(); keeper.Close() })
	s := &stage{t: t, keeper: NewLink(keeper), start: time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)}
	s.now = s.start
	// the pipe has no buffer: the question is written while Start reads it
	go func() { _ = s.keeper.WriteRequest(request) }()
	session, err := Start(NewLink(window), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.session, s.view = session, newView(session)
	s.theme = theme.New(palette.Signature(true))
	anim.SetReduce(true)
	t.Cleanup(func() { anim.SetReduce(false) })
	// the first frame asks for the focus, the second has it
	s.frame()
	s.frame()
	return s
}

func (s *stage) frame() {
	s.ops.Reset()
	gtx := layout.Context{
		Ops: &s.ops, Now: s.now, Source: s.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(Width, Height)),
	}
	s.view.Layout(gtx, s.theme)
	s.router.Frame(&s.ops)
	s.now = s.now.Add(16 * time.Millisecond)
}

func (s *stage) typeText(text string) {
	s.router.Queue(key.EditEvent{Text: text})
	s.frame()
	s.frame()
}

func (s *stage) press(name key.Name) {
	s.router.Queue(key.Event{Name: name, State: key.Press})
	s.frame()
	s.router.Queue(key.Event{Name: name, State: key.Release})
	s.frame()
	s.frame()
}

func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == class && node.Desc.Label == name {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

func (s *stage) click(name string) {
	s.t.Helper()
	node, ok := s.control(name, semantic.Button)
	if !ok {
		s.t.Fatalf("no button is called %q", name)
	}
	bounds := node.Desc.Bounds
	if !bounds.In(image.Rect(0, 0, Width, Height)) {
		s.t.Fatalf("%q is drawn at %v, outside the window", name, bounds)
	}
	s.now = s.now.Add(300 * time.Millisecond)
	at := f32.Pt(float32(bounds.Min.X+bounds.Max.X)/2, float32(bounds.Min.Y+bounds.Max.Y)/2)
	for _, event := range []pointer.Event{
		{Kind: pointer.Move, Position: at},
		{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: at},
		{Kind: pointer.Release, Position: at},
	} {
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(s.start)
		s.router.Queue(event)
		s.frame()
	}
	s.frame()
}

// shows reports whether words are on screen, alone or inside a longer line.
func (s *stage) shows(words string) bool {
	for _, node := range s.router.AppendSemantics(nil) {
		if strings.Contains(node.Desc.Label, words) || strings.Contains(node.Desc.Description, words) {
			return true
		}
	}
	return false
}

// answer is what the keeper hears next.
func (s *stage) answer() Answer {
	s.t.Helper()
	type heard struct {
		answer Answer
		err    error
	}
	arrived := make(chan heard, 1)
	go func() {
		answer, err := s.keeper.ReadAnswer()
		arrived <- heard{answer, err}
	}()
	select {
	case got := <-arrived:
		if got.err != nil {
			s.t.Fatalf("the keeper heard no answer: %v", got.err)
		}
		return got.answer
	case <-time.After(5 * time.Second):
		s.t.Fatal("the window sent the keeper nothing")
		return Answer{}
	}
}

// reply sends the keeper's verdict and draws until the window has taken it.
func (s *stage) reply(verdict Verdict) State {
	s.t.Helper()
	if err := s.keeper.WriteVerdict(verdict); err != nil {
		s.t.Fatal(err)
	}
	return s.until("the verdict lands", func(state State) bool { return !state.Waiting })
}

func (s *stage) until(what string, fits func(State) bool) State {
	s.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !fits(s.session.State()) {
		if time.Now().After(deadline) {
			s.t.Fatalf("never happened: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
	s.frame()
	s.frame()
	return s.session.State()
}

func TestTheRightPassphraseIsSentOnceAndThePromptEnds(t *testing.T) {
	s := newStage(t, approval)
	for _, words := range []string{approval.Title, approval.Requester, approval.Item, approval.Target} {
		if !s.shows(words) {
			t.Fatalf("the prompt does not show %q", words)
		}
	}
	s.typeText("correct horse")
	if s.shows("correct horse") {
		t.Fatal("the passphrase is readable on screen")
	}
	s.press(key.NameReturn)
	if got := s.answer(); got != (Answer{Passphrase: "correct horse", Choice: ChoiceOnce}) {
		t.Fatalf("the keeper heard %+v", got)
	}
	if s.view.field.Text() != "" {
		t.Fatal("the field still holds the passphrase after it was sent")
	}
	// while the keeper checks, nothing can be sent a second time
	s.typeText("again")
	s.press(key.NameReturn)
	if s.view.field.Text() != "" || s.shows("Type the passphrase first.") {
		t.Fatal("the prompt took input while the keeper was checking")
	}
	if state := s.reply(Verdict{OK: true}); state.Outcome != Accepted {
		t.Fatalf("the prompt ended as %d", state.Outcome)
	}
}

func TestThreeWrongPassphrasesEndThePrompt(t *testing.T) {
	s := newStage(t, approval)
	for attempt, left := range []int{2, 1, 0} {
		s.typeText("wrong")
		s.click("Allow once")
		if got := s.answer(); got.Passphrase != "wrong" {
			t.Fatalf("attempt %d: the keeper heard %+v", attempt+1, got)
		}
		state := s.reply(Verdict{Message: "That passphrase is not right.", Left: left})
		if state.Refusals != attempt+1 || state.Left != left {
			t.Fatalf("attempt %d: %d refusals counted, %d tries left", attempt+1, state.Refusals, state.Left)
		}
		if !s.shows("That passphrase is not right.") {
			t.Fatalf("attempt %d: the refusal is not on screen", attempt+1)
		}
		if s.view.field.Text() != "" {
			t.Fatalf("attempt %d: the wrong passphrase stays in the field", attempt+1)
		}
		want := Open
		if left == 0 {
			want = Refused
		}
		if state.Outcome != want {
			t.Fatalf("attempt %d: the prompt stands at %d, want %d", attempt+1, state.Outcome, want)
		}
	}
	// a prompt that is over takes nothing more
	s.typeText("late")
	s.press(key.NameEscape)
	if s.view.field.Text() != "" || s.session.State().Outcome != Refused {
		t.Fatal("a refused prompt still takes input")
	}
}

func TestTriesLeftAreSaidInWords(t *testing.T) {
	s := newStage(t, approval)
	s.typeText("wrong")
	s.press(key.NameReturn)
	s.answer()
	s.reply(Verdict{Message: "That passphrase is not right.", Left: 2})
	if !s.shows("2 tries are left.") {
		t.Fatal("two tries left are not counted on screen")
	}
	s.typeText("wrong")
	s.press(key.NameReturn)
	s.answer()
	s.reply(Verdict{Message: "That passphrase is not right.", Left: 1})
	if !s.shows("One try is left.") {
		t.Fatal("the last try is not announced")
	}
}

func TestEscapeTellsTheKeeperTheReaderWalkedAway(t *testing.T) {
	s := newStage(t, approval)
	s.typeText("half typed")
	s.press(key.NameEscape)
	if got := s.answer(); got != (Answer{Cancel: true}) {
		t.Fatalf("the keeper heard %+v", got)
	}
	if state := s.until("the cancel lands", func(state State) bool { return state.Outcome != Open }); state.Outcome != Cancelled {
		t.Fatalf("the prompt ended as %d", state.Outcome)
	}
}

func TestCancelAndDenyNeedNoPassphrase(t *testing.T) {
	s := newStage(t, approval)
	s.click("Cancel")
	if got := s.answer(); got != (Answer{Cancel: true}) {
		t.Fatalf("Cancel sent %+v", got)
	}

	s = newStage(t, approval)
	s.click("Deny")
	if got := s.answer(); got != (Answer{Choice: ChoiceDeny}) {
		t.Fatalf("Deny sent %+v", got)
	}
	if state := s.reply(Verdict{OK: true}); state.Outcome != Cancelled {
		t.Fatalf("a denial ended the prompt as %d", state.Outcome)
	}
}

func TestAllowAndBindCarriesItsChoice(t *testing.T) {
	s := newStage(t, approval)
	s.typeText("correct horse")
	s.click("Allow and bind")
	if got := s.answer(); got != (Answer{Passphrase: "correct horse", Choice: ChoiceBind}) {
		t.Fatalf("the keeper heard %+v", got)
	}
}

func TestAnEmptyFieldSendsNothing(t *testing.T) {
	s := newStage(t, approval)
	s.press(key.NameReturn)
	s.click("Allow and bind")
	if state := s.session.State(); state.Waiting || state.Outcome != Open {
		t.Fatalf("an empty field was sent (waiting %v, outcome %d)", state.Waiting, state.Outcome)
	}
	if !s.shows("Type the passphrase first.") {
		t.Fatal("nothing says why the answer was not sent")
	}
}

func TestAPlainUnlockOffersUnlockAndCancelOnly(t *testing.T) {
	s := newStage(t, Request{Kind: KindUnlock, Title: "Unlock Kura"})
	for name, want := range map[string]bool{"Unlock": true, "Cancel": true, "Deny": false, "Allow and bind": false, "Allow once": false} {
		if _, ok := s.control(name, semantic.Button); ok != want {
			t.Fatalf("a %q button on a plain unlock: %v, want %v", name, ok, want)
		}
	}
	s.typeText("correct horse")
	s.click("Unlock")
	if got := s.answer(); got != (Answer{Passphrase: "correct horse"}) {
		t.Fatalf("the keeper heard %+v", got)
	}
}

func TestAKeeperThatGoesAwayEndsThePromptWithoutAPress(t *testing.T) {
	window, keeper := net.Pipe()
	defer window.Close()
	asked := make(chan struct{})
	go func() {
		_ = NewLink(keeper).WriteRequest(approval)
		<-asked
		keeper.Close()
	}()
	woken := make(chan struct{}, 4)
	session, err := Start(NewLink(window), func() { woken <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	if session.State().Outcome != Open {
		t.Fatal("the prompt ended before the keeper left")
	}
	close(asked)
	// the window is asked for the frame in which it sees the end and closes
	select {
	case <-woken:
	case <-time.After(5 * time.Second):
		t.Fatal("the prompt waits on a keeper that is gone")
	}
	if state := session.State(); state.Outcome != Broken || state.Message == "" {
		t.Fatalf("the prompt ended as %d with message %q", state.Outcome, state.Message)
	}
	session.Submit("correct horse", ChoiceOnce)
	if session.State().Waiting {
		t.Fatal("an answer was sent into a channel that ended")
	}
}

func TestAQuestionTheWindowCannotShowIsRefused(t *testing.T) {
	for name, payload := range map[string]string{
		"an unknown kind":  `{"kind":"export","title":"Export everything"}`,
		"no title":         `{"kind":"unlock"}`,
		"an unknown field": `{"kind":"unlock","title":"Unlock Kura","command":"rm"}`,
		"not an object":    `"unlock"`,
	} {
		t.Run(name, func(t *testing.T) {
			window, keeper := net.Pipe()
			defer window.Close()
			go func() {
				_ = wire.WriteFrame(keeper, wire.FrameMessage, []byte(payload))
				keeper.Close()
			}()
			if _, err := Start(NewLink(window), nil); err == nil {
				t.Fatal("the window took the question")
			}
		})
	}
}

func TestTheScriptedKeeperTakesTheDemoPassphraseAndThreeTries(t *testing.T) {
	session, err := Start(scripted(), nil)
	if err != nil {
		t.Fatal(err)
	}
	settle := func() State {
		deadline := time.Now().Add(5 * time.Second)
		for session.State().Waiting {
			if time.Now().After(deadline) {
				t.Fatal("the scripted keeper never answered")
			}
			time.Sleep(time.Millisecond)
		}
		return session.State()
	}
	session.Submit("wrong", ChoiceOnce)
	if state := settle(); state.Outcome != Open || state.Left != 2 {
		t.Fatalf("after one wrong try: outcome %d, %d left", state.Outcome, state.Left)
	}
	session.Submit(demoPassphrase, ChoiceOnce)
	if state := settle(); state.Outcome != Accepted {
		t.Fatalf("the demo passphrase ended the prompt as %d", state.Outcome)
	}

	session, err = Start(scripted(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		session.Submit("wrong", ChoiceOnce)
		settle()
	}
	if state := session.State(); state.Outcome != Refused || state.Refusals != 3 {
		t.Fatalf("three wrong tries: outcome %d, %d refusals", state.Outcome, state.Refusals)
	}

	// the scripted keeper hangs up the moment it hears a cancel; that is still a cancel, not a loss
	for range 50 {
		session, err = Start(scripted(), nil)
		if err != nil {
			t.Fatal(err)
		}
		session.Cancel()
		deadline := time.Now().Add(5 * time.Second)
		for session.State().Outcome == Open {
			if time.Now().After(deadline) {
				t.Fatal("a cancel never ended the prompt")
			}
			time.Sleep(100 * time.Microsecond)
		}
		if outcome := session.State().Outcome; outcome != Cancelled {
			t.Fatalf("a cancel ended the prompt as %d", outcome)
		}
	}
}
