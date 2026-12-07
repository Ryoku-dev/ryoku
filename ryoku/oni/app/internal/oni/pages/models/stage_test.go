package models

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
	"gioui.org/io/event"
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
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

// stageTime is the moment the stage shows, the one the app's renders use.
var stageTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// stage is the page alone against the demo daemon, with a real input router
// and no window: a test points, presses and types the way a person does and
// finds controls by the name a screen reader would say. It stands in for
// the app's frame: it keeps the overlays, the confirmation and the toasts
// the page asks its frame for.
type stage struct {
	t      *testing.T
	daemon *demo.Daemon
	store  *conn.Store
	theme  *look.Theme
	page   *Page
	router input.Router
	ops    op.Ops
	// origins stands in for the window's: where a press landed
	origins widgets.Origins
	size    image.Point
	now     time.Time
	dirty   atomic.Bool

	overlays []layout.Widget
	confirm  kit.Confirm
	question pages.Confirm
	toasts   []string
	went     string
}

type stageOptions struct {
	demo.Options
	look  look.Choice
	size  image.Point
	route string
}

func newStage(t *testing.T, options stageOptions) *stage {
	t.Helper()
	root := t.TempDir()
	for name, directory := range map[string]string{
		"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache",
	} {
		t.Setenv(name, filepath.Join(root, directory))
	}
	// a socket path has to be short, so the runtime directory is not under the test's own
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
	options.Dir = run
	options.Now = func() time.Time { return stageTime }
	daemon, err := demo.Start(options.Options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(daemon.Close)
	s.daemon = daemon
	s.store = conn.New(conn.Options{
		Invalidate: func() { s.dirty.Store(true) },
		TurnOn:     daemon.TurnOn, TurnOff: daemon.TurnOff,
	})
	s.store.Start()
	t.Cleanup(s.store.Close)
	s.theme = look.NewFor(look.Read(options.look), nil)
	// a still stage: motion would only make every step wait for it
	anim.SetReduce(true)
	t.Cleanup(func() { anim.SetReduce(false) })

	deadline := time.Now().Add(8 * time.Second)
	for !s.store.Snapshot().Loaded {
		if time.Now().After(deadline) {
			t.Fatal("the demo daemon never answered")
		}
		time.Sleep(2 * time.Millisecond)
		s.store.Drain()
	}
	if options.route != "" {
		s.page.Route(options.route)
	}
	s.settle()
	return s
}

func (s *stage) frame() {
	s.ops.Reset()
	gtx := layout.Context{
		Ops: &s.ops, Now: s.now, Source: s.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(s.size),
	}
	s.store.Drain()
	th := s.theme.Theme
	paint.FillShape(gtx.Ops, th.Planes().Pane, clip.Rect(image.Rectangle{Max: s.size}).Op())
	s.overlays = s.overlays[:0]
	s.origins.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		env := &pages.Env{
			Th: th, Conn: s.store, Snap: s.store.Snapshot(), Reduce: anim.Reduced(),
			Toast: func(text string) { s.toasts = append(s.toasts, text) },
			Confirm: func(question pages.Confirm) {
				s.question = question
				s.confirm.SetConfirmationText("")
				s.confirm.Dialog.Open = true
				widgets.Grow(gtx, &s.confirm.Dialog, question.From)
				s.dirty.Store(true)
			},
			Dialog:   func(overlay layout.Widget) { s.overlays = append(s.overlays, overlay) },
			Navigate: func(page, sub string) { s.went = strings.TrimSuffix(page+"/"+sub, "/") },
			Now:      func() time.Time { return gtx.Now },
		}
		s.page.Layout(gtx, env)
		for _, overlay := range s.overlays {
			overlay(gtx)
		}
		q := s.question
		s.confirm.Danger = q.Danger
		if s.confirm.Layout(gtx, th, q.Title, q.Body, q.Action, q.Type) {
			if q.From != nil {
				q.From.Leave(gtx)
			}
			if q.Do != nil {
				q.Do()
			}
		}
		return layout.Dimensions{Size: s.size}
	})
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
			s.t.Fatal("the page never came to rest")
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
			s.t.Fatalf("never happened: %s; on screen: %s", what, strings.Join(s.names(), " | "))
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
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(stageTime)
		s.router.Queue(event)
		s.frame()
	}
}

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

// hold presses at one point and moves the pointer to another without
// letting go, as a drag in progress.
func (s *stage) hold(from, to image.Point) {
	s.t.Helper()
	s.now = s.now.Add(300 * time.Millisecond)
	start := f32.Pt(float32(from.X), float32(from.Y))
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: start},
		pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: start},
	)
	const steps = 6
	for step := 1; step <= steps; step++ {
		at := f32.Pt(
			start.X+float32(to.X-from.X)*float32(step)/steps,
			start.Y+float32(to.Y-from.Y)*float32(step)/steps,
		)
		s.queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: at})
	}
	s.frame()
}

func (s *stage) release(at image.Point) {
	s.t.Helper()
	s.queue(pointer.Event{Kind: pointer.Release, Position: f32.Pt(float32(at.X), float32(at.Y))})
	s.settle()
}

