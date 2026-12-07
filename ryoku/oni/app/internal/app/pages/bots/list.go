package bots

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/conn"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

// the list's filters, as its segmented control lists them
const (
	showAll = iota
	showNeeds
	showWorking
	showPaused
)

const (
	listFoot   = 48
	botRowSide = 32
)

// botList is the list pane of the Bots tab: the bots grouped by what they
// need, a row each, and New bot at its foot.
type botList struct {
	filter kit.Segmented
	scroll look.Scroller
	rows   rows
	fresh  kit.Plaque
	menu   kit.Menu
	// dreams narrows the list to the bots that run a dream or were hired
	// for one, whatever the filter says
	dreams     bool
	dreamsChip kit.Plaque
}

// listGroup is one heading of the list and its bots.
type listGroup struct {
	title string
	tone  palette.Tone
	bots  []wire.BotSummary
}

// dreamPhase is the phase of the dream a manager bot runs, "" for none.
func dreamPhase(s conn.BotsSnapshot, bot string) string {
	detail, ok := s.Detail(bot)
	if !ok {
		return ""
	}
	for _, task := range detail.Tasks {
		if task.Kind == "dream" && task.Dream != nil && task.Dream.Done == nil {
			return task.Dream.Phase
		}
	}
	return ""
}

// groups are the bots as the list stands them: who needs the reader,
// who works, who idles, who is paused, and the deleted ones that can
// still come back.
func (l *botList) groups(e *env.Env, s conn.BotsSnapshot) []listGroup {
	groups := []listGroup{
		{title: i18n.T("Needs you"), tone: palette.Attention},
		{title: i18n.T("Working")},
		{title: i18n.T("Idle")},
		{title: i18n.T("Paused")},
		{title: i18n.T("Deleted")},
	}
	for _, bot := range s.Bots {
		if bot.HiredBy != "" || bot.Manager {
			// a dream's bots are read in full, so the list can say their phase
			e.Client.Bots().Want(bot.ID)
		}
		if !l.shows(s, bot) {
			continue
		}
		index := 2
		switch bot.State {
		case wire.BotStateNeedsYou:
			index = 0
		case wire.BotStateWorking:
			index = 1
		case wire.BotStatePaused:
			index = 3
		case wire.BotStateDeleted:
			index = 4
		}
		groups[index].bots = append(groups[index].bots, bot)
	}
	return groups
}

func (l *botList) shows(s conn.BotsSnapshot, bot wire.BotSummary) bool {
	if l.dreams && !bot.Manager && bot.HiredBy == "" {
		return false
	}
	switch l.filter.Selected {
	case showNeeds:
		return bot.State == wire.BotStateNeedsYou
	case showWorking:
		return bot.State == wire.BotStateWorking
	case showPaused:
		return bot.State == wire.BotStatePaused
	}
	return true
}

// first is the bot that opens when none is chosen: the first the list shows.
func (l *botList) first(e *env.Env) string {
	for _, group := range l.groups(e, snapshot(e)) {
		for _, bot := range group.bots {
			if bot.State != wire.BotStateDeleted {
				return bot.ID
			}
		}
	}
	return ""
}

