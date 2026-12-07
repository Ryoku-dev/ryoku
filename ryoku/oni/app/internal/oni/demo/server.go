// Package demo is an in-process daemon that speaks the real wire protocol on
// real unix sockets, so the app and its client run exactly as they do against
// onid, with data that is plausible and changes when ops are called.
package demo

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// Passphrase unlocks the demo's Kura.
const Passphrase = "demo-passphrase"

// Options shape one demo daemon.
type Options struct {
	// Dir stands for XDG_RUNTIME_DIR; the sockets live in Dir/onid.
	Dir string
	// Now is the daemon's clock; nil means the wall clock. A render pins it.
	Now func() time.Time
	// Pace is one step of a slow op (a test, a connect); zero answers at once.
	Pace time.Duration
	// Tick emits live events: a request finishing every second or two and an
	// approval now and then.
	Tick bool
	// Off starts the daemon with Oni switched off.
	Off bool
	// Fresh starts as a first run finds Oni: nothing chosen, no harness
	// connected, no Kura store, the model servers on this machine found but
	// off, and nothing asked or logged yet.
	Fresh bool
	// Kura is the keeper's state at the start, one of the Kura constants;
	// empty means locked, or no store yet when Fresh is set.
	Kura string
}

// States the demo's Kura can start in.
const (
	// KuraLocked is a store that exists and is locked.
	KuraLocked = "locked"
	// KuraOpen is a store that is unlocked.
	KuraOpen = "open"
	// KuraFresh is no store yet.
	KuraFresh = "fresh"
)

// kuraStart is the state the keeper starts in.
func (d *Daemon) kuraStart() string {
	switch {
	case d.options.Kura != "":
		return d.options.Kura
	case d.options.Fresh:
		return KuraFresh
	}
	return KuraLocked
}

// Daemon is the demo's whole state. One lock guards all of it.
type Daemon struct {
	options Options
	dir     string
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	rng     *rand.Rand

	mu sync.Mutex
	on bool
	// crashed is true while the daemon is meant to run and does not
	crashed   bool
	start     net.Listener
	listeners []net.Listener
	conns     map[*wire.Conn]struct{}
	subs      map[*subscriber]struct{}
	nextID    uint64

	settings  settings
	system    systemState
	history   []string
	harnesses []wire.Harness
	selected  string
	sessions  map[string]string
	gate      gateState
	kura      kuraState
	pending   []wire.Approval
	grants    []wire.Grant
	rules     map[string]string
	approvals approvalsState
	timeline  []wire.Entry
	logLines  []wire.LogLine
	activity  activityState
	browser   browserState
	helper    helperState
}

// peer is what one connection has proved.
type peer struct {
	side wire.Side
	// kuraEpoch equals the store's epoch while this connection is authorized.
	kuraEpoch uint64
}

// call is one running request.
type call struct {
	d    *Daemon
	ctx  context.Context
	conn *wire.Conn
	peer *peer
	req  *wire.Request
	// input carries I frames; it is closed by the C frame.
	input chan []byte
	// inputDone belongs to the connection's reader alone.
	inputDone bool
	// after runs once the reply is written, for an op that ends the link.
	after func()
}

// handler answers one op. A quick handler runs with the daemon's lock held;
// a slow one takes the lock itself around what it reads and changes.
type handler struct {
	run  func(c *call) (any, error)
	slow bool
}

var handlers = map[string]handler{}

func quick(op string, run func(c *call) (any, error)) { handlers[op] = handler{run: run} }
func slow(op string, run func(c *call) (any, error))  { handlers[op] = handler{run: run, slow: true} }

var trust sync.Once

// TrustSelf makes the protocol client take this process for Oni's daemon.
// The client sends nothing until it has checked that the listener on the
// admin socket runs the onid file; the demo listens from the app's own
// process, so in demo mode that file is the app's. Start calls it, once and
// before anything can dial; a real window never does.
func TrustSelf() {
	trust.Do(func() { client.DaemonPath = os.Executable })
}

// Start opens the sockets and seeds the data.
func Start(options Options) (*Daemon, error) {
	TrustSelf()
	if options.Now == nil {
		options.Now = time.Now
	}
	dir := filepath.Join(options.Dir, "onid")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create the demo runtime directory: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &Daemon{
		options: options, dir: dir, ctx: ctx, cancel: cancel,
		rng:   rand.New(rand.NewPCG(0x6f6e69, 0x64656d6f)),
		conns: map[*wire.Conn]struct{}{}, subs: map[*subscriber]struct{}{}, sessions: map[string]string{},
	}
	d.seed()
	start, err := d.listen("start.sock")
	if err != nil {
		cancel()
		return nil, err
	}
	d.start = start
	d.wg.Add(1)
	go d.serveStart(start)
	if !options.Off {
		if err := d.open(); err != nil {
			d.Close()
			return nil, err
		}
	}
	if options.Tick {
		d.wg.Add(1)
		go d.tick()
	}
	return d, nil
}

