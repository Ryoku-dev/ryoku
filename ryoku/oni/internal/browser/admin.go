package browser

import (
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Status reports browser use in full. It looks the programs up on PATH and
// starts nothing.
func (m *Manager) Status() wire.BrowserStatus {
	m.mu.Lock()
	st := wire.BrowserStatus{On: m.enabled && !m.closed, Running: m.cur != nil}
	inst := m.cur
	if inst != nil {
		st.Engine = inst.kind
	}
	m.mu.Unlock()
	if inst != nil {
		st.Memory = m.memory(inst)
	}
	p := m.find()
	st.Obscura = program(p.obscura)
	st.AgentBrowser = program(p.agent)
	st.Chromium = program(p.chromium)
	st.Light, st.Full = p.light(), p.full()
	switch {
	case !st.On:
		st.Problem = errOff.Message
	case !st.Light && !st.Full:
		st.Problem = errNoBoth.Message
	default:
		st.Ready = true
	}
	return st
}

func program(path string) wire.BrowserProgram {
	return wire.BrowserProgram{Present: path != "", Path: path}
}

// Register answers the person's browser op on r.
func (m *Manager) Register(r opmux.Registrar) {
	r.Handle(wire.OpBrowserStatus, func(c opmux.Call) (any, error) {
		var args wire.Empty
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return m.Status(), nil
	})
}
