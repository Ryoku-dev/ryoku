package control

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"ryoku/oni/internal/bot"
	"ryoku/oni/internal/paths"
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
		wire.OpBotMemoryAdd, wire.OpBotMemoryForget, wire.OpBotMemoryUndo, wire.OpBotSkillSet,
		wire.OpBotSkillAdd, wire.OpBotSkillRemove, wire.OpBotGrantRevoke, wire.OpBotScheduleSecret,
		wire.OpBotDreamCreate, wire.OpBotDreamAnswer, wire.OpBotDreamResume, wire.OpBotRunStop,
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
		Triggers: d.link.triggers,
		Notice:   d.link.notice,
		Grants:   botGrants{d.keeper},
		Forgotten: func(id string) {
			if d.browser != nil {
				d.browser.Forget(id)
			}
		},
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

// botGrants reads and takes back a bot's Kura grants over the keeper's
// link. Without a Kura there are none; a locked Kura says so.
type botGrants struct{ k *keeper }

func (g botGrants) Grants(ctx context.Context, requester string) (wire.BotGrantsResult, error) {
	if st := g.k.known(); !st.Exists {
		return wire.BotGrantsResult{Grants: []wire.KuraGrant{}}, nil
	}
	if err := g.k.ensure(ctx); err != nil {
		return wire.BotGrantsResult{}, err
	}
	var out wire.BotGrantsResult
	err := g.k.linkCall(ctx, wire.OpLinkGrants, wire.LinkGrantsArgs{Requester: requester}, &out)
	return out, err
}

func (g botGrants) RevokeGrant(ctx context.Context, requester, id string) error {
	if err := g.k.ensure(ctx); err != nil {
		return err
	}
	return g.k.linkCall(ctx, wire.OpLinkGrantRevoke, wire.LinkGrantRevokeArgs{ID: id, Requester: requester}, &wire.Empty{})
}

// triggers tells the shell what to watch for the bots' event schedules;
// the link sends it again whenever it starts.
func (l *link) triggers(t bot.Triggers) {
	l.statusMu.Lock()
	l.trig, l.trigSet = t, true
	started := l.started
	l.statusMu.Unlock()
	if started {
		l.sendTriggers(t)
	}
}

func (l *link) sendTriggers(t bot.Triggers) {
	_ = l.send(struct {
		T string `json:"t"`
		bot.Triggers
	}{"triggers", t})
}

// hookPayload reads and removes the payload the shell left for a webhook
// call: a private file of at most 200 KiB in Oni's runtime folder's
// hooks/, which nothing else names.
func hookPayload(file string) ([]byte, error) {
	run, err := paths.Runtime()
	if err != nil {
		return nil, err
	}
	if filepath.Dir(file) != filepath.Join(run, "hooks") || !filepath.IsAbs(file) {
		return nil, errors.New("the payload is not in the hooks folder")
	}
	defer os.Remove(file)
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || st.Uid != uint32(os.Getuid()) || info.Size() > wire.BotHookBytes {
		return nil, errors.New("the payload is not a private file of at most 200 KiB")
	}
	return io.ReadAll(io.LimitReader(f, wire.BotHookBytes+1))
}
