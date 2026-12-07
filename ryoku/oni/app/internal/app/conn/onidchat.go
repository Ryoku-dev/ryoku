package conn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
	onid "ryoku/oni/client"
	"ryoku/oni/wire"
)

// Chats is Ryoni's link to the chats onid hosts. It keeps two connections
// of its own to onid's admin socket, dialled through ryoku/oni/client so
// onid admits the app as the person's: one for commands and one that holds
// chat.feed. It turns onid's chats and their events into sessions in the
// same store the preview daemon fills, and the Client sends session methods
// for chats here while onid answers.
//
// It dials only while Follow says Oni answers (the Oni area's store learns
// that), so nothing is asked of Oni while it is off.
type Chats struct {
	store      *state.Store
	invalidate func()
	dial       func(ctx context.Context) (*onid.Conn, error)

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	wake   chan struct{}

	mu      sync.Mutex
	started bool
	up      bool
	link    uint64
	cmd     *onid.Conn
	// endSession ends the connected stretch, when Oni stops answering or
	// another onid answers
	endSession context.CancelFunc
	live       bool
	harnesses  []wire.Harness
	selected   string
	history    bool
	// models are the harnesses' model lists by harness id, read once per link
	models map[string]*HarnessModels
	// queues are follow-ups waiting for a chat's turn to end, kept here
	// because a harness chat has no queue of its own
	queues  map[string][]protocol.QueuedPrompt
	sending map[string]bool
	nextQ   int
	// reattaching names the chats being read again after a gap
	reattaching map[string]bool
}

// HarnessModels is one harness's model list as harness.models gave it.
type HarnessModels struct {
	Loading bool
	Err     error
	Result  wire.HarnessModelsResult
}

// ChatsOptions are the seams a window and the tests set.
type ChatsOptions struct {
	// Invalidate asks for a frame when something only the transport holds
	// changed, such as a harness's model list.
	Invalidate func()
	// Dial opens one connection to onid's admin socket; nil dials it
	// through ryoku/oni/client.
	Dial func(ctx context.Context) (*onid.Conn, error)
}

// NewChats makes the link; Start begins it.
func NewChats(store *state.Store, options ChatsOptions) *Chats {
	ctx, cancel := context.WithCancel(context.Background())
	dial := options.Dial
	if dial == nil {
		dial = func(ctx context.Context) (*onid.Conn, error) { return onid.Dial(ctx, wire.SideAdmin) }
	}
	return &Chats{
		store: store, invalidate: options.Invalidate, dial: dial,
		ctx: ctx, cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1),
		history: true, models: map[string]*HarnessModels{},
		queues: map[string][]protocol.QueuedPrompt{}, sending: map[string]bool{}, reattaching: map[string]bool{},
	}
}

// Start begins following onid; Close ends it.
func (c *Chats) Start() {
	c.mu.Lock()
	c.started = true
	c.mu.Unlock()
	go c.run()
}

// Close ends the link and waits for it.
func (c *Chats) Close() {
	c.cancel()
	c.mu.Lock()
	started, cmd := c.started, c.cmd
	c.mu.Unlock()
	if cmd != nil {
		cmd.Close()
	}
	if started {
		<-c.done
	}
}

// Follow tells the link whether Oni answers, which connection of the Oni
// area's store that was (a new one may be a new onid), and the harnesses
// Oni has. The window calls it as a frame starts; it costs a comparison.
func (c *Chats) Follow(up bool, link uint64, harnesses []wire.Harness, selected string) {
	c.mu.Lock()
	changed := up != c.up || (up && link != c.link)
	c.up, c.link = up, link
	c.harnesses, c.selected = harnesses, selected
	if changed {
		c.models = map[string]*HarnessModels{}
		if c.endSession != nil {
			c.endSession()
		}
	}
	c.mu.Unlock()
	if changed {
		select {
		case c.wake <- struct{}{}:
		default:
		}
	}
}

// Live reports whether onid answers for chats now.
func (c *Chats) Live() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.live
}

// Harnesses are the harnesses Oni has and the one selected in it.
func (c *Chats) Harnesses() ([]wire.Harness, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.harnesses, c.selected
}

