package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ryoku/oni/internal/acp"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// maxMemoryEvents is how many events a chat keeps in memory; older ones
// are read back from its transcript when a window asks for them.
const maxMemoryEvents = 20000

// chat is one conversation. mu guards everything but start, which orders
// harness starts.
type chat struct {
	h *Host

	start sync.Mutex

	mu         sync.Mutex
	info       wire.ChatInfo
	published  wire.ChatInfo
	acpSession string
	workspace  string
	ownedWork  bool
	seq        int64
	turn       int
	events     []wire.ChatEvent
	loaded     bool
	store      *store
	tr         acp.Translator

	client *acp.Client
	sess   *assist.Session
	// running is set while a turn runs; cancelling while its cancel is
	// being honoured, stopping while Stop ends the harness.
	running    bool
	cancelling bool
	// fresh is set when the harness lost its own session: the next prompt
	// carries a recap of the transcript.
	fresh bool
	// wantModel and wantOptions are choices made while no harness ran,
	// applied when one starts.
	wantModel   string
	wantOptions map[string]string
	perms       map[string]*perm
	// calls are the tool calls of the running turn, to count its steps;
	// previewMsg is the message the preview shows.
	calls       map[string]bool
	previewMsg  string
	previewRaw  string
	idle        *time.Timer
	idleSince   time.Time
	cancelTimer *time.Timer
	// forkFrom is the harness session an exact fork copies when its own
	// harness first starts; forkTitle names the chat it was forked from.
	forkFrom  string
	forkTitle string
	// links are the chats the person linked into this one, which its
	// harness may read.
	links []string
	// watchers are told when the summary next changes.
	watchers []chan struct{}
	// turnText is what a bot chat's running turn wrote, for its report.
	turnText strings.Builder
}

// newChatID is <kind>-<yyyymmdd>-<hhmmss>-<4 hex>, Ryoni's session id form.
func newChatID(kind string, now time.Time) string {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return kind + "-" + now.Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

// New starts a chat and returns it in the starting state; the harness
// starts in the background.
func (h *Host) New(args wire.ChatNewArgs) (wire.ChatInfo, error) {
	c, err := h.create(args, nil)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	info := c.snapshot()
	h.start(c)
	return info, nil
}

// start opens the chat's harness in the background.
func (h *Host) start(c *chat) {
	h.spawn(func(ctx context.Context) {
		if err := c.ensure(ctx); err != nil {
			c.mu.Lock()
			c.failLocked(err)
			c.mu.Unlock()
		}
	})
}

// create makes a chat in the starting state and lists it; setup, when
// given, shapes it before anyone else can see it. No harness runs yet.
func (h *Host) create(args wire.ChatNewArgs, setup func(*chat)) (*chat, error) {
	kind := cmpOr(args.Kind, wire.ChatKindAsk)
	if kind != wire.ChatKindAsk && kind != wire.ChatKindAgent {
		return nil, wire.NewError(wire.CodeInvalid, "A chat is an ask or an agent chat.")
	}
	mode := cmpOr(args.Mode, wire.ChatModeAsk)
	if !validMode(mode) {
		return nil, wire.NewError(wire.CodeInvalid, "A chat's mode is read-only, ask or auto.")
	}
	var rec harness.Record
	var err error
	if strings.TrimSpace(args.Harness) == "" {
		rec, err = harness.Selected()
	} else {
		rec, err = harness.Lookup(strings.TrimSpace(args.Harness))
	}
	if err != nil {
		return nil, harness.AsWire(err)
	}
	if _, err := harness.ACPCommand(rec); err != nil {
		return nil, harness.AsWire(err)
	}
	now := h.o.Now().UTC()
	id := newChatID(kind, now)
	workspace, owned := "", false
	switch kind {
	case wire.ChatKindAgent:
		cwd := filepath.Clean(args.Cwd)
		if !filepath.IsAbs(args.Cwd) {
			return nil, wire.NewError(wire.CodeInvalid, "An agent chat needs the full path of the folder it works in.")
		}
		if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
			return nil, wire.NewError(wire.CodeInvalid, cwd+" is not a folder.")
		}
		workspace = cwd
	default:
		workspace, owned = h.o.WorkDir(id), true
		if err := os.MkdirAll(workspace, 0o700); err != nil {
			return nil, wire.NewError(wire.CodeUnavailable, "Oni could not make a folder for this chat.")
		}
	}
	title := strings.TrimSpace(args.Title)
	if title == "" {
		title = "New chat"
	}
	c := &chat{
		h: h,
		info: wire.ChatInfo{
			ID: id, Kind: kind, Title: oneLine(title, 200), Harness: rec.ID, Mode: mode, Cwd: workspace,
			Origin: cmpOr(args.Origin, "app"), State: wire.ChatStarting, Created: now, Updated: now,
			Temporary: args.Temporary || !h.o.Settings().Chat.History,
		},
		workspace: workspace, ownedWork: owned, loaded: true,
		wantModel: strings.TrimSpace(args.Model),
		perms:     map[string]*perm{},
	}
	if !c.info.Temporary {
		c.store = h.openStore(id)
	}
	c.mu.Lock()
	if setup != nil {
		setup(c)
	}
	c.mu.Unlock()
	// a bot's chat is kept whatever the history setting says
	if !c.info.Temporary && c.store == nil {
		c.store = h.openStore(id)
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		if c.store != nil {
			c.store.remove()
		}
		if owned {
			_ = os.RemoveAll(filepath.Dir(workspace))
		}
		return nil, wire.NewError(wire.CodeUnavailable, "Oni is stopping.")
	}
	h.chats[id] = c
	h.mu.Unlock()
	c.mu.Lock()
	c.emitLocked(wire.ChatEvMode, modeData(mode))
	c.saveMetaLocked()
	c.mu.Unlock()
	return c, nil
}

