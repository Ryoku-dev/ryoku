package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// polkit.go is the PolicyKit1 authentication agent. It registers on the system
// bus, receives BeginAuthentication from polkitd, runs the PAM conversation
// through the setuid (or socket-activated) polkit-agent-helper-1, streams the
// prompt state to QML over the "polkit" state topic, and takes the typed secret
// and the cancel intent back over control calls. QML (RyokuPolkitDialog) only
// renders and forwards keystrokes; the D-Bus and PAM plumbing lives here, keeping
// the shell's state-in-daemon / render-in-QML split. Contract 13 sec 2b, 4, 6.
//
// The helper line protocol (verified against polkit src/polkitagent): the helper
// prints "PAM_PROMPT_ECHO_OFF <msg>" / "PAM_PROMPT_ECHO_ON <msg>" (each expects a
// response line on stdin), "PAM_TEXT_INFO <msg>", "PAM_ERROR_MSG <msg>", then a
// final "SUCCESS" or "FAILURE". Messages are g_strescape'd; we g_strcompress them
// back. On SUCCESS the helper itself (running privileged) has already told polkitd
// the authorization was gained, so the agent only reports the outcome.
//
// SAFETY: registration is gated behind RYOKU_POLKIT_AGENT=1. Only one agent may
// hold a session at a time, and the full PAM flow cannot be exercised without a
// live privileged action, so the daemon does not silently take the session's
// polkit slot. With the flag set it registers (and fails closed if another agent
// already holds the slot); without it, the topic and calls still exist but no
// agent is registered, so whatever handles polkit today keeps working.

const (
	polkitAuthorityName  = "org.freedesktop.PolicyKit1"
	polkitAuthorityPath  = "/org/freedesktop/PolicyKit1/Authority"
	polkitAuthorityIface = "org.freedesktop.PolicyKit1.Authority"
	polkitAgentIface     = "org.freedesktop.PolicyKit1.AuthenticationAgent"
	polkitAgentPath      = "/org/freedesktop/PolicyKit1/AuthenticationAgent"
	polkitErrorFailed    = "org.freedesktop.PolicyKit1.Error.Failed"
	// Cancelled is what polkitd expects back when the user dismissed the window;
	// it knows the name, so pkexec says "Request dismissed" and exits 126 instead
	// of reporting a failure.
	polkitErrorCancelled = "org.freedesktop.PolicyKit1.Error.Cancelled"

	polkitMaxAttempts = 3

	// literal strings preserved from the reference (contract 13 sec 6).
	polkitRetryError = "Authentication failed. Try again."
	polkitFailed     = "authentication failed"
	polkitCancelled  = "cancelled by user"
	polkitNoIdentity = "no unix-user identity found"
)

// Registration retry bounds: logind settles the display session within a
// second or two on a fast boot, so a few hundred-millisecond tries cover the
// race without stalling. Package vars so tests can bound the loop instantly.
var (
	polkitRegisterRetries = 40
	polkitRegisterBackoff = 250 * time.Millisecond
)

// polkitHelperGrace bounds how long a cancelled conversation may leave a helper
// connection open. 20-ryoku-timeout.conf ends the helper in five minutes; this is
// the backstop for a box that has no such drop-in. Package var so tests can
// shrink it.
var polkitHelperGrace = 6 * time.Minute

// A helper that went away without saying SUCCESS or FAILURE never let PAM check
// anything, so it must not be counted as a wrong password.
var errPolkitHelperGone = errors.New("polkit helper ended without an answer")

// polkitHelperPath is the setuid helper; a package var so tests can substitute a
// fake. The real path is fixed by the polkit install.
var polkitHelperPath = "/usr/lib/polkit-1/polkit-agent-helper-1"

// polkitHelperSocket is where systemd listens for polkit 126 and newer, which
// dropped setuid from the helper. Connecting spawns a privileged instance with
// that connection as its stdio (polkit-agent-helper.socket, Accept=yes). Running
// the binary ourselves with --socket-activated instead only produces an
// unprivileged helper that fails PAM before it can ask anything, so the socket
// has to be dialled when it is there. A package var so tests can point it away.
var polkitHelperSocket = "/run/polkit/agent-helper.socket"