// History reports whether onid keeps chat transcripts; when it does not,
// every chat is temporary.
func (c *Chats) History() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.history
}

// Models returns a harness's model list, asking onid for it the first time
// on this link. Reading it may start the harness to list its models, so it
// runs on a connection of its own and never holds up a prompt.
func (c *Chats) Models(harness string) HarnessModels {
	c.mu.Lock()
	entry := c.models[harness]
	if entry == nil && c.live {
		entry = &HarnessModels{Loading: true}
		c.models[harness] = entry
		go c.loadModels(harness, entry)
	}
	var out HarnessModels
	if entry != nil {
		out = *entry
	}
	c.mu.Unlock()
	return out
}

func (c *Chats) loadModels(harness string, entry *HarnessModels) {
	ctx, cancel := context.WithTimeout(c.ctx, time.Minute)
	defer cancel()
	var result wire.HarnessModelsResult
	err := func() error {
		conn, err := c.dial(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		return conn.Call(ctx, wire.OpHarnessModels, wire.IDArgs{ID: harness}, &result)
	}()
	c.mu.Lock()
	entry.Loading, entry.Err, entry.Result = false, err, result
	c.mu.Unlock()
	c.changed()
}

func (c *Chats) changed() {
	if c.invalidate != nil {
		c.invalidate()
	}
}

func (c *Chats) run() {
	defer close(c.done)
	pause := 250 * time.Millisecond
	for c.ctx.Err() == nil {
		c.mu.Lock()
		up := c.up
		c.mu.Unlock()
		if up {
			ready, err := c.session()
			c.drop()
			if c.ctx.Err() != nil {
				return
			}
			if ready || err == nil {
				pause = 250 * time.Millisecond
			} else {
				pause = min(pause*2, 5*time.Second)
			}
		}
		wait := pause
		if !up {
			wait = time.Hour
		}
		select {
		case <-c.ctx.Done():
			return
		case <-c.wake:
		case <-time.After(wait):
		}
	}
}

// drop forgets the link: the chats leave the pages and the preview daemon
// takes their place until onid answers again.
func (c *Chats) drop() {
	c.mu.Lock()
	cmd := c.cmd
	c.cmd, c.live = nil, false
	c.models = map[string]*HarnessModels{}
	c.mu.Unlock()
	if cmd != nil {
		cmd.Close()
	}
	c.store.SetChats(false, nil)
}

// session is one connected stretch. ready says the chats were read; the
// error is what ended it.
func (c *Chats) session() (ready bool, err error) {
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	c.mu.Lock()
	c.endSession = cancel
	up := c.up
	c.mu.Unlock()
	if !up {
		return false, nil
	}
	feedConn, err := c.dial(ctx)
	if err != nil {
		return false, err
	}
	defer feedConn.Close()
	cmd, err := c.dial(ctx)
	if err != nil {
		return false, err
	}
	// the feed starts before the list is read, so nothing that changes in between is missed
	feed := feedConn.Stream(ctx, wire.OpChatFeed, wire.ChatFeedArgs{})
	defer feed.Close()
	list, err := listChats(ctx, cmd)
	if err != nil {
		cmd.Close()
		return false, err
	}
	var settings wire.SettingsGetResult
	history := true
	if cmd.Call(ctx, wire.OpSettingsGet, wire.Empty{}, &settings) == nil {
		history = settings.ChatHistory
	}
	c.mu.Lock()
	c.cmd, c.live, c.history = cmd, true, history
	c.mu.Unlock()
	infos := make([]protocol.SessionInfo, len(list))
	for i, info := range list {
		infos[i] = c.sessionInfo(info)
	}
	c.store.SetChats(true, infos)
	// transcripts that were open before the link broke go on from where they stopped
	for id := range c.store.OpenSessions() {
		if c.store.IsChat(id) {
			go c.reattach(id)
		}
	}
	for {
		part, err := feed.Recv()
		if errors.Is(err, io.EOF) {
			return true, feed.Result(nil)
		}
		if err != nil {
			return true, err
		}
		if part.Event != "" {
			c.feedEvent(part.Event, part.Data)
		}
	}
}

// listChats reads every chat, page by page.
func listChats(ctx context.Context, cmd *onid.Conn) ([]wire.ChatInfo, error) {
	const page = 200
	var all []wire.ChatInfo
	var before int64
	for {
		var result wire.ChatListResult
		if err := cmd.Call(ctx, wire.OpChatList, wire.ChatListArgs{Limit: page, Before: before}, &result); err != nil {
			return nil, err
		}
		all = append(all, result.Sessions...)
		if len(result.Sessions) < page {
			return all, nil
		}
		next := result.Sessions[len(result.Sessions)-1].Updated.UnixMilli()
		if next == before {
			return all, nil
		}
		before = next
	}
}

// feedEvent takes one event of the feed.
func (c *Chats) feedEvent(event string, data json.RawMessage) {
	switch event {
	case wire.EventChatEvent:
		var ev wire.ChatEvent
		if json.Unmarshal(data, &ev) != nil {
			return
		}
		if c.store.ApplyChatEvent(ev.Session, sessionEvent(ev)) {
			go c.reattach(ev.Session)
		}
	case wire.EventChatInfo:
		var info wire.ChatInfo
		if json.Unmarshal(data, &info) != nil {
			return
		}
		c.store.ApplyChatInfo(c.sessionInfo(info))
		c.sendQueued(info)
	case wire.EventChatRemoved:
		var removed wire.ChatRemoved
		if json.Unmarshal(data, &removed) != nil {
			return
		}
		c.mu.Lock()
		delete(c.queues, removed.ID)
		c.mu.Unlock()
		c.store.RemoveChat(removed.ID)
	case wire.EventChatGap:
		var gap wire.ChatGap
		if json.Unmarshal(data, &gap) != nil {
			return
		}
		if _, open := c.store.LastSeq(gap.Session); open {
			go c.reattach(gap.Session)
		}
	}
}

// reattach reads a chat's events again from the last one its transcript
// holds, after the feed dropped some or skipped ahead.
func (c *Chats) reattach(id string) {
	c.mu.Lock()
	if c.reattaching[id] {
		c.mu.Unlock()
		return
	}
	c.reattaching[id] = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.reattaching, id)
		c.mu.Unlock()
	}()
	if _, open := c.store.LastSeq(id); !open {
		return
	}
	ctx, cancel := context.WithTimeout(c.ctx, 30*time.Second)
	defer cancel()
	_ = c.Attach(ctx, id)
}

