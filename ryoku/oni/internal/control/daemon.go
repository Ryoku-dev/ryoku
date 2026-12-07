package control

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/bot"
	"ryoku/oni/internal/browser"
	"ryoku/oni/internal/chat"
	"ryoku/oni/internal/gate"
	"ryoku/oni/internal/helper"
	"ryoku/oni/internal/logbook"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/internal/system/tools"
	"ryoku/oni/wire"
)

// daemon is one running control role.
type daemon struct {
	opts   Options
	ctx    context.Context
	cancel context.CancelFunc
	on     atomic.Bool

	mux      *mux
	hub      *hub
	broker   *approve.Broker
	book     *logbook.Log
	gate     *gate.Gate
	sessions *assist.Sessions
	keeper   *keeper
	browser  *browser.Manager
	chats    *chat.Host
	bots     *bot.Bots
	helper   *helper.Service
	link     *link
	status   *statusBoard
	servers  []*server

	mu    sync.Mutex
	oni   settings.Oni
	conns int
	calls int
	// procConns and sessionConns count connections per process and per
	// harness session.
	procConns    map[procKey]int
	sessionConns map[string]int
	// known are the sessions requests have named, by id.
	known map[string]assist.Session

	// gateMu orders the Gate's starts and stops; gateDone closes when the
	// current serving ends.
	gateMu   sync.Mutex
	gateDone chan struct{}
}

