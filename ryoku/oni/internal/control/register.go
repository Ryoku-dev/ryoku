package control

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/bot"
	"ryoku/oni/internal/chat"
	"ryoku/oni/internal/gate"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/logbook"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/shield"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/internal/system/knowledge"
	"ryoku/oni/internal/system/prowl"
	"ryoku/oni/internal/system/tools"
	"ryoku/oni/wire"
)

// register hangs every package's ops, and this package's own, on the mux.
func (d *daemon) register() {
	tools.Register(d.mux, tools.Deps{Authorizer: toolAuthorizer{d.broker, d.bots}, Hidden: d.hiddenPaths, Browser: d.browser, Chats: d.chats})
	d.browser.Register(d.mux)
	chat.Register(d.mux, d.chats)
	bot.Register(d.mux, d.bots)
	knowledge.Register(d.mux)
	assist.Register(d.mux, assist.Deps{
		Sessions: d.sessions,
		Broker:   d.broker,
		Record:   d.record,
		Remember: func(prompt string) {
			if err := d.book.Remember(prompt); err != nil {
				d.logf("could not remember an ask: %v", err)
			}
		},
	})
	harness.Register(d.mux, d.harnessDeps())
	approve.Register(d.mux, d.broker)
	logbook.Register(d.mux, d.book)
	gate.Register(d.mux, d.gate, gate.Deps{
		SetGateSetting: d.setGateSetting,
		OnWiringChange: d.refreshWiring,
	})
	d.registerKura()
	d.registerWork()
	d.registerHelper()
	d.mux.Handle(wire.OpStatus, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return d.statusNow(), nil
	})
	d.mux.Handle(wire.OpSubscribe, d.subscribe)
	d.mux.Handle(wire.OpSettingsGet, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		oni, err := settings.Read()
		if err != nil {
			return nil, wire.NewError(wire.CodeUnavailable, err.Error())
		}
		return settingsResult(oni), nil
	})
	d.mux.Handle(wire.OpSettingsPatch, d.patchSetting)
	d.mux.Handle(wire.OpProwlStatus, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return prowlResult(prowl.Overview(c.Context()))
	})
	d.mux.Handle(wire.OpProwlIndex, func(c opmux.Call) (any, error) {
		var args wire.ProwlIndexArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(args.Dir) {
			return nil, wire.NewError(wire.CodeInvalid, "Indexing needs the full path of a directory.")
		}
		if info, err := os.Stat(args.Dir); err != nil || !info.IsDir() {
			return nil, wire.NewError(wire.CodeNotFound, args.Dir+" is not a directory.")
		}
		if _, err := prowl.Index(filepath.Clean(args.Dir)); err != nil {
			return nil, wire.NewError(wire.CodeUnavailable, "Prowl could not index "+args.Dir+": "+err.Error())
		}
		return prowlResult(prowl.Overview(c.Context()))
	})
}

func prowlResult(report prowl.Report) (wire.ProwlResult, error) {
	raw, err := json.Marshal(report)
	if err != nil {
		return wire.ProwlResult{}, err
	}
	return wire.ProwlResult{Report: raw}, nil
}

// toolAuthorizer hands tool approvals to the broker, after a bot's own
// tool classes have had their say for a bot's session.
type toolAuthorizer struct {
	b    *approve.Broker
	bots *bot.Bots
}

func (a toolAuthorizer) Authorize(ctx context.Context, ask tools.Ask) error {
	if a.bots != nil && !ask.Explicit {
		if handled, err := a.bots.Tool(ask.Requester, ask.Class, ask.Title, ask.Subject, ask.Detail, ask.Risk, ask.Key); handled {
			return err
		}
	}
	return a.b.Authorize(ctx, ask.Class, ask.Title, ask.Subject, ask.Detail, ask.Risk, ask.Key, ask.Requester, ask.Explicit)
}

