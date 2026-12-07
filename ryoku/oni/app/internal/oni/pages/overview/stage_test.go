package overview

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
)

// stageTime is the moment the demo and the stage start at: a working
// afternoon, so the ledger has a day behind it.
var stageTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// stage is the overview alone in a pane, against the demo daemon through the
// real store, with a real input router and no window: a test points, presses
// and types as a person does and finds controls by the name a screen reader
// would say.
type stage struct {
	t      *testing.T
	demo   *demo.Daemon
	store  *conn.Store
	page   *Page
	theme  *look.Theme
	router input.Router
	ops    op.Ops
	size   image.Point
	now    time.Time
	dirty  atomic.Bool

	// went is where the page asked the window to go, newest last.
	went []string
}

type stageOptions struct {
	look look.Choice
	size image.Point
	// moving keeps motion on; a still stage lands every change at once.
	moving bool
	// tick lets the demo finish requests and bring approvals while the test runs.
	tick bool
	// fresh starts the demo as a first run finds Oni: nothing chosen, connected or stored.
	fresh bool
}

func newStage(t *testing.T, options stageOptions) *stage {
	t.Helper()
	root := t.TempDir()
	for name, directory := range map[string]string{
		"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache",
	} {
		t.Setenv(name, filepath.Join(root, directory))
	}
	// a unix socket's path is short, and a test's own temporary directory is not
	run, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(run) })
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("WAYLAND_DISPLAY", "")

	if options.look == (look.Choice{}) {
		options.look = look.Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}
	}
	if options.size == (image.Point{}) {
		options.size = image.Pt(1100, 704)
	}
	s := &stage{t: t, size: options.size, now: stageTime, page: New()}
	daemon, err := demo.Start(demo.Options{Dir: run, Now: func() time.Time { return stageTime }, Tick: options.tick, Fresh: options.fresh})
	if err != nil {
		t.Fatal(err)
	}
	s.demo = daemon
	t.Cleanup(daemon.Close)
	s.store = conn.New(conn.Options{
		Invalidate: func() { s.dirty.Store(true) }, TurnOn: daemon.TurnOn, TurnOff: daemon.TurnOff,
		RetryMin: 20 * time.Millisecond, RetryMax: 100 * time.Millisecond,
	})
	s.store.Start()
	t.Cleanup(s.store.Close)
	s.theme = look.NewFor(look.Read(options.look), nil)
	anim.SetReduce(!options.moving)
	t.Cleanup(func() { anim.SetReduce(false) })

	s.await("the demo daemon answers", func() bool { return s.store.Snapshot().Phase == conn.Ready })
	s.await("the ledger is read", func() bool { return s.page.usage.have })
	return s
}

// frame draws the page once, as the window would with the page on its stage.
func (s *stage) frame() {
	s.ops.Reset()
	gtx := layout.Context{
		Ops: &s.ops, Now: s.now, Source: s.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(s.size),
	}
	s.store.Drain()
	th := s.theme.Theme
	env := &pages.Env{
		Th: th, Conn: s.store, Snap: s.store.Snapshot(), Reduce: anim.Reduced(),
		Toast:    func(string) {},
		Dialog:   func(layout.Widget) {},
		Confirm:  func(pages.Confirm) {},
		Navigate: func(page, sub string) { s.went = append(s.went, strings.TrimSuffix(page+"/"+sub, "/")) },
		Now:      func() time.Time { return gtx.Now },
	}
	paint.FillShape(gtx.Ops, th.Planes().Pane, clip.Rect(image.Rectangle{Max: s.size}).Op())
	s.page.Layout(gtx, env)
	s.router.Frame(&s.ops)
	s.now = s.now.Add(16 * time.Millisecond)
}

// settle draws until the daemon's answers stop arriving and nothing asks for
// another frame.
func (s *stage) settle() {
	s.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for quiet := 0; quiet < 6; {
		if time.Now().After(deadline) {
			s.t.Fatal("the page never came to rest")
		}
		time.Sleep(3 * time.Millisecond)
		// a wake that is still ahead is something due later, not work left to do now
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

// until draws only the frames the page or the store ask for until something
// is true, and stops there: what the change set moving is still moving, and
// the stage's clock has not run ahead of it.
func (s *stage) until(what string, ready func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			s.t.Fatalf("never happened: %s", what)
		}
		at, wake := s.router.WakeupTime()
		if s.dirty.Swap(false) || wake && !at.After(s.now) {
			s.frame()
			continue
		}
		time.Sleep(time.Millisecond)
	}
	// reading the router's wake-up takes it; this frame leaves whatever the page still wants asked for anew
	s.frame()
}

// await draws until the daemon's answer has made something true and what
// followed from it has come to rest.
func (s *stage) await(what string, ready func() bool) {
	s.t.Helper()
	s.until(what, ready)
	s.settle()
}

func (s *stage) queue(events ...pointer.Event) {
	for _, event := range events {
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(stageTime)
		s.router.Queue(event)
		s.frame()
	}
}