func (d *Daemon) listen(name string) (net.Listener, error) {
	path := filepath.Join(d.dir, name)
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("open the demo socket %s: %w", name, err)
	}
	return ln, nil
}

// open brings the admin and Kura admin sockets up, as onid does once started.
func (d *Daemon) open() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.on {
		return nil
	}
	for name, side := range map[string]wire.Side{"control.sock": wire.SideAdmin, "kura-admin.sock": wire.SideKuraAdmin} {
		ln, err := d.listen(name)
		if err != nil {
			return err
		}
		d.listeners = append(d.listeners, ln)
		d.wg.Add(1)
		go d.accept(ln, side)
	}
	d.on, d.crashed = true, false
	return nil
}

// shut closes the sockets and every connection, as onid does when it exits.
func (d *Daemon) shut() {
	d.mu.Lock()
	listeners, conns := d.listeners, d.conns
	d.listeners, d.conns = nil, map[*wire.Conn]struct{}{}
	d.on = false
	d.kura.lock()
	d.mu.Unlock()
	for _, ln := range listeners {
		ln.Close()
	}
	for c := range conns {
		c.Close()
	}
	for _, name := range []string{"control.sock", "kura-admin.sock"} {
		_ = os.Remove(filepath.Join(d.dir, name))
	}
}

// Crash drops every connection and stops answering while Oni stays switched
// on, as a daemon that died and does not come back would. TurnOn revives it.
func (d *Daemon) Crash() {
	// first, so a client that redials at once is never told Oni is off
	d.mu.Lock()
	d.crashed = true
	d.mu.Unlock()
	d.shut()
}

// TurnOn is what "ryoni on" does for the demo.
func (d *Daemon) TurnOn(context.Context) error { return d.open() }

// TurnOff is what "ryoni off" does for the demo.
func (d *Daemon) TurnOff(context.Context) error {
	d.shut()
	d.mu.Lock()
	d.crashed = false
	d.mu.Unlock()
	return nil
}

// Close stops the daemon and removes nothing but its sockets.
func (d *Daemon) Close() {
	d.cancel()
	d.shut()
	if d.start != nil {
		d.start.Close()
	}
	d.wg.Wait()
}

// serveStart plays the shell's start.sock: it says whether Oni may run.
func (d *Daemon) serveStart(ln net.Listener) {
	defer d.wg.Done()
	for {
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer nc.Close()
			_ = nc.SetDeadline(time.Now().Add(time.Second))
			line := make([]byte, 6)
			if n, _ := nc.Read(line); string(line[:n]) != "start\n" {
				return
			}
			d.mu.Lock()
			on := d.on || d.crashed
			d.mu.Unlock()
			if on {
				_, _ = nc.Write([]byte("ok\n"))
			} else {
				_, _ = nc.Write([]byte("disabled\n"))
			}
		}()
	}
}

func (d *Daemon) accept(ln net.Listener, side wire.Side) {
	defer d.wg.Done()
	for {
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		c := wire.NewConn(nc)
		d.mu.Lock()
		if !d.on {
			d.mu.Unlock()
			c.Close()
			continue
		}
		d.conns[c] = struct{}{}
		d.mu.Unlock()
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			d.serve(c, side)
			d.mu.Lock()
			delete(d.conns, c)
			d.mu.Unlock()
			c.Close()
		}()
	}
}

