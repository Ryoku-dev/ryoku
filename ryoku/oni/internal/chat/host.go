// Package chat hosts harness conversations for Ryoni over the Agent Client
// Protocol. onid is the only ACP client: each chat runs one harness
// process in a session of its own (shielded as the harness's record says),
// translates the harness's updates into Ryoni's session events, keeps the
// transcript and hands every permission the harness asks for to the
// approval broker, so the desktop pop-up, the Approvals page and the chat
// card are one question. A chat belongs to the Host, never to the
// connection that started it: it outlives the Ryoni window, stops when its
// harness sits idle, and resumes on its next prompt.
package chat

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// Options build a Host. Sessions and Broker are required; the rest may be
// left zero.
type Options struct {
	// Sessions is the table every chat opens its harness session in.
	Sessions *assist.Sessions
	// Broker asks the person about the harness's permission requests.
	Broker *approve.Broker
	// Scrub replaces Kura's stored values in kept text; it runs after
	// redaction on every string a transcript keeps.
	Scrub func(string) string
	// Settings is oni as last read; nil reads the file.
	Settings func() settings.Oni
	// Log receives what only the daemon's own log may show.
	Log io.Writer
	// Changed is told when chats start or stop holding a harness.
	Changed func()
	// Dir is where kept chats live; empty means paths.Chats().
	Dir string
	// WorkDir is the scratch folder of an Ask chat, alone in a folder of
	// the chat's own, which goes with the chat; nil means paths.ChatWork.
	WorkDir func(id string) string
	// StartTimeout bounds starting a harness and opening its session;
	// zero means a minute.
	StartTimeout time.Duration
	// CancelGrace is how long a cancelled turn may take to end before the
	// harness is stopped; zero means ten seconds.
	CancelGrace time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// IdleUnit is what one of the idle-stop setting's minutes lasts; zero
	// means a minute. Tests shorten it.
	IdleUnit time.Duration
}

// Host owns every chat.
type Host struct {
	o      Options
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu    sync.Mutex
	chats map[string]*chat
	feeds map[*feed]bool
	// mirrored maps an Oni tool approval shown in a chat to that chat.
	mirrored map[string]*chat
	closed   bool
	// bots are the hooks of the bots' chats.
	bots BotHooks
}

// Open returns a Host with the chats kept in o.Dir, every one stopped: no
// harness runs until a prompt asks for one.
func Open(o Options) *Host {
	if o.Settings == nil {
		o.Settings = func() settings.Oni { oni, _ := settings.Read(); return oni }
	}
	if o.Log == nil {
		o.Log = os.Stderr
	}
	if o.Changed == nil {
		o.Changed = func() {}
	}
	if o.Dir == "" {
		o.Dir = paths.Chats()
	}
	if o.WorkDir == nil {
		o.WorkDir = paths.ChatWork
	}
	if o.StartTimeout == 0 {
		o.StartTimeout = time.Minute
	}
	if o.CancelGrace == 0 {
		o.CancelGrace = 10 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.IdleUnit == 0 {
		o.IdleUnit = time.Minute
	}
	h := &Host{o: o, chats: map[string]*chat{}, feeds: map[*feed]bool{}, mirrored: map[string]*chat{}}
	h.ctx, h.cancel = context.WithCancel(context.Background())
	for _, c := range h.loadKept() {
		h.chats[c.info.ID] = c
	}
	h.linkFamilies()
	return h
}

func (h *Host) logf(format string, args ...any) {
	fmt.Fprintf(h.o.Log, "onid: chat: "+format+"\n", args...)
}

// Close stops every chat's harness and writes what the transcripts still
// hold. Chats stay kept, stopped, for the next onid.
func (h *Host) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	all := make([]*chat, 0, len(h.chats))
	for _, c := range h.chats {
		all = append(all, c)
	}
	h.mu.Unlock()
	h.cancel()
	for _, c := range all {
		c.stop()
	}
	h.wg.Wait()
	for _, c := range all {
		c.closeStore()
		// a temporary chat ends with onid and leaves nothing behind
		if c.info.Temporary && c.ownedWork {
			_ = os.RemoveAll(filepath.Dir(c.workspace))
		}
	}
}

// Running counts the chats whose harness runs.
func (h *Host) Running() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, c := range h.chats {
		if c.alive() {
			n++
		}
	}
	return n
}

// SettingsChanged re-arms every idle chat's stop timer with the minutes
// the settings now name.
func (h *Host) SettingsChanged() {
	for _, c := range h.list() {
		c.mu.Lock()
		c.armIdleLocked()
		c.mu.Unlock()
	}
}

// get finds chat id.
func (h *Host) get(id string) (*chat, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.chats[id]
	if c == nil {
		return nil, wire.NewError(wire.CodeNotFound, "There is no chat with that name.")
	}
	return c, nil
}

func (h *Host) list() []*chat {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*chat, 0, len(h.chats))
	for _, c := range h.chats {
		out = append(out, c)
	}
	return out
}

// List returns chats, most recently updated first.
func (h *Host) List(args wire.ChatListArgs) (wire.ChatListResult, error) {
	if args.Kind != "" && args.Kind != wire.ChatKindAsk && args.Kind != wire.ChatKindAgent {
		return wire.ChatListResult{}, wire.NewError(wire.CodeInvalid, "A chat is an ask or an agent chat.")
	}
	limit := args.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	infos := []wire.ChatInfo{}
	for _, c := range h.list() {
		info := c.snapshot()
		if args.Kind != "" && info.Kind != args.Kind {
			continue
		}
		if args.Before > 0 && info.Updated.UnixMilli() >= args.Before {
			continue
		}
		infos = append(infos, info)
	}
	slices.SortFunc(infos, func(a, b wire.ChatInfo) int {
		if c := b.Updated.Compare(a.Updated); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	if len(infos) > limit {
		infos = infos[:limit]
	}
	return wire.ChatListResult{Sessions: infos}, nil
}

// spawn runs fn on the Host's own context, never a request's, and Close
// waits for it; false says the Host is closing and fn will not run.
func (h *Host) spawn(fn func(ctx context.Context)) bool {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return false
	}
	h.wg.Add(1)
	h.mu.Unlock()
	go func() {
		defer h.wg.Done()
		fn(h.ctx)
	}()
	return true
}

// remove forgets chat c.
func (h *Host) remove(c *chat) {
	h.mu.Lock()
	delete(h.chats, c.info.ID)
	for id, m := range h.mirrored {
		if m == c {
			delete(h.mirrored, id)
		}
	}
	h.mu.Unlock()
}
