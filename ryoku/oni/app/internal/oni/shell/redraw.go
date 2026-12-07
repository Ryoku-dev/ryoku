package shell

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	// how long after a change the window is asked whether it drew it
	redrawCheck = 20 * time.Millisecond
	// a window that draws nothing for this many checks is hidden and is left alone until it shows again
	redrawTries = 5
)

// invalidator is what a redraw is asked of: the window.
type invalidator interface{ Invalidate() }

// redrawer asks the window for a frame after a change. Gio ignores a
// request made while a frame is being drawn, so a change that lands
// mid-frame is asked for again until a frame has started after it.
type redrawer struct {
	window invalidator
	// changes asked for, and how many of them the last frame had seen when it started
	asked, drawn atomic.Uint64
	// checks left before giving up; zero when none is scheduled
	left atomic.Int32
}

func (r *redrawer) ask() {
	r.asked.Add(1)
	r.window.Invalidate()
	if r.left.Swap(redrawTries) == 0 {
		time.AfterFunc(redrawCheck, r.check)
	}
}

// frame is called as a frame starts, before it reads any state.
func (r *redrawer) frame() { r.drawn.Store(r.asked.Load()) }

func (r *redrawer) check() {
	if r.drawn.Load() == r.asked.Load() {
		r.left.Store(0)
		return
	}
	r.window.Invalidate()
	if r.left.Add(-1) > 0 {
		time.AfterFunc(redrawCheck, r.check)
	}
}

// hub fans one "something changed" out to whoever draws: the window, a
// headless render, a test stage.
type hub struct {
	mu      sync.Mutex
	next    uint64
	targets map[uint64]func()
}

// Add registers a target and returns how to remove it.
func (h *hub) Add(target func()) func() {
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

// Invalidate tells every target. It may be called from any goroutine.
func (h *hub) Invalidate() {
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