// serve reads one connection: requests one at a time, with cancels and input
// frames for the one that is running.
func (d *Daemon) serve(c *wire.Conn, side wire.Side) {
	if c.WriteReady() != nil {
		return
	}
	p := &peer{side: side}
	var (
		mu      sync.Mutex
		running *call
		stop    context.CancelFunc
	)
	defer func() {
		mu.Lock()
		if stop != nil {
			stop()
		}
		mu.Unlock()
	}()
	for {
		f, err := c.ReadFrame()
		if err != nil {
			return
		}
		mu.Lock()
		current := running
		mu.Unlock()
		switch f.Type {
		case wire.FrameInput:
			if current != nil && !current.inputDone {
				select {
				case current.input <- f.Payload:
				case <-current.ctx.Done():
				}
			}
			continue
		case wire.FrameInputEnd:
			if current != nil && !current.inputDone {
				close(current.input)
				current.inputDone = true
			}
			continue
		case wire.FrameMessage:
		default:
			return
		}
		m, err := wire.DecodeMessage(f.Payload)
		if err != nil {
			return
		}
		switch m := m.(type) {
		case *wire.Cancel:
			mu.Lock()
			if running != nil && running.req.ID == m.ID && stop != nil {
				stop()
			}
			mu.Unlock()
		case *wire.Request:
			if current != nil {
				_ = c.WriteMessage(wire.FailReply(m.ID, wire.NewError(wire.CodeBusy, "This connection is still running its last request.")))
				continue
			}
			ctx, cancel := context.WithCancel(d.ctx)
			next := &call{d: d, ctx: ctx, conn: c, peer: p, req: m, input: make(chan []byte, 4)}
			mu.Lock()
			running, stop = next, cancel
			mu.Unlock()
			go func() {
				reply := d.answer(next)
				mu.Lock()
				running, stop = nil, nil
				mu.Unlock()
				cancel()
				_ = c.WriteMessage(reply)
				if next.after != nil {
					next.after()
				}
			}()
		}
	}
}

// answer runs the op and builds its reply.
func (d *Daemon) answer(c *call) wire.Message {
	op := c.req.Op
	if !wire.Accepts(c.peer.side, op) {
		return wire.FailReply(c.req.ID, wire.NewError(wire.CodeUnsupported, fmt.Sprintf("The %s side does not serve %q.", c.peer.side, op)))
	}
	h, ok := handlers[op]
	if !ok {
		return wire.FailReply(c.req.ID, wire.NewError(wire.CodeUnsupported, fmt.Sprintf("The demo does not know %q.", op)))
	}
	var result any
	var err error
	if h.slow {
		result, err = h.run(c)
	} else {
		d.mu.Lock()
		result, err = h.run(c)
		d.mu.Unlock()
	}
	if err == nil && c.ctx.Err() != nil && h.slow {
		err = wire.NewError(wire.CodeCancelled, "The request was cancelled.")
	}
	if err != nil {
		return wire.FailReply(c.req.ID, err)
	}
	if result == nil {
		result = wire.Empty{}
	}
	reply, err := wire.NewReply(c.req.ID, result)
	if err != nil {
		return wire.FailReply(c.req.ID, err)
	}
	return reply
}

// args decodes the request's arguments, strictly, as the real daemon does.
func args[T any](c *call) (T, error) {
	var v T
	err := wire.DecodeArgs(c.req.Args, &v)
	return v, err
}

// event sends one event of the running request.
func (c *call) event(name string, data any) {
	if m, err := wire.NewEvent(c.req.ID, name, data); err == nil {
		_ = c.conn.WriteMessage(m)
	}
}

// step reports one step of a slow op and waits one pace; false means the
// caller cancelled.
func (c *call) step(text string) bool {
	c.event(wire.EventStep, wire.Text{Text: text})
	return c.wait(1)
}

// wait pauses for n paces; false means the caller cancelled.
func (c *call) wait(n int) bool {
	pace := c.d.options.Pace * time.Duration(n)
	if pace <= 0 {
		return c.ctx.Err() == nil
	}
	select {
	case <-c.ctx.Done():
		return false
	case <-time.After(pace):
		return true
	}
}

// locked runs fn with the daemon's lock held, for slow handlers.
func (d *Daemon) locked(fn func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	fn()
}

func (d *Daemon) now() time.Time { return d.options.Now() }

// ms is the time on the wire: unix milliseconds.
func ms(t time.Time) int64 { return t.UnixMilli() }

// id returns the next identifier with a prefix, stable from run to run.
func (d *Daemon) id(prefix string) string {
	d.nextID++
	return fmt.Sprintf("%s-%06x", prefix, d.nextID)
}

func invalid(format string, a ...any) error {
	return wire.NewError(wire.CodeInvalid, fmt.Sprintf(format, a...))
}

func notFound(format string, a ...any) error {
	return wire.NewError(wire.CodeNotFound, fmt.Sprintf(format, a...))
}

func denied(format string, a ...any) error {
	return wire.NewError(wire.CodeDenied, fmt.Sprintf(format, a...))
}

// seed fills every area, oldest data first so identifiers stay stable.
func (d *Daemon) seed() {
	d.seedSystem()
	d.seedHarnesses()
	d.seedKura()
	d.seedGate()
	d.seedApprovals()
	d.seedActivity()
	d.seedBrowser()
	d.seedHelper()
	d.seedBots()
}