// Attach opens a chat's transcript: its events after the last one held,
// page by page, while what the feed brings meanwhile is held back.
func (c *Chats) Attach(ctx context.Context, id string) error {
	since := c.store.Open(id)
	for {
		var result wire.ChatAttachResult
		if err := c.command(ctx, wire.OpChatAttach, wire.ChatAttachArgs{ID: id, Since: since}, &result); err != nil {
			c.store.Opened(id)
			return err
		}
		events := make([]protocol.SessionEvent, len(result.Events))
		for i, ev := range result.Events {
			events[i] = sessionEvent(ev)
		}
		c.store.ApplyAttach(since, protocol.SessionAttachResult{Info: c.sessionInfo(result.Info), Events: events, More: result.More})
		if !result.More || len(events) == 0 {
			return nil
		}
		since = events[len(events)-1].Seq
	}
}

// command runs one op on the command connection.
func (c *Chats) command(ctx context.Context, op string, args, result any) error {
	c.mu.Lock()
	cmd := c.cmd
	c.mu.Unlock()
	if cmd == nil {
		return wire.NewError(wire.CodeUnavailable, i18n.T("Oni does not answer, so this chat cannot be reached now."))
	}
	return cmd.Call(ctx, op, args, result)
}

// Serves reports whether a session method belongs here: session.new for a
// chat no project or team binds, while onid answers, and every other
// method that names one of onid's chats.
func (c *Chats) Serves(method string, params any) bool {
	if !c.Live() {
		return false
	}
	switch method {
	case protocol.MSessionNew:
		var p protocol.SessionNewParams
		if !recast(params, &p) {
			return false
		}
		return p.Project == "" && p.Worktree == "" && p.Team == "" && p.TeamTask == "" && p.Member == "" && p.Task == ""
	case protocol.MSessionList:
		return false
	}
	if len(method) < len("session.") || method[:len("session.")] != "session." {
		return false
	}
	var ref struct {
		ID string `json:"id"`
	}
	return recast(params, &ref) && ref.ID != "" && c.store.IsChat(ref.ID)
}

