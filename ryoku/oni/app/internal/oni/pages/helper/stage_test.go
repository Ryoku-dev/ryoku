package helper

import (
	"context"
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
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// headerHeight is the strip the window draws over a page; the stage leaves
// the same room, so the page has the size it has in the window.
const headerHeight = 56

// stageTime is the moment the stage starts at.
var stageTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// stage is the page against the demo daemon with a real input router and
// no window, in the kit's own frame with the overlays the window gives a
// page: its dialogs, the confirm and the notices. A test points, presses
// and types the way a person does and finds controls by the name a screen
// reader would say.
type stage struct {
	t      *testing.T
	page   *Page
	store  *conn.Store
	daemon *demo.Daemon
	look   *look.Theme

	router input.Router
	ops    op.Ops
	size   image.Point
	now    time.Time
	dirty  atomic.Bool

	frame    kit.AppFrame
	origins  widgets.Origins
	confirm  kit.Confirm
	question pages.Confirm
	overlays []layout.Widget
	toasts   []string
	went     []string
	// chosen is the path the stand-in file chooser hands back.
	chosen string
	// ran is every program the page started, and how the stand-in answered.
	ran  [][]string
	code int
	said string
}

type stageOptions struct {
	size   image.Point
	pace   time.Duration
	choice look.Choice
	// fresh starts the daemon as a first run finds Oni.
	fresh bool
	// kura is the state the keeper starts in.
	kura string
}

func newStage(t *testing.T, options stageOptions) *stage {
	t.Helper()
	root := t.TempDir()
	for name, directory := range map[string]string{
		"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache",
	} {
		t.Setenv(name, filepath.Join(root, directory))
	}
	// a socket path has to stay short, so the runtime directory is not under the test's long one
	run, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(run) })
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("WAYLAND_DISPLAY", "")

	if options.size == (image.Point{}) {
		options.size = image.Pt(1180, 760)
	}
	if options.choice == (look.Choice{}) {
		options.choice = look.Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}
	}
	daemon, err := demo.Start(demo.Options{Dir: run, Pace: options.pace, Fresh: options.fresh, Kura: options.kura, Now: func() time.Time { return stageTime }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(daemon.Close)
	s := &stage{t: t, daemon: daemon, size: options.size, now: stageTime, page: New()}
	s.page.browsers.run = func(argv []string) (int, string) {
		s.ran = append(s.ran, argv)
		return s.code, s.said
	}
	s.store = conn.New(conn.Options{
		Invalidate: func() { s.dirty.Store(true) },
		TurnOn:     daemon.TurnOn, TurnOff: daemon.TurnOff,
		RetryMin: 2 * time.Millisecond, RetryMax: 10 * time.Millisecond, OffPoll: 10 * time.Millisecond,
	})
	s.store.Start()
	t.Cleanup(s.store.Close)
	s.look = look.NewFor(look.Read(options.choice), nil)
	// a still stage: motion would only make every step wait for it
	anim.SetReduce(true)
	t.Cleanup(func() { anim.SetReduce(false) })
	s.await("the demo daemon answers", func() bool { return s.store.Snapshot().Phase == conn.Ready })
	return s
}

func (s *stage) draw() {
	s.ops.Reset()
	gtx := layout.Context{
		Ops: &s.ops, Now: s.now, Source: s.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(s.size),
	}
	th := s.look.Theme
	s.store.Drain()
	snap := s.store.Snapshot()
	s.overlays = s.overlays[:0]
	s.origins.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		env := &pages.Env{
			Th: th, Conn: s.store, Snap: snap, Reduce: anim.Reduced(),
			Toast: func(text string) { s.toasts = append(s.toasts, text) },
			Confirm: func(question pages.Confirm) {
				s.question = question
				s.confirm.SetConfirmationText("")
				s.confirm.Dialog.Open = true
				widgets.Grow(gtx, &s.confirm.Dialog, question.From)
			},
			Choose: func(title string, chosen func(path string), unavailable func()) {
				if s.chosen == "" {
					unavailable()
					return
				}
				chosen(s.chosen)
			},
			Dialog:   func(overlay layout.Widget) { s.overlays = append(s.overlays, overlay) },
			Navigate: func(page, sub string) { s.went = append(s.went, strings.TrimSuffix(page+"/"+sub, "/")) },
			Now:      func() time.Time { return gtx.Now },
		}
		return s.frame.Layout(gtx, th, kit.AppFrameContent{
			Work: func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Max
				// as the window does: a page is drawn only while Oni is on and its state was read
				if snap.Phase == conn.Off || !snap.Loaded {
					return layout.Dimensions{Size: size}
				}
				top := gtx.Dp(headerHeight)
				offset := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
				gtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-top))
				s.page.Layout(gtx, env)
				offset.Pop()
				return layout.Dimensions{Size: size}
			},
			Overlays: func(gtx layout.Context) layout.Dimensions {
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
				return layout.Dimensions{Size: gtx.Constraints.Max}
			},
		})
	})
	s.router.Frame(&s.ops)
	s.now = s.now.Add(16 * time.Millisecond)
}

