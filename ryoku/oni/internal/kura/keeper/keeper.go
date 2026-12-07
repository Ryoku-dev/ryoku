// Package keeper is onid in its keeper role: the one process that ever holds
// Kura's data key or a stored value. It serves kura-link.sock to its parent
// control process and kura-admin.sock to the app, decides every use, and
// lets a value out only as bytes on a connection to a bound host, the
// environment of an approved program, or keystrokes for an approved fill.
package keeper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"ryoku/oni/internal/harden"
	"ryoku/oni/internal/kura/connect"
	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// Options start the keeper role.
type Options struct {
	// ControlFD is the inherited socketpair end to control; 0 means fd 3.
	ControlFD int
	// Self is the onid program, for the shield; empty means this executable.
	Self string
	// PromptCommand starts the prompt window; empty means ryoni-app --prompt
	// beside Self or in /usr/bin.
	PromptCommand []string
	// KeyboardHelper is onid-keyboard, found the same way when empty.
	KeyboardHelper string
}

// Fixed timings of the role.
const (
	idleExit     = 60 * time.Second
	refusal      = 30 * time.Second
	flushEvery   = time.Minute
	approvalWait = 2 * time.Minute
	maxAttempts  = 3
)

// keptEnv is all of the parent's environment the keeper keeps: where its
// files and sockets are, the language, and what the prompt window and the
// login keyring need to reach the desktop.
var keptEnv = []string{
	"HOME", "USER", "LOGNAME", "LANG",
	"XDG_RUNTIME_DIR", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME",
	"WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS",
}

