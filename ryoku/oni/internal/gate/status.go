package gate

import (
	"context"
	"net"
	"slices"
	"strconv"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/wire"
)

// Status is the Gate in full. On is the switch as the settings have it;
// Listening is whether the Gate accepts connections right now.
func (g *Gate) Status() wire.GateStatus {
	address, listening := g.listening()
	endpoint, _ := g.Endpoint()
	g.mu.Lock()
	st := wire.GateStatus{
		On: g.on, Listening: listening, Port: g.cfg.Port, BindError: g.bindErr, Endpoint: endpoint,
		Savers: g.cfg.Savers, StickyMinutes: g.cfg.StickyMinutes, Clients: len(g.cfg.Clients) + len(g.sessions),
		Wired: []string{},
	}
	for _, c := range g.cfg.Clients {
		if c.Harness != "" && !slices.Contains(st.Wired, c.Harness) {
			st.Wired = append(st.Wired, c.Harness)
		}
	}
	g.mu.Unlock()
	slices.Sort(st.Wired)
	if listening {
		if _, port, err := net.SplitHostPort(address); err == nil {
			st.Port, _ = strconv.Atoi(port)
		}
	}
	providers := map[string]bool{}
	for _, m := range g.router.Models(context.Background(), false) {
		if m.Available {
			st.Models++
			providers[m.Provider] = true
		}
	}
	st.Providers = len(providers)
	st.KuraLocked = g.kuraLocked()
	return st
}

// kuraLocked asks Kura about one provider key: a locked Kura cannot tell
// one sealed name from another, so it says locked for every item.
func (g *Gate) kuraLocked() bool {
	if g.opts.Kura == nil {
		return false
	}
	for _, p := range g.table().Providers() {
		if !p.Keyless {
			return catalog.KeyState(g.opts.Kura.KeyState(g.keyItem(p.ID), p.BaseURL)) == catalog.KeyLocked
		}
	}
	return false
}

// notifyStatus tells subscribers the Gate changed, without making the
// caller wait for the status to be gathered.
func (g *Gate) notifyStatus() {
	if g.opts.Notify == nil {
		return
	}
	g.background(func(context.Context) { g.notify(wire.TopicGate, g.Status()) })
}
