package main

import (
	"context"
	"encoding/json"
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
	fired      bool
	closed     bool
	delay      time.Duration
	fire       func()
	release    func()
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
	held := alt && ctrl && !other
	releasing := h.fired && !held
	if releasing {
		h.fired = false
	}
	if !held || h.blocked || h.closed {
		if h.timer != nil {
			h.timer.Stop()
			h.timer = nil
			h.generation++
		}
		if alt && ctrl && other {
			h.blocked = true
		}
	} else if h.timer == nil {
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
			h.fired = true
			fire := h.fire
			h.mu.Unlock()
			if fire != nil {
				fire()
			}
		})
	}
	if releasing && h.release != nil {
		release := h.release
		go release()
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
		m.mu.Unlock()
		return
	}
	go run(ctx)
}

func (d *daemon) runOniHold(ctx context.Context) {
	// push to talk: the chord starting captures speech, releasing it stops the
	// capture so the transcript finalises and goes straight to the harness.
	watchOniHold(ctx, "/sys/class/input", "/dev/input", time.Second, func() {
		if ctx.Err() == nil && !isLocked() {
			_ = d.oniVoice.start()
		}
	}, func() {
		if ctx.Err() == nil {
			d.oniVoice.stop()
		}
	})
}

func watchOniHold(ctx context.Context, sysRoot, devRoot string, delay time.Duration, fire, release func()) {
	h := &oniHold{delay: delay, fire: fire, release: release}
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
			On              bool            `json:"on"`
			ScreenAssistant bool            `json:"screenAssistant"`
			VoiceCommand    *bool           `json:"voiceCommand"`
			Gate            json.RawMessage `json:"gate"`
		} `json:"oni"`
	}
	if json.Unmarshal(frame, &settings) != nil {
		settings.Oni.On = false
		settings.Oni.ScreenAssistant = false
	}
	voice := true
	if settings.Oni.VoiceCommand != nil {
		voice = *settings.Oni.VoiceCommand
	}
	if d.oni != nil {
		var whole struct {
			Oni json.RawMessage `json:"oni"`
		}
		_ = json.Unmarshal(frame, &whole)
		d.oni.noteSettings(whole.Oni)
		d.oni.setEnabled(settings.Oni.On, d)
		var gate struct {
			On   bool     `json:"on"`
			Port *float64 `json:"port"`
		}
		if len(settings.Oni.Gate) > 0 && json.Unmarshal(settings.Oni.Gate, &gate) != nil {
			gate.On = false
		}
		port, portOK := oniGatePort(gate.Port)
		d.oni.configureGate(settings.Oni.On, gate.On, port, portOK)
	}
	if d.oniMachine != nil {
		d.oniMachine.configure(settings.Oni.On)
	}
	if d.oniHold != nil {
		d.oniHold.configure(settings.Oni.On && voice, d.quit)
	}
}
