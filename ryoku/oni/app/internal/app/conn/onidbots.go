package conn

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"ryoku-i18n"

	onid "ryoku/oni/client"
	"ryoku/oni/wire"
)

// runsRead is how many runs the Runs ledger holds; older ones stay in onid.
const runsRead = 120

// Bots is Ryoni's view of onid's bots: the list, every schedule, the runs
// ledger and the bots' Inbox cards, with the bots a page opened read in
// full. It rides the chats link's command connection, so it asks nothing of
// onid while Oni is off, and it never polls: one subscription to onid's
// bots topic, held while the link is up, says when to read again.
type Bots struct {
	chats *Chats

	mu   sync.Mutex
	snap BotsSnapshot
	// following is the command connection the subscription belongs to;
	// stop ends it
	following *onid.Conn
	stop      context.CancelFunc
	// reading is set while a read runs; again asks for one more after it
	reading, again bool
	// wanted are the bots a page opened, read in full on every change
	wanted  map[string]bool
	details map[string]wire.BotDetail
}

// BotsSnapshot is the bots at one moment. Its slices are never changed after
// they are handed out.
type BotsSnapshot struct {
	// Live says onid answers bot.*; Loaded that it has been read once.
	Live, Loaded bool
	// Err is what the last read said when it failed.
	Err       string
	Bots      []wire.BotSummary
	Schedules []wire.BotScheduleOf
	Runs      []wire.BotRun
	Cards     []wire.BotCard
	Unread    int
	// Settings are what every bot shares; SettingsRead says onid gave them.
	Settings     wire.BotSettings
	SettingsRead bool
	details      map[string]wire.BotDetail
}

// Detail is one bot in full, once it was read.
func (s BotsSnapshot) Detail(id string) (wire.BotDetail, bool) {
	detail, ok := s.details[id]
	return detail, ok
}

// Bot is one bot of the list.
func (s BotsSnapshot) Bot(id string) (wire.BotSummary, bool) {
	for _, bot := range s.Bots {
		if bot.ID == id {
			return bot, true
		}
	}
	return wire.BotSummary{}, false
}

// NewBots makes the mapping over a chats link.
func NewBots(chats *Chats) *Bots {
	return &Bots{chats: chats, wanted: map[string]bool{}, details: map[string]wire.BotDetail{}}
}

// Bots maps the bot ops onto onid, nil when the window has no chats link.
func (c *Client) Bots() *Bots {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bots
}

// Snapshot is the bots as last read. It starts following onid when the
// chats link is up and stops when it goes down, so a page that draws it is
// all the bots need to stay current.
func (b *Bots) Snapshot() BotsSnapshot {
	if b == nil {
		return BotsSnapshot{}
	}
	cmd := b.chats.commandConn()
	b.mu.Lock()
	if cmd != b.following {
		b.follow(cmd)
	}
	snap := b.snap
	b.mu.Unlock()
	return snap
}

// Want reads a bot in full now and on every change after.
func (b *Bots) Want(id string) {
	if b == nil || id == "" {
		return
	}
	b.mu.Lock()
	known := b.wanted[id]
	b.wanted[id] = true
	following := b.following != nil
	b.mu.Unlock()
	if !known && following {
		go b.read()
	}
}

// follow ends the subscription of the last link and starts one on cmd;
// call it with b.mu held.
func (b *Bots) follow(cmd *onid.Conn) {
	if b.stop != nil {
		b.stop()
		b.stop = nil
	}
	b.following = cmd
	if cmd == nil {
		b.snap = BotsSnapshot{}
		b.details = map[string]wire.BotDetail{}
		return
	}
	ctx, cancel := context.WithCancel(b.chats.ctx)
	b.stop = cancel
	go b.subscribe(ctx)
	go b.read()
}

