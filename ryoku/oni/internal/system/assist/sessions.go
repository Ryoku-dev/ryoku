package assist

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// SessionDeps is what the session table needs from the rest of onid. Every
// field may be nil or empty.
type SessionDeps struct {
	// Self is the onid program the shield runs first inside the sandbox;
	// empty means this executable.
	Self string
	// Gate reports where the Gate listens and whether it is on; the Token
	// field is left empty.
	Gate func() (harness.Endpoint, bool)
	// NewGateSession mints a Gate token for one session of harness.
	NewGateSession func(harness string) string
	// EndGateSession forgets a token NewGateSession minted.
	EndGateSession func(token string)
	// Passthrough reports the pass-through switch of a harness's durable
	// Gate client, which its sessions follow; nil means off.
	Passthrough func(harness string) bool
	// Ended runs after a session closes, so the approval and Kura grants it
	// was given end with it.
	Ended func(Session)
	// ShieldHide are the user's extra paths a shielded session never sees.
	ShieldHide func() []string
}

// Session is one running harness. ID names it to the admin side and in
// requester labels; Token is what the harness carries as ONI_SESSION and,
// when the session reaches the Gate, its Gate credential.
type Session struct {
	ID        string
	Token     string
	Harness   string
	Shielded  bool
	Workspace string
	// Argv and Env are the exact command line and environment to start.
	Argv []string
	Env  []string
	// Shield is what a shielded session may write and never sees, for a
	// program Kura starts on its behalf; nil when the session runs open.
	Shield *wire.ShieldProfile

	gateToken bool
}

// OpenOptions describe the session to open.
type OpenOptions struct {
	// Argv is the harness's command line, program first; empty means the
	// record's command alone.
	Argv []string
	// Workspace is the absolute directory the harness works in.
	Workspace string
	// CallerEnv is the caller's environment; empty means onid's own.
	CallerEnv []string
	// Unshielded asks to run open. Only the admin side may ask it.
	Unshielded bool
	// Gate points the session at the Gate with a token of its own when the
	// Gate is on. A one-shot ask leaves it off: the harness's durable
	// wiring and the model the ask names decide where it goes.
	Gate bool
	// Env are NAME=value entries the session gets, under the Gate's own
	// variables; EnvNames are variables it gets from the caller's
	// environment beside the record's Env names. Neither carries a secret.
	Env      []string
	EnvNames []string
	// ReadWrite are more folders a shielded session may change, and Hide
	// more paths it never sees, on top of what every session gets: a bot's
	// granted folders and hidden paths. Both must be absolute and clean.
	ReadWrite []string
	Hide      []string
}

// Sessions is the table of running harness sessions.
type Sessions struct {
	deps    SessionDeps
	mu      sync.Mutex
	byID    map[string]*Session
	byToken map[string]string
}

// NewSessions makes an empty table.
func NewSessions(deps SessionDeps) *Sessions {
	return &Sessions{deps: deps, byID: map[string]*Session{}, byToken: map[string]string{}}
}