// Run serves until ctx ends, the lifeline closes, Oni is switched off, or
// the daemon has had nothing to do for the idle time. Another onid already
// holding the lock is not an error: that one serves.
func Run(ctx context.Context, opts Options) error {
	if err := opts.defaults(); err != nil {
		return err
	}
	defer opts.Lifeline.Close()
	if opts.Link != nil {
		defer opts.Link.Close()
	}
	for _, l := range opts.Gate {
		defer l.Close()
	}
	lockPath, err := paths.Lock()
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("could not open %s: %w", lockPath, err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil
		}
		return fmt.Errorf("could not lock %s: %w", lockPath, err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	changes, err := settings.Watch(ctx)
	if err != nil {
		return err
	}
	oni, err := settings.Read()
	if err != nil || !oni.On {
		return errors.New(disabledSentence + ".")
	}
	if _, err := paths.EnsureState(); err != nil {
		return err
	}
	if _, err := paths.EnsureConfig(); err != nil {
		return err
	}
	d := &daemon{opts: opts, ctx: ctx, cancel: cancel, oni: oni}
	d.on.Store(true)
	if err := d.open(); err != nil {
		d.close()
		return err
	}
	defer d.close()
	if err := d.listen(); err != nil {
		return err
	}
	go func() {
		var b [1]byte
		for {
			if _, err := opts.Lifeline.Read(b[:]); err != nil {
				cancel()
				return
			}
		}
	}()
	d.startGate(oni)
	// fires that came due while onid was not running
	go d.bots.Fire()
	return d.loop(changes)
}

// open builds every part and hangs its ops on the mux.
func (d *daemon) open() error {
	d.hub = newHub()
	d.mux = newMux(d)
	d.status = newStatusBoard(d)
	d.link = newLink(d, d.opts.Link)
	var err error
	d.broker, err = approve.New(approve.Options{
		Presenter: d.link,
		Settings:  func() bool { return d.settings().FullAccess },
		Notify:    d.notify,
		Resolved: func(a wire.Approval, verdict string, answered bool) {
			if d.chats != nil {
				d.chats.ApprovalResolved(a, verdict, answered)
			}
			if d.bots != nil {
				d.bots.ApprovalResolved(a, verdict, answered)
			}
		},
	})
	if err != nil {
		fmt.Fprintln(d.opts.Log, "onid:", err)
	}
	d.keeper = newKeeper(d)
	d.gate, err = gate.Open(gate.Options{
		ConfigPath: paths.GateConfig(),
		LedgerPath: paths.Ledger(),
		SavedDir:   paths.Saved(),
		Kura:       d.keeper,
		Notify:     d.notify,
	})
	if err != nil {
		return err
	}
	d.gate.SetSwitch(d.oni.Gate.On, d.oni.Gate.Port)
	d.book, err = logbook.Open(logbook.Options{
		Scrub:      d.keeper.scrub,
		GateRows:   d.gateRows,
		KuraEvents: d.keeper.events,
		Names:      harnessName,
	})
	if err != nil {
		return err
	}
	d.sessions = assist.NewSessions(assist.SessionDeps{
		Self:           d.opts.Self,
		Gate:           d.harnessDeps().Gate,
		NewGateSession: d.gate.NewSession,
		EndGateSession: d.gate.EndSession,
		Passthrough:    d.passthrough,
		Ended:          d.sessionEnded,
		ShieldHide:     func() []string { return d.settings().ShieldHide },
	})
	run, err := paths.BrowserRuntime()
	if err != nil {
		return err
	}
	d.browser = browser.New(browser.Options{
		Dir:     paths.BrowserData(),
		Run:     run,
		Enabled: d.oni.Browser,
		Log:     d.opts.Log,
	})
	d.chats = chat.Open(chat.Options{
		Sessions: d.sessions,
		Broker:   d.broker,
		Scrub:    d.keeper.scrub,
		Settings: func() settings.Oni { return d.settings() },
		Log:      d.opts.Log,
		Changed:  d.status.kick,
	})
	d.openBots()
	d.openHelper()
	d.register()
	d.link.start()
	d.status.start()
	return nil
}

// listen opens the agent and admin sockets.
func (d *daemon) listen() error {
	for _, side := range []wire.Side{wire.SideAgent, wire.SideAdmin} {
		path := paths.AgentSocket
		if side == wire.SideAdmin {
			path = paths.ControlSocket
		}
		p, err := path()
		if err != nil {
			return err
		}
		s, err := listenSide(d, side, p)
		if err != nil {
			return err
		}
		d.servers = append(d.servers, s)
		go s.serve()
	}
	return nil
}

// loop follows the settings and the idle rule until the daemon must end.
func (d *daemon) loop(changes <-chan settings.Oni) error {
	ticker := time.NewTicker(min(time.Second, d.opts.Idle/4))
	defer ticker.Stop()
	last := time.Now()
	for {
		select {
		case <-d.ctx.Done():
			return nil
		case oni, ok := <-changes:
			if !ok {
				if d.ctx.Err() != nil {
					return nil
				}
				return errors.New("Oni lost its watch on the desktop settings, so it stopped.")
			}
			if !oni.On {
				d.on.Store(false)
				return nil
			}
			d.settingsChanged(oni)
		case now := <-ticker.C:
			switch {
			case d.busy():
				last = now
			case now.Sub(last) >= d.opts.Idle:
				return nil
			}
		}
	}
}

// busy reports anything that ending now would cut short or lose.
func (d *daemon) busy() bool {
	d.mu.Lock()
	working := d.conns > 0 || d.calls > 0
	d.mu.Unlock()
	return working || d.sessions.Len() > 0 || d.gate.Busy() || d.keeper.holdsUnlock() || d.bots.Busy() || d.helper.Busy()
}

// close ends everything the daemon started, in the order that lets each
// part finish what the one before it was still doing.
func (d *daemon) close() {
	d.on.Store(false)
	d.cancel()
	for _, s := range d.servers {
		s.close()
	}
	if d.helper != nil {
		d.helper.Close()
	}
	if d.chats != nil {
		d.chats.Close()
	}
	if d.bots != nil {
		// its last word tells the shell when to bring onid back
		d.bots.Close()
	}
	if d.sessions != nil {
		d.sessions.CloseAll()
	}
	if d.keeper != nil {
		d.keeper.stop()
	}
	if d.gate != nil {
		d.stopGate()
		if err := d.gate.Close(); err != nil {
			fmt.Fprintln(d.opts.Log, "onid: could not close the Gate:", err)
		}
	}
	if d.browser != nil {
		d.browser.Close()
	}
	if err := tools.CleanupCaptures(); err != nil {
		fmt.Fprintln(d.opts.Log, "onid: could not remove the screen captures:", err)
	}
	if d.link != nil {
		d.link.close()
	}
}

// settings is the oni object as last read.
func (d *daemon) settings() settings.Oni {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.oni
}

// notify fans one change out to subscribers and keeps the status in step.
func (d *daemon) notify(topic string, data any) {
	d.hub.publish(topic, data)
	if ev, ok := data.(wire.ApprovalsEvent); ok && topic == wire.TopicApprovals && d.chats != nil {
		d.chats.ApprovalsChanged(ev.Pending)
	}
	if topic == wire.TopicGate {
		d.publishHelperStatus()
	}
	if topic == wire.TopicUsage {
		d.publishActivity()
	}
	d.status.kick()
}

// publishActivity sends the newest timeline entry to subscribers.
func (d *daemon) publishActivity() {
	if !d.hub.wants(wire.TopicActivity) {
		return
	}
	entries, _ := d.book.Activity(wire.ActivityListArgs{Limit: 1})
	if len(entries) > 0 {
		d.hub.publish(wire.TopicActivity, entries[0])
	}
}

// record writes one line of the request log and tells the timeline.
func (d *daemon) record(r logbook.Record) {
	d.book.Record(r)
	d.publishActivity()
}

func (d *daemon) gateRows(limit int, before int64) []wire.RequestRow {
	res, err := d.gate.Requests(wire.GateRequestsArgs{Limit: limit, Before: before})
	if err != nil {
		return nil
	}
	return res.Rows
}

// sessionEnded ends what a closed session was given: its approval grants
// and its Kura grants.
func (d *daemon) sessionEnded(s assist.Session) {
	d.forget(s.ID)
	d.broker.EndSession(s.ID)
	d.keeper.sessionEnded(s.ID)
	d.status.kick()
}

func (d *daemon) count(field *int, by int) {
	d.mu.Lock()
	*field += by
	d.mu.Unlock()
}

// startGate serves the Gate on the listeners inherited at start when it is
// on; with the Gate off they are closed at once, so the shell's port is
// free. The Gate on without listeners means the shell could not bind its
// port, which the shell reports itself.
func (d *daemon) startGate(oni settings.Oni) {
	if len(d.opts.Gate) == 0 {
		return
	}
	if !oni.Gate.On {
		for _, l := range d.opts.Gate {
			_ = l.Close()
		}
		return
	}
	d.serveGate(d.opts.Gate)
}

// serveGate serves the Gate on lns at once, ending and closing whatever it
// served on before.
func (d *daemon) serveGate(lns []net.Listener) {
	d.gateMu.Lock()
	defer d.gateMu.Unlock()
	d.stopGateLocked()
	if d.ctx.Err() != nil {
		for _, l := range lns {
			_ = l.Close()
		}
		return
	}
	done := make(chan struct{})
	d.gateDone = done
	go func() {
		defer close(done)
		if err := d.gate.Serve(d.ctx, lns...); err != nil {
			fmt.Fprintln(d.opts.Log, "onid: the Gate stopped:", err)
			for _, l := range lns {
				_ = l.Close()
			}
		}
	}()
	d.status.kick()
}

// stopGate stops serving the Gate and closes its listeners.
func (d *daemon) stopGate() {
	d.gateMu.Lock()
	defer d.gateMu.Unlock()
	d.stopGateLocked()
}

// stopGateLocked asks again until the serving ends, since a Serve just
// started may not yet have taken its listeners when Stop is first called.
func (d *daemon) stopGateLocked() {
	d.gate.Stop()
	if d.gateDone == nil {
		return
	}
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-d.gateDone:
			d.gateDone = nil
			return
		case <-tick.C:
			d.gate.Stop()
		}
	}
}