func (l *botList) layout(gtx layout.Context, e *env.Env, s *state) look.ListDimensions {
	th := e.Theme
	snap := snapshot(e)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)

	needs, dreams := 0, false
	for _, bot := range snap.Bots {
		if bot.State == wire.BotStateNeedsYou {
			needs++
		}
		dreams = dreams || bot.Manager
	}
	l.filter.Labels = []string{i18n.T("All"), i18n.T("Needs"), i18n.T("Working"), i18n.T("Paused")}
	if needs > 0 {
		l.filter.Labels[1] = i18n.Tf("Needs %d", needs)
	}
	if index, ok := l.filter.Changed(); ok {
		l.filter.Selected = index
	}
	if snap.Loaded {
		l.filter.Selected = min(l.filter.Selected, len(l.filter.Labels)-1)
	}
	pad := gtx.Dp(th.Sp.S2)
	filterCall, filterDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = size.X - 2*pad
		gtx.Constraints.Max.X = size.X - 2*pad
		return l.filter.Layout(gtx, th.Theme)
	})
	place(gtx, image.Pt(pad, 0), filterCall)
	top := filterDims.Size.Y + gtx.Dp(th.Sp.S3)
	foot := gtx.Dp(listFoot)

	groups := l.groups(e, snap)
	type entry struct {
		group *listGroup
		bot   *wire.BotSummary
	}
	var entries []entry
	for gi := range groups {
		if len(groups[gi].bots) == 0 {
			continue
		}
		entries = append(entries, entry{group: &groups[gi]})
		for bi := range groups[gi].bots {
			entries = append(entries, entry{bot: &groups[gi].bots[bi]})
		}
	}
	chosen := s.place.Bot
	if s.place.Draft != "" {
		chosen = ""
	}
	listRect := image.Rect(0, top, size.X, max(top, size.Y-foot))
	look.Place(gtx, listRect, func(gtx layout.Context) layout.Dimensions {
		if len(entries) == 0 {
			words := i18n.T("Bots you make are listed here.")
			if len(snap.Bots) > 0 {
				words = i18n.T("No bot stands under this filter.")
			}
			return layout.Inset{Left: th.Sp.S2, Top: th.Sp.S2}.Layout(gtx, kit.Text(th.Theme, th.T.Detail, th.R.Fg3, words))
		}
		return l.scroll.Layout(gtx, th, len(entries), func(gtx layout.Context, index int) layout.Dimensions {
			en := entries[index]
			if en.group != nil {
				d := layout.Inset{Top: th.Sp.S3, Bottom: th.Sp.S1, Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ink := th.R.Fg3
					if ink2, ok := look.ToneInk(th, en.group.tone); ok {
						ink = ink2
					}
					return kit.RawText(th.Theme, th.T.Group, ink, strings.ToUpper(en.group.title))(gtx)
				})
				return d
			}
			return l.layoutRow(gtx, e, s, snap, *en.bot, en.bot.ID == chosen)
		})
	})

	l.fresh.Kind, l.fresh.Small, l.fresh.Icon, l.fresh.Label = kit.PlaqueQuiet, true, look.Icon.Add, i18n.T("New bot")
	if l.fresh.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabBots, Draft: env.DraftBot})
	}
	look.FillRect(gtx, image.Rect(0, size.Y-foot, size.X, size.Y-foot+max(1, gtx.Dp(1))), th.R.Vein)
	look.Place(gtx, image.Rect(0, size.Y-foot, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return look.MiddleLeft(gtx, gtx.Dp(th.Sp.S1), foot, func(gtx layout.Context) layout.Dimensions {
			return l.fresh.Layout(gtx, th.Theme)
		})
	})
	// the dreams are a filter of their own at the foot's end, there while one exists
	if dreams || l.dreams {
		l.dreamsChip.Kind, l.dreamsChip.Small, l.dreamsChip.Icon, l.dreamsChip.Label = kit.PlaqueQuiet, true, look.Icon.Dreams, i18n.T("Dreams")
		if l.dreams {
			l.dreamsChip.Kind = kit.PlaqueTonal
		}
		if l.dreamsChip.Clicked(gtx) {
			l.dreams = !l.dreams
		}
		chip, chipDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return l.dreamsChip.Layout(gtx, th.Theme) })
		place(gtx, image.Pt(size.X-pad-chipDims.Size.X, size.Y-foot+(foot-chipDims.Size.Y)/2), chip)
	}
	return look.ListDimensions{Dimensions: layout.Dimensions{Size: size}}
}