// Call runs a session method on a chat.
func (c *Chats) Call(ctx context.Context, method string, params, result any) error {
	switch method {
	case protocol.MSessionNew:
		var p protocol.SessionNewParams
		recast(params, &p)
		var info wire.ChatInfo
		if err := c.command(ctx, wire.OpChatNew, wire.ChatNewArgs{
			Harness: p.Harness, Kind: string(p.Kind), Cwd: p.Cwd, Model: p.Model, Mode: p.Mode,
			Title: p.Title, Origin: p.Origin, Temporary: p.Temporary,
		}, &info); err != nil {
			return err
		}
		if info.Temporary && !p.Temporary {
			c.mu.Lock()
			c.history = false
			c.mu.Unlock()
		}
		session := c.sessionInfo(info)
		c.store.ApplyChatInfo(session)
		return deliver(result, session)
	case protocol.MSessionDetach:
		var ref protocol.SessionRef
		recast(params, &ref)
		c.store.Close(ref.ID)
		return deliver(result, protocol.Empty{})
	case protocol.MSessionPrompt, protocol.MSessionSteer:
		var p protocol.PromptParams
		recast(params, &p)
		if p.Run != "" {
			return wire.NewError(wire.CodeUnsupported, i18n.T("A harness chat takes messages; ask it to run the command instead."))
		}
		if method == protocol.MSessionSteer {
			if info, ok := c.store.Chat(p.ID); ok && busy(info) {
				c.queue(p.ID, protocol.QueuedPrompt{Text: p.Text, Images: p.Images, Links: p.Links}, true)
				return errors.Join(c.command(ctx, wire.OpChatCancel, wire.IDArgs{ID: p.ID}, nil), deliver(result, protocol.PromptResult{}))
			}
		}
		var out wire.ChatPromptResult
		if err := c.command(ctx, wire.OpChatPrompt, wire.ChatPromptArgs{ID: p.ID, Text: p.Text, Images: chatAttachments(p.Images), Links: p.Links}, &out); err != nil {
			return err
		}
		return deliver(result, protocol.PromptResult{Turn: out.Turn})
	case protocol.MSessionQueue:
		var p protocol.QueueParams
		recast(params, &p)
		info := c.queue(p.ID, protocol.QueuedPrompt{Text: p.Text, Images: p.Images, Links: p.Links}, false)
		if latest, ok := c.store.Chat(p.ID); ok && !busy(latest) {
			c.sendQueued(wireInfo(latest))
		}
		return deliver(result, info)
	case protocol.MSessionUnqueue:
		var p protocol.UnqueueParams
		recast(params, &p)
		c.mu.Lock()
		list := c.queues[p.ID]
		kept := list[:0:0]
		for _, q := range list {
			if q.ID != p.Queue {
				kept = append(kept, q)
			}
		}
		c.queues[p.ID] = kept
		c.mu.Unlock()
		info, _ := c.store.Chat(p.ID)
		info.Queue = kept
		c.store.ApplyChatInfo(info)
		return deliver(result, info)
	case protocol.MSessionCancel:
		return c.idOp(ctx, wire.OpChatCancel, params, result)
	case protocol.MSessionStop:
		return c.idOp(ctx, wire.OpChatStop, params, result)
	case protocol.MSessionRead:
		return c.idOp(ctx, wire.OpChatRead, params, result)
	case protocol.MSessionDelete:
		var ref protocol.SessionRef
		recast(params, &ref)
		if err := c.command(ctx, wire.OpChatDelete, wire.IDArgs{ID: ref.ID}, nil); err != nil {
			return err
		}
		c.mu.Lock()
		delete(c.queues, ref.ID)
		c.mu.Unlock()
		c.store.RemoveChat(ref.ID)
		return deliver(result, protocol.Empty{})
	case protocol.MSessionRename:
		var p protocol.RenameParams
		recast(params, &p)
		var info wire.ChatInfo
		if err := c.command(ctx, wire.OpChatRename, wire.ChatRenameArgs{ID: p.ID, Title: p.Title}, &info); err != nil {
			return err
		}
		session := c.sessionInfo(info)
		c.store.ApplyChatInfo(session)
		return deliver(result, session)
	case protocol.MSessionPermission:
		var p protocol.PermissionParams
		recast(params, &p)
		if err := c.command(ctx, wire.OpChatPermission, wire.ChatPermissionArgs{ID: p.ID, Request: p.Request, Option: p.Option}, nil); err != nil {
			return err
		}
		return deliver(result, protocol.Empty{})
	case protocol.MSessionSetModel:
		var p protocol.SetModelParams
		recast(params, &p)
		if err := c.command(ctx, wire.OpChatSetModel, wire.ChatSetModelArgs{ID: p.ID, Model: p.Model}, nil); err != nil {
			return err
		}
		return deliver(result, protocol.Empty{})
	case protocol.MSessionSetMode:
		var p protocol.SetModeParams
		recast(params, &p)
		if err := c.command(ctx, wire.OpChatSetMode, wire.ChatSetModeArgs{ID: p.ID, Mode: p.Mode}, nil); err != nil {
			return err
		}
		return deliver(result, protocol.Empty{})
	case protocol.MSessionSetOption:
		var p protocol.SetOptionParams
		recast(params, &p)
		if err := c.command(ctx, wire.OpChatSetOption, wire.ChatSetOptionArgs{ID: p.ID, Option: p.Option, Value: p.Value}, nil); err != nil {
			return err
		}
		return deliver(result, protocol.Empty{})
	case protocol.MSessionSetFlags:
		return wire.NewError(wire.CodeUnsupported, i18n.T("A harness chat cannot be starred or archived."))
	case protocol.MSessionHandoff:
		return wire.NewError(wire.CodeUnsupported, i18n.T("A harness chat stays where it is; start an Agent chat in the folder to hand work on."))
	case protocol.MSessionFork:
		var p protocol.ForkParams
		recast(params, &p)
		var info wire.ChatInfo
		if err := c.command(ctx, wire.OpChatFork, wire.ChatForkArgs{ID: p.ID, Seq: p.Seq, Mode: p.Mode, Title: p.Title, Cwd: p.Cwd}, &info); err != nil {
			return err
		}
		session := c.sessionInfo(info)
		c.store.ApplyChatInfo(session)
		return deliver(result, session)
	}
	return wire.NewError(wire.CodeUnsupported, i18n.T("A harness chat does not offer this."))
}

