package control

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"ryoku/oni/client"
	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// KeeperProcess is a running keeper.
type KeeperProcess interface {
	Wait() error
	Pid() int
	Kill() error
}

// keeperEnv is all of onid's environment the keeper is given: where its
// files and sockets are, the language, and what its prompt window and the
// login keyring need to reach the desktop.
var keeperEnv = []string{
	"HOME", "USER", "LOGNAME", "LANG",
	"XDG_RUNTIME_DIR", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME",
	"WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS",
}

type cmdProcess struct{ cmd *exec.Cmd }

func (p cmdProcess) Wait() error { return p.cmd.Wait() }
func (p cmdProcess) Kill() error { return p.cmd.Process.Kill() }
func (p cmdProcess) Pid() int    { return p.cmd.Process.Pid }

// startKeeperProcess runs this same program again in the keeper role, with
// the channel on fd 3. The executable is the one this process runs, never
// one found by name.
func startKeeperProcess(channel *os.File) (KeeperProcess, error) {
	cmd := exec.Command("/proc/self/exe")
	cmd.Args = []string{"onid"}
	cmd.Env = []string{"ONID_ROLE=kura"}
	for _, name := range keeperEnv {
		if v, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	cmd.ExtraFiles = []*os.File{channel}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmdProcess{cmd}, nil
}

// keeper supervises the Kura keeper: it starts it on first need, answers
// the questions the keeper asks on its channel, follows its state, and
// reaches it on kura-link.sock for every use.
type keeper struct {
	d *daemon

	startMu sync.Mutex

	mu      sync.Mutex
	proc    KeeperProcess
	channel *wire.Conn
	ready   chan struct{}
	exited  chan struct{}
	state   *wire.KuraState
	last    *wire.KuraState // the last state seen, kept after the keeper ends
	started time.Time
	// names are the open Kura's items as agents may see them, read at
	// namesAt; a change of the keeper's state drops them
	names   map[string]wire.NameEntry
	namesAt time.Time
	asks    map[uint64]context.CancelFunc
}

func newKeeper(d *daemon) *keeper { return &keeper{d: d} }

func unavailable(message string) error { return wire.NewError(wire.CodeUnavailable, message) }

// ensure starts the keeper unless it runs, and waits until it serves. A
// keeper that died is started again at most once per retry time.
func (k *keeper) ensure(ctx context.Context) error {
	k.startMu.Lock()
	k.mu.Lock()
	if k.proc == nil {
		if !k.started.IsZero() && time.Since(k.started) < k.d.opts.KeeperRetry {
			k.mu.Unlock()
			k.startMu.Unlock()
			return unavailable("Kura stopped a moment ago. Try again in a few seconds.")
		}
		if err := k.startLocked(); err != nil {
			k.mu.Unlock()
			k.startMu.Unlock()
			fmt.Fprintln(k.d.opts.Log, "onid: could not start Kura:", err)
			return unavailable("Kura could not be started.")
		}
	}
	ready, exited := k.ready, k.exited
	k.mu.Unlock()
	k.startMu.Unlock()
	timer := time.NewTimer(keeperReady)
	defer timer.Stop()
	select {
	case <-ready:
		return nil
	case <-exited:
		return unavailable("Kura stopped before it was ready.")
	case <-timer.C:
		return unavailable("Kura did not start in time.")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (k *keeper) startLocked() error {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	ours := os.NewFile(uintptr(fds[0]), "kura channel")
	theirs := os.NewFile(uintptr(fds[1]), "kura channel")
	k.started = time.Now()
	proc, err := k.d.opts.StartKeeper(theirs)
	theirs.Close()
	if err != nil {
		ours.Close()
		return err
	}
	nc, err := net.FileConn(ours)
	ours.Close()
	if err != nil {
		_ = proc.Kill()
		_ = proc.Wait()
		return err
	}
	ch := wire.NewConn(nc)
	ready, exited := make(chan struct{}), make(chan struct{})
	k.proc, k.channel, k.ready, k.exited = proc, ch, ready, exited
	k.state, k.names, k.asks = nil, nil, map[uint64]context.CancelFunc{}
	go k.serveChannel(ch, ready)
	go func() {
		err := proc.Wait()
		ch.Close()
		k.mu.Lock()
		k.proc, k.channel, k.state, k.names = nil, nil, nil, nil
		for _, cancel := range k.asks {
			cancel()
		}
		k.asks = nil
		k.mu.Unlock()
		close(exited)
		if err != nil && k.d.ctx.Err() == nil {
			fmt.Fprintln(k.d.opts.Log, "onid: Kura stopped:", err)
		}
		k.changed()
	}()
	return nil
}

// stop closes the channel, which makes the keeper lock and exit, and kills
// it if it does not.
func (k *keeper) stop() {
	k.mu.Lock()
	proc, ch, exited := k.proc, k.channel, k.exited
	k.mu.Unlock()
	if proc == nil {
		return
	}
	ch.Close()
	select {
	case <-exited:
	case <-time.After(keeperStopIn):
		_ = proc.Kill()
		<-exited
	}
}

// serveChannel reads what the keeper sends on its channel: its state, and
// questions control answers by id in any order.
func (k *keeper) serveChannel(ch *wire.Conn, ready chan struct{}) {
	var once sync.Once
	defer ch.Close()
	for {
		m, err := ch.ReadMessage()
		if err != nil {
			return
		}
		switch m := m.(type) {
		case *wire.Event:
			if m.ID != 0 || m.Event != wire.TopicKura {
				continue
			}
			var st wire.KuraState
			if wire.DecodeArgs(m.Data, &st) != nil {
				continue
			}
			k.mu.Lock()
			if k.channel == ch {
				st.Running, st.Pid = true, k.proc.Pid()
				k.state, k.last, k.names = &st, &st, nil
			}
			k.mu.Unlock()
			once.Do(func() { close(ready) })
			k.d.gate.KuraChanged()
			k.changed()
		case *wire.Request:
			k.answer(ch, m)
		case *wire.Cancel:
			k.mu.Lock()
			cancel := k.asks[m.ID]
			k.mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
	}
}

// changed tells subscribers and the status that Kura's state moved.
func (k *keeper) changed() {
	k.d.hub.publish(wire.TopicKura, k.known())
	k.d.status.kick()
}

// answer runs one question from the keeper and replies on its channel.
func (k *keeper) answer(ch *wire.Conn, req *wire.Request) {
	if !wire.Accepts(wire.SideKeeper, req.Op) {
		_ = ch.WriteMessage(wire.FailReply(req.ID, wire.NewError(wire.CodeUnsupported, fmt.Sprintf("Control does not answer %q.", req.Op))))
		return
	}
	ctx, cancel := context.WithCancel(k.d.ctx)
	k.mu.Lock()
	if k.asks == nil {
		k.mu.Unlock()
		cancel()
		return
	}
	k.asks[req.ID] = cancel
	k.mu.Unlock()
	go func() {
		defer func() {
			k.mu.Lock()
			delete(k.asks, req.ID)
			k.mu.Unlock()
			cancel()
		}()
		result, err := k.question(ctx, req)
		var reply *wire.Reply
		if err == nil {
			reply, err = wire.NewReply(req.ID, result)
		}
		if err != nil {
			if wire.CodeOf(err) == "" {
				err = wire.NewError(wire.CodeUnavailable, err.Error())
			}
			reply = wire.FailReply(req.ID, err)
		}
		_ = ch.WriteMessage(reply)
	}()
}

func (k *keeper) question(ctx context.Context, req *wire.Request) (any, error) {
	switch req.Op {
	case wire.OpSoftApprove:
		var args wire.SoftApproveArgs
		if err := wire.DecodeArgs(req.Args, &args); err != nil {
			return nil, err
		}
		a := args.Approval
		verdict, err := k.d.broker.Ask(ctx, approve.Request{
			Kind: approve.KindUse, Title: a.Title, Subject: a.Subject, Detail: a.Detail,
			Risk: a.Risk, Requester: a.Requester, Options: a.Options,
		})
		if err != nil {
			return nil, err
		}
		return wire.SoftApproveResult{Verdict: verdict}, nil
	case wire.OpWindowFocus:
		return k.d.opts.Focus(ctx)
	case wire.OpNotify:
		var args wire.NotifyArgs
		if err := wire.DecodeArgs(req.Args, &args); err != nil {
			return nil, err
		}
		level := args.Level
		if level != "warn" {
			level = "info"
		}
		k.d.link.notice(level, args.Title, args.Body)
		return wire.Empty{}, nil
	}
	return nil, wire.NewError(wire.CodeUnsupported, fmt.Sprintf("Control does not answer %q.", req.Op))
}

// running is the keeper's state while it serves.
func (k *keeper) running() (wire.KuraState, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.proc == nil || k.state == nil {
		return wire.KuraState{}, false
	}
	return *k.state, true
}

// holdsUnlock reports an unlocked keeper whose unlock a restart would lose:
// without a keyring slot the person would have to type the passphrase again.
func (k *keeper) holdsUnlock() bool {
	st, ok := k.running()
	return ok && !st.Locked && !st.AutoUnlock
}

// known is Kura's state whether or not the keeper runs. A stopped keeper
// is locked; whether a store exists, unlocks at login, was read from its
// backup or is not the file this machine last saved comes from the sealed
// file's header and the memory beside it, which hold no secret.
func (k *keeper) known() wire.KuraState {
	if st, ok := k.running(); ok {
		return st
	}
	k.mu.Lock()
	st := wire.KuraState{LockOnScreen: true, LockOnSuspend: true}
	if k.last != nil {
		st = *k.last
	}
	k.mu.Unlock()
	st.Running, st.Locked, st.PromptOpen, st.Pid = false, true, false, 0
	st.Exists, st.AutoUnlock, st.FromBackup, st.Changed = false, false, false, ""
	if sealed, err := store.Open(paths.KuraDB(), paths.KuraMemory()); err == nil {
		st.Exists = true
		st.AutoUnlock = sealed.AutoUnlock()
		st.FromBackup = sealed.FromBackup()
		st.Changed = sealed.Changed()
	}
	return st
}

// stamp marks a state the keeper returned with what control knows of it:
// it runs, and the pid is the child this daemon started, whatever the
// state itself says.
func (k *keeper) stamp(st wire.KuraState) wire.KuraState {
	k.mu.Lock()
	defer k.mu.Unlock()
	st.Running, st.Pid = k.proc != nil, 0
	if k.proc != nil {
		st.Pid = k.proc.Pid()
	}
	return st
}

// linkCall runs one op on kura-link.sock.
func (k *keeper) linkCall(ctx context.Context, op string, args, result any) error {
	c, err := k.dial(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	return linkError(ctx, c.Call(ctx, op, args, result))
}

// dial reaches kura-link.sock and makes sure the kernel names the keeper
// this daemon started as the one listening there: a socket another program
// put at that path is refused before a request is sent. Only the socket's
// own credentials are read: the keeper is undumpable, so nothing about it
// can be read from /proc, and the pid of a child this daemon has not reaped
// cannot belong to anything else.
func (k *keeper) dial(ctx context.Context) (*client.Conn, error) {
	k.mu.Lock()
	proc := k.proc
	k.mu.Unlock()
	if proc == nil {
		return nil, unavailable("Kura is not running right now.")
	}
	c, err := client.DialWith(ctx, wire.SideLink, func(nc *net.UnixConn) error {
		pid, uid, err := peer.Cred(nc)
		if err != nil || pid != proc.Pid() || uid != os.Getuid() {
			return errNotKeeper
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errNotKeeper) {
			fmt.Fprintln(k.d.opts.Log, "onid: the Kura link socket is not served by Oni's keeper.")
		}
		return nil, linkError(ctx, err)
	}
	return c, nil
}

// linkError keeps the keeper's own answers and turns a lost connection
// into one sentence.
func linkError(ctx context.Context, err error) error {
	switch {
	case err == nil:
		return nil
	case wire.CodeOf(err) != "":
		return err
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return unavailable("Kura is not answering right now.")
}

// sessionEnded ends the Kura grants a closed harness session was given.
func (k *keeper) sessionEnded(id string) {
	if _, ok := k.running(); !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := k.linkCall(ctx, wire.OpLinkSessionEnd, wire.LinkSessionEndArgs{Session: id}, nil); err != nil {
			fmt.Fprintln(k.d.opts.Log, "onid: could not end a session's Kura grants:", err)
		}
	}()
}

// desktop tells a running keeper that the screen locked, unlocked or the
// machine is suspending; a stopped keeper is locked already.
func (k *keeper) desktop(state string) {
	if _, ok := k.running(); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(k.d.ctx, 5*time.Second)
	defer cancel()
	if err := k.linkCall(ctx, wire.OpLinkSession, wire.LinkSessionArgs{State: state}, nil); err != nil {
		fmt.Fprintln(k.d.opts.Log, "onid: could not tell Kura the screen state:", err)
	}
}

// scrub replaces the stored values found in text with their names, for
// the request log. It never starts or unlocks the keeper: when the keeper
// cannot look (stopped, locked, failed or too slow) the text is dropped,
// since it may hold a value a harness was given earlier. Only a machine
// with no Kura store at all has no values to find.
func (k *keeper) scrub(text string) string {
	if text == "" {
		return text
	}
	st, ok := k.running()
	if !ok {
		if _, err := os.Stat(paths.KuraDB()); errors.Is(err, os.ErrNotExist) {
			return text
		}
		return ""
	}
	if !st.Exists {
		return text
	}
	if st.Locked {
		return ""
	}
	ctx, cancel := context.WithTimeout(k.d.ctx, 2*time.Second)
	defer cancel()
	var out wire.Text
	if k.linkCall(ctx, wire.OpLinkScrub, wire.Text{Text: text}, &out) != nil {
		return ""
	}
	return out.Text
}

// events pages Kura's record for the timeline while it is open; the
// record is sealed, so a locked Kura shows none.
func (k *keeper) events(limit int, before int64) []wire.KuraEvent {
	st, ok := k.running()
	if !ok || st.Locked {
		return nil
	}
	ctx, cancel := context.WithTimeout(k.d.ctx, 2*time.Second)
	defer cancel()
	var out wire.KuraEventsResult
	if k.linkCall(ctx, wire.OpLinkEvents, wire.EventsArgs{Limit: limit, Before: before}, &out) != nil {
		return nil
	}
	return out.Events
}

var errNotKeeper = errors.New("the Kura link socket is not served by Oni's keeper")
