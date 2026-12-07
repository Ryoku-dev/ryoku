package control

import (
	"os"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/shield"
	"ryoku/oni/wire"
)

// Version is onid's module version, or the commit it was built from.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "(unknown build)"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev, dirty string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = "+changes"
			}
		}
	}
	if rev == "" {
		return "(devel)"
	}
	return rev[:min(len(rev), 12)] + dirty
}

// statusNow gathers the whole of Oni.
func (d *daemon) statusNow() wire.Status {
	oni := d.settings()
	level := shield.Probe()
	reasons := level.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	hidden := []wire.ShieldHidden{}
	if home, err := os.UserHomeDir(); err == nil {
		for _, grp := range shield.Groups(home) {
			hidden = append(hidden, wire.ShieldHidden{Why: grp.Why, Paths: grp.Paths})
		}
	}
	g := d.gate.Status()
	st := wire.Status{
		On:           oni.On,
		Version:      Version(),
		FullAccess:   oni.FullAccess,
		VoiceCommand: oni.VoiceCommand,
		LogText:      oni.LogText,
		Thinking:     oni.Thinking,
		Shield:       wire.ShieldState{Default: oni.Shield, Level: level.Name, Reasons: reasons, Hidden: hidden},
		Gate: wire.GateBrief{
			On: g.On, Listening: g.Listening, Port: g.Port, Providers: g.Providers,
			Clients: g.Clients, Wired: len(g.Wired), Savers: g.Savers,
		},
		Kura:    d.keeper.known(),
		Pending: len(d.broker.Pending()),
	}
	if rec, err := harness.Selected(); err == nil {
		st.Harness = wire.HarnessBrief{ID: rec.ID, Name: rec.Name, Model: harness.ModelSettings().Model}
		if h, err := harness.Status(rec.ID); err == nil {
			st.Harness.Connected = h.Connected == wire.ConnectedYes
		}
	}
	return st
}

// statusBoard keeps the status topic and the link's status line current.
// Changes only kick it; one goroutine gathers the status, so a burst of
// changes costs one gathering.
type statusBoard struct {
	d    *daemon
	wake chan struct{}

	mu   sync.Mutex
	last *wire.Status
}

func newStatusBoard(d *daemon) *statusBoard {
	return &statusBoard{d: d, wake: make(chan struct{}, 1)}
}

func (b *statusBoard) start() {
	b.kick()
	go func() {
		for {
			select {
			case <-b.d.ctx.Done():
				return
			case <-b.wake:
			}
			b.refresh()
		}
	}()
}

// kick asks for the status to be gathered again.
func (b *statusBoard) kick() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *statusBoard) refresh() {
	st := b.d.statusNow()
	b.d.link.status(linkStatusOf(st, b.d.gate.Busy()))
	b.mu.Lock()
	same := b.last != nil && reflect.DeepEqual(*b.last, st)
	b.last = &st
	b.mu.Unlock()
	if !same {
		b.d.hub.publish(wire.TopicStatus, st)
	}
}

// linkStatusOf is the short status the shell shows.
func linkStatusOf(st wire.Status, busy bool) linkStatus {
	ls := linkStatus{Gate: "off", Kura: "none", Pending: st.Pending, Harness: st.Harness.ID, Wired: st.Gate.Wired}
	switch {
	case !st.Gate.On:
	case busy:
		ls.Gate = "active"
	default:
		ls.Gate = "idle"
	}
	switch {
	case !st.Kura.Exists:
	case st.Kura.Locked:
		ls.Kura = "locked"
	default:
		ls.Kura = "unlocked"
	}
	ls.Harness = strings.ToValidUTF8(ls.Harness, "")
	return ls
}
