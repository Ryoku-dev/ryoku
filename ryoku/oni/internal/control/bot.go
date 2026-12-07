package control

import (
	"slices"
	"time"

	"ryoku/oni/internal/bot"
	"ryoku/oni/wire"
)

// Bots run as chats; onid keeps their records, runs and Inbox cards, and
// the shell keeps the one timer that brings onid back for the next fire.
func init() {
	topics = append(topics, wire.TopicBots)
	for _, op := range []string{
		wire.OpBotCreate, wire.OpBotUpdate, wire.OpBotPause, wire.OpBotResume, wire.OpBotDuplicate,
		wire.OpBotDelete, wire.OpBotRestore, wire.OpBotExport, wire.OpBotImport, wire.OpBotRun,
		wire.OpBotTaskAdd, wire.OpBotTaskSet, wire.OpBotScheduleCreate, wire.OpBotScheduleUpdate,
		wire.OpBotScheduleDelete, wire.OpBotProposalAccept, wire.OpBotAgent,
	} {
		recorded[op] = true
	}
}

// openBots opens the bots over the chat host and hands the host their
// hooks.
func (d *daemon) openBots() {
	d.bots = bot.Open(bot.Options{
		Chats:    d.chats,
		Broker:   d.broker,
		Sessions: d.sessions,
		Changed:  func(ev wire.BotsEvent) { d.hub.publish(wire.TopicBots, ev) },
		Wake:     d.link.wake,
		Notice:   d.link.notice,
		KuraLocked: func() bool {
			st := d.keeper.known()
			return st.Exists && st.Locked && !st.AutoUnlock
		},
		Log: d.opts.Log,
	})
	d.chats.SetBots(d.bots)
}

// botUses refuses a bot's run a Kura item its record does not list for
// that kind of use; any other caller passes.
func (d *daemon) botUses(who wire.Requester, kind string, items ...string) error {
	if who.Bot == "" || d.bots == nil {
		return nil
	}
	detail, err := d.bots.Record(who.Bot)
	if err != nil {
		return wire.NewError(wire.CodeDenied, "This bot no longer exists.")
	}
	for _, item := range items {
		if item == "" {
			continue
		}
		if !slices.ContainsFunc(detail.Kura, func(s wire.BotSecret) bool { return s.Item == item && s.Kind == kind }) {
			return wire.NewError(wire.CodeDenied, detail.Name+" may not use "+item+" for "+kind+"; the person lists the items a bot may use in its settings.")
		}
	}
	return nil
}

// wake tells the shell the earliest moment a bot needs onid, zero for
// none; the link sends it again whenever it starts.
func (l *link) wake(at time.Time) {
	l.statusMu.Lock()
	l.wakeAt, l.wakeSet = at, true
	started := l.started
	l.statusMu.Unlock()
	if started {
		l.sendWake(at)
	}
}

func (l *link) sendWake(at time.Time) {
	var ms int64
	if !at.IsZero() {
		ms = at.UnixMilli()
	}
	_ = l.send(struct {
		T  string `json:"t"`
		At int64  `json:"at"`
	}{"wake", ms})
}

// cmpItem is the Kura item an env reference uses: its item, else the
// variable's own name.
func cmpItem(e wire.EnvRef) string {
	if e.Item != "" {
		return e.Item
	}
	return e.Name
}
