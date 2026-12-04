package main

import (
	"context"
	"encoding/json"
	"os/exec"
	"sync"
	"time"
)

// oniHold only acts on modifier state; other key presses invalidate the chord.
type oniHold struct {
	mu         sync.Mutex
	generation uint64
	keys       map[uint64]map[uint16]bool
	timer      *time.Timer
	blocked    bool
	closed     bool
	delay      time.Duration
	fire       func()
}

func (h *oniHold) update(source uint64, code uint16, value int32) {
	if value != 0 && value != 1 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	if h.keys == nil {
		h.keys = make(map[uint64]map[uint16]bool)
	}
	if h.keys[source] == nil {
		h.keys[source] = make(map[uint16]bool)
	}
	if value == 1 {
		h.keys[source][code] = true
	} else {
		delete(h.keys[source], code)
	}
	h.reconcile()
}

func (h *oniHold) remove(source uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.keys, source)
	h.reconcile()
}

func (h *oniHold) reconcile() {
	alt, ctrl, other := false, false, false
	for _, keys := range h.keys {
		for code := range keys {
			switch code {
			case 56, 100:
				alt = true
			case 29, 97:
				ctrl = true
			default:
				other = true
			}
		}
	}
	if !alt && !ctrl {
		h.blocked = false
	}
	if !alt || !ctrl || other || h.blocked || h.closed {
		if h.timer != nil {
			h.timer.Stop()
			h.timer = nil
			h.generation++
		}
		if alt && ctrl && other {
			h.blocked = true
		}
		return
	}
	if h.timer == nil {
		h.generation++
		generation := h.generation
		h.timer = time.AfterFunc(h.delay, func() {
			h.mu.Lock()
			if h.closed || h.blocked || h.timer == nil || h.generation != generation {
				h.mu.Unlock()
				return
			}
			h.timer = nil
			h.blocked = true
			fire := h.fire
			h.mu.Unlock()
			if fire != nil {
				fire()
			}
		})
	}
}

func (h *oniHold) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
}

type oniHoldManager struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	run    func(context.Context)
}

func (m *oniHoldManager) configure(enabled bool, quit <-chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !enabled {
		if m.cancel != nil {
			m.cancel()
			m.cancel = nil
		}
		return
	}
	if m.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	go func() {
		select {
		case <-quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	run := m.run
	if run == nil {
		run = runOniHold
	}
	go run(ctx)
}

func runOniHold(ctx context.Context) {
	watchOniHold(ctx, "/sys/class/input", "/dev/input", time.Second, func() {
		if ctx.Err() == nil && !isLocked() {
			_ = exec.CommandContext(ctx, "qs", "-c", "shell", "ipc", "call", "oni", "screen").Run()
		}
	})
}

func watchOniHold(ctx context.Context, sysRoot, devRoot string, delay time.Duration, fire func()) {
	h := &oniHold{delay: delay, fire: fire}
	defer h.close()
	runKeyboardReader(ctx, sysRoot, devRoot, func(message keyDeviceMessage, _ int) {
		if message.hasEvent {
			h.update(message.readerID, message.event.code, message.event.value)
		} else if !message.opened {
			h.remove(message.readerID)
		}
	})
}

func (d *daemon) syncOniHold(frame []byte) {
	if d.oniHold == nil && d.oni == nil && d.oniMachine == nil {
		return
	}
	var settings struct {
		Oni struct {
			On              bool `json:"on"`
			FullAccess      bool `json:"fullAccess"`
			ScreenAssistant bool `json:"screenAssistant"`
		} `json:"oni"`
	}
	if json.Unmarshal(frame, &settings) != nil {
		settings.Oni.On = false
		settings.Oni.ScreenAssistant = false
	}
	if d.oni != nil {
		d.oni.setEnabled(settings.Oni.On, d)
	}
	if d.oniMachine != nil {
		d.oniMachine.configure(settings.Oni.On, settings.Oni.FullAccess)
	}
	if d.oniHold != nil {
		d.oniHold.configure(settings.Oni.On && settings.Oni.ScreenAssistant, d.quit)
	}
}