func cmpOr(s, fallback string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return fallback
}

func validMode(m string) bool {
	return m == wire.ChatModeReadOnly || m == wire.ChatModeAsk || m == wire.ChatModeAuto
}

// modeData lists the chat modes with mode current.
func modeData(mode string) wire.ChatChoiceData {
	return wire.ChatChoiceData{Current: mode, Options: []wire.ChatChoice{
		{ID: wire.ChatModeReadOnly, Name: "Read only", Description: "Reads and searches in the chat's folder; refuses everything else."},
		{ID: wire.ChatModeAsk, Name: "Ask", Description: "Asks before anything but reading in the chat's folder."},
		{ID: wire.ChatModeAuto, Name: "Auto", Description: "Allows what the harness asks for; Oni's own approvals still apply."},
	}}
}

// snapshot is the chat's summary now.
func (c *chat) snapshot() wire.ChatInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info
}

func (c *chat) alive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.client != nil
}

// emitLocked appends one event, keeps it, sends it to the feeds and folds
// it into the summary.
func (c *chat) emitLocked(kind string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		c.h.logf("could not encode a %s event: %v", kind, err)
		return
	}
	now := c.h.o.Now().UTC()
	c.seq++
	ev := wire.ChatEvent{Session: c.info.ID, Seq: c.seq, TS: now, Kind: kind, Data: raw}
	if c.loaded {
		c.events = append(c.events, ev)
		if len(c.events) > maxMemoryEvents {
			c.events = append([]wire.ChatEvent(nil), c.events[len(c.events)-maxMemoryEvents/2:]...)
		}
	}
	if c.store != nil {
		c.store.event(ev)
	}
	c.info.LastSeq = c.seq
	c.info.Updated = now
	c.fold(kind, data, now)
	c.h.publish(c.info.ID, wire.EventChatEvent, ev)
	c.publishInfoLocked()
}

