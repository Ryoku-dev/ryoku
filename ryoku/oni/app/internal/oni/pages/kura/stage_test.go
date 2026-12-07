package kura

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
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

// stageTime is the moment the stage's clock starts at, the frame's own
// render time, so a stage picture and a window picture agree.
var stageTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// headerHeight is the band the shell keeps over a page for its header.
const headerHeight = 56

type stageOptions struct {
	// fresh starts without a Kura store.
	fresh bool
	// motion leaves animation on; a still stage is the default.
	motion bool
	// start is the state Kura starts in, one of the demo's Kura words.
	start string
	size  image.Point
	look  look.Choice
	// growing gives the page the window's area for presses, so a dialog can
	// grow out of its opener. It lies over everything and is itself a target
	// in Gio's semantic tree, which is what control() reads to see what is on
	// top, so only the tests of growing ask for it.
	growing bool
}

// stage is the Kura page in the app's frame against the demo daemon, with
// a real input router and no window. A test points, presses and types the
// way a person does and finds controls by the name a screen reader says.
type stage struct {
	t      *testing.T
	daemon *demo.Daemon
	store  *conn.Store
	theme  *look.Theme
	page   *Page
	frameK kit.AppFrame
	// origins stands in for the window's: where a press landed
	origins widgets.Origins
	growing bool
	router  input.Router
	ops     op.Ops
	size    image.Point
	now     time.Time
	clock   atomic.Int64
	dirty   atomic.Bool

	overlays []layout.Widget
	confirm  kit.Confirm
	question pages.Confirm
	toasts   []string
	sub      string
}

func newStage(t *testing.T, options stageOptions) *stage {
	t.Helper()
	root := t.TempDir()
	for name, directory := range map[string]string{
		"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache",
	} {
		t.Setenv(name, filepath.Join(root, directory))
	}
	// a socket's path has a short limit, so the runtime directory is not under the test's long one
	run, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(run) })
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("WAYLAND_DISPLAY", "")

	s := &stage{t: t, size: image.Pt(1180, 760), now: stageTime, page: New()}
	s.growing = options.growing
	if options.size != (image.Point{}) {
		s.size = options.size
	}
	choice := options.look
	if choice == (look.Choice{}) {
		choice = look.Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}
	}
	s.theme = look.NewFor(look.Read(choice), nil)
	s.clock.Store(s.now.UnixMilli())
	s.daemon, err = demo.Start(demo.Options{
		Dir: run, Fresh: options.fresh, Kura: options.start,
		Now: func() time.Time { return time.UnixMilli(s.clock.Load()) },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.daemon.Close)
	s.store = conn.New(conn.Options{
		Invalidate: func() { s.dirty.Store(true) },
		TurnOn:     s.daemon.TurnOn, TurnOff: s.daemon.TurnOff,
	})
	s.store.Start()
	t.Cleanup(s.store.Close)

	anim.SetReduce(!options.motion)
	t.Cleanup(func() { anim.SetReduce(false) })
	s.await("the demo daemon answers", func() bool { return s.store.Snapshot().Loaded })
	return s
}

// frame draws one frame the way the shell does: the page on its stage
// under the header's band, then what stands over the window.
func (s *stage) frame() {
	s.ops.Reset()
	s.clock.Store(s.now.UnixMilli())
	gtx := layout.Context{
		Ops: &s.ops, Now: s.now, Source: s.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(s.size),
	}
	s.store.Drain()
	snap := s.store.Snapshot()
	th := s.theme.Theme
	s.overlays = s.overlays[:0]
	frame := func(gtx layout.Context) layout.Dimensions {
		env := &pages.Env{
			Th: th, Conn: s.store, Snap: snap, Reduce: anim.Reduced(),
			Toast: func(text string) { s.toasts = append(s.toasts, text) },
			Confirm: func(question pages.Confirm) {
				s.question = question
				s.confirm.SetConfirmationText("")
				s.confirm.Dialog.Open = true
				widgets.Grow(gtx, &s.confirm.Dialog, question.From)
			},
			Dialog: func(overlay layout.Widget) { s.overlays = append(s.overlays, overlay) },
			Navigate: func(page, sub string) {
				if page == pages.Kura {
					s.sub = sub
					s.page.Route(sub)
				}
			},
			Now: func() time.Time { return gtx.Now },
		}
		return s.frameK.Layout(gtx, th, kit.AppFrameContent{
			Work: func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Max
				title := layout.Inset{Left: th.Sp.S5, Top: 16}
				title.Layout(gtx, kit.Text(th, th.T.Title, th.R.Fg, s.page.Title()))
				if snap.Phase == conn.Off || !snap.Loaded {
					return layout.Dimensions{Size: size}
				}
				// the shell clips a page to its stage, which is what keeps the parting seal off the header
				area := clip.Rect(image.Rect(0, headerHeight, size.X, size.Y)).Push(gtx.Ops)
				offset := op.Offset(image.Pt(0, headerHeight)).Push(gtx.Ops)
				gtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-headerHeight))
				s.page.Layout(gtx, env)
				offset.Pop()
				area.Pop()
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
			DismissOverlay: func() bool {
				if s.sub == "" {
					return false
				}
				s.sub = ""
				s.page.Route("")
				return true
			},
		})
	}
	if s.growing {
		s.origins.Layout(gtx, frame)
	} else {
		frame(gtx)
	}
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
		// a wake that is still ahead is a countdown or a caret, not work left to do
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