// hiddenPaths are what a caller never sees through a tool: the shield's
// own list and the user's, and for a caller inside a session that
// session's hidden list and every other harness's state folders. A
// shielded caller without a session is kept from every harness's.
func (d *daemon) hiddenPaths(who wire.Requester) []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	extra := expandHome(d.settings().ShieldHide, home)
	s, inSession := d.sessionOf(who)
	if inSession && s.Shield != nil {
		extra = append(extra, s.Shield.Hide...)
	}
	extra = append(extra, chatFolders(s, inSession)...)
	if inSession || who.Shielded {
		if list, err := harness.List(); err == nil {
			for _, rec := range list {
				if inSession && rec.ID == s.Harness {
					continue
				}
				extra = append(extra, harness.DriverFor(rec).StateDirs(rec, home)...)
			}
		}
	}
	return shield.DefaultHide(home, nil, extra)
}

// chatFolders are the Ask chats' folders a caller must not see through a
// tool: all of them, but for a caller in a chat's session the other chats'
// only, so the chat's tools still reach its own folder.
func chatFolders(s assist.Session, inSession bool) []string {
	root := paths.ChatFolders()
	rel, err := filepath.Rel(root, s.Workspace)
	if !inSession || err != nil || !filepath.IsLocal(rel) {
		return []string{root}
	}
	own, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	entries, err := os.ReadDir(root)
	if err != nil {
		return []string{root}
	}
	var out []string
	for _, e := range entries {
		if e.Name() != own {
			out = append(out, filepath.Join(root, e.Name()))
		}
	}
	return out
}

func expandHome(list []string, home string) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		if rest, ok := strings.CutPrefix(p, "~/"); ok {
			p = filepath.Join(home, rest)
		}
		out = append(out, p)
	}
	return out
}

// harnessDeps lets the harness ops and sessions reach the Gate.
func (d *daemon) harnessDeps() harness.Deps {
	return harness.Deps{
		Gate: func() (harness.Endpoint, bool) {
			url, _ := d.gate.Endpoint()
			return harness.Endpoint{URL: url, Routes: d.gate.Routes(), Favourites: d.gate.Favourites()}, d.settings().Gate.On
		},
		NewClientToken:  d.gate.ClientToken,
		DropClientToken: d.gate.DropClient,
		Passthrough:     d.passthrough,
	}
}

// passthrough is the pass-through switch of harness id's durable Gate
// client.
func (d *daemon) passthrough(id string) bool {
	for _, c := range d.gate.Clients() {
		if c.Durable && c.Harness == id {
			return c.Passthrough
		}
	}
	return false
}

// refreshWiring rewrites the Gate wiring of every connected harness after
// the routes or favourites changed.
func (d *daemon) refreshWiring() {
	go func() {
		if _, err := harness.Refresh("", d.harnessDeps()); err != nil {
			d.link.notice("warn", "Oni could not update a harness's Gate settings.", err.Error())
		}
		d.publishHarness()
		d.status.kick()
	}()
}

// setGateSetting changes oni.gate in shell.json; the shell holds the
// Gate's ports and follows that object. Turning the Gate off also stops it
// accepting here before the op replies, so the reply and every status
// after it say it is off; the shell closes its own copies of the ports
// when it reads the setting.
func (d *daemon) setGateSetting(on *bool, port *int) error {
	if port != nil {
		if err := settings.Patch("gate.port", *port); err != nil {
			return wire.NewError(wire.CodeUnavailable, err.Error())
		}
	}
	if on != nil {
		if err := settings.Patch("gate.on", *on); err != nil {
			return wire.NewError(wire.CodeUnavailable, err.Error())
		}
		if !*on {
			d.stopGate()
		}
	}
	return nil
}

// harnessName is the name people know a harness by.
func harnessName(id string) string {
	if rec, err := harness.Lookup(id); err == nil && rec.Name != "" {
		return rec.Name
	}
	return id
}

func harnessEvent() (wire.HarnessEvent, error) {
	list, err := harness.Harnesses()
	if err != nil {
		return wire.HarnessEvent{}, err
	}
	return wire.HarnessEvent{Harnesses: list.Harnesses, Selected: list.Selected}, nil
}

func (d *daemon) logf(format string, args ...any) {
	fmt.Fprintf(d.opts.Log, "onid: "+format+"\n", args...)
}
