package settings

import (
	"context"
	"slices"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/widgets"
	"ryoku/oni/wire"
)

// keepChoices are how long an ended run is kept; 0 keeps a bot's newest 500.
var keepChoices = []int{7, 30, 90, 365, 0}

// the modes and the notices a new bot may start with, in their controls' order
var (
	botModes   = []string{"read-only", "ask", "auto"}
	botNotices = []string{wire.BotNotifyAll, wire.BotNotifyNeeds, wire.BotNotifyNone}
)

// botsPanel is what every bot shares: whether they run at all, how many
// runs work at once, how long a run is kept, the paths no bot sees and what
// a new bot starts with. Each change replaces the whole and applies at once.
type botsPanel struct {
	paused, wake, capped kit.Toggle
	running              kit.Stepper
	keep                 look.Select
	hidden               widgets.PathList

	mode, notify kit.Segmented
	tokens       widgets.TokenStepper
	warn, hours  kit.Stepper

	// shown is what was last sent, drawn until onid's own settings are read again
	shown   wire.BotSettings
	sending bool
}

// botsBlocks are the Bots section: one group for how bots run, one for
// what a new bot starts with.
func (p *Page) botsBlocks(gtx layout.Context, e *env.Env, blocks []layout.Widget) []layout.Widget {
	bp := &p.bots
	bots := e.Client.Bots()
	snap := bots.Snapshot()
	if !snap.SettingsRead {
		th := e.Theme
		words := i18n.T("Oni does not answer, so what your bots share cannot be read now.")
		if snap.Live && !snap.Loaded {
			words = i18n.T("Reading your bots…")
		}
		return append(blocks, func(gtx layout.Context) layout.Dimensions {
			return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Bots")}, []look.Setting{{Title: words}})
		})
	}
	cur := snap.Settings
	if bp.sending {
		cur = bp.shown
	}
	send := func(next wire.BotSettings) {
		bp.shown, bp.sending = next, true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := bots.Call(ctx, wire.OpBotSettingsSet, next, new(wire.BotSettings))
			done := func() {
				bp.sending = false
				if err != nil {
					e.Report(err)
				}
			}
			if e.Post != nil {
				e.Post(done)
			} else {
				done()
			}
		}()
	}
	edit := func(change func(s *wire.BotSettings)) {
		next := cur
		next.Hidden = slices.Clone(cur.Hidden)
		change(&next)
		send(next)
		cur = next
	}
	return append(blocks,
		bp.runningGroup(gtx, e, cur, edit),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Theme.Sp.S5}.Layout(gtx, bp.defaultsGroup(gtx, e, cur, edit))
		},
	)
}

// runningGroup is whether bots run, how many runs at once, how long ended
// runs stay and the paths every bot sees as empty.
func (bp *botsPanel) runningGroup(gtx layout.Context, e *env.Env, cur wire.BotSettings, edit func(func(*wire.BotSettings))) layout.Widget {
	th := e.Theme
	if bp.paused.Changed() {
		on := bp.paused.Value
		edit(func(s *wire.BotSettings) { s.Paused = on })
	}
	bp.paused.Value = cur.Paused
	if bp.wake.Changed() {
		on := bp.wake.Value
		edit(func(s *wire.BotSettings) { s.Wake = on })
	}
	bp.wake.Value = cur.Wake
	bp.running.Min, bp.running.Max, bp.running.Step, bp.running.Unit = 1, wire.BotMaxRunningMax, 1, i18n.T("at once")
	if bp.running.Changed() {
		n := bp.running.Value
		edit(func(s *wire.BotSettings) { s.MaxRunning = n })
	}
	bp.running.Value = cur.MaxRunning
	keepAt := slices.Index(keepChoices, cur.KeepDays)
	options := make([]look.SelectOption, 0, len(keepChoices)+1)
	for _, days := range keepChoices {
		options = append(options, look.SelectOption{Label: keepWords(days)})
	}
	if keepAt < 0 {
		// a value set elsewhere stands as its own choice
		options = append(options, look.SelectOption{Label: keepWords(cur.KeepDays)})
		keepAt = len(options) - 1
	}
	if index, changed := bp.keep.Changed(); changed && index != keepAt && index < len(keepChoices) {
		days := keepChoices[index]
		edit(func(s *wire.BotSettings) { s.KeepDays = days })
		keepAt = index
	}
	if list, changed := bp.hidden.Changed(); changed {
		edit(func(s *wire.BotSettings) { s.Hidden = list })
	}
	bp.hidden.Title, bp.hidden.Placeholder = i18n.T("A path hidden from every bot"), i18n.T("~/Documents/private")
	paused := i18n.T("Off: each bot runs on its own schedules and events.")
	if cur.Paused {
		paused = i18n.T("No run starts, no schedule fires and no event is watched, whatever a bot's own switch says.")
	}
	wake := i18n.T("Oni starts for a bot's schedule or event even with Ryoni closed.")
	if !cur.Wake {
		wake = i18n.T("Bots run only while Oni runs for something else: nothing fires on its own.")
	}
	rows := []look.Setting{
		{Title: i18n.T("Pause every bot"), Detail: paused, Control: func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, i18n.T("Pause every bot"), func(gtx layout.Context) layout.Dimensions { return bp.paused.Layout(gtx, th.Theme) })
		}},
		{Title: i18n.T("Wake for bots"), Detail: wake, Control: func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, i18n.T("Wake for bots"), func(gtx layout.Context) layout.Dimensions { return bp.wake.Layout(gtx, th.Theme) })
		}},
		{Title: i18n.T("Runs at once"), Detail: i18n.T("Across every bot; a run over it waits its turn."),
			Control: func(gtx layout.Context) layout.Dimensions { return bp.running.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Keep ended runs"), Detail: i18n.T("This month's runs stay whatever it says, since its tokens count them."),
			Control: func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(selectWidth)
				bp.keep.Form, bp.keep.Label = look.SelectQuiet, i18n.T("Keep ended runs")
				return bp.keep.LayoutOptions(gtx, th, e.Overlays, options, keepAt)
			}},
		{Title: i18n.T("Hidden from every bot"), Detail: i18n.T("Every bot sees these as empty, beside its own hidden paths."),
			Control: func(gtx layout.Context) layout.Dimensions { return bp.hidden.Layout(gtx, e, cur.Hidden) }},
	}
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Bots")}, rows)
	}
}