// idOp runs an op that takes the chat's id and answers with its summary.
func (c *Chats) idOp(ctx context.Context, op string, params, result any) error {
	var ref protocol.SessionRef
	recast(params, &ref)
	var info wire.ChatInfo
	if err := c.command(ctx, op, wire.IDArgs{ID: ref.ID}, &info); err != nil {
		return err
	}
	if info.ID != "" {
		c.store.ApplyChatInfo(c.sessionInfo(info))
	}
	return deliver(result, protocol.Empty{})
}

// queue keeps a follow-up for when the chat's turn ends; first puts it
// ahead of the others.
func (c *Chats) queue(id string, q protocol.QueuedPrompt, first bool) protocol.SessionInfo {
	c.mu.Lock()
	c.nextQ++
	q.ID = "q" + strconv.Itoa(c.nextQ)
	if first {
		c.queues[id] = append([]protocol.QueuedPrompt{q}, c.queues[id]...)
	} else {
		c.queues[id] = append(c.queues[id], q)
	}
	list := append([]protocol.QueuedPrompt(nil), c.queues[id]...)
	c.mu.Unlock()
	info, _ := c.store.Chat(id)
	info.Queue = list
	c.store.ApplyChatInfo(info)
	return info
}

// sendQueued sends a chat's next follow-up once nothing runs in it.
func (c *Chats) sendQueued(info wire.ChatInfo) {
	if info.State == wire.ChatWorking || info.State == wire.ChatWaiting || info.State == wire.ChatStarting && info.TurnStarted != nil {
		return
	}
	c.mu.Lock()
	list := c.queues[info.ID]
	if len(list) == 0 || c.sending[info.ID] {
		c.mu.Unlock()
		return
	}
	next := list[0]
	c.queues[info.ID] = list[1:]
	c.sending[info.ID] = true
	c.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(c.ctx, 30*time.Second)
		defer cancel()
		err := c.command(ctx, wire.OpChatPrompt, wire.ChatPromptArgs{ID: info.ID, Text: next.Text, Images: chatAttachments(next.Images), Links: next.Links}, nil)
		c.mu.Lock()
		delete(c.sending, info.ID)
		if err != nil {
			// still the next one; it goes when the chat is free again
			c.queues[info.ID] = append([]protocol.QueuedPrompt{next}, c.queues[info.ID]...)
		}
		c.mu.Unlock()
		if latest, ok := c.store.Chat(info.ID); ok {
			c.mu.Lock()
			latest.Queue = append([]protocol.QueuedPrompt(nil), c.queues[info.ID]...)
			c.mu.Unlock()
			c.store.ApplyChatInfo(latest)
		}
	}()
}

