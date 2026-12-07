package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/bot"
	"ryoku/oni/internal/system/tools"
	"ryoku/oni/wire"
)

// linkLineMax is the longest line either side of the supervisor link may
// write, newline excluded; the shell closes the link on a longer one.
const linkLineMax = 64 << 10

// Bounds that keep an approval line well inside linkLineMax whatever a
// tool asked about.
const (
	approvalSubjectMax = 8 << 10
	approvalDetailMax  = 1 << 10
	approvalDetails    = 16
	// a plan lists every step, up to the most a plan may hold, and a line
	// the shell reads as the note under them
	approvalPlanDetails = 40
)

// The kinds of approval the shell draws. Tool and use are the kinds onid
// holds; the others tell the shell what shape the question has.
const (
	linkKindPlan     = "plan"
	linkKindExplicit = "explicit"
	linkKindSite     = "site"
)

// linkKind is the kind the shell draws an approval as: a harness's own
// permission request as agent, a plan of steps, a browser site and a
// question only the person may answer (it offers once and deny alone) each
// in their own shape, every other approval as the kind onid holds.
func linkKind(a wire.Approval) string {
	switch {
	case a.Kind == approve.KindAgent:
		return approve.KindAgent
	case a.Kind != approve.KindTool:
		return a.Kind
	case a.Class == wire.ClassBrowser && strings.HasPrefix(a.Title, tools.SiteTitlePrefix):
		return linkKindSite
	case (a.Class == wire.ClassInput || a.Class == wire.ClassScreenshot) && strings.HasPrefix(a.Subject, tools.PlanSubjectPrefix):
		return linkKindPlan
	case len(a.Options) == 2 && slices.Contains(a.Options, wire.VerdictOnce) && slices.Contains(a.Options, wire.VerdictDeny):
		return linkKindExplicit
	}
	return a.Kind
}

// link is onid's end of the supervisor link to the shell. It shows
// approvals on the desktop and takes the person's answers and the screen's
// state. Without a link the daemon still serves; approvals then wait for
// the app or ryoni to answer them.
type link struct {
	d    *daemon
	conn net.Conn

	writeMu sync.Mutex
	done    chan struct{}
	once    sync.Once

	statusMu sync.Mutex
	last     *linkStatus
	// wakeAt is the last wake the bots asked for; started says hello went.
	wakeAt  time.Time
	wakeSet bool
	started bool
	// trig is what the shell watches for the bots' event schedules.
	trig    bot.Triggers
	trigSet bool
}

type linkStatus struct {
	T       string `json:"t"`
	Gate    string `json:"gate"`
	Kura    string `json:"kura"`
	Pending int    `json:"pending"`
	Harness string `json:"harness"`
	Wired   int    `json:"wired"`
}

type linkApproval struct {
	T         string   `json:"t"`
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Subject   string   `json:"subject"`
	Detail    []string `json:"detail"`
	Risk      string   `json:"risk"`
	Requester string   `json:"requester"`
	Options   []string `json:"options"`
	Expires   int64    `json:"expires"`
}

func newLink(d *daemon, conn net.Conn) *link {
	return &link{d: d, conn: conn, done: make(chan struct{})}
}

// start greets the shell and reads its lines until the link closes.
func (l *link) start() {
	if l.conn == nil {
		return
	}
	go l.read()
	_ = l.send(struct {
		T   string `json:"t"`
		V   int    `json:"v"`
		Pid int    `json:"pid"`
	}{"hello", 1, os.Getpid()})
	l.statusMu.Lock()
	l.started = true
	at, set := l.wakeAt, l.wakeSet
	trig, trigSet := l.trig, l.trigSet
	l.statusMu.Unlock()
	if set {
		l.sendWake(at)
	}
	if trigSet {
		l.sendTriggers(trig)
	}
}

func (l *link) close() {
	if l.conn == nil {
		return
	}
	l.once.Do(func() {
		close(l.done)
		_ = l.conn.Close()
	})
}

func (l *link) send(message any) error {
	if l.conn == nil {
		return net.ErrClosed
	}
	line, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(line) > linkLineMax {
		return errors.New("the line is longer than the supervisor link allows")
	}
	select {
	case <-l.done:
		return net.ErrClosed
	default:
	}
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	_ = l.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := l.conn.Write(append(line, '\n')); err != nil {
		l.close()
		return err
	}
	return nil
}

