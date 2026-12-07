// Package shell owns the Oni window: its frame, navigation, overlays and
// the application's lifetime.
package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	gioapp "gioui.org/app"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/look"
)

// ApplicationID is the window's Wayland app id.
const ApplicationID = "dev.ryoku.oni"

// Default and least window size in dp.
const (
	DefaultWidth, DefaultHeight = 1180, 760
	MinWidth, MinHeight         = 760, 560
)

// renderTime is the moment a still render shows: a working afternoon, so the
// demo's rhythm has something to say.
var renderTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

// Options are what a launch asks for.
type Options struct {
	// PNG renders one frame to this file and exits.
	PNG           string
	Width, Height int
	// Route is the place to open, as "page" or "page/sub".
	Route string
	// Look pins parts of the look, for renders and tests.
	Look look.Choice
	// Demo runs against the in-process demo daemon; DemoTick makes it emit
	// live events.
	Demo, DemoTick bool
	// DemoOff starts the demo with Oni switched off.
	DemoOff bool
	// DemoFresh starts the demo as a first run finds Oni.
	DemoFresh bool
	// DemoKura is the state the demo's Kura starts in: locked, open (unlocked
	// and proved in this window) or fresh (no store yet); empty leaves it to
	// the demo.
	DemoKura string
	// Opens carries routes later launches forwarded to this one.
	Opens <-chan string
}

type runtime struct {
	ctx    context.Context
	cancel context.CancelFunc
	hub    hub
	store  *conn.Store
	demo   *demo.Daemon
	// demoDir is the demo's private runtime directory, removed on close
	demoDir string
	// proveKura is set until the demo's Kura has been unlocked from this window
	proveKura bool

	// one theme for the runtime's life, worn anew in place when the desktop changes
	theme   *look.Theme
	themeMu sync.Mutex
	// a reading the watcher left for the window's goroutine
	pending *palette.Desktop
}

// Run opens the window, or renders one frame when a PNG is asked for.
func Run(options Options) error {
	if err := options.Look.Validate(); err != nil {
		return err
	}
	if options.Width <= 0 {
		options.Width = DefaultWidth
	}
	if options.Height <= 0 {
		options.Height = DefaultHeight
	}
	r, err := startRuntime(options)
	if err != nil {
		return err
	}
	defer r.Close()
	if options.PNG != "" {
		return r.renderPNG(options)
	}
	return r.runWindow(options)
}

func startRuntime(options Options) (*runtime, error) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &runtime{ctx: ctx, cancel: cancel, theme: look.New(look.Read(options.Look), nil)}
	storeOptions := conn.Options{Invalidate: r.hub.Invalidate}
	if options.Demo {
		if err := r.startDemo(options); err != nil {
			cancel()
			return nil, err
		}
		storeOptions.TurnOn, storeOptions.TurnOff = r.demo.TurnOn, r.demo.TurnOff
	}
	r.store = conn.New(storeOptions)
	r.store.Start()
	// a PNG is one look at one moment; a window follows the desktop for its whole life
	if options.PNG == "" {
		go look.Watch(ctx, options.Look, r.offerDesktop)
	}
	return r, nil
}

// startDemo runs the demo daemon in a runtime directory of its own and
// points this process at it, so the real client dials the demo's sockets.
func (r *runtime) startDemo(options Options) error {
	dir, err := os.MkdirTemp("", "ryoni-demo-")
	if err != nil {
		return fmt.Errorf("create the demo's runtime directory: %w", err)
	}
	// the window still has to find the compositor once the runtime directory moves
	if display := os.Getenv("WAYLAND_DISPLAY"); display != "" && !filepath.IsAbs(display) {
		if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
			_ = os.Setenv("WAYLAND_DISPLAY", filepath.Join(runtimeDir, display))
		}
	}
	if err := os.Setenv("XDG_RUNTIME_DIR", dir); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	demoOptions := demo.Options{
		Dir: dir, Tick: options.DemoTick, Off: options.DemoOff, Fresh: options.DemoFresh, Kura: options.DemoKura,
		Pace: 350 * time.Millisecond,
	}
	r.proveKura = options.DemoKura == demo.KuraOpen
	if options.PNG != "" {
		demoOptions.Now, demoOptions.Pace = func() time.Time { return renderTime }, 0
	}
	daemon, err := demo.Start(demoOptions)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	r.demo, r.demoDir = daemon, dir
	return nil
}

// offerDesktop leaves a new reading for the window's goroutine and asks for
// the frame that wears it. It runs on the watcher's goroutine.
func (r *runtime) offerDesktop(desktop palette.Desktop) {
	r.themeMu.Lock()
	r.pending = &desktop
	r.themeMu.Unlock()
	r.hub.Invalidate()
}

// wearDesktop puts on the reading the watcher left, if any. It is called as
// a frame starts, so every part of a frame sees one look.
func (r *runtime) wearDesktop() {
	r.themeMu.Lock()
	pending := r.pending
	r.pending = nil
	r.themeMu.Unlock()
	if pending != nil {
		r.theme.Wear(*pending)
	}
}

func (r *runtime) Close() {
	r.cancel()
	if r.store != nil {
		r.store.Close()
	}
	if r.demo != nil {
		r.demo.Close()
	}
	if r.demoDir != "" {
		_ = os.RemoveAll(r.demoDir)
	}
}

func init() { gioapp.ID = ApplicationID }