// defaultsGroup is what a new bot starts with when its draft says nothing else.
func (bp *botsPanel) defaultsGroup(gtx layout.Context, e *env.Env, cur wire.BotSettings, edit func(func(*wire.BotSettings))) layout.Widget {
	th := e.Theme
	d := cur.Defaults
	bp.mode.Labels = []string{i18n.T("Read-only"), i18n.T("Ask"), i18n.T("Auto")}
	if index, changed := bp.mode.Changed(); changed && index < len(botModes) && botModes[index] != d.Mode {
		mode := botModes[index]
		edit(func(s *wire.BotSettings) { s.Defaults.Mode = mode })
		d.Mode = mode
	}
	bp.mode.Selected = max(0, slices.Index(botModes, d.Mode))
	bp.notify.Labels = []string{i18n.T("All"), i18n.T("Needs me"), i18n.T("None")}
	if index, changed := bp.notify.Changed(); changed && index < len(botNotices) && botNotices[index] != d.Notify {
		notify := botNotices[index]
		edit(func(s *wire.BotSettings) { s.Defaults.Notify = notify })
		d.Notify = notify
	}
	bp.notify.Selected = max(0, slices.Index(botNotices, d.Notify))
	if bp.capped.Changed() {
		on := bp.capped.Value
		edit(func(s *wire.BotSettings) {
			s.Defaults.MonthTokens = 0
			if on {
				s.Defaults.MonthTokens = 1_000_000
			}
		})
		if on {
			d.MonthTokens = 1_000_000
		} else {
			d.MonthTokens = 0
		}
	}
	bp.capped.Value = d.MonthTokens > 0
	if bp.tokens.Changed() {
		n := bp.tokens.Value
		edit(func(s *wire.BotSettings) { s.Defaults.MonthTokens = n })
		d.MonthTokens = n
	}
	bp.tokens.Value = d.MonthTokens
	bp.warn.Min, bp.warn.Max, bp.warn.Step, bp.warn.Unit = 50, 100, 5, "%"
	if bp.warn.Changed() {
		n := bp.warn.Value
		edit(func(s *wire.BotSettings) { s.Defaults.WarnPercent = n })
	}
	bp.warn.Value = d.WarnPercent
	bp.hours.Min, bp.hours.Max, bp.hours.Step, bp.hours.Unit = 1, 168, 1, i18n.T("hours")
	if bp.hours.Changed() {
		n := bp.hours.Value
		edit(func(s *wire.BotSettings) { s.Defaults.ApprovalHours = n })
	}
	bp.hours.Value = d.ApprovalHours
	tokens := i18n.T("No cap: a new bot spends what its runs need.")
	if d.MonthTokens > 0 {
		tokens = i18n.T("A new bot pauses itself at the cap.")
	}
	rows := []look.Setting{
		{Title: i18n.T("Access when you are away"), Detail: i18n.T("What a new bot's unattended runs may do without asking."),
			Control: func(gtx layout.Context) layout.Dimensions { return bp.mode.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Notifications"), Detail: i18n.T("What of a new bot reaches the desktop; everything waits in the Inbox."),
			Control: func(gtx layout.Context) layout.Dimensions { return bp.notify.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Tokens a month"), Detail: tokens, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if d.MonthTokens == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return bp.tokens.Layout(gtx, th) })
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return look.Named(gtx, i18n.T("Cap a new bot's tokens"), func(gtx layout.Context) layout.Dimensions { return bp.capped.Layout(gtx, th.Theme) })
				}),
			)
		}},
	}
	if d.MonthTokens > 0 {
		rows = append(rows, look.Setting{Title: i18n.T("Warn me at"), Detail: i18n.Tf("An Inbox card says so once a bot has used %d%% of its cap.", d.WarnPercent),
			Control: func(gtx layout.Context) layout.Dimensions { return bp.warn.Layout(gtx, th.Theme) }})
	}
	rows = append(rows, look.Setting{Title: i18n.T("A question waits"), Detail: i18n.T("Then it counts as no and the task stops, never as yes."),
		Control: func(gtx layout.Context) layout.Dimensions { return bp.hours.Layout(gtx, th.Theme) }})
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("A new bot starts with")}, rows)
	}
}

// keepWords says how long ended runs are kept.
func keepWords(days int) string {
	switch days {
	case 0:
		return i18n.T("A bot's newest 500")
	case 1:
		return i18n.T("1 day")
	case 365:
		return i18n.T("A year")
	}
	return i18n.Tf("%d days", days)
}