// maxLinkFDs is the most descriptors one read of the link may carry; a
// gate line brings at most two.
const maxLinkFDs = 4

// read takes the shell's lines. The link may carry the Gate's listeners
// as SCM_RIGHTS, so every read is a recvmsg: a plain read would make the
// kernel drop and close them. Linux ends a unix stream recvmsg at a
// message that carries descriptors, so they arrive with the read whose
// last bytes are the gate line the shell sent them with.
func (l *link) read() {
	defer l.close()
	uc, ok := l.conn.(*net.UnixConn)
	if !ok {
		return
	}
	var (
		buf     []byte
		offset  int64 // stream position of buf[0]
		fds     []int
		fdsEnd  int64 // stream position just after the read the fds came with
		chunk   = make([]byte, linkLineMax+1)
		oob     = make([]byte, unix.CmsgSpace(4*maxLinkFDs))
		dropFDs = func() {
			for _, fd := range fds {
				unix.Close(fd)
			}
			fds = nil
		}
	)
	defer func() { dropFDs() }()
	for {
		n, oobn, flags, _, err := uc.ReadMsgUnix(chunk, oob)
		n, oobn = max(n, 0), max(oobn, 0)
		if oobn > 0 {
			got, perr := rightsOf(oob[:oobn])
			dropFDs()
			fds, fdsEnd = got, offset+int64(len(buf)+n)
			if perr != nil || flags&unix.MSG_CTRUNC != 0 {
				return
			}
		}
		buf = append(buf, chunk[:n]...)
		for {
			i := bytes.IndexByte(buf, '\n')
			if i < 0 {
				break
			}
			end := offset + int64(i+1)
			var mine []int
			if fds != nil && fdsEnd > offset && fdsEnd <= end {
				mine, fds = fds, nil
			}
			ok := l.handle(bytes.TrimSpace(buf[:i]), mine)
			buf, offset = buf[i+1:], end
			if !ok {
				return
			}
		}
		if len(buf) > linkLineMax || err != nil {
			return
		}
	}
}

// rightsOf takes the descriptors out of one read's control messages and
// keeps them from any child onid starts.
func rightsOf(oob []byte) ([]int, error) {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, err
	}
	var fds []int
	for _, m := range msgs {
		got, err := unix.ParseUnixRights(&m)
		if err != nil {
			continue
		}
		for _, fd := range got {
			unix.CloseOnExec(fd)
		}
		fds = append(fds, got...)
	}
	return fds, nil
}

// handle reports false for a line that breaks the protocol, which ends the
// link the way the shell ends it. fds are the descriptors that came with
// the line; it owns them.
func (l *link) handle(line []byte, fds []int) bool {
	closeAll := func() {
		for _, fd := range fds {
			unix.Close(fd)
		}
	}
	if len(line) == 0 {
		closeAll()
		return true
	}
	var msg struct {
		T         string `json:"t"`
		V         int    `json:"v"`
		ID        string `json:"id"`
		Verdict   string `json:"verdict"`
		State     string `json:"state"`
		On        bool   `json:"on"`
		Port      int    `json:"port"`
		Listeners int    `json:"listeners"`
		// an event or a webhook call for the bots
		Source string `json:"source"`
		Change string `json:"change"`
		Below  int    `json:"below"`
		Data   string `json:"data"`
		File   string `json:"file"`
	}
	if line[0] != '{' || json.Unmarshal(line, &msg) != nil {
		closeAll()
		return false
	}
	if msg.T == "gate" {
		return l.gate(msg.On, msg.Port, msg.Listeners, fds)
	}
	closeAll()
	switch msg.T {
	case "hello":
		return msg.V == 1
	case "answer":
		if msg.ID == "" {
			return false
		}
		// an approval that expired or was answered elsewhere is not an error
		_ = l.d.broker.Answer(msg.ID, msg.Verdict)
	case "session":
		switch msg.State {
		case wire.SessionLocked, wire.SessionUnlocked, wire.SessionSuspending:
		default:
			return false
		}
		l.d.desktopSession(msg.State)
	case "fire":
		// the shell's timer for the bots came due
		if l.d.bots != nil {
			go l.d.bots.Fire()
		}
	case "event":
		// a change the shell watches for the bots' event schedules
		if msg.Source == "" || msg.Change == "" || len(msg.Data) > wire.BotHookBytes {
			return false
		}
		if l.d.bots != nil {
			go l.d.bots.Event(msg.Source, msg.Change, msg.Below, msg.Data)
		}
	case "hook":
		// a webhook call the shell took; its payload waits in a file
		if msg.ID == "" || msg.File == "" {
			return false
		}
		go func() {
			payload, err := hookPayload(msg.File)
			if err != nil {
				fmt.Fprintf(l.d.opts.Log, "onid: bots: could not read a webhook payload: %v\n", err)
				return
			}
			if l.d.bots != nil {
				l.d.bots.Hook(msg.ID, payload)
			}
		}()
	}
	return true
}