// pass moves the stage's clock on and draws what the page asked to draw
// in that time.
func (s *stage) pass(duration time.Duration) {
	s.t.Helper()
	end := s.now.Add(duration)
	for range 100000 {
		at, wake := s.router.WakeupTime()
		if !wake || at.After(end) {
			break
		}
		if at.After(s.now) {
			s.now = at
		}
		s.frame()
	}
	s.now = end
	s.frame()
	s.settle()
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

func (s *stage) queue(events ...pointer.Event) {
	for _, event := range events {
		event.Source, event.PointerID, event.Time = pointer.Mouse, 1, s.now.Sub(stageTime)
		s.router.Queue(event)
		s.frame()
	}
}

// a press and its release land in their own frames, as they do from a
// hand, and a hand takes a moment to get there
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

// press is one keystroke, down and up. Tab moves the focus on, which is
// what Gio's window does with a Tab no control asked for.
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

// typeText types into whatever holds the focus.
func (s *stage) typeText(text string) {
	s.t.Helper()
	s.router.Queue(key.EditEvent{Text: text})
	s.frame()
	s.settle()
}

// scrollTo turns the wheel over the work pane until the thing called name
// is near the top of the window.
func (s *stage) scrollTo(name string) {
	s.t.Helper()
	for range 80 {
		for _, node := range s.router.AppendSemantics(nil) {
			if node.Desc.Label == name && node.Desc.Bounds.Min.Y < s.size.Y/3 {
				s.settle()
				return
			}
		}
		position := f32.Pt(float32(s.size.X*2/3), float32(s.size.Y/2))
		s.queue(
			pointer.Event{Kind: pointer.Move, Position: position},
			pointer.Event{Kind: pointer.Scroll, Position: position, Scroll: f32.Pt(0, 60)},
		)
	}
	s.t.Fatalf("%q never came near the top of the window", name)
}

// scrollInto turns the wheel over the work pane until the thing called
// name is whole inside the window, for what sits at a sheet's end.
func (s *stage) scrollInto(name string) {
	s.t.Helper()
	for range 80 {
		for _, node := range s.router.AppendSemantics(nil) {
			if node.Desc.Label == name && node.Desc.Bounds.Max.Y <= s.size.Y && node.Desc.Bounds.Min.Y >= headerHeight {
				s.settle()
				return
			}
		}
		position := f32.Pt(float32(s.size.X*2/3), float32(s.size.Y/2))
		s.queue(
			pointer.Event{Kind: pointer.Move, Position: position},
			pointer.Event{Kind: pointer.Scroll, Position: position, Scroll: f32.Pt(0, 60)},
		)
	}
	s.t.Fatalf("%q never came into the window", name)
}

// nodes is everything on screen under a name, covered or not.
func (s *stage) nodes(name string, class semantic.ClassOp) []input.SemanticNode {
	var found []input.SemanticNode
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == class && (node.Desc.Label == name || node.Desc.Description == name) {
			found = append(found, node)
		}
	}
	return found
}

func (s *stage) control(name string, class semantic.ClassOp) (input.SemanticNode, bool) {
	found := s.nodes(name, class)
	if len(found) == 0 {
		return input.SemanticNode{}, false
	}
	// the same name can be on the page and on a dialog over it; the one a
	// hand reaches is the one that is topmost at its own middle
	parents := map[input.SemanticID]input.SemanticID{}
	for _, node := range s.router.AppendSemantics(nil) {
		parents[node.ID] = node.ParentID
	}
	for _, node := range found {
		bounds := node.Desc.Bounds
		middle := f32.Pt(float32(bounds.Min.X+bounds.Max.X)/2, float32(bounds.Min.Y+bounds.Max.Y)/2)
		top, ok := s.router.SemanticAt(middle)
		for steps := 0; ok && steps < 64; steps++ {
			if top == node.ID {
				return node, true
			}
			parent, known := parents[top]
			if !known || parent == top {
				break
			}
			top = parent
		}
	}
	return found[0], true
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

// button presses the button called name.
func (s *stage) button(name string) {
	s.t.Helper()
	s.click(name, semantic.Button)
}

// into points at the field called name, which gives it the focus.
func (s *stage) into(name string) {
	s.t.Helper()
	s.click(name, semantic.Editor)
}

// shows reports whether the words are on screen, as a name or as what a
// name describes.
func (s *stage) shows(words string) bool {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Label == words || node.Desc.Description == words {
			return true
		}
	}
	return false
}

// has reports whether some text on screen holds the words.
func (s *stage) has(words string) bool {
	for _, node := range s.router.AppendSemantics(nil) {
		if strings.Contains(node.Desc.Label, words) || strings.Contains(node.Desc.Description, words) {
			return true
		}
	}
	return false
}

func (s *stage) want(words string) {
	s.t.Helper()
	if !s.has(words) {
		s.t.Fatalf("%q is not on screen; there is: %s", words, strings.Join(s.names(), " | "))
	}
}

func (s *stage) wantNot(words string) {
	s.t.Helper()
	if s.has(words) {
		s.t.Fatalf("%q is on screen and should not be", words)
	}
}

// described returns what the thing called name is described as.
func (s *stage) described(name string) string {
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Label == name && node.Desc.Description != "" {
			return node.Desc.Description
		}
	}
	return ""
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

// toasted reports whether a notice holding the words was raised.
func (s *stage) toasted(words string) bool {
	for _, toast := range s.toasts {
		if strings.Contains(toast, words) {
			return true
		}
	}
	return false
}

// unlock types the demo's passphrase into the lock pane and waits for the
// lists.
func (s *stage) unlock() {
	s.t.Helper()
	s.typeText(demo.Passphrase)
	s.press(key.NameReturn)
	s.await("Kura opens in this window", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })
}
