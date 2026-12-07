// Package shell owns the Ryoni window, navigation, overlays and application
// lifetime: Ryoni's destinations on their preview data and Oni's area on
// the real daemon.
package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/app/conn"
	"ryoku/oni/app/internal/app/demo"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/client"
	oniconn "ryoku/oni/app/internal/oni/conn"
	onidemo "ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/protocol"
)

// ApplicationID is the window's Wayland app id, the one the desktop entry,
// the window rules and the notifications name.
const ApplicationID = "dev.ryoku.oni"

// The window's least size in dp: the Oni area's pages are laid out for no less.
const MinWidth, MinHeight = 760, 560

// oniRenderTime is the moment a still render of the Oni area shows: a
// working afternoon, so the demo's rhythm has something to say.
var oniRenderTime = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)

type Options struct {
	PNG           string
	Width, Height int
	// Look pins parts of the look, for renders and the demo only
	Look            look.Choice
	Route           string
	Session         string
	Project         string
	WorkTab         string
	Worktree        string
	SettingsSection string
	Memory          env.MemoryPlace
	Bots            env.BotsPlace
	// Oni is the place inside the Oni area when Route is the area
	Oni         string
	ZoomPercent int
	Script      string
	Shots       []int
	Preferences state.AppPreferences
	// Demo runs Oni's area against its in-process demo daemon; DemoTick makes
	// it emit live events, DemoOff starts it switched off, DemoFresh as a
	// first run finds it, DemoKura names the state its Kura starts in
	Demo, DemoTick, DemoOff, DemoFresh bool
	DemoKura                           string
	// PreviewChats keeps Ask and Agents on the preview daemon even while Oni
	// answers, for the stages that exercise what only the preview offers
	PreviewChats bool
	// liveChats asks a test stage for Ask and Agents on Oni's demo chats,
	// where stages otherwise keep the preview daemon
	liveChats bool
	// Opens carries the routes later launches hand this window
	Opens <-chan string
}

type invalidationHub struct {
	mu      sync.Mutex
	next    uint64
	targets map[uint64]func()
}

func (h *invalidationHub) Add(target func()) func() {
	if target == nil {
		return func() {}
	}
	h.mu.Lock()
	if h.targets == nil {
		h.targets = make(map[uint64]func())
	}
	h.next++
	id := h.next
	h.targets[id] = target
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		delete(h.targets, id)
		h.mu.Unlock()
	}
}

func (h *invalidationHub) Invalidate() {
	h.mu.Lock()
	targets := make([]func(), 0, len(h.targets))
	for _, target := range h.targets {
		targets = append(targets, target)
	}
	h.mu.Unlock()
	for _, target := range targets {
		target()
	}
}

type runtime struct {
	ctx    context.Context
	cancel context.CancelFunc
	store  *state.Store
	client *conn.Client
	hub    invalidationHub
	// one theme for the runtime's life, worn anew in place when the desktop changes
	theme   *look.Theme
	themeMu sync.Mutex
	// a desktop reading the watcher left for the window's goroutine
	pending  *palette.Desktop
	tempDir  string
	serveErr chan error
	// the daemon is the in-process demo, so every figure on screen is sample data
	sample bool

	// oni is Oni's store, beside Ryoni's; it dials the real onid unless
	// the demo runs, and only once oniLive is set
	oni     *oniconn.Store
	oniLive bool
	oniDemo *onidemo.Daemon
	// oniDir is the Oni demo's private runtime directory, removed on close
	oniDir string
	// chats follows onid's chats for Ask and Agents while Oni answers;
	// nil where Oni is never dialled
	chats *conn.Chats
	// proveKura is set until the demo's Kura has been unlocked from this window
	proveKura bool
}

