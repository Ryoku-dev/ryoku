package knowledge

import (
	"context"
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
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// headerHeight is the strip the window draws over a page; the stage leaves
// the same room, so the page has the size it has in the window.
const headerHeight = 56

// stageTime is the moment the stage starts at.
var stageTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// stage is the page against the demo daemon with a real input router and no
// window, in the kit's own frame with what the window gives a page: the
// confirm, the notices, and Escape for the sheet. A test points, presses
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
	confirm  kit.Confirm
	question pages.Confirm
	overlays []layout.Widget
	toasts   []string
	// sub is the place inside the page the window shows.
	sub string
	// holder is the control that held the keyboard in the last frame.
	holder string
}

type stageOptions struct {
	size   image.Point
	pace   time.Duration
	choice look.Choice
	route  string
	// before runs on the daemon ahead of the page's first reading.
	before func(d *demo.Daemon)
	// moving leaves motion on, for the frame counts.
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
	daemon, err := demo.Start(demo.Options{Dir: run, Pace: options.pace, Now: func() time.Time { return stageTime }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(daemon.Close)
	if options.before != nil {
		options.before(daemon)
	}
	s := &stage{t: t, daemon: daemon, size: options.size, now: stageTime, page: New()}
	s.store = conn.New(conn.Options{
		Invalidate: func() { s.dirty.Store(true) },
		TurnOn:     daemon.TurnOn, TurnOff: daemon.TurnOff,
		RetryMin: 2 * time.Millisecond, RetryMax: 10 * time.Millisecond, OffPoll: 10 * time.Millisecond,
	})
	s.store.Start()
	t.Cleanup(s.store.Close)
	s.look = look.NewFor(look.Read(options.choice), nil)
	// a still stage: motion would only make every step wait for it
	anim.SetReduce(!options.moving)
	t.Cleanup(func() { anim.SetReduce(false) })
	s.open(options.route)
	s.await("the demo daemon answers", func() bool { return s.store.Snapshot().Phase == conn.Ready })
	return s
}

// open shows a place inside the page, as the window does for a route.
func (s *stage) open(sub string) {
	s.sub = sub
	s.page.Route(sub)
	s.dirty.Store(true)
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
	env := &pages.Env{
		Th: th, Conn: s.store, Snap: snap, Reduce: anim.Reduced(),
		Toast: func(text string) { s.toasts = append(s.toasts, text) },
		Confirm: func(question pages.Confirm) {
			s.question = question
			s.confirm.SetConfirmationText("")
			s.confirm.Dialog.Open = true
		},
		Dialog: func(overlay layout.Widget) { s.overlays = append(s.overlays, overlay) },
		Navigate: func(page, sub string) {
			if page != pages.Knowledge {
				s.t.Errorf("the page left for %q", page)
			}
			s.open(sub)
		},
		Now: func() time.Time { return gtx.Now },
	}
	s.frame.Layout(gtx, th, kit.AppFrameContent{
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
			s.holder = ""
			for name, tag := range s.controls() {
				if gtx.Focused(tag) {
					s.holder = name
				}
			}
			offset.Pop()
			return layout.Dimensions{Size: size}
		},
		Overlays: func(gtx layout.Context) layout.Dimensions {
			for _, overlay := range s.overlays {
				overlay(gtx)
			}
			q := s.question
			s.confirm.Danger = q.Danger
			if s.confirm.Layout(gtx, th, q.Title, q.Body, q.Action, q.Type) && q.Do != nil {
				q.Do()
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		},
		// the window's own rule: the Escape nothing else used leaves a page's inner place
		DismissOverlay: func() bool {
			if s.sub == "" {
				return false
			}
			s.open("")
			return true
		},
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
func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == class && (node.Desc.Label == name || node.Desc.Description == name) {
			return node, true
		}
	}
	return input.SemanticNode{}, false
}

// reach scrolls the page until the named control is inside the window, the
// way a reader turns the wheel to get to a section.
func (s *stage) reach(name string, class semantic.ClassOp) input.SemanticNode {
	s.t.Helper()
	inside := image.Rect(0, headerHeight+16, s.size.X, s.size.Y-8)
	for range 40 {
		node, ok := s.control(name, class)
		if ok {
			bounds := node.Desc.Bounds
			centre := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
			if centre.In(inside) {
				return node
			}
			if centre.Y < inside.Min.Y {
				s.wheel(image.Pt(s.size.X/2, s.size.Y/2), -160)
				continue
			}
		}
		s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 160)
	}
	s.t.Fatalf("no %v called %q could be scrolled into view; there is: %s", class, name, strings.Join(s.names(), " | "))
	return input.SemanticNode{}
}

// click scrolls a control into view and presses it.
func (s *stage) click(name string, class semantic.ClassOp) {
	s.t.Helper()
	bounds := s.reach(name, class).Desc.Bounds
	s.clickAt(image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2))
}

// controls are the page's controls a test may want the keyboard on, by a
// short name of the test's own.
func (s *stage) controls() map[string]any {
	p := s.page
	return map[string]any{
		"refresh": &p.prowl.refresh.Clickable, "folder": &p.prowl.field.Editor, "index": &p.prowl.index.Clickable,
		"copy": &p.skill.copy.Clickable, "read": &p.skill.read.Clickable, "voice": &p.voice.toggle.Clickable,
		"clear": &p.asks.clear.Clickable, "back": &p.reader.back.Clickable, "sheet copy": &p.reader.copy.Clickable,
	}
}

// focusOn moves the keyboard to a control with Tab alone.
func (s *stage) focusOn(name string) {
	s.t.Helper()
	for range 40 {
		if s.holder == name {
			return
		}
		s.press(key.NameTab, 0)
	}
	s.t.Fatalf("Tab never reached %q; the keyboard is on %q", name, s.holder)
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

// says is what a screen reader reads after the name of a labelled area: a
// row's figures, a figure's value.
func (s *stage) says(label string) string {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Label == label && node.Desc.Description != "" {
			return node.Desc.Description
		}
	}
	return ""
}

func (s *stage) want(words string) {
	s.t.Helper()
	if !s.shows(words) {
		s.t.Fatalf("the page does not say %q; it says: %s", words, strings.Join(s.names(), " | "))
	}
}

func (s *stage) wantNot(words string) {
	s.t.Helper()
	if s.shows(words) {
		s.t.Fatalf("the page says %q and should not", words)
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

// ask runs one admin op on a connection of the test's own: what the page
// did has to be true there, not only on screen.
func ask[R any](s *stage, op string, args any) R {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := client.Dial(ctx, wire.SideAdmin)
	if err != nil {
		s.t.Fatal(err)
	}
	defer c.Close()
	var result R
	if err := c.Stream(ctx, op, args).Wait(&result); err != nil {
		s.t.Fatal(err)
	}
	return result
}

// idleFrames follows the frames the page asks for through a settling
// stretch and then counts the ones it asks for in the stretch after it.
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
		s.draw()
		if !at.Before(start) {
			frames++
		}
		if frames > 10000 {
			s.t.Fatal("the page never stopped asking for frames")
		}
	}
	return frames
}

// picture writes the stage as it stands to a PNG.
func (s *stage) picture(path string) {
	s.t.Helper()
	s.draw()
	window, err := headless.NewWindow(s.size.X, s.size.Y)
	if err != nil {
		s.t.Fatal(err)
	}
	defer window.Release()
	if err := window.Frame(&s.ops); err != nil {
		s.t.Fatal(err)
	}
	shot := image.NewRGBA(image.Rectangle{Max: s.size})
	if err := window.Screenshot(shot); err != nil {
		s.t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		s.t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, shot); err != nil {
		s.t.Fatal(err)
	}
}