// gate takes the Gate's listeners the shell bound while onid runs, or
// stops the Gate. A line whose count differs from what came with it
// breaks the protocol.
func (l *link) gate(on bool, port, count int, fds []int) bool {
	if !on {
		for _, fd := range fds {
			unix.Close(fd)
		}
		if len(fds) != 0 || count != 0 {
			return false
		}
		l.d.stopGate()
		return true
	}
	if count < 1 || count > 2 || len(fds) != count || port < 1 || port > 65535 {
		for _, fd := range fds {
			unix.Close(fd)
		}
		return false
	}
	var lns []net.Listener
	for _, fd := range fds {
		f := os.NewFile(uintptr(fd), "Oni Gate socket")
		ln, err := net.FileListener(f)
		f.Close()
		if err != nil {
			for _, l := range lns {
				l.Close()
			}
			return false
		}
		lns = append(lns, ln)
	}
	l.d.gate.SetBindError("")
	l.d.serveGate(lns)
	return true
}

// Show puts an approval on the desktop. A bot's parked approval is never
// shown there: it waits in the Inbox.
func (l *link) Show(a wire.Approval) error {
	if a.Kind == approve.KindBot {
		return nil
	}
	kind := linkKind(a)
	detail := a.Detail
	keep := approvalDetails
	if kind == linkKindPlan {
		keep = approvalPlanDetails
	}
	if len(detail) > keep {
		detail = detail[:keep]
	}
	cut := make([]string, len(detail))
	for i, line := range detail {
		cut[i] = shorten(line, approvalDetailMax)
	}
	return l.send(linkApproval{
		T: "approval", ID: a.ID, Kind: kind,
		Title:     shorten(a.Title, approvalDetailMax),
		Subject:   shorten(a.Subject, approvalSubjectMax),
		Detail:    cut,
		Risk:      a.Risk,
		Requester: requesterLabel(a.Requester),
		Options:   a.Options,
		Expires:   (a.Expires + 999) / 1000,
	})
}

// End takes an approval off the desktop.
func (l *link) End(id string) {
	_ = l.send(struct {
		T  string `json:"t"`
		ID string `json:"id"`
	}{"approval.end", id})
}

// notice shows the person something they must know.
func (l *link) notice(level, title, body string) {
	_ = l.send(struct {
		T     string `json:"t"`
		Level string `json:"level"`
		Title string `json:"title"`
		Body  string `json:"body"`
	}{"notice", level, shorten(title, 256), shorten(body, 4096)})
}

// status sends the status line when it differs from the last one sent.
func (l *link) status(s linkStatus) {
	s.T = "status"
	l.statusMu.Lock()
	defer l.statusMu.Unlock()
	if l.last != nil && *l.last == s {
		return
	}
	if l.send(s) == nil {
		l.last = &s
	}
}

// requesterLabel names the caller as the person knows it: the harness of
// its session, else the harness it runs under, or the program, with its
// pid.
func requesterLabel(who wire.Requester) string {
	label := who.Exe
	switch {
	case who.Harness != "":
		label = harnessName(who.Harness)
	case who.Via != "":
		label = harnessName(who.Via)
	}
	if who.Pid > 0 {
		label = strings.TrimSpace(label + " (" + strconv.Itoa(who.Pid) + ")")
	}
	if who.Shielded {
		label += ", shielded"
	}
	return label
}

// shorten cuts s to at most n bytes of valid UTF-8, marking the cut.
func shorten(s string, n int) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if len(s) <= n {
		return s
	}
	n -= len("…")
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