func Run(options Options) error {
	preferences := state.LoadAppPreferences()
	if options.ZoomPercent != 0 {
		preferences.ZoomPercent = options.ZoomPercent
	}
	options.Preferences = preferences.Normalize()
	if err := options.Look.Validate(); err != nil {
		return err
	}
	r, err := startRuntime(options)
	if err != nil {
		return err
	}
	defer r.Close()
	width, height := options.Width, options.Height
	if width <= 0 {
		width = preferences.Width
	}
	if height <= 0 {
		height = preferences.Height
	}
	if width <= 0 {
		width = 1280
	}
	if height <= 0 {
		height = 820
	}
	options.Width, options.Height = width, height
	if options.PNG != "" {
		return r.renderPNG(options)
	}
	return r.runWindow(options)
}

func startRuntime(options Options) (*runtime, error) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &runtime{ctx: ctx, cancel: cancel, theme: look.NewFor(look.Read(options.Look), nil), serveErr: make(chan error, 1)}
	r.store = state.New(r.hub.Invalidate)
	if err := r.startOni(options); err != nil {
		cancel()
		return nil, err
	}
	directory, err := os.MkdirTemp("/dev/shm", "ryoni-demo-")
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create demo directory: %w", err)
	}
	r.tempDir = directory
	socket := filepath.Join(directory, "ryoni.sock")
	go func() { r.serveErr <- demo.Serve(ctx, socket, demoFeatures(options)...) }()
	r.sample = true
	deadline := time.Now().Add(time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		select {
		case err := <-r.serveErr:
			r.Close()
			return nil, fmt.Errorf("start demo daemon: %w", err)
		default:
		}
		if time.Now().After(deadline) {
			r.Close()
			return nil, errors.New("demo daemon did not open its socket")
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.client = conn.NewOptions(r.store, client.Options{Client: protocol.ClientApp, Socket: socket})
	if r.oniLive && !options.PreviewChats {
		r.chats = conn.NewChats(r.store, conn.ChatsOptions{Invalidate: r.hub.Invalidate})
		r.chats.Start()
		r.client.SetChats(r.chats)
		if options.PNG != "" && (options.Route == protocol.TabAsk || options.Route == protocol.TabAgent) {
			r.awaitChats()
		}
		if options.PNG != "" && options.Bots.Tab != "" {
			r.awaitBots(options.Bots)
		}
	}
	// a PNG is one look at one moment; a window follows the desktop for its whole life
	if options.PNG == "" {
		go look.Watch(ctx, options.Look, r.offerDesktop)
	}
	return r, nil
}

// startOni makes Oni's store, on the demo daemon when one is asked for. A
// window and the demo dial at once; a still of a Ryoni destination never
// dials Oni, which it does not show.
func (r *runtime) startOni(options Options) error {
	storeOptions := oniconn.Options{Invalidate: r.hub.Invalidate}
	if options.Demo {
		if err := r.startOniDemo(options); err != nil {
			return err
		}
		storeOptions.TurnOn, storeOptions.TurnOff = r.oniDemo.TurnOn, r.oniDemo.TurnOff
	}
	r.oni = oniconn.New(storeOptions)
	if options.PNG == "" || options.Demo || options.Route == env.TabOni {
		r.oni.Start()
		r.oniLive = true
	}
	return nil
}

// startOniDemo runs Oni's demo daemon in a runtime directory of its own and
// points this process at it, so the real client dials the demo's sockets.
func (r *runtime) startOniDemo(options Options) error {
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
	demoOptions := onidemo.Options{
		Dir: dir, Tick: options.DemoTick, Off: options.DemoOff, Fresh: options.DemoFresh, Kura: options.DemoKura,
		Pace: 350 * time.Millisecond,
	}
	r.proveKura = options.DemoKura == onidemo.KuraOpen
	if options.PNG != "" {
		demoOptions.Now, demoOptions.Pace = func() time.Time { return oniRenderTime }, 0
	}
	daemon, err := onidemo.Start(demoOptions)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	r.oniDemo, r.oniDir = daemon, dir
	return nil
}

// tendOni runs as a frame starts: it takes the store's news on the window's
// goroutine, and where the demo was asked for an open Kura, proves the
// passphrase as a person would.
func (r *runtime) tendOni() {
	r.oni.Drain()
	if r.chats != nil {
		snap := r.oni.Snapshot()
		r.chats.Follow(snap.Phase == oniconn.Ready, snap.Link, snap.Harnesses, snap.Selected)
	}
	if r.proveKura && r.oni.Snapshot().Phase == oniconn.Ready {
		r.proveKura = false
		r.oni.KuraUnlock(onidemo.Passphrase, "", nil)
	}
}

// awaitChats lets a still of Ask or Agents picture onid's chats: it waits a
// moment for Oni to answer and then for its chats to be read, and pictures
// the preview daemon's sessions when Oni does not answer in time.
func (r *runtime) awaitChats() {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap := r.oni.Snapshot()
		r.chats.Follow(snap.Phase == oniconn.Ready, snap.Link, snap.Harnesses, snap.Selected)
		if r.chats.Live() || snap.Phase == oniconn.Off || snap.Phase == oniconn.Lost {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// awaitBots lets a still of the Bots destination or the Inbox picture
// onid's bots: it waits for the chats link, then for the bots to be read
// and, when the place names a bot, for that bot in full.
func (r *runtime) awaitBots(place env.BotsPlace) {
	r.awaitChats()
	bots := r.client.Bots()
	bots.Want(place.Bot)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap := bots.Snapshot()
		if snap.Loaded && (!snap.Live || place.Bot == "") {
			return
		}
		if _, ok := snap.Detail(place.Bot); ok && snap.Live {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func demoFeatures(options Options) []string {
	switch options.Route {
	case protocol.TabAsk:
		switch options.Session {
		case "ask-compare":
			return []string{"compare"}
		case "ask-artifacts":
			return []string{"artifacts", "mindmap"}
		case "ask-searchsteps-live", "ask-searchsteps-done":
			return []string{"searchsteps"}
		}
	case protocol.TabIndex:
		if strings.HasPrefix(options.Session, "collections/") {
			return []string{"collections"}
		}
	case protocol.TabSettings:
		switch options.SettingsSection {
		case "ask":
			return []string{"prompts", "history"}
		case "agents":
			return []string{"mcp"}
		case "work":
			return []string{"diskcare"}
		case "memory":
			return []string{"profile"}
		}
	case protocol.TabLearning:
		return []string{protocol.FeatureAutolearn, protocol.FeatureDecisions, protocol.FeatureRules}
	}
	return nil
}

// Theme is the window's theme, the same one for the runtime's life. Read it
// on the window's goroutine.
func (r *runtime) Theme() *look.Theme { return r.theme }

// offerDesktop leaves a new reading for the window's goroutine and asks for
// the frame that wears it; the hub's redrawer asks again when the request
// lands mid-frame. It runs on the watcher's goroutine.
func (r *runtime) offerDesktop(desktop palette.Desktop) {
	r.themeMu.Lock()
	r.pending = &desktop
	r.themeMu.Unlock()
	r.hub.Invalidate()
}

// wearDesktop puts on the reading the watcher left, if any. Call it on the
// window's goroutine as a frame starts, so every part of a frame sees one look.
func (r *runtime) wearDesktop() {
	r.themeMu.Lock()
	pending := r.pending
	r.pending = nil
	r.themeMu.Unlock()
	if pending != nil {
		r.theme.SetDesktop(*pending)
	}
}

func (r *runtime) Close() {
	r.cancel()
	if r.chats != nil {
		r.chats.Close()
	}
	if r.client != nil {
		r.client.Close()
	}
	if r.tempDir != "" {
		_ = os.RemoveAll(r.tempDir)
	}
	if r.oniLive {
		r.oni.Close()
	}
	if r.oniDemo != nil {
		r.oniDemo.Close()
	}
	if r.oniDir != "" {
		_ = os.RemoveAll(r.oniDir)
	}
}
