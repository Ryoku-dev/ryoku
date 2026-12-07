package bots

import (
	"slices"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/inbox"
	"ryoku/oni/app/internal/oni/conn"
)

// the views of a bot's page in the order its tabs stand
var botViews = [...]string{env.BotOverview, env.BotWork, env.BotSchedules, env.BotMind, env.BotSettings}

// Page is one tab of the Bots destination: the bots, every schedule, or the
// runs. The three share their state, so a schedule open in one bot's page
// is the one the Schedules tab shows.
type Page struct {
	tab   string
	state *state
}

// state is what the Bots destination keeps between frames.
type state struct {
	place env.BotsPlace

	// oni is the link to Oni's daemon, where a bot's Kura grants are made
	oni *conn.Store

	// needs draws a bot's Inbox cards on its Overview: the same cards as
	// the Inbox, answered here or there
	needs *inbox.Page

	list     botList
	draft    draft
	header   botHeader
	tabs     kit.Tabs
	rise     rise
	overview overview
	work     work
	mind     mind
	settings settings

	schedules schedules
	runs      runs

	dialogs dialogs
}

// New returns the three tabs of the Bots destination, which read the bots'
// questions from oni.
func New(oni *conn.Store) (bots, schedules, runs *Page) {
	s := &state{needs: inbox.New(), oni: oni}
	s.needs.Oni = oni
	s.place.Tab = env.TabBots
	return &Page{tab: env.TabBots, state: s}, &Page{tab: env.TabSchedules, state: s}, &Page{tab: env.TabRuns, state: s}
}

// Select shows a place of the destination.
func (p *Page) Select(e *env.Env, place env.BotsPlace) {
	s := p.state
	if place.Tab == env.TabBots && place.Bot == "" && place.View == env.BotsDreams {
		// the dreams are the list's own filter, not a tab
		s.list.dreams = true
	}
	if !slices.Contains(botViews[:], place.View) {
		place.View = env.BotOverview
	}
	switch {
	case place.Draft == env.DraftBot:
		s.draft.open(e, place)
	case place.Draft == env.DraftSchedule:
		s.schedules.startNew(e, place.Bot)
	case place.Schedule != "":
		s.schedules.open(place.Bot, place.Schedule)
	}
	if place.Tab == env.TabRuns && place.Run != "" {
		s.runs.open(place.Bot, place.Run)
	}
	if place.Tab == env.TabRuns && place.Bot != "" && place.Run == "" {
		s.runs.filterBot = place.Bot
	}
	if place.Bot != "" {
		e.Client.Bots().Want(place.Bot)
	}
	s.place = place
}

// List is the list pane: the bots, or every schedule; the runs have none.
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions {
	switch p.tab {
	case env.TabBots:
		return p.state.list.layout(gtx, e, p.state)
	case env.TabSchedules:
		return p.state.schedules.layoutList(gtx, e, p.state, "")
	}
	return look.ListDimensions{}
}

// Content draws the tab's work pane.
func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	s := p.state
	snap := snapshot(e)
	if !snap.Live {
		return layoutOff(gtx, e, snap.Loaded)
	}
	switch p.tab {
	case env.TabSchedules:
		return s.schedules.layoutEditor(gtx, e, s)
	case env.TabRuns:
		return s.runs.layout(gtx, e, s)
	}
	if s.place.Draft == env.DraftBot {
		return s.draft.layout(gtx, e, s)
	}
	if bot, ok := snap.Bot(s.place.Bot); ok && bot.Deleted == nil {
		return s.layoutBot(gtx, e, bot)
	}
	// with nothing chosen the first bot that wants the reader stands open
	if first := s.list.first(e); first != "" {
		s.place.Bot = first
		e.Client.Bots().Want(first)
		if bot, ok := snap.Bot(first); ok {
			return s.layoutBot(gtx, e, bot)
		}
	}
	return s.draft.layoutEmpty(gtx, e)
}

// New opens the draft of a new bot.
func (p *Page) New(e *env.Env) {
	if p.tab == env.TabSchedules {
		open(e, env.BotsPlace{Tab: env.TabSchedules, Draft: env.DraftSchedule, Bot: p.state.place.Bot})
		return
	}
	open(e, env.BotsPlace{Tab: env.TabBots, Draft: env.DraftBot})
}

// NewLabel names the New action of the rail.
func (p *Page) NewLabel() string { return i18n.T("New bot") }

// Overlay draws the destination's dialogs; the bots tab owns them so they
// are drawn once.
func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	if p.tab != env.TabBots {
		return false
	}
	return p.state.dialogs.layout(gtx, e, p.state)
}

// layoutOff is the pane while onid does not answer, or does not keep bots.
func layoutOff(gtx layout.Context, e *env.Env, loaded bool) layout.Dimensions {
	body := i18n.T("Bots live in Oni. Turn Oni on to see them, their schedules and what they did.")
	if loaded {
		body = i18n.T("This Oni keeps no bots. Update Ryoku to get them.")
	}
	return kit.Empty{Icon: look.Icon.Agents, Title: i18n.T("Bots wait for Oni"), Body: body}.Layout(gtx, e.Theme.Theme)
}