// Main runs the keeper role until control goes away, SIGTERM arrives, or it
// has been locked and unused for a minute, and returns the exit status.
func Main(ctx context.Context, opts Options) int {
	report := harden.Keeper()
	harden.CleanEnv(keptEnv...)
	logw := io.Writer(os.Stderr)
	fmt.Fprintf(logw, "onid kura: hardening: not dumpable %s, no core dumps %s, no new privileges %s, whole process memory locked %s.\n",
		yes(report.NotDumpable), yes(report.NoCoreDumps), yes(report.NoNewPrivs), yes(report.MemoryLocked))
	notes := report.Notes
	if !report.MemoryLocked && len(notes) > 0 {
		// harden names the memory lock last and speaks of stored values,
		// which the store locks in memory of its own
		notes = notes[:len(notes)-1]
		fmt.Fprintln(logw, "onid kura: The whole process is not locked in memory; stored values get their own locked memory when Kura unlocks.")
	}
	for _, note := range notes {
		fmt.Fprintln(logw, "onid kura:", note)
	}
	if opts.ControlFD == 0 {
		opts.ControlFD = 3
	}
	if opts.Self == "" {
		self, err := os.Executable()
		if err != nil {
			fmt.Fprintln(logw, "onid kura: Could not find the onid program:", err)
			return 1
		}
		opts.Self = self
	}
	if len(opts.PromptCommand) == 0 {
		opts.PromptCommand = []string{helper(opts.Self, "ryoni-app"), "--prompt"}
	}
	if opts.KeyboardHelper == "" {
		opts.KeyboardHelper = helper(opts.Self, "onid-keyboard")
	}
	control, err := controlConn(opts.ControlFD)
	if err != nil {
		fmt.Fprintln(logw, "onid kura:", err)
		return 1
	}
	k, err := newKeeper(config{
		control:  control,
		self:     opts.Self,
		prompt:   opts.PromptCommand,
		keyboard: opts.KeyboardHelper,
		keyring:  store.SecretTool{Env: keyringEnv()},
		log:      logw,
	})
	if err != nil {
		fmt.Fprintln(logw, "onid kura:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, os.Interrupt)
	defer stop()
	if err := k.Run(ctx); err != nil {
		fmt.Fprintln(logw, "onid kura:", err)
		return 1
	}
	return 0
}

func yes(held bool) string {
	if held {
		return "yes"
	}
	return "no"
}

// helper finds a program shipped with onid: beside it, else in /usr/bin.
// PATH is never searched, since an earlier directory there could hold a
// program that reads the passphrase or the typed login.
func helper(self, name string) string {
	beside := filepath.Join(filepath.Dir(self), name)
	if info, err := os.Stat(beside); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
		return beside
	}
	return filepath.Join("/usr/bin", name)
}

func controlConn(fd int) (*net.UnixConn, error) {
	f := os.NewFile(uintptr(fd), "kura control channel")
	if f == nil {
		return nil, errors.New("The keeper was started without its control channel.")
	}
	defer f.Close()
	nc, err := net.FileConn(f)
	if err != nil {
		return nil, errors.New("The keeper's control channel is not a socket.")
	}
	uc, ok := nc.(*net.UnixConn)
	if !ok {
		nc.Close()
		return nil, errors.New("The keeper's control channel is not a unix socket.")
	}
	return uc, nil
}

func keyringEnv() []string {
	var env []string
	for _, name := range []string{"DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// config is the keeper's construction, with the seams tests use.
type config struct {
	control  *net.UnixConn
	self     string
	prompt   []string
	keyboard string
	keyring  store.Keyring
	connect  connect.Options
	log      io.Writer

	now        func() time.Time
	parentPid  func() int
	tracer     func() int
	idleExit   time.Duration
	refusal    time.Duration
	minute     time.Duration
	flushEvery time.Duration
	tick       time.Duration
	// waitFile keeps the passphrase wait across restarts.
	waitFile string
}

func (c *config) defaults() {
	if c.log == nil {
		c.log = io.Discard
	}
	if c.now == nil {
		c.now = time.Now
	}
	if c.parentPid == nil {
		c.parentPid = os.Getppid
	}
	if c.tracer == nil {
		c.tracer = tracerPid
	}
	if c.idleExit == 0 {
		c.idleExit = idleExit
	}
	if c.refusal == 0 {
		c.refusal = refusal
	}
	if c.minute == 0 {
		c.minute = time.Minute
	}
	if c.flushEvery == 0 {
		c.flushEvery = flushEvery
	}
	if c.tick == 0 {
		c.tick = time.Second
	}
	if c.waitFile == "" {
		c.waitFile = defaultWaitFile()
	}
}

// Keeper is the running role.
type Keeper struct {
	cfg  config
	path string
	// memory is where the store remembers the file and save last used here.
	memory  string
	control *channel
	client  *connect.Client

	// unlockMu lets one unlock or creation run at a time; the store's
	// writer lock would refuse a second one as busy.
	unlockMu sync.Mutex
	// promptSlot holds the one prompt window that may be open.
	promptSlot chan struct{}

	mu           sync.Mutex
	vault        *store.Vault
	gen          context.Context
	endGen       context.CancelCauseFunc
	options      store.Options
	autoUnlock   bool
	items        int
	lastUse      time.Time
	promptOpen   bool
	blockedUntil time.Time
	failures     int
	waitUntil    time.Time
	tracerLogged int
	// noticed holds the causes already told to the person in this process.
	noticed map[string]bool
	// fromBackup says the vault in use was read from the backup copy; the
	// vault's own fact clears at its first save, which comes at unlock.
	fromBackup bool
	adminConns int
	inflight   int
	idleSince  time.Time
	lastFlush  time.Time
	flushTimer *time.Timer

	// waitMu orders writes of the passphrase wait file.
	waitMu sync.Mutex

	// scrubMu guards allValues, the one scrubber over every value Kura
	// holds, built at unlock and rebuilt when a value changes.
	scrubMu   sync.RWMutex
	allValues *connect.Scrubber
	allBlock  *store.LockedMemory

	stateMu sync.Mutex
	sent    *wire.KuraState
}

func newKeeper(cfg config) (*Keeper, error) {
	cfg.defaults()
	if cfg.control == nil {
		return nil, errors.New("The keeper has no control channel.")
	}
	k := &Keeper{
		cfg:        cfg,
		path:       paths.KuraDB(),
		memory:     paths.KuraMemory(),
		client:     connect.New(cfg.connect),
		promptSlot: make(chan struct{}, 1),
		options:    store.Options{LockOnScreen: true, LockOnSuspend: true},
		noticed:    map[string]bool{},
	}
	k.control = newChannel(cfg.control)
	if sealed, err := k.open(); err == nil {
		k.autoUnlock = sealed.AutoUnlock()
		if sealed.FromBackup() {
			k.noticeBackup()
		}
	}
	k.loadWait()
	return k, nil
}

func (k *Keeper) logf(format string, args ...any) {
	fmt.Fprintf(k.cfg.log, "onid kura: "+format+"\n", args...)
}

// Run serves both sockets until ctx ends, the control channel closes, or
// the keeper has been locked with no admin connection and no use for the
// idle time. Kura is locked on the way out.
func (k *Keeper) Run(ctx context.Context) error {
	_ = k.mayUnlock()
	linkPath, err := paths.KuraLinkSocket()
	if err != nil {
		return err
	}
	adminPath, err := paths.KuraAdminSocket()
	if err != nil {
		return err
	}
	link, err := k.linkServer(linkPath)
	if err != nil {
		return err
	}
	admin, err := k.adminServer(adminPath)
	if err != nil {
		link.close()
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go link.serve(ctx)
	go admin.serve(ctx)
	k.publish()

	ticker := time.NewTicker(k.cfg.tick)
	defer ticker.Stop()
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-k.control.closed:
			break loop
		case <-ticker.C:
			if k.idleCheck() {
				break loop
			}
		}
	}
	k.lock()
	cancel()
	link.close()
	admin.close()
	k.control.close()
	return nil
}

// idleCheck locks Kura after the idle minutes in its options and reports
// whether the keeper should exit: locked, no admin connection, nothing in
// flight and no prompt, for the whole idle time.
func (k *Keeper) idleCheck() bool {
	now := k.cfg.now()
	k.mu.Lock()
	idleLock := k.vault != nil && k.options.IdleMinutes > 0 && k.inflight == 0 &&
		now.Sub(k.lastUse) >= time.Duration(k.options.IdleMinutes)*k.cfg.minute
	k.mu.Unlock()
	if idleLock {
		k.lock()
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.vault != nil || k.adminConns > 0 || k.inflight > 0 || k.promptOpen {
		k.idleSince = time.Time{}
		return false
	}
	if k.idleSince.IsZero() {
		k.idleSince = now
		return false
	}
	return now.Sub(k.idleSince) >= k.cfg.idleExit
}

// begin and end bracket a use, so neither the idle lock nor the idle exit
// cuts it short.
func (k *Keeper) begin() {
	k.mu.Lock()
	k.inflight++
	k.mu.Unlock()
}

func (k *Keeper) end() {
	k.mu.Lock()
	k.inflight--
	k.lastUse = k.cfg.now()
	k.mu.Unlock()
}