func busy(info protocol.SessionInfo) bool {
	return info.State == protocol.StateWorking || info.State == protocol.StateWaiting
}

// sessionInfo is a chat as Ryoni's pages read a session.
func (c *Chats) sessionInfo(info wire.ChatInfo) protocol.SessionInfo {
	out := protocol.SessionInfo{
		ID: info.ID, Kind: protocol.SessionKind(info.Kind), Title: info.Title, Harness: info.Harness,
		Model: info.Model, Mode: info.Mode, Cwd: info.Cwd, Origin: info.Origin, State: protocol.SessionState(info.State),
		Created: info.Created, Updated: info.Updated, Turns: info.Turns, LastSeq: info.LastSeq,
		LastMessageAt: info.LastMessageAt, Preview: info.Preview, Pending: info.Pending, Alive: info.Alive,
		Error: info.Error, Activity: info.Activity, TurnStarted: info.TurnStarted, Steps: info.Steps,
		Unread: info.Unread, Temporary: info.Temporary,
		Parent: info.Parent, Rel: info.Rel, ForkSeq: info.ForkSeq, ForkTurn: info.ForkTurn, ForkMode: info.ForkMode,
		StartedBy: info.StartedBy, Children: info.Children,
	}
	// a chat whose harness is on its way is ready for a message, which waits for it
	if info.State == wire.ChatStarting {
		out.State, out.Alive = protocol.StateIdle, true
		if out.Activity == "" {
			out.Activity = i18n.Tf("Starting %s", c.harnessName(info.Harness))
		}
	}
	c.mu.Lock()
	if queued := c.queues[info.ID]; len(queued) > 0 {
		out.Queue = append([]protocol.QueuedPrompt(nil), queued...)
	}
	c.mu.Unlock()
	return out
}

// wireInfo is the part of a session's info sendQueued reads.
func wireInfo(info protocol.SessionInfo) wire.ChatInfo {
	return wire.ChatInfo{ID: info.ID, State: string(info.State), TurnStarted: info.TurnStarted}
}

func (c *Chats) harnessName(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, h := range c.harnesses {
		if h.ID == id && h.Name != "" {
			return h.Name
		}
	}
	return id
}

// sessionEvent is a chat event as a session event; the data is the same JSON.
func sessionEvent(ev wire.ChatEvent) protocol.SessionEvent {
	return protocol.SessionEvent{Seq: ev.Seq, TS: ev.TS, Kind: ev.Kind, Data: ev.Data}
}

func chatAttachments(list []protocol.Attachment) []wire.ChatAttachment {
	if len(list) == 0 {
		return nil
	}
	out := make([]wire.ChatAttachment, len(list))
	for i, a := range list {
		out[i] = wire.ChatAttachment{Path: a.Path, Mime: a.Mime}
	}
	return out
}

// recast copies params, whatever its Go type, into v by its JSON shape.
func recast(params, v any) bool {
	raw, err := json.Marshal(params)
	return err == nil && json.Unmarshal(raw, v) == nil
}

// deliver writes value into the caller's result by its JSON shape.
func deliver(result, value any) error {
	if result == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("could not read Oni's answer: %w", err)
	}
	return json.Unmarshal(raw, result)
}