// polkitHelperIO is one helper conversation, whichever way it was opened: the
// same line protocol either way, so converse does not care which it got.
type polkitHelperIO struct {
	w io.WriteCloser
	r io.Reader
	// stop closes the transport, and kills the helper first when it may be killed.
	stop func()
	// killable is true only for a helper we started ourselves: a systemd-spawned
	// socket instance cannot be signalled, so cancelling it is a different job.
	killable bool
}

// openPolkitHelper dials the socket when systemd is listening, else runs the
// setuid binary over pipes. Returns the transport and the first line to send.
func openPolkitHelper(username, cookie string) (*polkitHelperIO, string, error) {
	if _, err := os.Stat(polkitHelperSocket); err == nil {
		conn, err := net.Dial("unix", polkitHelperSocket)
		if err == nil {
			return &polkitHelperIO{w: conn, r: conn, stop: func() { _ = conn.Close() }},
				username + "\n" + cookie + "\n", nil
		}
		// Fall through: a listening socket we cannot reach is no better than none.
	}
	// No socket: run the binary. Setuid it can authenticate on its own; without
	// either it still gets the pre-126 argv, which is all an old install offers.
	argv, initial := polkitHelperCommand(username, cookie)
	cmd := exec.Command(argv[0], argv[1:]...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, "", err
	}
	return &polkitHelperIO{w: stdin, r: stdout, killable: true, stop: func() {
		// Kill before the close: an end of file read first fails the PAM
		// conversation, and pam_faillock counts that as a wrong password.
		_ = cmd.Process.Kill()
		_ = stdin.Close()
		_ = cmd.Wait()
	}}, initial, nil
}

// polkitIdentity is one entry of the a(sa{sv}) identities array polkitd sends.
type polkitIdentity struct {
	Kind    string
	Details map[string]dbus.Variant
}

// polkitSubject is the (sa{sv}) subject passed to RegisterAuthenticationAgent.
type polkitSubject struct {
	Kind    string
	Details map[string]dbus.Variant
}

// polkitFrame is the QML view of the current prompt.
type polkitFrame struct {
	Active  bool   `json:"active"`
	Message string `json:"message"`
	// Info holds every PAM_TEXT_INFO line of the running attempt, in the order
	// PAM sent them, one per line, in PAM's own words.
	Info   string `json:"info"`
	Error  string `json:"error"`
	Prompt string `json:"prompt"`
	Echo   bool   `json:"echo"`
	// Fingerprint narrates pam_fprintd's own PAM messages to the reader
	// animation: "" none, "scanning" a finger is being read, "fail" no match.
	Fingerprint string `json:"fingerprint"`
	// Asked counts every new prompt and carries across windows, so QML can
	// wake a field stuck on "Checking..." even when the retry's text repeats.
	Asked int `json:"asked"`
	// Refused marks the last frame of a run whose final attempt PAM said no to:
	// the system's own lines, no field, and a way out that is not a cancel.
	Refused bool `json:"refused"`
}

// polkitPrompt is one BeginAuthentication in flight. respCh carries the password
// from QML; cancelCh fires on QML cancel or a CancelAuthentication for the cookie.
type polkitPrompt struct {
	cookie   string
	respCh   chan string
	cancelCh chan struct{}
	once     sync.Once
}

func (p *polkitPrompt) cancel() { p.once.Do(func() { close(p.cancelCh) }) }

// withdrawn reports whether polkitd has taken this request back.
func (p *polkitPrompt) withdrawn() bool {
	select {
	case <-p.cancelCh:
		return true
	default:
		return false
	}
}

type polkitAgent struct {
	conn    *dbus.Conn
	topic   *stateTopic
	mu      sync.Mutex
	state   polkitFrame
	current *polkitPrompt
	// turn is the one window, passed as a token: it rests in the channel while no
	// window is on screen, and the request showing one holds it. A waiting request
	// wakes in the order it came, so windows come one after the other.
	turn chan struct{}
	// requests holds every request in flight, waiting ones included, so polkitd
	// can withdraw any of them by its cookie. Built with the first request,
	// because the agent is assembled plainly in tests too.
	requests map[string]*polkitPrompt
}

