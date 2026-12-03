package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

// hubNavMotion keeps independent, interruptible sidebar transitions by ID.
// Its zero value is ready for use.
type hubNavMotion struct {
	states map[string]hubNavMotionState
}

type hubNavMotionState struct {
	from, to float32
	start    time.Time
	duration time.Duration
	active   bool
}

func (m *hubNavMotion) Value(gtx layout.Context, id string, target bool, duration time.Duration, reduced bool) float32 {
	end := float32(0)
	if target {
		end = 1
	}
	if m.states == nil {
		m.states = make(map[string]hubNavMotionState)
	}
	state, exists := m.states[id]
	if !exists || reduced || duration <= 0 {
		m.states[id] = hubNavMotionState{from: end, to: end}
		return end
	}

	value := state.to
	if state.active {
		elapsed := gtx.Now.Sub(state.start)
		if elapsed >= state.duration {
			state.active = false
		} else {
			progress := float32(0)
			if elapsed > 0 {
				progress = float32(float64(elapsed) / float64(state.duration))
			}
			remaining := 1 - progress
			eased := 1 - remaining*remaining*remaining
			value = state.from + (state.to-state.from)*eased
		}
	}
	if end != state.to {
		state = hubNavMotionState{from: value, to: end, start: gtx.Now, duration: duration, active: true}
	}
	if state.active {
		next := gtx.Now.Add(time.Second / 60)
		if finish := state.start.Add(state.duration); finish.Before(next) {
			next = finish
		}
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	m.states[id] = state
	return value
}