// subscribe holds the bots topic while the link lasts; each event reads
// the bots again.
func (b *Bots) subscribe(ctx context.Context) {
	for ctx.Err() == nil {
		conn, err := b.chats.dial(ctx)
		if err != nil {
			return
		}
		err = conn.Subscribe(ctx, []string{wire.TopicBots}, func(string, json.RawMessage) { go b.read() })
		conn.Close()
		var refused *wire.Error
		if errors.As(err, &refused) && refused.Code == wire.CodeInvalid {
			// an onid without bots knows no such topic
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// read reads the list, the schedules, the runs, the cards and the wanted
// bots. Reads asked for while one runs fold into one more after it.
func (b *Bots) read() {
	b.mu.Lock()
	if b.reading {
		b.again = true
		b.mu.Unlock()
		return
	}
	b.reading = true
	b.mu.Unlock()
	for {
		b.readOnce()
		b.mu.Lock()
		if !b.again {
			b.reading = false
			b.mu.Unlock()
			b.chats.changed()
			return
		}
		b.again = false
		b.mu.Unlock()
	}
}

func (b *Bots) readOnce() {
	cmd := b.chats.commandConn()
	if cmd == nil {
		return
	}
	ctx, cancel := context.WithTimeout(b.chats.ctx, 15*time.Second)
	defer cancel()
	var list wire.BotListResult
	err := cmd.Call(ctx, wire.OpBotList, wire.Empty{}, &list)
	var refused *wire.Error
	if errors.As(err, &refused) && refused.Code == wire.CodeUnsupported {
		b.set(func(s *BotsSnapshot) { *s = BotsSnapshot{Loaded: true} })
		return
	}
	if err != nil {
		b.set(func(s *BotsSnapshot) { s.Err = err.Error() })
		return
	}
	var schedules wire.BotScheduleListResult
	var runs wire.BotRunsResult
	var inbox wire.BotInboxResult
	var settings wire.BotSettings
	settingsErr := cmd.Call(ctx, wire.OpBotSettings, wire.Empty{}, &settings)
	err = errors.Join(
		cmd.Call(ctx, wire.OpBotScheduleList, wire.BotScheduleListArgs{}, &schedules),
		cmd.Call(ctx, wire.OpBotRuns, wire.BotRunsArgs{Limit: runsRead}, &runs),
		cmd.Call(ctx, wire.OpBotInbox, wire.Empty{}, &inbox),
	)
	b.mu.Lock()
	wanted := make([]string, 0, len(b.wanted))
	for id := range b.wanted {
		wanted = append(wanted, id)
	}
	b.mu.Unlock()
	details := make(map[string]wire.BotDetail, len(wanted))
	for _, id := range wanted {
		var detail wire.BotDetail
		if cmd.Call(ctx, wire.OpBotGet, wire.IDArgs{ID: id}, &detail) == nil {
			details[id] = detail
		}
	}
	unread := 0
	for _, card := range inbox.Cards {
		if !card.Read {
			unread++
		}
	}
	b.mu.Lock()
	if b.following != cmd {
		b.mu.Unlock()
		return
	}
	b.details = details
	b.snap = BotsSnapshot{
		Live: true, Loaded: true, Bots: list.Bots, Schedules: schedules.Schedules, Runs: runs.Runs,
		Cards: inbox.Cards, Unread: unread, details: details,
		Settings: settings, SettingsRead: settingsErr == nil,
	}
	if err != nil {
		b.snap.Err = err.Error()
	}
	b.mu.Unlock()
}

func (b *Bots) set(edit func(s *BotsSnapshot)) {
	b.mu.Lock()
	edit(&b.snap)
	b.mu.Unlock()
	b.chats.changed()
}

// Call runs one bot op on onid and reads the bots again after it.
func (b *Bots) Call(ctx context.Context, op string, args, result any) error {
	if b == nil {
		return wire.NewError(wire.CodeUnavailable, i18n.T("Oni does not answer, so your bots cannot be reached now."))
	}
	cmd := b.chats.commandConn()
	if cmd == nil {
		return wire.NewError(wire.CodeUnavailable, i18n.T("Oni does not answer, so your bots cannot be reached now."))
	}
	err := cmd.Call(ctx, op, args, result)
	if err == nil {
		go b.read()
	}
	return err
}