// press is one keystroke, down and up. Tab moves the focus on, which is what
// Gio's window does with a Tab no control asked for.
func (s *stage) press(name key.Name, modifiers key.Modifiers) {
	s.t.Helper()
	if name == key.NameTab {
		direction := key.FocusForward
		if modifiers.Contain(key.ModShift) {
			direction = key.FocusBackward
		}
		s.router.MoveFocus(direction)
	} else {
		s.router.Queue(key.Event{Name: name, Modifiers: modifiers, State: key.Press})
		s.frame()
		s.router.Queue(key.Event{Name: name, Modifiers: modifiers, State: key.Release})
	}
	s.frame()
	s.settle()
}

// write types text into whatever holds the keyboard.
func (s *stage) write(text string) {
	s.t.Helper()
	s.router.Queue(key.EditEvent{Text: text})
	s.frame()
	s.settle()
}

func (s *stage) nodes() []input.SemanticNode { return s.router.AppendSemantics(nil) }

// control finds what a screen reader would call name and treat as class.
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.nodes() {
		if node.Desc.Class == class && (node.Desc.Label == name || node.Desc.Description == name) {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

func centre(node input.SemanticNode) image.Point {
	bounds := node.Desc.Bounds
	return image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
}

// visible reports a control drawn whole inside the page.
func (s *stage) visible(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	node, ok := s.control(name, class)
	return node, ok && centre(node).In(image.Rectangle{Max: s.size}) && node.Desc.Bounds.Dy() > 0
}

// wheel turns the mouse wheel over a point.
func (s *stage) wheel(over image.Point, by float32) {
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: f32.Pt(float32(over.X), float32(over.Y))},
		pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(float32(over.X), float32(over.Y)), Scroll: f32.Pt(0, by)},
	)
	s.settle()
}

// must finds a control, turning the wheel over the list pane and then over
// the work pane when it is not in view, as a person looking for it would.
func (s *stage) must(name string, class semantic.ClassOp) input.SemanticNode {
	s.t.Helper()
	if node, ok := s.visible(name, class); ok {
		return node
	}
	list := image.Pt(s.size.X/6, s.size.Y*3/4)
	work := image.Pt(s.size.X*2/3, s.size.Y*3/4)
	for _, turn := range []struct {
		over image.Point
		by   float32
	}{{list, 140}, {list, -140}, {work, 140}, {work, -140}} {
		for range 40 {
			if node, ok := s.visible(name, class); ok {
				return node
			}
			s.wheel(turn.over, turn.by)
		}
	}
	s.t.Fatalf("no %v on screen is called %q; there is: %s", class, name, strings.Join(s.names(), " | "))
	return input.SemanticNode{}
}

func (s *stage) click(name string, class semantic.ClassOp) {
	s.t.Helper()
	s.clickAt(centre(s.must(name, class)))
}

// clickIn presses the control called name that lies inside the control
// called within: the button of one row among rows with the same button.
func (s *stage) clickIn(within, name string) {
	s.t.Helper()
	outer := s.must(within, semantic.Button).Desc.Bounds
	for _, node := range s.nodes() {
		if node.Desc.Label == name && node.Desc.Class == semantic.Button && centre(node).In(outer) && node.Desc.Bounds != outer {
			s.clickAt(centre(node))
			return
		}
	}
	s.t.Fatalf("%q has no %q in it; there is: %s", within, name, strings.Join(s.names(), " | "))
}

// tabTo presses Tab until the control laid out with tag holds the keyboard.
// A semantic node does not say who is focused, so the page's own control is
// what the stage asks about.
func (s *stage) tabTo(what string, tag event.Tag) {
	s.t.Helper()
	for range 400 {
		if s.router.Source().Focused(tag) {
			return
		}
		s.press(key.NameTab, 0)
	}
	s.t.Fatalf("Tab never reached %s", what)
}

func (s *stage) holds(tag event.Tag) bool { return s.router.Source().Focused(tag) }

// shows reports whether the words are on screen.
func (s *stage) shows(words string) bool {
	for _, node := range s.nodes() {
		if node.Desc.Label == words || node.Desc.Description == words {
			return true
		}
	}
	return false
}

// showsPart reports whether any name on screen contains the words.
func (s *stage) showsPart(words string) bool {
	for _, node := range s.nodes() {
		if strings.Contains(node.Desc.Label, words) || strings.Contains(node.Desc.Description, words) {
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

// accept answers the confirmation the page asked its frame for.
func (s *stage) accept(action string) {
	s.t.Helper()
	s.click(action, semantic.Button)
}

// png draws the page as it stands into a file under the directory named by
// ONI_MODELS_RENDERS, for the states only a hand can reach. Without that
// variable it draws nothing.
func (s *stage) png(name string) {
	s.t.Helper()
	directory := os.Getenv("ONI_MODELS_RENDERS")
	if directory == "" {
		return
	}
	window, err := headless.NewWindow(s.size.X, s.size.Y)
	if err != nil {
		s.t.Skipf("no headless renderer here: %v", err)
	}
	defer window.Release()
	s.now = s.now.Add(-16 * time.Millisecond)
	s.frame()
	if err := window.Frame(&s.ops); err != nil {
		s.t.Fatal(err)
	}
	shot := image.NewRGBA(image.Rectangle{Max: s.size})
	if err := window.Screenshot(shot); err != nil {
		s.t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(directory, name+".png"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, shot); err != nil {
		s.t.Fatal(err)
	}
}