// settle draws until the daemon's answers stop arriving and nothing asks
// for another frame.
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
		s.draw()
	}
	s.draw()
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
		s.draw()
	}
	s.settle()
}

// every event carries the stage's time, which is what tells a second press
// on the same spot from a new one
func (s *stage) queue(events ...pointer.Event) {
	for _, event := range events {
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(stageTime)
		s.router.Queue(event)
		s.draw()
	}
}

// a press and its release land in their own frames, as they do from a hand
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
func (s *stage) wheel(at image.Point, distance int) {
	s.t.Helper()
	position := f32.Pt(float32(at.X), float32(at.Y))
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: position},
		pointer.Event{Kind: pointer.Scroll, Position: position, Scroll: f32.Pt(0, float32(distance))},
	)
	s.settle()
}

// press is one keystroke, down and up. Tab moves the focus on, which is
// what Gio's window does with a Tab no control asked for.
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
		s.draw()
		s.router.Queue(key.Event{Name: name, Modifiers: modifiers, State: key.Release})
	}
	s.draw()
	s.settle()
}

// typeText types into the control that holds the keyboard.
func (s *stage) typeText(text string) {
	s.t.Helper()
	s.router.Queue(key.EditEvent{Text: text})
	s.draw()
	s.settle()
}

// control finds what a screen reader would call name and treat as class.
// Of several with one name it is the one drawn last, which is the one on
// top: a plaque in a dialog over a row of the list behind it.
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	var found input.SemanticNode
	ok := false
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == class && (node.Desc.Label == name || node.Desc.Description == name) {
			found, ok = node, true
		}
	}
	return found, ok
}

// reach scrolls the work pane until the named control is inside the
// window, the way a reader turns the wheel to get to a section.
func (s *stage) reach(name string, class semantic.ClassOp) input.SemanticNode {
	s.t.Helper()
	inside := image.Rect(0, headerHeight+16, s.size.X, s.size.Y-8)
	for turn := range 60 {
		node, ok := s.control(name, class)
		if ok {
			bounds := node.Desc.Bounds
			centre := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
			if centre.In(inside) {
				return node
			}
			if centre.Y < inside.Min.Y {
				s.wheel(image.Pt(s.size.X-200, s.size.Y/2), -160)
				continue
			}
		}
		// down to the foot of the pane first, then back up: what is off screen has no place to steer by
		distance := 160
		if !ok && turn >= 30 {
			distance = -160
		}
		s.wheel(image.Pt(s.size.X-200, s.size.Y/2), distance)
	}
	s.t.Fatalf("no %v called %q could be scrolled into view; there is: %s", class, name, strings.Join(s.names(), " | "))
	return input.SemanticNode{}
}

func (s *stage) click(name string, class semantic.ClassOp) {
	s.t.Helper()
	node, ok := s.control(name, class)
	if !ok {
		s.t.Fatalf("no %v on screen is called %q; there is: %s", class, name, strings.Join(s.names(), " | "))
	}
	bounds := node.Desc.Bounds
	at := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
	if !at.In(image.Rectangle{Max: s.size}) {
		s.t.Fatalf("%q is drawn at %v, outside the window", name, bounds)
	}
	s.clickAt(at)
}

// use scrolls a control of the work pane into view and presses it.
func (s *stage) use(name string, class semantic.ClassOp) {
	s.t.Helper()
	s.reach(name, class)
	s.click(name, class)
}

// shows reports whether the words are on screen, whole or as part of a line.
func (s *stage) shows(words string) bool {
	for _, node := range s.router.AppendSemantics(nil) {
		if strings.Contains(node.Desc.Label, words) || strings.Contains(node.Desc.Description, words) {
			return true
		}
	}
	return false
}

func (s *stage) want(words string) {
	s.t.Helper()
	if !s.shows(words) {
		s.t.Fatalf("the page does not say %q; it says: %s", words, strings.Join(s.names(), " | "))
	}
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

// settings is oni.helper as the daemon reports it now.
func (s *stage) settings() wire.HelperSettings { return s.daemon.HelperSettings() }

// call runs an op on a connection of the test's own and reads its answer.
func (s *stage) call(op string, args, result any) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := client.Dial(ctx, wire.SideAdmin)
	if err != nil {
		s.t.Fatal(err)
	}
	defer c.Close()
	if err := c.Call(ctx, op, args, result); err != nil {
		s.t.Fatal(err)
	}
}

// clickFirst presses the first control drawn with a name, where several
// share it.
func (s *stage) clickFirst(name string, class semantic.ClassOp) {
	s.t.Helper()
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == class && (node.Desc.Label == name || node.Desc.Description == name) {
			b := node.Desc.Bounds
			s.clickAt(image.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2))
			return
		}
	}
	s.t.Fatalf("no %v called %q; there is: %s", class, name, strings.Join(s.names(), " | "))
}

// later lets the page's clock run on, so it reads the daemon again.
func (s *stage) later(d time.Duration) {
	s.now = s.now.Add(d)
	s.settle()
}