// moveTo rests the pointer on a point without pressing.
func (s *stage) moveTo(at image.Point) {
	s.t.Helper()
	s.queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(float32(at.X), float32(at.Y))})
	s.settle()
}

// clickAt presses and releases in frames of their own, a moment after the
// last press, as a hand does.
func (s *stage) clickAt(at image.Point) {
	s.t.Helper()
	s.tap(at)
	s.settle()
}

// tap is a press and its release, without waiting for what they set off.
func (s *stage) tap(at image.Point) {
	s.t.Helper()
	s.now = s.now.Add(300 * time.Millisecond)
	position := f32.Pt(float32(at.X), float32(at.Y))
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: position},
		pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: position},
		pointer.Event{Kind: pointer.Release, Position: position},
	)
}

// wheel turns the wheel over a point by a distance in pixels.
func (s *stage) wheel(at image.Point, distance float32) {
	s.t.Helper()
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: f32.Pt(float32(at.X), float32(at.Y))},
		pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(float32(at.X), float32(at.Y)), Scroll: f32.Pt(0, distance)},
	)
	s.settle()
}

// press is one keystroke. Tab moves the focus on, as Gio's window does with
// a Tab no control asked for.
func (s *stage) press(name key.Name) {
	s.t.Helper()
	if name == key.NameTab {
		s.router.MoveFocus(key.FocusForward)
		// the window scrolls the focus into view after it moves it
		s.router.RevealFocus(image.Rectangle{Max: s.size})
	} else {
		s.router.Queue(key.Event{Name: name, State: key.Press})
		s.frame()
		s.router.Queue(key.Event{Name: name, State: key.Release})
	}
	s.frame()
	s.settle()
}

// nodes are what a screen reader would find, in drawing order.
func (s *stage) nodes() []input.SemanticNode { return s.router.AppendSemantics(nil) }

// control finds the first thing called name that is of class.
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.nodes() {
		if node.Desc.Class == class && node.Desc.Label == name {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

// said is what the thing called name says about itself.
func (s *stage) said(name string) string {
	s.t.Helper()
	for _, node := range s.nodes() {
		if node.Desc.Label == name && node.Desc.Description != "" {
			return node.Desc.Description
		}
	}
	return ""
}

func centre(bounds image.Rectangle) image.Point {
	return image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
}

// reach turns the wheel until the thing called name is wholly in the pane.
func (s *stage) reach(name string, class semantic.ClassOp) input.SemanticNode {
	s.t.Helper()
	for range 40 {
		node, ok := s.control(name, class)
		if ok && node.Desc.Bounds.Max.Y <= s.size.Y && node.Desc.Bounds.Min.Y >= 0 {
			return node
		}
		s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 120)
	}
	s.t.Fatalf("no %v called %q could be scrolled into the pane; there is: %s", class, name, strings.Join(s.names(), ", "))
	return input.SemanticNode{}
}

func (s *stage) click(name string, class semantic.ClassOp) {
	s.t.Helper()
	s.clickAt(centre(s.reach(name, class).Desc.Bounds))
}

// shows reports whether the words are on screen.
func (s *stage) shows(words string) bool {
	for _, node := range s.nodes() {
		if node.Desc.Label == words {
			return true
		}
	}
	return false
}

func (s *stage) names() []string {
	var names []string
	for _, node := range s.nodes() {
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

// idleFrames follows the frames the page asks for through a settling
// stretch, then counts the ones it asks for in the stretch after it.
func (s *stage) idleFrames(settle, duration time.Duration) int {
	s.t.Helper()
	start := s.now.Add(settle)
	end := start.Add(duration)
	frames := 0
	for s.now.Before(end) {
		at, wake := s.router.WakeupTime()
		if !wake || at.After(end) {
			break
		}
		if at.After(s.now) {
			s.now = at
		}
		s.frame()
		if !at.Before(start) {
			frames++
		}
		if frames > 10000 {
			s.t.Fatal("the page never stopped asking for frames")
		}
	}
	return frames
}

// snapshot writes the pane as it stands to a PNG.
func (s *stage) snapshot(path string) {
	s.t.Helper()
	window, err := headless.NewWindow(s.size.X, s.size.Y)
	if err != nil {
		s.t.Fatalf("create the headless renderer: %v", err)
	}
	defer window.Release()
	s.frame()
	if err := window.Frame(&s.ops); err != nil {
		s.t.Fatalf("render a frame: %v", err)
	}
	frame := image.NewRGBA(image.Rectangle{Max: s.size})
	if err := window.Screenshot(frame); err != nil {
		s.t.Fatalf("capture the frame: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		s.t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, frame); err != nil {
		s.t.Fatal(err)
	}
}

func pointerMove(at image.Point) pointer.Event {
	return pointer.Event{Kind: pointer.Move, Position: f32.Pt(float32(at.X), float32(at.Y))}
}