// Open creates a session of the registered harness harnessID and returns
// how to start it. A shielded session is refused rather than run open when
// this machine cannot shield.
func (t *Sessions) Open(harnessID string, opts OpenOptions) (Session, error) {
	rec, err := harness.Lookup(harnessID)
	if err != nil {
		return Session{}, err
	}
	if opts.Workspace == "" || !filepath.IsAbs(opts.Workspace) || filepath.Clean(opts.Workspace) != opts.Workspace {
		return Session{}, wire.NewError(wire.CodeInvalid, "A harness session needs an absolute workspace directory.")
	}
	if info, err := os.Stat(opts.Workspace); err != nil || !info.IsDir() {
		return Session{}, wire.NewError(wire.CodeInvalid, "The workspace "+opts.Workspace+" is not a directory.")
	}
	argv := slices.Clone(opts.Argv)
	if len(argv) == 0 {
		argv = []string{rec.Command}
	}
	caller := opts.CallerEnv
	if len(caller) == 0 {
		caller = os.Environ()
	}
	s := &Session{
		ID:        newSessionID(),
		Harness:   rec.ID,
		Shielded:  shielded(rec, opts.Unshielded),
		Workspace: opts.Workspace,
	}
	sessionEnv := slices.Clone(opts.Env)
	if g, on := t.gate(); opts.Gate && on && t.deps.NewGateSession != nil {
		if token := t.deps.NewGateSession(rec.ID); token != "" {
			s.Token, s.gateToken = token, true
			g.Token = token
			if t.deps.Passthrough != nil {
				g.Passthrough = t.deps.Passthrough(rec.ID)
			}
			d := harness.DriverFor(rec)
			sessionEnv = append(sessionEnv, d.SessionEnv(rec, g)...)
			if extra := d.SessionArgs(rec, g); len(extra) > 0 {
				argv = slices.Concat(argv[:1], extra, argv[1:])
			}
		}
	}
	if s.Token == "" {
		s.Token = newSessionToken()
	}
	if s.Shielded {
		s.Argv, s.Env, err = t.shieldedCommand(rec, s, argv, caller, opts.EnvNames, sessionEnv, opts.ReadWrite, opts.Hide)
		if err != nil {
			t.endGate(s)
			return Session{}, err
		}
	} else {
		s.Argv = argv
		s.Env = openEnv(caller, sessionEnv, s.Token)
	}
	t.mu.Lock()
	t.byID[s.ID] = s
	t.byToken[s.Token] = s.ID
	t.mu.Unlock()
	return *s, nil
}

// Close ends a session and the state it was given. Closing one that is
// already gone reports not_found.
func (t *Sessions) Close(id string) error {
	t.mu.Lock()
	s, ok := t.byID[id]
	if ok {
		delete(t.byID, id)
		delete(t.byToken, s.Token)
	}
	t.mu.Unlock()
	if !ok {
		return wire.NewError(wire.CodeNotFound, "There is no running harness session with that name.")
	}
	t.end(s)
	return nil
}

// CloseAll ends every session, as onid does on its way out.
func (t *Sessions) CloseAll() {
	t.mu.Lock()
	all := make([]*Session, 0, len(t.byID))
	for _, s := range t.byID {
		all = append(all, s)
	}
	clear(t.byID)
	clear(t.byToken)
	t.mu.Unlock()
	for _, s := range all {
		t.end(s)
	}
}

// Lookup finds the session that carries token.
func (t *Sessions) Lookup(token string) (Session, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.byID[t.byToken[token]]
	if !ok || token == "" {
		return Session{}, false
	}
	return *s, true
}

// Len is how many sessions are running.
func (t *Sessions) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.byID)
}

func (t *Sessions) end(s *Session) {
	t.endGate(s)
	if t.deps.Ended != nil {
		t.deps.Ended(*s)
	}
}

func (t *Sessions) endGate(s *Session) {
	if s.gateToken && t.deps.EndGateSession != nil {
		t.deps.EndGateSession(s.Token)
	}
}

func (t *Sessions) gate() (harness.Endpoint, bool) {
	if t.deps.Gate == nil {
		return harness.Endpoint{}, false
	}
	return t.deps.Gate()
}

func (t *Sessions) self() (string, error) {
	if t.deps.Self != "" {
		return t.deps.Self, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", errors.New("Oni cannot find its own program to start the shield.")
	}
	return self, nil
}

// shielded is the record's own switch, else the desktop setting, which
// defaults to on. An unshielded request wins over both.
func shielded(rec harness.Record, unshielded bool) bool {
	if unshielded {
		return false
	}
	if rec.Shield != nil {
		return *rec.Shield
	}
	oni, _ := settings.Read()
	return oni.Shield
}

func newSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// newSessionToken has the shape of a Gate token, so a session that does
// not reach the Gate carries the same kind of value as one that does.
func newSessionToken() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return "oni-" + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}