// layoutRow is one bot: its picture with its state's badge, its name, its
// harness and folder, and at the end what it needs, its step or its next run.
func (l *botList) layoutRow(gtx layout.Context, e *env.Env, s *state, snap conn.BotsSnapshot, bot wire.BotSummary, selected bool) layout.Dimensions {
	th := e.Theme
	r := l.rows.get(bot.ID)
	if r.click.Clicked(gtx) {
		if bot.State == wire.BotStateDeleted {
			call(e, wire.OpBotRestore, wire.IDArgs{ID: bot.ID}, new(wire.Bot), func(err error) {
				if err == nil {
					e.Notify(i18n.Tf("%s is back.", bot.Name))
				} else {
					e.Report(err)
				}
			})
		} else {
			openBot(e, bot.ID, s.place.View)
		}
	}
	if r.menuAsked() && bot.State != wire.BotStateDeleted {
		s.dialogs.botMenu(e, s, bot, e.Overlays.Pointer())
	}
	width := gtx.Constraints.Max.X
	height := gtx.Dp(56)
	title, quiet := look.RowInk(th, selected)
	return r.layout(gtx, th, bot.Name, selected, func(gtx layout.Context) layout.Dimensions {
		pad := gtx.Dp(th.Sp.S2)
		side := gtx.Dp(botRowSide)
		offset := op.Offset(image.Pt(pad, (height-side)/2)).Push(gtx.Ops)
		avatarTile(gtx, th, bot.Avatar, bot.State, side)
		offset.Pop()
		trail, tone := l.trail(gtx, e, snap, bot)
		trailCall, trailDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			ink := th.R.Fg3
			if toneInk, ok := look.ToneInk(th, tone); ok && tone != 0 {
				ink = toneInk
			}
			return kit.RawText(th.Theme, th.T.Caption, ink, trail)(gtx)
		})
		place(gtx, image.Pt(width-pad-trailDims.Size.X, (height-trailDims.Size.Y)/2), trailCall)
		text := pad + side + gtx.Dp(th.Sp.S3)
		room := max(0, width-text-pad-trailDims.Size.X-gtx.Dp(th.Sp.S2))
		nameCall, nameDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return kit.Label{Style: th.T.Row, Color: title, MaxLines: 1}.Layout(gtx, th.Theme, bot.Name)
		})
		line := facts(e, bot.Bot)
		if phase := dreamPhase(snap, bot.ID); phase != "" {
			line = i18n.Tf("Dream · %s", phaseWord(phase))
		} else if bot.HiredBy != "" {
			line = i18n.Tf("Hired by %s", botName(snap, bot.HiredBy))
		}
		factCall, factDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th.Theme, line)
		})
		y := (height - nameDims.Size.Y - factDims.Size.Y) / 2
		place(gtx, image.Pt(text, y), nameCall)
		place(gtx, image.Pt(text, y+nameDims.Size.Y), factCall)
		return layout.Dimensions{Size: image.Pt(width, height)}
	})
}

// trail is what a row says at its end: Needs you, the step it works on,
// Paused, or when it runs next.
func (l *botList) trail(gtx layout.Context, e *env.Env, snap conn.BotsSnapshot, bot wire.BotSummary) (string, palette.Tone) {
	switch bot.State {
	case wire.BotStateNeedsYou:
		return i18n.T("Needs you"), palette.Attention
	case wire.BotStateWorking:
		for _, r := range snap.Runs {
			if r.Bot == bot.ID && r.Status == wire.BotRunRunning {
				return i18n.Tf("step %d", max(1, r.Turns)), palette.Becoming
			}
		}
		return i18n.T("Working"), palette.Becoming
	case wire.BotStatePaused:
		return i18n.T("Paused"), palette.Idle
	case wire.BotStateDeleted:
		return i18n.T("Restore"), palette.Idle
	}
	if bot.NextRun != nil {
		return nextShort(gtx.Now, *bot.NextRun), palette.Idle
	}
	return "", palette.Idle
}

// nextShort is a next run as a row says it: the time today, else the day
// and the time.
func nextShort(now, at time.Time) string {
	local, today := at.Local(), now.Local()
	if local.YearDay() == today.YearDay() && local.Year() == today.Year() {
		return local.Format("15:04")
	}
	return local.Format("Mon 15:04")
}
