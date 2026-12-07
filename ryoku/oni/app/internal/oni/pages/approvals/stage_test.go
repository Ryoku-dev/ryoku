package approvals

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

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
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// stageTime is the moment the demo and the stage start at.
var stageTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// stage is the approvals page alone in a pane, against the demo daemon
// through the real store, with a real input router and no window: a test
// points, presses and types as a person does and finds controls by the name
// a screen reader would say.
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
	// seeded is how many approvals the demo had waiting when the stage
	// opened: Oni's own and the bots' questions, all of which the page lists
	seeded int

	// went is where the page asked the window to go, newest last.
	went []string
	// toasts are the notices the page asked the window to show.
	toasts []string
}

type stageOptions struct {
	look look.Choice
	size image.Point
	// moving keeps motion on; a still stage lands every change at once.
	moving bool
	route  string
	// fresh starts the daemon as a first run finds Oni.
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
		options.size = image.Pt(1092, 696)
	}
	s := &stage{t: t, size: options.size, now: stageTime, page: New()}
	s.page.Route(options.route)
	daemon, err := demo.Start(demo.Options{Dir: run, Fresh: options.fresh, Now: func() time.Time { return stageTime }})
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
	s.await("the rules, the grants and the paths are read", func() bool {
		return s.page.rules.loaded && s.page.grants.loaded && s.page.shield.hide.loaded
	})
	// the page is Oni's gate: the bots' questions it also lists are the
	// Inbox's business, and the demo's are answered so the tests read
	// Oni's own approvals
	for _, approval := range s.store.Snapshot().Pending {
		if approval.Kind == "bot" {
			if err := s.admin().Call(bg, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: approval.ID, Verdict: wire.VerdictDeny}, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.await("only Oni's approvals wait", func() bool {
		for _, approval := range s.store.Snapshot().Pending {
			if approval.Kind == "bot" {
				return false
			}
		}
		return true
	})
	s.seeded = len(s.store.Snapshot().Pending)
	s.await("the waiting approvals are drawn", func() bool { return len(s.page.waiting.asks) == s.seeded })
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
	snap := s.store.Snapshot()
	paint.FillShape(gtx.Ops, th.Planes().Pane, clip.Rect(image.Rectangle{Max: s.size}).Op())
	// the window shows a page only once the daemon's state was read
	if snap.Loaded {
		env := &pages.Env{
			Th: th, Conn: s.store, Snap: snap, Reduce: anim.Reduced(),
			Toast:   func(text string) { s.toasts = append(s.toasts, text) },
			Dialog:  func(layout.Widget) {},
			Confirm: func(pages.Confirm) {},
			Navigate: func(page, sub string) {
				s.went = append(s.went, strings.TrimSuffix(page+"/"+sub, "/"))
				if page == pages.Approvals {
					s.page.Route(sub)
					s.dirty.Store(true)
				}
			},
			Now: func() time.Time { return gtx.Now },
		}
		s.page.Layout(gtx, env)
	}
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

// run plays motion out on the stage's clock for a stretch of it.
func (s *stage) run(stretch time.Duration) {
	end := s.now.Add(stretch)
	for s.now.Before(end) {
		s.frame()
	}
}

func (s *stage) queue(events ...pointer.Event) {
	for _, event := range events {
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(stageTime)
		s.router.Queue(event)
		s.frame()
	}
}

// clickAt presses and releases in frames of their own, a moment after the
// last press, as a hand does.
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
	} else {
		s.router.Queue(key.Event{Name: name, State: key.Press})
		s.frame()
		s.router.Queue(key.Event{Name: name, State: key.Release})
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

// kitTag is the clickable of one part of a kit control, which the kit keeps
// to itself: a test has to know where the keyboard is to say where Tab took
// it. The part's clickable is the first thing in it.
func kitTag(control any, parts string, index int) event.Tag {
	part := reflect.ValueOf(control).Elem().FieldByName(parts).Index(index)
	return (*widget.Clickable)(unsafe.Pointer(part.UnsafeAddr()))
}

// gtx is a context at the stage's clock that draws nowhere, for reading
// where a motion stands.
func (s *stage) gtx() layout.Context {
	return layout.Context{Ops: new(op.Ops), Now: s.now}
}

// node is one thing a screen reader would find.
type node = input.SemanticNode

// nodes are what a screen reader would find, in drawing order.
func (s *stage) nodes() []input.SemanticNode { return s.router.AppendSemantics(nil) }

func visible(s *stage, node input.SemanticNode) bool {
	b := node.Desc.Bounds
	return b.Dx() > 0 && b.Dy() > 0 && b.Min.Y >= 0 && b.Max.Y <= s.size.Y
}

// control finds the first thing called name that is of class.
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.nodes() {
		if node.Desc.Class == class && (node.Desc.Label == name || (node.Desc.Label == "" && node.Desc.Description == name)) {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

// within finds the thing called name, of class, that stands inside the
// area called group: one approval's plaque among several with the same words.
func (s *stage) within(group, name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	var frame image.Rectangle
	found := false
	for _, node := range s.nodes() {
		if node.Desc.Label == group && node.Desc.Class == semantic.Unknown {
			// a name is drawn as text too; the widest area of that name is the group
			if !found || node.Desc.Bounds.Dx()*node.Desc.Bounds.Dy() > frame.Dx()*frame.Dy() {
				frame, found = node.Desc.Bounds, true
			}
		}
	}
	if !found {
		return input.SemanticNode{}, false
	}
	for _, node := range s.nodes() {
		labelled := node.Desc.Label == name || (node.Desc.Label == "" && node.Desc.Description == name)
		if node.Desc.Class == class && labelled && centre(node.Desc.Bounds).In(frame) {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

// beside finds the thing called name, of class, on the line of the words
// row: one setting's control among several with the same words.
func (s *stage) beside(row, name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	anchor, ok := s.control(row, semantic.Unknown)
	if !ok {
		return input.SemanticNode{}, false
	}
	best, bestGap := input.SemanticNode{}, 1<<30
	for _, node := range s.nodes() {
		labelled := node.Desc.Label == name || (node.Desc.Label == "" && node.Desc.Description == name)
		if node.Desc.Class != class || !labelled {
			continue
		}
		gap := centre(node.Desc.Bounds).Y - centre(anchor.Desc.Bounds).Y
		if gap < 0 {
			gap = -gap
		}
		if gap < bestGap {
			best, bestGap = node, gap
		}
	}
	return best, bestGap < 48
}

// said is what the thing called name says about itself.
func (s *stage) said(name string) string {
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

// reach turns the wheel over the work pane until find gives something that
// is wholly in view.
func (s *stage) reach(what string, find func() (input.SemanticNode, bool)) input.SemanticNode {
	s.t.Helper()
	for range 60 {
		node, ok := find()
		if ok && visible(s, node) {
			return node
		}
		distance := float32(90)
		if ok && node.Desc.Bounds.Min.Y < 0 {
			distance = -90
		}
		s.wheel(image.Pt(s.size.X*3/4, s.size.Y/2), distance)
	}
	s.t.Fatalf("%s could not be scrolled into the pane; there is: %s", what, strings.Join(s.names(), " | "))
	return input.SemanticNode{}
}

func (s *stage) click(name string, class semantic.ClassOp) {
	s.t.Helper()
	node := s.reach(name, func() (input.SemanticNode, bool) { return s.control(name, class) })
	s.clickAt(centre(node.Desc.Bounds))
}

func (s *stage) clickWithin(group, name string) {
	s.t.Helper()
	node := s.reach(name+" of "+group, func() (input.SemanticNode, bool) { return s.within(group, name, semantic.Button) })
	s.clickAt(centre(node.Desc.Bounds))
}

func (s *stage) clickBeside(row, name string, class semantic.ClassOp) {
	s.t.Helper()
	node := s.reach(name+" beside "+row, func() (input.SemanticNode, bool) { return s.beside(row, name, class) })
	s.clickAt(centre(node.Desc.Bounds))
}

// shows reports whether the words are on screen.
func (s *stage) shows(words string) bool {
	for _, node := range s.nodes() {
		if node.Desc.Label == words && node.Desc.Bounds.Dy() > 0 {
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

// admin is a second connection to the daemon, for what happens elsewhere
// while the page is open: an answer on the desktop, a grant taken back.
func (s *stage) admin() *client.Conn {
	s.t.Helper()
	c, err := client.Dial(context.Background(), wire.SideAdmin)
	if err != nil {
		s.t.Fatalf("dial the daemon: %v", err)
	}
	s.t.Cleanup(func() { c.Close() })
	return c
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
