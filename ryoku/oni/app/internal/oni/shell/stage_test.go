package shell

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/look"
)

// stage is the whole app against the demo daemon with a real input router
// and no window: a test points, presses and types the way a person does,
// and finds controls by the name a screen reader would say.
type stage struct {
	t       *testing.T
	runtime *runtime
	shell   *uiShell
	router  input.Router
	ops     op.Ops
	size    image.Point
	now     time.Time
	dirty   atomic.Bool
}

func newStage(t *testing.T, options Options) *stage {
	t.Helper()
	root := t.TempDir()
	for name, directory := range map[string]string{
		"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache",
	} {
		t.Setenv(name, filepath.Join(root, directory))
	}
	// the demo moves the runtime directory for the process; these two put the old values back when the test ends
	run, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(run) })
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("WAYLAND_DISPLAY", "")

	options.Demo = true
	if options.Look == (look.Choice{}) {
		options.Look = look.Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}
	}
	size := image.Pt(DefaultWidth, DefaultHeight)
	if options.Width > 0 && options.Height > 0 {
		size = image.Pt(options.Width, options.Height)
	}
	r, err := startRuntime(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	// a still stage: motion would only make every step wait for it
	anim.SetReduce(true)
	t.Cleanup(func() { anim.SetReduce(false) })

	s := &stage{t: t, runtime: r, size: size, now: renderTime}
	s.shell = newShell(r, ParseRoute(options.Route))
	t.Cleanup(r.hub.Add(func() { s.dirty.Store(true) }))
	want := conn.Ready
	if options.DemoOff {
		want = conn.Off
	}
	s.await("the demo daemon answers", func() bool { return r.store.Snapshot().Phase == want })
	return s
}

func (s *stage) frame() {
	s.ops.Reset()
	gtx := layout.Context{
		Ops: &s.ops, Now: s.now, Source: s.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(s.size),
	}
	s.shell.Frame(gtx)
	s.router.Frame(&s.ops)
	s.now = s.now.Add(16 * time.Millisecond)
}

// settle draws until the daemon's answers stop arriving and nothing asks for
// another frame.
func (s *stage) settle() {
	s.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for quiet := 0; quiet < 6; {
		if time.Now().After(deadline) {
			s.t.Fatal("the app never came to rest")
		}
		time.Sleep(3 * time.Millisecond)
		// a wake that is still ahead is a caret waiting to blink, not work left to do
		at, wake := s.router.WakeupTime()
		if !s.dirty.Swap(false) && (!wake || at.After(s.now)) {
			quiet++
			continue
		}
		quiet = 0
		s.frame()
	}
	s.frame()
}

// await draws until the daemon's answer has made something true.
func (s *stage) await(what string, ready func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			s.t.Fatalf("never happened: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
		s.frame()
	}
	s.settle()
}

// every event carries the stage's time, which is what tells a second press
// on the same spot from a new one
func (s *stage) queue(events ...pointer.Event) {
	for _, event := range events {
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(renderTime)
		s.router.Queue(event)
		s.frame()
	}
}

// a press and its release land in their own frames, as they do from a hand,
// and a hand takes a moment to get there
func (s *stage) clickAt(at image.Point) {
	s.t.Helper()
	s.now = s.now.Add(300 * time.Millisecond)
	position := f32.Pt(float32(at.X), float32(at.Y))
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: position},
		pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: position},
		pointer.Event{Kind: pointer.Release, Position: position},
	)
	s.settle()
}

// press is one keystroke, down and up. Tab moves the focus on, which is what
// Gio's window does with a Tab no control asked for, and nothing in this app
// asks for one.
func (s *stage) press(name key.Name, modifiers key.Modifiers) {
	s.t.Helper()
	if name == key.NameTab {
		direction := key.FocusForward
		if modifiers.Contain(key.ModShift) {
			direction = key.FocusBackward
		}
		s.router.MoveFocus(direction)
		// as the window does after it moves the focus: scroll what took it into view
		s.router.RevealFocus(image.Rectangle{Max: s.size})
	} else {
		s.router.Queue(key.Event{Name: name, Modifiers: modifiers, State: key.Press})
		s.frame()
		s.router.Queue(key.Event{Name: name, Modifiers: modifiers, State: key.Release})
	}
	s.frame()
	s.settle()
}

// control finds what a screen reader would call name and treat as class.
// Text names the area it is drawn in too, so the class is what tells the
// rail's Overview from the header's.
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == class && (node.Desc.Label == name || node.Desc.Description == name) {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

func (s *stage) click(name string, class semantic.ClassOp) {
	s.t.Helper()
	node, ok := s.control(name, class)
	if !ok {
		s.t.Fatalf("no %v on screen is called %q; there is: %s", class, name, strings.Join(s.names(), ", "))
	}
	bounds := node.Desc.Bounds
	at := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
	if !at.In(image.Rectangle{Max: s.size}) {
		s.t.Fatalf("%q is drawn at %v, outside the window", name, bounds)
	}
	s.clickAt(at)
}

// shows reports whether the words are on screen.
func (s *stage) shows(words string) bool {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Label == words {
			return true
		}
	}
	return false
}

func (s *stage) names() []string {
	var names []string
	for _, node := range s.router.AppendSemantics(nil) {
		name := node.Desc.Label
		if name == "" {
			name = node.Desc.Description
		}
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// on asserts the place the window shows.
func (s *stage) on(page, sub string) {
	s.t.Helper()
	if got := s.shell.Route(); got.Page != page || got.Sub != sub {
		s.t.Fatalf("the window shows %q, want %q", got, Route{Page: page, Sub: sub})
	}
}