// startPolkit registers the polkit topic and control calls unconditionally, then
// registers the D-Bus agent only when RYOKU_POLKIT_AGENT=1 (see SAFETY above).
func (d *daemon) startPolkit() {
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	d.polkit = a
	a.publish()

	d.registerCall("polkit.submit", func(raw json.RawMessage) (any, error) {
		var p struct {
			Password string `json:"password"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		a.submit(p.Password)
		return map[string]any{"ok": true}, nil
	})
	d.registerCall("polkit.cancel", func(json.RawMessage) (any, error) {
		a.cancelCurrent()
		return map[string]any{"ok": true}, nil
	})

	if os.Getenv("RYOKU_POLKIT_AGENT") != "1" {
		log.Printf("ryoku-shell: polkit agent not registered (set RYOKU_POLKIT_AGENT=1 to enable)")
		return
	}
	if _, err := os.Stat(polkitHelperPath); err != nil {
		log.Printf("ryoku-shell: polkit agent disabled: helper %s missing: %v", polkitHelperPath, err)
		return
	}
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		log.Printf("ryoku-shell: polkit agent disabled: %v", err)
		return
	}
	a.conn = conn
	if err := conn.Export(a, dbus.ObjectPath(polkitAgentPath), polkitAgentIface); err != nil {
		log.Printf("ryoku-shell: polkit agent export failed: %v", err)
		return
	}
	subject, err := polkitSessionSubject(conn)
	if err != nil {
		log.Printf("ryoku-shell: polkit agent disabled: no session subject: %v", err)
		return
	}
	locale := polkitLocale()
	// The topic and both calls above already answer, so QML is wired either
	// way. A fast boot can reach polkitd before logind marks this session the
	// display one; polkitd then rejects with "the session ... differs", which
	// fixes itself in a moment. Retry only that, off the startup path, and
	// stop on the first hard failure so Ryoku never fights a real second agent.
	go d.keepPolkitAgent(conn, func() error {
		return conn.Object(polkitAuthorityName, dbus.ObjectPath(polkitAuthorityPath)).Call(
			polkitAuthorityIface+".RegisterAuthenticationAgent", 0, subject, locale, polkitAgentPath).Err
	})
}

// keepPolkitAgent registers now and again each time polkitd comes back. polkitd
// keeps its agents in memory only, so a restarted one knows none (#1247). A
// prompt left open, on screen or still waiting, belongs to the polkitd that went
// away and is closed.
func (d *daemon) keepPolkitAgent(conn *dbus.Conn, attempt func() error) {
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, polkitAuthorityName),
	); err != nil {
		log.Printf("ryoku-shell: polkit restarts not watched: %v", err)
	}
	d.registerPolkitAgent(attempt, transientPolkitRejection)
	for {
		select {
		case <-d.quit:
			return
		case sig, ok := <-signals:
			if !ok {
				return
			}
			if sig.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(sig.Body) != 3 ||
				sig.Body[0] != polkitAuthorityName {
				continue
			}
			if sig.Body[1] != "" {
				d.polkit.cancelAll()
			}
			if sig.Body[2] != "" {
				d.registerPolkitAgent(attempt, transientPolkitRejection)
			}
		}
	}
}

// registerPolkitAgent retries the D-Bus registration until it succeeds, the
// error stops being transient, or the daemon is shutting down. A fast boot can
// reach polkitd before logind has marked this session the display one, and
// polkitd rejects with "the session ... differs"; that resolves within a
// second or two on its own. A slot held by a real second agent is not transient
// and stays fatal, so Ryoku never fights it. A package var so tests can bound
// the loop without a live daemon.
func (d *daemon) registerPolkitAgent(attempt func() error, transient func(error) bool) {
	for range polkitRegisterRetries {
		err := attempt()
		if err == nil {
			log.Printf("ryoku-shell: polkit agent registered")
			return
		}
		if !transient(err) {
			log.Printf("ryoku-shell: polkit agent not registered (slot held?): %v", err)
			return
		}
		log.Printf("ryoku-shell: polkit agent not registered yet (%v), retrying", err)
		select {
		case <-d.quit:
			return
		case <-time.After(polkitRegisterBackoff):
		}
	}
	log.Printf("ryoku-shell: polkit agent not registered (session never became display)")
}

// transientPolkitRejection reports the error polkitd returns when it cannot
// yet match the caller to the session's display: the session and the caller
// differ, which a fast boot settles on its own. Any other rejection (a slot
// another agent holds) is not transient.
func transientPolkitRejection(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "differs") && strings.Contains(msg, "must be equal")
}

// BeginAuthentication is polkitd asking the user to authenticate. It blocks (in
// its own goroutine) for the whole PAM conversation, returns nil on success, a
// Cancelled error when the user dismissed the window and a Failed error on a
// wrong password or a broken conversation, matching the reference outcomes.
// Only one window shows at a time: a request that arrives while one is on screen
// waits for it to end, and answers Cancelled at once if polkitd withdraws it
// first, without ever starting a helper.
func (a *polkitAgent) BeginAuthentication(actionID, message, iconName string, details map[string]string, cookie string, identities []polkitIdentity) *dbus.Error {
	username, ok := polkitPickUser(identities)
	if !ok {
		return dbus.NewError(polkitErrorFailed, []interface{}{polkitNoIdentity})
	}

	p := &polkitPrompt{cookie: cookie, respCh: make(chan string, 1), cancelCh: make(chan struct{})}
	turn := a.admit(p)
	if !a.takeTurn(turn, p) {
		a.forget(p)
		return dbus.NewError(polkitErrorCancelled, []interface{}{polkitCancelled})
	}

	a.mu.Lock()
	a.current = p
	a.state = polkitFrame{Active: true, Message: message, Asked: a.state.Asked}
	secureSurface("polkit", true)
	a.mu.Unlock()
	a.publish()

	defer func() {
		a.mu.Lock()
		if a.current == p {
			a.current = nil
			a.state = polkitFrame{Asked: a.state.Asked}
			secureSurface("polkit", false)
		}
		a.mu.Unlock()
		a.forget(p)
		a.publish()
		// Handed back after the window is cleared, so whoever was waiting for the
		// turn publishes its prompt over an empty frame and not over ours.
		turn <- struct{}{}
	}()

	refused := false
	for attempt, vanished := 0, 0; attempt < polkitMaxAttempts; {
		ok, cancelled, err := a.converse(username, cookie, p)
		if cancelled {
			return dbus.NewError(polkitErrorCancelled, []interface{}{polkitCancelled})
		}
		if errors.Is(err, errPolkitHelperGone) && vanished < polkitMaxAttempts {
			// Nothing reached PAM, so the window just asks again: no failed attempt
			// spent and no error text. Bounded, because a helper that dies on sight
			// must not be started over for ever.
			vanished++
			continue
		}
		attempt++
		if err != nil {
			log.Printf("ryoku-shell: polkit conversation: %v", err)
		}
		if ok {
			return nil
		}
		// Only the helper's own FAILURE counts as a refusal: a conversation that
		// broke some other way never let PAM judge the password.
		refused = err == nil
		if attempt < polkitMaxAttempts {
			a.setError(polkitRetryError)
		}
	}
	if refused {
		// pam_faillock's words arrive at the start of the next conversation, so
		// hold the window on one more, unscored, and let the reader see why.
		// Not where a reader or a security key was asked first: it would only be
		// started again, before any word about a lock.
		var notices []string
		if !a.askedForTouch() {
			notices = polkitListenNotices(username, cookie, p)
		}
		if !p.withdrawn() {
			a.showRefused(message, p, notices)
		}
	}
	return dbus.NewError(polkitErrorFailed, []interface{}{polkitFailed})
}

// polkitListenWait bounds how long the listening conversation may hold the
// window shut before its frame shows without lines.
var polkitListenWait = 2 * time.Second

// polkitListenNotices opens one more conversation after the last attempt was
// refused, only to hear what PAM says before its first prompt. No answer is ever
// written and the helper is left the way a cancel leaves it, so nothing is
// counted. A helper that cannot be opened simply has no lines.
func polkitListenNotices(username, cookie string, p *polkitPrompt) []string {
	h, initial, err := openPolkitHelper(username, cookie)
	if err != nil {
		return nil
	}
	if _, err := io.WriteString(h.w, initial); err != nil {
		h.stop()
		return nil
	}
	lines := make(chan string)
	scanErr := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(h.r)
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-done:
				return
			}
		}
		scanErr <- sc.Err()
		close(lines)
	}()
	var notices []string
	timer := time.NewTimer(polkitListenWait)
	defer timer.Stop()
listen:
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				break listen
			}
			msg, said := strings.CutPrefix(line, "PAM_TEXT_INFO ")
			if !said {
				msg, said = strings.CutPrefix(line, "PAM_ERROR_MSG ")
			}
			if !said || mentionsTouch(msg) {
				// A prompt, a finger or key to touch or the verdict: PAM has nothing
				// more to tell, and nothing is answered here.
				break listen
			}
			notices = append(notices, unescapeGStr(msg))
		case <-p.cancelCh:
			break listen
		case <-timer.C:
			break listen
		}
	}
	if h.killable {
		close(done)
		h.stop()
	} else {
		retirePolkitHelper(h, lines, scanErr)
	}
	return notices
}

// showRefused holds the last frame of a refused request until the window is
// closed, so the next waiting request takes its turn only after the reader has
// seen what PAM said.
func (a *polkitAgent) showRefused(message string, p *polkitPrompt, notices []string) {
	a.mu.Lock()
	a.state = polkitFrame{
		Active:  true,
		Message: message,
		Info:    strings.Join(notices, "\n"),
		Refused: true,
		Asked:   a.state.Asked,
	}
	a.mu.Unlock()
	a.publish()
	<-p.cancelCh
}

// CancelAuthentication is polkitd withdrawing the request for a cookie, which may
// still be waiting for the window rather than showing it.
func (a *polkitAgent) CancelAuthentication(cookie string) *dbus.Error {
	a.mu.Lock()
	p := a.requests[cookie]
	a.mu.Unlock()
	if p != nil {
		p.cancel()
	}
	return nil
}

// admit notes a request so it can be withdrawn while it waits, and hands back the
// token that is the single window.
func (a *polkitAgent) admit(p *polkitPrompt) chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.requests == nil {
		a.requests = make(map[string]*polkitPrompt)
	}
	if a.turn == nil {
		a.turn = make(chan struct{}, 1)
		a.turn <- struct{}{}
	}
	a.requests[p.cookie] = p
	return a.turn
}

// forget drops a request that has answered.
func (a *polkitAgent) forget(p *polkitPrompt) {
	a.mu.Lock()
	if a.requests[p.cookie] == p {
		delete(a.requests, p.cookie)
	}
	a.mu.Unlock()
}

// takeTurn waits for the one window. It is false when the request was withdrawn
// before its window could show; a withdrawal landing exactly as the window comes
// free hands the turn back, so the request after it is never stuck.
func (a *polkitAgent) takeTurn(turn chan struct{}, p *polkitPrompt) bool {
	select {
	case <-turn:
		if p.withdrawn() {
			turn <- struct{}{}
			return false
		}
		return true
	case <-p.cancelCh:
		return false
	}
}

// cancelAll ends every request, on screen or waiting: they all belonged to the
// polkitd that went away.
func (a *polkitAgent) cancelAll() {
	a.mu.Lock()
	all := make([]*polkitPrompt, 0, len(a.requests)+1)
	if a.current != nil {
		all = append(all, a.current)
	}
	for _, p := range a.requests {
		all = append(all, p)
	}
	a.mu.Unlock()
	for _, p := range all {
		p.cancel()
	}
}

// converse runs one helper attempt. Returns (gained, cancelled, err).
func (a *polkitAgent) converse(username, cookie string, p *polkitPrompt) (bool, bool, error) {
	h, initial, err := openPolkitHelper(username, cookie)
	if err != nil {
		return false, false, err
	}
	stdin := h.w
	if _, err := io.WriteString(stdin, initial); err != nil {
		h.stop()
		return false, false, err
	}

	// Read the helper's stdout on its own goroutine so a prompt still on screen
	// never stops us from noticing the helper finishing. A prompt-racing PAM
	// module (pam-fprint-grosshack) leaves a password prompt pending while it
	// verifies a fingerprint from a second thread; on a touch PAM returns
	// PAM_SUCCESS and the helper exits 0 without ever reading that prompt. Reading
	// in the background lets the loop act on SUCCESS (or the helper closing) the
	// moment it arrives, instead of stalling until the user answers a prompt that
	// success has already made unnecessary (issue #237).
	lines := make(chan string)
	scanErr := make(chan error, 1)
	done := make(chan struct{})
	// handing is set on the one end that leaves the transport open, so the reader
	// below survives this return and still notices when the helper goes away.
	handing := false
	defer func() {
		if !handing {
			close(done)
		}
	}()
	go func() {
		sc := bufio.NewScanner(h.r)
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-done:
				return
			}
		}
		scanErr <- sc.Err()
		close(lines)
	}()

	gained := false
	awaiting := false // a prompt is on screen, waiting for the QML response
	answered := false // the helper said SUCCESS or FAILURE, so PAM saw the password
	a.setFingerprint("")
	a.clearInfo()
	for {
		// Only accept a QML response while a prompt is actually pending, so a
		// queued submit is never consumed before its prompt appears.
		var respCh chan string
		if awaiting {
			respCh = p.respCh
		}
		select {
		case line, ok := <-lines:
			if !ok {
				// The helper closed its stdout: exiting 0 after a SUCCESS is a
				// fingerprint (or password) win even with a prompt left pending.
				h.stop()
				if answered {
					return gained, false, <-scanErr
				}
				<-scanErr
				return gained, false, errPolkitHelperGone
			}
			switch {
			case strings.HasPrefix(line, "PAM_PROMPT_ECHO_OFF "):
				a.setPrompt(unescapeGStr(strings.TrimPrefix(line, "PAM_PROMPT_ECHO_OFF ")), false)
				awaiting = true
			case strings.HasPrefix(line, "PAM_PROMPT_ECHO_ON "):
				a.setPrompt(unescapeGStr(strings.TrimPrefix(line, "PAM_PROMPT_ECHO_ON ")), true)
				awaiting = true
			case strings.HasPrefix(line, "PAM_TEXT_INFO "):
				msg := unescapeGStr(strings.TrimPrefix(line, "PAM_TEXT_INFO "))
				if mentionsFinger(msg) {
					a.setFingerprint("scanning")
				}
				a.setInfo(msg)
			case strings.HasPrefix(line, "PAM_ERROR_MSG "):
				msg := unescapeGStr(strings.TrimPrefix(line, "PAM_ERROR_MSG "))
				if mentionsFinger(msg) {
					a.setFingerprint("fail")
				}
				a.setError(msg)
			case line == "SUCCESS":
				gained, answered = true, true
			case line == "FAILURE":
				gained, answered = false, true
			default:
				// Unrecognized lines are surfaced as info, matching the
				// reference's tolerance, and logged for diagnosis.
				log.Printf("ryoku-shell: polkit helper said %q", line)
				a.setInfo(unescapeGStr(line))
			}
		case pw := <-respCh:
			awaiting = false
			// The helper may have already exited on a racing fingerprint win; a
			// broken pipe here is harmless, the closed stdout ends the loop.
			_, _ = io.WriteString(stdin, pw+"\n")
		case <-p.cancelCh:
			a.mu.Lock()
			scanning := a.state.Fingerprint == "scanning"
			a.mu.Unlock()
			if h.killable || scanning {
				// A helper we started can be taken away before it reads the end of
				// file, and a scan must give up the fingerprint reader now, so both
				// close here as they always did.
				h.stop()
				return false, true, nil
			}
			// We cannot signal a socket-spawned helper, and closing hands it an end
			// of file: pam_faillock counts that as a wrong password. Leave it open
			// until the helper has gone, which 20-ryoku-timeout.conf arranges in
			// five minutes, and answer polkitd at once.
			handing = true
			retirePolkitHelper(h, lines, scanErr)
			return false, true, nil
		}
	}
}

// retirePolkitHelper keeps a cancelled helper connection open until the helper
// has gone, then closes it, or until polkitHelperGrace and closes it then. It
// never blocks the caller, because the cancel must answer polkitd at once.
func retirePolkitHelper(h *polkitHelperIO, lines <-chan string, scanErr <-chan error) {
	gone := make(chan struct{})
	go func() {
		for range lines {
		}
		<-scanErr
		close(gone)
		h.stop()
	}()
	time.AfterFunc(polkitHelperGrace, func() {
		select {
		case <-gone:
		default:
			log.Printf("ryoku-shell: polkit helper outlived its limit; is 20-ryoku-timeout.conf in place?")
			h.stop()
		}
	})
}

// setPrompt publishes the prompt QML must render and answer over polkit.submit.
func (a *polkitAgent) setPrompt(prompt string, echo bool) {
	a.mu.Lock()
	a.state.Prompt = prompt
	a.state.Echo = echo
	a.state.Asked++
	a.mu.Unlock()
	a.publish()
}

func (a *polkitAgent) submit(pw string) {
	a.mu.Lock()
	p := a.current
	a.mu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.respCh <- pw:
	default:
	}
}

func (a *polkitAgent) cancelCurrent() {
	a.mu.Lock()
	p := a.current
	a.mu.Unlock()
	if p != nil {
		p.cancel()
	}
}

func (a *polkitAgent) setError(msg string) {
	a.mu.Lock()
	a.state.Error = msg
	a.state.Prompt = ""
	a.mu.Unlock()
	a.publish()
}

// setInfo adds a line to those of this attempt. pam_fprintd repeats itself, so a
// finger line takes the place of the finger line before it.
func (a *polkitAgent) setInfo(msg string) {
	a.mu.Lock()
	lines := strings.Split(a.state.Info, "\n")
	last := len(lines) - 1
	if lines[last] == "" || mentionsFinger(msg) && mentionsFinger(lines[last]) {
		lines[last] = msg
	} else {
		lines = append(lines, msg)
	}
	a.state.Info = strings.Join(lines, "\n")
	a.mu.Unlock()
	a.publish()
}

// clearInfo starts an attempt without the lines of the one before. The next
// frame carries it; one of its own would only make the window jump.
func (a *polkitAgent) clearInfo() {
	a.mu.Lock()
	a.state.Info = ""
	a.mu.Unlock()
}

func (a *polkitAgent) setFingerprint(state string) {
	a.mu.Lock()
	a.state.Fingerprint = state
	a.mu.Unlock()
	a.publish()
}

// mentionsFinger spots pam_fprintd's narration ("place your finger", "swipe
// your finger", "failed to match fingerprint") so the reader animation keys off
// the live PAM stream rather than guessing whether fprintd is in the stack.
func mentionsFinger(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "finger") || strings.Contains(m, "swipe")
}

// mentionsTouch also spots pam_u2f's cue ("Please touch the device.").
func mentionsTouch(msg string) bool {
	return mentionsFinger(msg) || strings.Contains(strings.ToLower(msg), "touch")
}

// askedForTouch reports whether the last attempt called on a fingerprint reader
// or a security key.
func (a *polkitAgent) askedForTouch() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state.Fingerprint != "" || mentionsTouch(a.state.Info)
}

func (a *polkitAgent) publish() {
	a.mu.Lock()
	frame, err := json.Marshal(a.state)
	a.mu.Unlock()
	if err != nil || a.topic == nil {
		return
	}
	a.topic.publish(frame)
}

// polkitHelperCommand returns the helper argv and the bytes to write to its stdin
// first. A setuid helper takes the username as argv[1] and the cookie on stdin; a
// non-setuid (socket-activated) helper takes --socket-activated and reads the
// username then the cookie from stdin (contract 13 sec 9; polkit read_cookie).
func polkitHelperCommand(username, cookie string) ([]string, string) {
	if polkitHelperIsSetuid(polkitHelperPath) {
		return []string{polkitHelperPath, username}, cookie + "\n"
	}
	return []string{polkitHelperPath, "--socket-activated"}, username + "\n" + cookie + "\n"
}

func polkitHelperIsSetuid(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeSetuid != 0
}

// polkitPickUser returns the login name of the first unix-user identity, matching
// the reference's uid -> getpwuid resolution.
func polkitPickUser(identities []polkitIdentity) (string, bool) {
	for _, id := range identities {
		if id.Kind != "unix-user" {
			continue
		}
		v, ok := id.Details["uid"]
		if !ok {
			continue
		}
		uid, ok := v.Value().(uint32)
		if !ok {
			continue
		}
		u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
		if err != nil {
			continue
		}
		return u.Username, true
	}
	return "", false
}

// polkitSessionSubject builds the unix-session subject for this process, taking
// the session id from XDG_SESSION_ID, falling back to logind GetSessionByPID.
func polkitSessionSubject(conn *dbus.Conn) (polkitSubject, error) {
	id := os.Getenv("XDG_SESSION_ID")
	if id == "" {
		id = seatSessionForUser(conn)
	}
	if id == "" {
		var path dbus.ObjectPath
		err := conn.Object("org.freedesktop.login1", "/org/freedesktop/login1").Call(
			"org.freedesktop.login1.Manager.GetSessionByPID", 0, uint32(os.Getpid())).Store(&path)
		if err != nil {
			return polkitSubject{}, err
		}
		v, err := conn.Object("org.freedesktop.login1", path).GetProperty("org.freedesktop.login1.Session.Id")
		if err != nil {
			return polkitSubject{}, err
		}
		if s, ok := v.Value().(string); ok {
			id = s
		}
	}
	if id == "" {
		return polkitSubject{}, fmt.Errorf("no session id")
	}
	return polkitSubject{
		Kind:    "unix-session",
		Details: map[string]dbus.Variant{"session-id": dbus.MakeVariant(id)},
	}, nil
}

func polkitLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return "en_US.UTF-8"
}

// unescapeGStr reverses g_strescape: the helper escapes its PAM messages before
// writing them, so \n \t \r \b \f \v \\ \" and octal \NNN come back to bytes.
func unescapeGStr(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteByte(c)
			continue
		}
		i++
		switch n := s[i]; n {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'v':
			b.WriteByte('\v')
		case '\\':
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
		case '0', '1', '2', '3', '4', '5', '6', '7':
			// up to three octal digits
			oct := string(n)
			for len(oct) < 3 && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '7' {
				i++
				oct += string(s[i])
			}
			if v, err := strconv.ParseUint(oct, 8, 8); err == nil {
				b.WriteByte(byte(v))
			}
		default:
			b.WriteByte(n)
		}
	}
	return b.String()
}

// seatSessionForUser finds this user's seated session. Under the systemd user
// manager the daemon sits outside the login session, so GetSessionByPID finds
// nothing and the agent would register for no one; logind still knows which
// session has the seat.
func seatSessionForUser(conn *dbus.Conn) string {
	var sessions []struct {
		ID   string
		UID  uint32
		User string
		Seat string
		Path dbus.ObjectPath
	}
	err := conn.Object("org.freedesktop.login1", "/org/freedesktop/login1").Call(
		"org.freedesktop.login1.Manager.ListSessions", 0).Store(&sessions)
	if err != nil {
		return ""
	}
	uid := uint32(os.Getuid())
	for _, s := range sessions {
		if s.UID == uid && s.Seat != "" {
			return s.ID
		}
	}
	return ""
}