// fold keeps the summary in step with an event.
func (c *chat) fold(kind string, data any, now time.Time) {
	switch d := data.(type) {
	case wire.ChatTextData:
		if kind == wire.ChatEvText {
			c.info.LastMessageAt = now
			if d.Message != c.previewMsg {
				c.previewRaw, c.previewMsg = "", d.Message
			}
			c.previewRaw, c.info.Preview = preview(c.previewRaw, d.Delta)
			if c.info.Bot != "" && c.turnText.Len() < turnTextMax {
				c.turnText.WriteString(d.Delta)
			}
		}
	case wire.ChatToolData:
		if d.Title != "" {
			c.info.Activity = oneLine(d.Title, 120)
		}
		if c.calls == nil {
			c.calls = map[string]bool{}
		}
		if !c.calls[d.Call] {
			c.calls[d.Call] = true
			c.info.Steps++
		}
	case wire.ChatTitleData:
		c.info.Title = oneLine(d.Title, 200)
	case wire.ChatChoiceData:
		if kind == wire.ChatEvModel {
			c.info.Model = d.Current
		}
	case wire.ChatUserData:
		c.info.LastMessageAt = now
		c.info.Preview = oneLine(d.Text, 140)
	}
}

// preview adds delta to the message's raw text, keeping its tail, and
// returns that and the last 140 runes of it on one line.
func preview(raw, delta string) (string, string) {
	raw += delta
	if len(raw) > 2048 {
		raw = strings.ToValidUTF8(raw[len(raw)-2048:], "")
	}
	text := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(text) > 140 {
		r := []rune(text)
		text = string(r[len(r)-140:])
	}
	return raw, text
}

// oneLine folds s to one line of at most n runes.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n-1]) + "…"
	}
	return s
}

// summary is the part of the summary a feed hears about: everything but
// what each event moves.
func summary(i wire.ChatInfo) wire.ChatInfo {
	i.LastSeq, i.Updated, i.LastMessageAt, i.Preview = 0, time.Time{}, time.Time{}, ""
	return i
}

// publishInfoLocked sends the summary when it changed beyond what every
// event moves, and keeps it on disk.
func (c *chat) publishInfoLocked() {
	if equalInfo(summary(c.info), summary(c.published)) {
		return
	}
	c.published = c.info
	c.h.publish(c.info.ID, wire.EventChatInfo, c.info)
	c.saveMetaLocked()
	for _, w := range c.watchers {
		close(w)
	}
	c.watchers = nil
}

// watchLocked returns a channel closed when the summary next changes.
func (c *chat) watchLocked() <-chan struct{} {
	w := make(chan struct{})
	c.watchers = append(c.watchers, w)
	return w
}

func equalInfo(a, b wire.ChatInfo) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// setStateLocked moves the chat to state.
func (c *chat) setStateLocked(state string) {
	c.info.State = state
	c.info.Alive = c.client != nil
	c.info.Pending = len(c.perms)
	if state != wire.ChatFailed {
		c.info.Error = ""
	}
	c.armIdleLocked()
	c.publishInfoLocked()
}

// failLocked records an error the chat cannot go on from.
func (c *chat) failLocked(err error) {
	msg := sentence(err)
	c.emitLocked(wire.ChatEvError, wire.ChatErrorData{Message: msg, Code: wire.CodeOf(err)})
	c.info.Error = msg
	c.setStateLocked(wire.ChatFailed)
}

// sentence is an error as the person reads it.
func sentence(err error) string {
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return "The harness stopped."
	}
	return msg
}

// restingStateLocked is where a chat stands from what it holds: no
// harness, an open permission, a running turn or nothing to do.
func (c *chat) restingStateLocked() string {
	switch {
	case c.client == nil:
		return wire.ChatStopped
	case len(c.perms) > 0:
		return wire.ChatWaiting
	case c.running:
		return wire.ChatWorking
	}
	return wire.ChatIdle
}

// armIdleLocked starts the idle stop timer of a chat whose harness runs
// with nothing to do, and stops it otherwise.
func (c *chat) armIdleLocked() {
	if c.idle != nil {
		c.idle.Stop()
		c.idle = nil
	}
	if c.client == nil || c.running || len(c.perms) > 0 {
		return
	}
	minutes := c.h.o.Settings().Chat.IdleStopMinutes
	if minutes <= 0 {
		return
	}
	client := c.client
	c.idle = time.AfterFunc(time.Duration(minutes)*c.h.o.IdleUnit, func() {
		c.mu.Lock()
		still := c.client == client && !c.running && len(c.perms) == 0
		c.mu.Unlock()
		if still {
			c.stop()
		}
	})
}
