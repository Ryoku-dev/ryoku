package activity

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
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

// base is the moment the stage starts at: a working afternoon, the same one
// the window's own renders show.
var base = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// stage is the page against the demo daemon with a real input router and
// no window: a test points, presses and types the way a person does, and
// finds controls by the name a screen reader would say. The daemon's clock
// is the stage's, so "today" is the same day for both.
type stage struct {
	t      *testing.T
	demo   *demo.Daemon
	store  *conn.Store
	theme  *look.Theme
	page   *Page
	router input.Router
	// origins stands in for the window's: where a press landed
	origins widgets.Origins
	ops     op.Ops
	size    image.Point
	now     time.Time
	clock   atomic.Int64
	dirty   atomic.Bool

	toasts   []string
	went     []string
	overlays []layout.Widget
}

type stageOptions struct {
	size  image.Point
	look  look.Choice
	route string
	// quiet starts on a machine where nothing has happened yet.
	quiet bool
	// moving leaves motion on; a still stage is the default, so a step
	// does not wait for an animation.
	moving bool
}

func newStage(t *testing.T, options stageOptions) *stage {
	t.Helper()
	root := t.TempDir()
	for name, directory := range map[string]string{
		"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache",
	} {
		t.Setenv(name, filepath.Join(root, directory))
	}
	// unix socket paths are short, so the runtime directory is not under the test's long one
	run, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(run) })
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("WAYLAND_DISPLAY", "")

	if options.size == (image.Point{}) {
		// the window's default size less its rail and header
		options.size = image.Pt(1100, 704)
	}
	if options.look == (look.Choice{}) {
		options.look = look.Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}
	}
	s := &stage{t: t, size: options.size, now: base, page: New()}
	s.clock.Store(base.UnixNano())
	s.demo, err = demo.Start(demo.Options{
		Dir: run, Fresh: options.quiet, Now: func() time.Time { return time.Unix(0, s.clock.Load()).UTC() },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.demo.Close)
	s.store = conn.New(conn.Options{
		Invalidate: func() { s.dirty.Store(true) },
		TurnOn:     s.demo.TurnOn, TurnOff: s.demo.TurnOff,
		RetryMin: 5 * time.Millisecond, RetryMax: 40 * time.Millisecond,
	})
	s.store.Start()
	t.Cleanup(s.store.Close)
	s.theme = look.NewFor(look.Read(options.look), nil)
	anim.SetReduce(!options.moving)
	t.Cleanup(func() { anim.SetReduce(false) })
	if options.route != "" {
		s.page.Route(options.route)
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		if snap := s.store.Snapshot(); snap.Phase == conn.Ready && snap.Loaded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the demo daemon never answered")
		}
		time.Sleep(2 * time.Millisecond)
	}
	s.settle()
	return s
}

func (s *stage) frame() {
	s.ops.Reset()
	s.clock.Store(s.now.UnixNano())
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
			Toast:    func(text string) { s.toasts = append(s.toasts, text) },
			Dialog:   func(overlay layout.Widget) { s.overlays = append(s.overlays, overlay) },
			Confirm:  func(pages.Confirm) {},
			Navigate: func(page, sub string) { s.went = append(s.went, strings.TrimSuffix(page+"/"+sub, "/")) },
			Now:      func() time.Time { return gtx.Now },
		}
		s.page.Layout(gtx, env)
		for _, overlay := range s.overlays {
			overlay(gtx)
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
	deadline := time.Now().Add(8 * time.Second)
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

// pass lets the stage's clock run for a while, drawing every frame that is
// asked for on the way.
func (s *stage) pass(d time.Duration) {
	end := s.now.Add(d)
	for s.now.Before(end) {
		at, wake := s.router.WakeupTime()
		if s.dirty.Swap(false) || (wake && !at.After(s.now)) {
			s.frame()
			continue
		}
		if wake && at.Before(end) {
			s.now = at
			continue
		}
		s.now = end
	}
	s.frame()
	s.settle()
}

// every event carries the stage's time, which is what tells a second press
// on the same spot from a new one
func (s *stage) queue(events ...pointer.Event) {
	for _, event := range events {
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(base)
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

// wheel turns the wheel over a point; a positive distance goes down the list.
func (s *stage) wheel(at image.Point, distance float32) {
	s.t.Helper()
	position := f32.Pt(float32(at.X), float32(at.Y))
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: position},
		pointer.Event{Kind: pointer.Scroll, Position: position, Scroll: f32.Pt(0, distance)},
	)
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

// typeText types into whatever holds the keyboard.
func (s *stage) typeText(text string) {
	s.t.Helper()
	s.router.Queue(key.EditEvent{Text: text})
	s.frame()
	s.settle()
}

// control finds what a screen reader would call name and treat as class.
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.router.AppendSemantics(nil) {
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

func (s *stage) click(name string, class semantic.ClassOp) {
	s.t.Helper()
	node, ok := s.control(name, class)
	if !ok {
		s.t.Fatalf("no %v on screen is called %q; there is: %s", class, name, strings.Join(s.names(), " | "))
	}
	at := centre(node)
	if !at.In(image.Rectangle{Max: s.size}) {
		s.t.Fatalf("%q is drawn at %v, outside the stage", name, node.Desc.Bounds)
	}
	s.clickAt(at)
}

// shows reports whether the words are on screen, as a name or as what is
// said about a name.
func (s *stage) shows(words string) bool {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Label == words || node.Desc.Description == words {
			return true
		}
	}
	return false
}

// showing reports whether anything on screen has the words in it.
func (s *stage) showing(part string) bool {
	for _, node := range s.router.AppendSemantics(nil) {
		if strings.Contains(node.Desc.Label, part) || strings.Contains(node.Desc.Description, part) {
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

// rows are the timeline's rows on screen, top to bottom, by title.
func (s *stage) rows() []input.SemanticNode {
	var rows []input.SemanticNode
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == semantic.Button && node.Desc.Bounds.Dx() > s.size.X/2 {
			rows = append(rows, node)
		}
	}
	return rows
}

// titles are the rows' titles, top to bottom.
func (s *stage) titles() []string {
	var titles []string
	for _, node := range s.rows() {
		titles = append(titles, node.Desc.Label)
	}
	return titles
}
