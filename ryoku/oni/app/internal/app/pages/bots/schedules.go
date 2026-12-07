package bots

import (
	"encoding/json"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

// the schedule list's filters, as its segmented control lists them
const (
	schedAll = iota
	schedSoon
	schedFailing
	schedOff
)

// when a schedule fires, as the editor's segmented control lists it
const (
	whenRepeat = iota
	whenOnce
	whenEvent
)

// presets of a repeating schedule
const (
	presetHourly = iota
	presetDaily
	presetWeekdays
	presetWeekly
	presetCustom
)

// the list beside the editor in a bot's Schedules tab
const scheduleListWidth = 300

// schedules is every schedule of every bot, or one bot's, as a list with a
// switch on each row and a sentence field that makes one, beside the editor
// of the one open.
type schedules struct {
	// the list
	sentence look.MultiLine
	create   kit.Plaque
	forBot   look.Select
	forBotID string
	filter   kit.Segmented
	scroll   look.Scroller
	rows     rows
	switches map[string]*kit.Toggle
	fresh    kit.Plaque

	// the open schedule, or a new one for createBot
	bot, id   string
	creating  bool
	createBot string
	loaded    string
	editor    editor
}

func (s *schedules) startNew(e *env.Env, bot string) {
	s.creating, s.createBot, s.bot, s.id = true, bot, "", ""
	s.editor.load(wire.BotSchedule{
		When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * 1-5"}, Missed: wire.BotMissedOnce, GraceMinutes: 30,
		Overlap: wire.BotOverlapSkip, RunsIn: wire.BotRunsInNew, Report: wire.BotReportChanged,
	})
	s.loaded = "\x00new"
}

func (s *schedules) open(bot, id string) {
	s.creating, s.bot, s.id = false, bot, id
}

func (s *schedules) close() { s.bot, s.id, s.creating, s.loaded = "", "", false, "" }

// key names a schedule of a bot.
func key(bot, id string) string { return bot + "/" + id }

// shows says whether a schedule stands under the list's filter.
func (s *schedules) shows(now time.Time, sch wire.BotScheduleOf) bool {
	switch s.filter.Selected {
	case schedSoon:
		return sch.Enabled && sch.NextRun != nil && sch.NextRun.Sub(now) < 24*time.Hour
	case schedFailing:
		return sch.Failures > 0
	case schedOff:
		return !sch.Enabled
	}
	return true
}

// layoutList is the sentence field, the filter and the schedules grouped
// by bot; bot names one bot's when it is set.
func (s *schedules) layoutList(gtx layout.Context, e *env.Env, st *state, bot string) look.ListDimensions {
	th := e.Theme
	snap := snapshot(e)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	pad := gtx.Dp(th.Sp.S2)
	y := 0
	put := func(w layout.Widget) {
		call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = size.X - 2*pad
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return w(gtx)
		})
		place(gtx, image.Pt(pad, y), call)
		y += dims.Size.Y + gtx.Dp(th.Sp.S3)
	}
	put(func(gtx layout.Context) layout.Dimensions { return s.layoutSentence(gtx, e, snap, bot) })
	s.filter.Labels = []string{i18n.T("All"), i18n.T("Soon"), i18n.T("Failing"), i18n.T("Off")}
	if index, ok := s.filter.Changed(); ok {
		s.filter.Selected = index
	}
	put(func(gtx layout.Context) layout.Dimensions { return s.filter.Layout(gtx, th.Theme) })

	type entry struct {
		head string
		sch  *wire.BotScheduleOf
	}
	var entries []entry
	last := ""
	for index := range snap.Schedules {
		sch := &snap.Schedules[index]
		if bot != "" && sch.Bot != bot || !s.shows(gtx.Now, *sch) {
			continue
		}
		if bot == "" && sch.Bot != last {
			entries = append(entries, entry{head: botName(snap, sch.Bot)})
			last = sch.Bot
		}
		entries = append(entries, entry{sch: sch})
	}
	open := key(s.bot, s.id)
	foot := 0
	if bot != "" {
		foot = gtx.Dp(listFoot)
	}
	look.Place(gtx, image.Rect(0, y, size.X, size.Y-foot), func(gtx layout.Context) layout.Dimensions {
		if len(entries) == 0 {
			return layout.Inset{Left: th.Sp.S3}.Layout(gtx, kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("No schedule stands here. Describe one above.")))
		}
		return s.scroll.Layout(gtx, th, len(entries), func(gtx layout.Context, index int) layout.Dimensions {
			en := entries[index]
			if en.sch == nil {
				return layout.Inset{Top: th.Sp.S3, Bottom: th.Sp.S1, Left: th.Sp.S3}.Layout(gtx, kit.RawText(th.Theme, th.T.Group, th.R.Fg3, strings.ToUpper(en.head)))
			}
			return s.layoutRow(gtx, e, st, *en.sch, key(en.sch.Bot, en.sch.ID) == open && !s.creating, bot != "")
		})
	})
	if bot != "" {
		s.fresh.Kind, s.fresh.Small, s.fresh.Icon, s.fresh.Label = kit.PlaqueQuiet, true, look.Icon.Add, i18n.T("New schedule")
		if s.fresh.Clicked(gtx) {
			s.startNew(e, bot)
		}
		look.FillRect(gtx, image.Rect(0, size.Y-foot, size.X, size.Y-foot+max(1, gtx.Dp(1))), th.R.Vein)
		look.Place(gtx, image.Rect(0, size.Y-foot, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
			return look.MiddleLeft(gtx, pad, foot, func(gtx layout.Context) layout.Dimensions { return s.fresh.Layout(gtx, th.Theme) })
		})
	}
	return look.ListDimensions{Dimensions: layout.Dimensions{Size: size}}
}

// layoutSentence is the field a schedule is described in, with the bot it
// is for when the list holds every bot's, and Create.
func (s *schedules) layoutSentence(gtx layout.Context, e *env.Env, snap snapOf, bot string) layout.Dimensions {
	th := e.Theme
	s.sentence.Placeholder, s.sentence.Lines, s.sentence.MaxLines = i18n.T("Describe it: every weekday at 9, check the mail and draft replies"), 2, 4
	s.create.Kind, s.create.Small, s.create.Label = kit.PlaqueGold, true, i18n.T("Create")
	target := bot
	var options []look.SelectOption
	var ids []string
	if bot == "" {
		for _, b := range snap.Bots {
			if b.State == wire.BotStateDeleted || b.HiredBy != "" {
				continue
			}
			ids = append(ids, b.ID)
			options = append(options, look.SelectOption{Label: b.Name})
		}
		if index, ok := s.forBot.Changed(); ok && index < len(ids) {
			s.forBotID = ids[index]
		}
		if !slices.Contains(ids, s.forBotID) && len(ids) > 0 {
			s.forBotID = ids[0]
		}
		target = s.forBotID
	}
	text := strings.TrimSpace(s.sentence.Text())
	if (s.create.Clicked(gtx) || s.sentence.Submitted(gtx)) && text != "" && target != "" {
		s.sentence.SetText("")
		s.fromSentence(e, snap, target, text)
	}
	return card(gtx, th, gtx.Dp(th.Sp.S2), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.sentence.Layout(gtx, th) }),
			vgap(th, th.Sp.S2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if bot != "" || len(options) == 0 {
							return layout.Dimensions{}
						}
						at := slices.Index(ids, s.forBotID)
						s.forBot.Form, s.forBot.Icon = look.SelectChip, look.Icon.Agents
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(170))
						return s.forBot.LayoutOptions(gtx, th, e.Overlays, options, max(at, 0))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if text == "" || target == "" {
							gtx = gtx.Disabled()
						}
						return s.create.Layout(gtx, th.Theme)
					}),
				)
			}),
		)
	})
}

// fromSentence makes a schedule, switched off, from what a sentence says,
// and offers to take it back; a sentence without a time it can be sure of
// opens the editor with the brief instead.
func (s *schedules) fromSentence(e *env.Env, snap snapOf, bot, text string) {
	got := hear(text)
	name := botName(snap, bot)
	if got.Cron == "" {
		s.startNew(e, bot)
		s.editor.title.SetText(got.Title)
		s.editor.brief.SetText(got.Brief)
		e.Notify(i18n.T("Say when it runs; a time is never guessed."))
		return
	}
	sch := wire.BotSchedule{
		Title: got.Title, Brief: got.Brief, When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: got.Cron},
		Missed: wire.BotMissedOnce, GraceMinutes: 30, Overlap: wire.BotOverlapSkip, RunsIn: wire.BotRunsInNew, Report: wire.BotReportChanged,
	}
	var made wire.BotSchedule
	call(e, wire.OpBotScheduleCreate, wire.BotSchedulePutArgs{ID: bot, Schedule: sch}, &made, func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		s.open(bot, made.ID)
		e.NotifyAction(i18n.Tf("%s took «%s» · %s. It is off until you switch it on.", name, made.Title, strings.ToLower(made.Sentence)), i18n.T("Undo"), func() {
			call(e, wire.OpBotScheduleDelete, wire.BotScheduleRef{ID: bot, Schedule: made.ID}, nil, func(err error) {
				if err == nil {
					s.close()
				} else {
					e.Report(err)
				}
			})
		})
	})
}

// layoutRow is one schedule: its name, when in words with when it runs
// next or how it fails, and its switch.
func (s *schedules) layoutRow(gtx layout.Context, e *env.Env, st *state, sch wire.BotScheduleOf, selected, inBot bool) layout.Dimensions {
	th := e.Theme
	k := key(sch.Bot, sch.ID)
	r := s.rows.get(k)
	if s.switches == nil {
		s.switches = map[string]*kit.Toggle{}
	}
	toggle := s.switches[k]
	if toggle == nil {
		toggle = &kit.Toggle{}
		s.switches[k] = toggle
	}
	if toggle.Changed() {
		next := sch.BotSchedule
		next.Enabled = toggle.Value
		call(e, wire.OpBotScheduleUpdate, wire.BotSchedulePutArgs{ID: sch.Bot, Schedule: next}, new(wire.BotSchedule), nil)
	} else {
		toggle.Value = sch.Enabled
	}
	if r.click.Clicked(gtx) {
		if inBot {
			s.open(sch.Bot, sch.ID)
		} else {
			open(e, env.BotsPlace{Tab: env.TabSchedules, Bot: sch.Bot, Schedule: sch.ID})
		}
	}
	if r.menuAsked() {
		s.rowMenu(e, st, sch)
	}
	width, height := gtx.Constraints.Max.X, gtx.Dp(52)
	title, quiet := look.RowInk(th, selected)
	return r.layout(gtx, th, sch.Title, selected, func(gtx layout.Context) layout.Dimensions {
		pad := gtx.Dp(th.Sp.S3)
		sw, swDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, i18n.Tf("%s on", sch.Title), func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, th.Theme) })
		})
		place(gtx, image.Pt(width-pad-swDims.Size.X, (height-swDims.Size.Y)/2), sw)
		room := max(0, width-2*pad-swDims.Size.X-gtx.Dp(th.Sp.S2))
		name, nameDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return kit.Label{Style: th.T.Row, Color: title, MaxLines: 1}.Layout(gtx, th.Theme, sch.Title)
		})
		line, lineDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return scheduleFacts(gtx, th, sch.BotSchedule, quiet)
		})
		top := (height - nameDims.Size.Y - lineDims.Size.Y) / 2
		place(gtx, image.Pt(pad, top), name)
		place(gtx, image.Pt(pad, top+nameDims.Size.Y), line)
		return layout.Dimensions{Size: image.Pt(width, height)}
	})
}

// scheduleFacts is a schedule's second line: when in words, then when it
// runs next or how it fails, said in words and not only in colour.
func scheduleFacts(gtx layout.Context, th *look.Theme, sch wire.BotSchedule, quiet colorOf) layout.Dimensions {
	when := sch.Sentence
	if when == "" {
		when = whenWords(sch.When)
	}
	switch {
	case sch.Failures > 0:
		return kit.Sentence(gtx, th.Theme, th.T.Caption, quiet, []kit.Span{
			{Text: when + "  ·  "},
			{Text: i18n.Tf("failed %d times", sch.Failures), Color: th.R.Stone(palette.Failed)},
		})
	case !sch.Enabled:
		return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th.Theme, i18n.Tf("%s · off", when))
	case sch.NextRun != nil:
		return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th.Theme, when+"  ·  "+look.Until(gtx.Now, *sch.NextRun))
	}
	return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th.Theme, when)
}

// whenWords says when a schedule fires without onid's sentence.
func whenWords(when wire.BotWhen) string {
	switch when.Kind {
	case wire.BotWhenOnce:
		return i18n.Tf("Once, %s", when.At.Local().Format("Mon 2 Jan 15:04"))
	case wire.BotWhenManual:
		return i18n.T("Only when you run it")
	case wire.BotWhenEvent:
		if when.Event != nil {
			return eventSentence(*when.Event)
		}
	}
	return when.Cron
}

// rowMenu offers what a schedule row can do: run now, switch, delete.
func (s *schedules) rowMenu(e *env.Env, st *state, sch wire.BotScheduleOf) {
	turn := kit.MenuItem{Icon: look.Icon.Pause, Label: i18n.T("Switch off")}
	if !sch.Enabled {
		turn = kit.MenuItem{Icon: look.Icon.Play, Label: i18n.T("Switch on")}
	}
	items := []kit.MenuItem{{Icon: look.Icon.Play, Label: i18n.T("Run now")}, turn, {Divider: true}, {Icon: look.Icon.Delete, Label: i18n.T("Delete"), Danger: true}}
	tag := &s.rows
	at := e.Overlays.Pointer()
	e.Overlays.Open(tag, image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
		dims := st.dialogs.menu.Layout(gtx, e.Theme.Theme, items)
		index, ok := st.dialogs.menu.Clicked(gtx)
		if !ok {
			return dims
		}
		e.Overlays.Close(tag)
		switch index {
		case 0:
			runSchedule(e, sch.Bot, sch.BotSchedule)
		case 1:
			next := sch.BotSchedule
			next.Enabled = !next.Enabled
			call(e, wire.OpBotScheduleUpdate, wire.BotSchedulePutArgs{ID: sch.Bot, Schedule: next}, new(wire.BotSchedule), nil)
		case 3:
			st.dialogs.dropSchedule(sch)
		}
		return dims
	})
}

// openSchedule is the schedule the editor shows: the one chosen, or the
// first the list holds.
func (s *schedules) openSchedule(snap snapOf, bot string) (wire.BotScheduleOf, bool) {
	var first *wire.BotScheduleOf
	for index := range snap.Schedules {
		sch := &snap.Schedules[index]
		if bot != "" && sch.Bot != bot {
			continue
		}
		if sch.Bot == s.bot && sch.ID == s.id {
			return *sch, true
		}
		if first == nil {
			first = sch
		}
	}
	if first == nil || s.id != "" && s.loaded != "" {
		return wire.BotScheduleOf{}, false
	}
	s.bot, s.id = first.Bot, first.ID
	return *first, true
}

// layoutEditor is the open schedule's editor, or the one being made.
func (s *schedules) layoutEditor(gtx layout.Context, e *env.Env, st *state) layout.Dimensions {
	return s.layoutEditorOf(gtx, e, st, "")
}

func (s *schedules) layoutEditorOf(gtx layout.Context, e *env.Env, st *state, bot string) layout.Dimensions {
	th := e.Theme
	snap := snapshot(e)
	if s.creating && (bot == "" || s.createBot == bot) {
		return s.editor.layout(gtx, e, st, s, wire.BotScheduleOf{Bot: s.createBot}, true)
	}
	sch, ok := s.openSchedule(snap, bot)
	if !ok {
		s.close()
		return kit.Empty{Icon: look.Icon.Schedule, Title: i18n.T("No schedule open"),
			Body: i18n.T("A schedule gives a bot its brief on a clock, once, or when something happens. It stays off until you switch it on.")}.Layout(gtx, th.Theme)
	}
	k := key(sch.Bot, sch.ID)
	if s.loaded != k {
		s.loaded = k
		s.editor.load(sch.BotSchedule)
	}
	return s.editor.layout(gtx, e, st, s, sch, false)
}

// layoutBot is a bot's Schedules tab: its list beside the editor.
func (s *schedules) layoutBot(gtx layout.Context, e *env.Env, st *state, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	if s.bot != bot.ID && s.createBot != bot.ID {
		s.close()
	}
	width := min(gtx.Dp(scheduleListWidth), size.X*2/5)
	look.Place(gtx, image.Rect(0, gtx.Dp(th.Sp.S3), width, size.Y), func(gtx layout.Context) layout.Dimensions {
		return s.layoutList(gtx, e, st, bot.ID).Dimensions
	})
	hair := max(1, gtx.Dp(1))
	look.FillRect(gtx, image.Rect(width, 0, width+hair, size.Y), th.R.Vein)
	look.Place(gtx, image.Rect(width+hair, 0, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return s.layoutEditorOf(gtx, e, st, bot.ID)
	})
	return layout.Dimensions{Size: size}
}

// editor is one schedule's form: what it does, when, what happens when the
// computer was away or the last run still goes, where it runs, what it
// reports, its Only if and its limits; the sentence on top always says what
// the form says.
type editor struct {
	scroll  look.Scroller
	title   kit.TextField
	brief   look.MultiLine
	when    kit.Segmented
	presets [5]kit.Plaque
	preset  int
	clock   kit.TextField
	days    [7]kit.Plaque
	dayOn   [7]bool
	cron    kit.TextField
	once    kit.TextField

	source   look.Select
	on       look.Select
	below    kit.TextField
	match    kit.TextField
	newHook  kit.Plaque
	eventSrc string
	eventOn  string

	away    look.Select
	overlap look.Select
	runsIn  kit.Segmented
	report  kit.Segmented
	onlyIf  kit.Disclosure
	limits  kit.Disclosure
	onlyIfH kit.Click
	limitsH kit.Click
	check   kit.TextField
	timeout kit.TextField
	enabled kit.Toggle

	runNow, del, discard, save kit.Plaque

	base wire.BotSchedule
	// preview is onid's word on the form's when, asked for again when it changes
	preview    wire.BotPreview
	previewFor string
	asking     bool
}

// awayChoices are what a missed run does, with how late it may still run.
var awayChoices = []struct {
	missed string
	grace  int
}{{wire.BotMissedSkip, 0}, {wire.BotMissedOnce, 30}, {wire.BotMissedOnce, 120}}

func (ed *editor) load(sch wire.BotSchedule) {
	ed.base = sch
	ed.title.SetText(sch.Title)
	ed.brief.SetText(sch.Brief)
	ed.enabled.Value = sch.Enabled
	ed.clock.SetText("09:00")
	ed.cron.SetText(sch.When.Cron)
	ed.once.SetText("")
	ed.dayOn = [7]bool{}
	ed.preset = presetCustom
	switch sch.When.Kind {
	case wire.BotWhenOnce:
		ed.when.Selected = whenOnce
		if !sch.When.At.IsZero() {
			ed.once.SetText(sch.When.At.Local().Format("2006-01-02 15:04"))
		}
	case wire.BotWhenEvent:
		ed.when.Selected = whenEvent
		if ev := sch.When.Event; ev != nil {
			ed.eventSrc, ed.eventOn = ev.Source, ev.On
			ed.below.SetText("")
			if ev.Below > 0 {
				ed.below.SetText(strconv.Itoa(ev.Below))
			}
			ed.match.SetText(ev.Match)
		}
	default:
		ed.when.Selected = whenRepeat
		ed.readCron(sch.When.Cron)
	}
	if ed.eventSrc == "" {
		ed.eventSrc = wire.BotEventWebhook
	}
	ed.check.SetText("")
	ed.timeout.SetText("")
	if sch.Precheck != nil {
		ed.check.SetText(sch.Precheck.Command)
		if sch.Precheck.TimeoutS > 0 {
			ed.timeout.SetText(strconv.Itoa(sch.Precheck.TimeoutS))
		}
	}
	ed.runsIn.Selected = 0
	if sch.RunsIn == wire.BotRunsInChat {
		ed.runsIn.Selected = 1
	}
	ed.report.Selected = map[string]int{wire.BotReportInbox: 0, wire.BotReportChanged: 1, wire.BotReportFiles: 2}[sch.Report]
	ed.previewFor = ""
}

// readCron fills the preset, the time and the days from five fields the
// form can say; anything else stays Custom.
func (ed *editor) readCron(expr string) {
	f := strings.Fields(expr)
	if len(f) != 5 || f[2] != "*" || f[3] != "*" {
		return
	}
	minute, err := strconv.Atoi(f[0])
	if err != nil {
		return
	}
	if f[1] == "*" && f[4] == "*" {
		ed.preset = presetHourly
		ed.clock.SetText(fmt.Sprintf("00:%02d", minute))
		return
	}
	hour, err := strconv.Atoi(f[1])
	if err != nil {
		return
	}
	ed.clock.SetText(fmt.Sprintf("%02d:%02d", hour, minute))
	switch f[4] {
	case "*":
		ed.preset = presetDaily
		ed.dayOn = [7]bool{true, true, true, true, true, true, true}
		return
	case "1-5":
		ed.preset = presetWeekdays
		ed.dayOn = [7]bool{false, true, true, true, true, true, false}
		return
	}
	for _, part := range strings.Split(f[4], ",") {
		day, err := strconv.Atoi(part)
		if err != nil || day < 0 || day > 7 {
			ed.dayOn = [7]bool{}
			return
		}
		ed.dayOn[day%7] = true
	}
	ed.preset = presetWeekly
}

// clockParts reads HH:MM.
func (ed *editor) clockParts() (int, int, bool) {
	h, m, ok := strings.Cut(strings.TrimSpace(ed.clock.Text()), ":")
	hour, errH := strconv.Atoi(h)
	minute, errM := strconv.Atoi(m)
	if !ok || errH != nil || errM != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

// whenOf is the form's when.
func (ed *editor) whenOf() wire.BotWhen {
	switch ed.when.Selected {
	case whenOnce:
		at, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(ed.once.Text()), time.Local)
		if err != nil {
			return wire.BotWhen{Kind: wire.BotWhenOnce}
		}
		return wire.BotWhen{Kind: wire.BotWhenOnce, At: at}
	case whenEvent:
		ev := &wire.BotEvent{Source: ed.eventSrc, On: ed.eventOn, Match: strings.TrimSpace(ed.match.Text())}
		if base := ed.base.When.Event; base != nil && base.Source == ev.Source {
			ev.Hook, ev.URL, ev.SecretHash = base.Hook, base.URL, base.SecretHash
		}
		if below, err := strconv.Atoi(strings.TrimSpace(ed.below.Text())); err == nil {
			ev.Below = below
		}
		if ev.Source == wire.BotEventWebhook {
			ev.On = ""
		} else {
			ev.Match = ""
		}
		return wire.BotWhen{Kind: wire.BotWhenEvent, Event: ev}
	}
	if ed.preset == presetCustom {
		return wire.BotWhen{Kind: wire.BotWhenCron, Cron: strings.Join(strings.Fields(ed.cron.Text()), " ")}
	}
	hour, minute, ok := ed.clockParts()
	if !ok {
		return wire.BotWhen{Kind: wire.BotWhenCron, Cron: ""}
	}
	switch ed.preset {
	case presetHourly:
		return wire.BotWhen{Kind: wire.BotWhenCron, Cron: fmt.Sprintf("%d * * * *", minute)}
	case presetDaily:
		return wire.BotWhen{Kind: wire.BotWhenCron, Cron: fmt.Sprintf("%d %d * * *", minute, hour)}
	case presetWeekdays:
		return wire.BotWhen{Kind: wire.BotWhenCron, Cron: fmt.Sprintf("%d %d * * 1-5", minute, hour)}
	}
	var days []string
	for day, on := range ed.dayOn {
		if on {
			days = append(days, strconv.Itoa(day))
		}
	}
	if len(days) == 0 {
		days = []string{"1"}
	}
	return wire.BotWhen{Kind: wire.BotWhenCron, Cron: fmt.Sprintf("%d %d * * %s", minute, hour, strings.Join(days, ","))}
}

// value is the schedule the form says.
func (ed *editor) value() wire.BotSchedule {
	sch := ed.base
	sch.Title = strings.TrimSpace(ed.title.Text())
	sch.Brief = strings.TrimSpace(ed.brief.Text())
	sch.When = ed.whenOf()
	sch.Enabled = ed.enabled.Value
	choice := awayChoices[min(ed.awayAt(), len(awayChoices)-1)]
	sch.Missed, sch.GraceMinutes = choice.missed, choice.grace
	sch.RunsIn = [...]string{wire.BotRunsInNew, wire.BotRunsInChat}[ed.runsIn.Selected]
	sch.Report = [...]string{wire.BotReportInbox, wire.BotReportChanged, wire.BotReportFiles}[ed.report.Selected]
	sch.Precheck = nil
	if command := strings.TrimSpace(ed.check.Text()); command != "" {
		timeout, _ := strconv.Atoi(strings.TrimSpace(ed.timeout.Text()))
		sch.Precheck = &wire.BotPrecheck{Command: command, TimeoutS: timeout}
	}
	return sch
}

// awayAt is the away choice the form stands on.
func (ed *editor) awayAt() int {
	for index, choice := range awayChoices {
		if choice.missed == ed.base.Missed && (choice.grace == ed.base.GraceMinutes || choice.missed == wire.BotMissedSkip) {
			return index
		}
	}
	return 1
}

// dirty says the form differs from the schedule it was read from.
func (ed *editor) dirty() bool {
	a, _ := json.Marshal(ed.value())
	b, _ := json.Marshal(ed.base)
	return string(a) != string(b)
}

// askPreview asks onid what the form's when means, once for each when.
func (ed *editor) askPreview(e *env.Env, when wire.BotWhen) {
	raw, _ := json.Marshal(when)
	if string(raw) == ed.previewFor || ed.asking {
		return
	}
	ed.previewFor, ed.asking = string(raw), true
	var out wire.BotPreview
	call(e, wire.OpBotSchedulePreview, wire.BotPreviewArgs{When: when}, &out, func(err error) {
		ed.asking = false
		if err != nil {
			out = wire.BotPreview{Error: err.Error()}
		}
		ed.preview = out
	})
}

func (ed *editor) layout(gtx layout.Context, e *env.Env, st *state, s *schedules, sch wire.BotScheduleOf, creating bool) layout.Dimensions {
	th := e.Theme
	snap := snapshot(e)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	pad := gutter(gtx, th)
	bot := sch.Bot
	botTitle := botName(snap, bot)

	ed.handleWhen(gtx)
	when := ed.whenOf()
	ed.askPreview(e, when)
	value := ed.value()

	ed.runNow.Kind, ed.runNow.Small, ed.runNow.Icon, ed.runNow.Label = kit.PlaqueLine, true, look.Icon.Play, i18n.T("Run now")
	ed.del.Kind, ed.del.Small, ed.del.Label = kit.PlaqueQuiet, true, i18n.T("Delete")
	ed.discard.Kind, ed.discard.Small, ed.discard.Label = kit.PlaqueQuiet, true, i18n.T("Discard")
	ed.save.Kind, ed.save.Small, ed.save.Label = kit.PlaqueGold, true, i18n.T("Save")
	if creating {
		ed.save.Label = i18n.T("Create")
	}
	if ed.runNow.Clicked(gtx) && !creating {
		runSchedule(e, bot, sch.BotSchedule)
	}
	if ed.del.Clicked(gtx) {
		if creating {
			s.close()
		} else {
			st.dialogs.dropSchedule(sch)
		}
	}
	if ed.discard.Clicked(gtx) {
		if creating {
			s.close()
		} else {
			ed.load(sch.BotSchedule)
		}
	}
	if ed.save.Clicked(gtx) {
		ed.saveTo(e, st, s, bot, value, creating)
	}
	if ed.newHook.Clicked(gtx) && !creating {
		var hook wire.BotHookSecret
		call(e, wire.OpBotScheduleSecret, wire.BotScheduleRef{ID: bot, Schedule: sch.ID}, &hook, func(err error) {
			if err != nil {
				e.Report(err)
				return
			}
			st.dialogs.showSecret(hook)
		})
	}

	// the head: its name, its bot and its last run, Run now, its switch
	headH := gtx.Dp(64)
	ed.title.SingleLine, ed.title.Placeholder = true, i18n.T("Name it")
	look.Place(gtx, image.Rect(pad, 0, size.X-pad, headH), func(gtx layout.Context) layout.Dimensions {
		last := i18n.T("never run")
		if sch.LastStatus != "" {
			word, _, _ := runWord(wire.BotRun{Status: sch.LastStatus})
			last = i18n.Tf("last run %s", strings.ToLower(word))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ed.title.Label = ""
						return ed.title.Layout(gtx, th.Theme)
					}),
					layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, botTitle+" · "+last)),
				)
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("On"))),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return look.Named(gtx, i18n.T("On"), func(gtx layout.Context) layout.Dimensions { return ed.enabled.Layout(gtx, th.Theme) })
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if creating {
					return layout.Dimensions{}
				}
				return ed.runNow.Layout(gtx, th.Theme)
			}),
		)
	})
	foot := gtx.Dp(52)
	blocks := ed.blocks(gtx, e, value, botTitle, creating)
	look.Place(gtx, image.Rect(0, headH, size.X, size.Y-foot), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		return ed.scroll.Layout(gtx, th, len(blocks), func(gtx layout.Context, index int) layout.Dimensions {
			return layout.Inset{Left: unitOf(pad, gtx), Right: unitOf(pad, gtx), Top: th.Sp.S3}.Layout(gtx, blocks[index])
		})
	})
	look.FillRect(gtx, image.Rect(0, size.Y-foot, size.X, size.Y-foot+max(1, gtx.Dp(1))), th.R.Vein)
	look.Place(gtx, image.Rect(pad, size.Y-foot, size.X-pad, size.Y), func(gtx layout.Context) layout.Dimensions {
		dirty := creating || ed.dirty()
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ed.del.Layout(gtx, th.Theme) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !dirty {
					gtx = gtx.Disabled()
				}
				return ed.discard.Layout(gtx, th.Theme)
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !dirty || value.Title == "" || ed.preview.Error != "" {
					gtx = gtx.Disabled()
				}
				return ed.save.Layout(gtx, th.Theme)
			}),
		)
	})
	return layout.Dimensions{Size: size}
}

// saveTo writes the form: a new schedule for bot, or the one it shows.
func (ed *editor) saveTo(e *env.Env, st *state, s *schedules, bot string, value wire.BotSchedule, creating bool) {
	op := wire.OpBotScheduleUpdate
	if creating {
		op = wire.OpBotScheduleCreate
	}
	var saved wire.BotSchedule
	call(e, op, wire.BotSchedulePutArgs{ID: bot, Schedule: value}, &saved, func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		s.creating = false
		s.open(bot, saved.ID)
		s.loaded = key(bot, saved.ID)
		ed.load(saved)
		if ev := saved.When.Event; ev != nil && ev.Secret != "" {
			// the one time Oni says the secret: a webhook made or moved
			st.dialogs.showSecret(wire.BotHookSecret{URL: ev.URL, Header: wire.BotHookHeader, Secret: ev.Secret})
		} else if creating {
			e.Notify(i18n.Tf("«%s» is made.", saved.Title))
		}
	})
}

// handleWhen takes the presses on the when controls.
func (ed *editor) handleWhen(gtx layout.Context) {
	if index, ok := ed.when.Changed(); ok {
		ed.when.Selected = index
	}
	for index := range ed.presets {
		if !ed.presets[index].Clicked(gtx) {
			continue
		}
		ed.preset = index
		switch index {
		case presetDaily:
			ed.dayOn = [7]bool{true, true, true, true, true, true, true}
		case presetWeekdays:
			ed.dayOn = [7]bool{false, true, true, true, true, true, false}
		case presetWeekly:
			if ed.dayOn == [7]bool{} || ed.dayOn == [7]bool{true, true, true, true, true, true, true} {
				ed.dayOn = [7]bool{false, true}
			}
		case presetCustom:
			if strings.TrimSpace(ed.cron.Text()) == "" {
				ed.cron.SetText(ed.whenOfPreset())
			}
		}
	}
	for day := range ed.days {
		if ed.days[day].Clicked(gtx) {
			ed.dayOn[day] = !ed.dayOn[day]
			ed.preset = presetWeekly
			if ed.dayOn == [7]bool{true, true, true, true, true, true, true} {
				ed.preset = presetDaily
			} else if ed.dayOn == [7]bool{false, true, true, true, true, true, false} {
				ed.preset = presetWeekdays
			}
		}
	}
}

// whenOfPreset is the cron a preset gives, for Custom to start from.
func (ed *editor) whenOfPreset() string {
	preset := ed.preset
	ed.preset = presetWeekly
	defer func() { ed.preset = preset }()
	return ed.whenOf().Cron
}

// blocks are the editor's sections under its head, in the order the
// mockup sets them.
func (ed *editor) blocks(gtx layout.Context, e *env.Env, value wire.BotSchedule, bot string, creating bool) []layout.Widget {
	th := e.Theme
	ed.brief.Placeholder, ed.brief.Lines = i18n.T("Check the inbox, draft replies, and tell me only when something needs an answer."), 2
	blocks := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return ed.layoutSentence(gtx, e, value, bot) },
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("What should it do?"), "") }),
				vgap(th, th.Sp.S1),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ed.brief.Layout(gtx, th) }),
			)
		},
		func(gtx layout.Context) layout.Dimensions { return ed.layoutWhen(gtx, e, creating) },
		func(gtx layout.Context) layout.Dimensions { return ed.layoutPolicies(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return ed.layoutWhere(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return ed.layoutMore(gtx, e, bot) },
	}
	return blocks
}

// layoutSentence is the card that says the form in words, with the next
// five fires: always the truth of the form.
func (ed *editor) layoutSentence(gtx layout.Context, e *env.Env, value wire.BotSchedule, bot string) layout.Dimensions {
	th := e.Theme
	line, next := "", ""
	switch {
	case ed.preview.Error != "":
		line = ed.preview.Error
	case ed.preview.Sentence != "":
		name := value.Title
		if name == "" {
			name = i18n.T("this schedule")
		}
		line = i18n.Tf("%s will run «%s» %s.", bot, name, lowerFirst(ed.preview.Sentence))
		if !value.Enabled {
			line += " " + i18n.T("It is off until you switch it on.")
		}
		var at []string
		for _, t := range ed.preview.Next {
			at = append(at, t.Local().Format("Mon 15:04"))
		}
		if len(at) > 0 {
			next = i18n.Tf("Next: %s", strings.Join(at, ", "))
		}
	default:
		line = i18n.T("Reading when it runs…")
	}
	tone := palette.Attention
	if ed.preview.Error != "" {
		tone = palette.Failed
	}
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S4)
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width - 2*pad - gtx.Dp(28)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Text(th.Theme, th.T.Row, th.R.Fg, line)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if next == "" {
					return layout.Dimensions{}
				}
				return kit.Text(th.Theme, th.T.Caption, th.R.Fg2, next)(gtx)
			}),
		)
	})
	height := dims.Size.Y + 2*gtx.Dp(th.Sp.S3)
	kit.Fill(gtx, th.Theme, image.Rect(0, 0, width, height), gtx.Dp(th.Cut.Mid), th.R.MineralField(tone))
	look.PlaceIcon(gtx, look.Icon.Schedule, image.Pt(pad, gtx.Dp(th.Sp.S3)), 18, th.R.Stone(tone))
	place(gtx, image.Pt(pad+gtx.Dp(28), gtx.Dp(th.Sp.S3)), call)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutWhen is Repeat, Once or On an event, and what each needs.
func (ed *editor) layoutWhen(gtx layout.Context, e *env.Env, creating bool) layout.Dimensions {
	th := e.Theme
	ed.when.Labels = []string{i18n.T("Repeat"), i18n.T("Once"), i18n.T("On an event")}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("When"), "") }),
		vgap(th, th.Sp.S1),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(360))
			return ed.when.Layout(gtx, th.Theme)
		}),
		vgap(th, th.Sp.S2),
	}
	switch ed.when.Selected {
	case whenOnce:
		ed.once.SingleLine, ed.once.Mono, ed.once.Label, ed.once.Placeholder = true, true, "", "2026-12-05 09:00"
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(240))
			return ed.once.Layout(gtx, th.Theme)
		}))
	case whenEvent:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ed.layoutEvent(gtx, e, creating) }))
	default:
		labels := []string{i18n.T("Hourly"), i18n.T("Daily"), i18n.T("Weekdays"), i18n.T("Weekly"), i18n.T("Custom")}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var row []layout.FlexChild
			for index := range ed.presets {
				index := index
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					p := &ed.presets[index]
					p.Small, p.Label, p.Kind = true, labels[index], kit.PlaqueLine
					if index == ed.preset {
						p.Kind = kit.PlaqueOn
					}
					return layout.Inset{Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return p.Layout(gtx, th.Theme) })
				}))
			}
			return layout.Flex{}.Layout(gtx, row...)
		}), vgap(th, th.Sp.S2))
		if ed.preset == presetCustom {
			ed.cron.SingleLine, ed.cron.Mono, ed.cron.Label = true, true, ""
			ed.cron.Help = i18n.T("Five fields: minute, hour, day of the month, month, day of the week. At most every 15 minutes.")
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ed.cron.Layout(gtx, th.Theme) }))
		} else {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ed.layoutClockDays(gtx, e) }))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutClockDays is the time, the day chips and the computer's zone.
func (ed *editor) layoutClockDays(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	ed.clock.SingleLine, ed.clock.Mono, ed.clock.Label = true, true, ""
	letters := []string{i18n.T("S"), i18n.T("M"), i18n.T("T"), i18n.T("W"), i18n.T("T"), i18n.T("F"), i18n.T("S")}
	names := []string{i18n.T("Sunday"), i18n.T("Monday"), i18n.T("Tuesday"), i18n.T("Wednesday"), i18n.T("Thursday"), i18n.T("Friday"), i18n.T("Saturday")}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Dp(96)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return ed.clock.Layout(gtx, th.Theme)
		}),
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
	}
	if ed.preset != presetHourly {
		// Monday first, as the mockup sets the week
		for _, day := range []int{1, 2, 3, 4, 5, 6, 0} {
			day := day
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p := &ed.days[day]
				p.Small, p.Label, p.Kind = true, letters[day], kit.PlaqueLine
				if ed.dayOn[day] {
					p.Kind = kit.PlaqueOn
				}
				_ = names
				return layout.Inset{Right: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return p.Layout(gtx, th.Theme) })
			}))
		}
	} else {
		children = append(children, layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("at this minute past every hour"))))
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
		layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, zoneName())),
	)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// layoutEvent is what starts an event schedule: a webhook, or a change on
// this computer the shell sees.
func (ed *editor) layoutEvent(gtx layout.Context, e *env.Env, creating bool) layout.Dimensions {
	th := e.Theme
	sources := []string{wire.BotEventWebhook, wire.BotEventBattery, wire.BotEventNetwork, wire.BotEventUSB, wire.BotEventSession}
	at := max(slices.Index(sources, ed.eventSrc), 0)
	labels := make([]string, len(sources))
	for index, source := range sources {
		labels[index] = eventSourceWord(source)
	}
	if index, ok := ed.source.Changed(); ok && index < len(sources) {
		ed.eventSrc = sources[index]
		ed.eventOn = ""
	}
	ons := eventChanges(ed.eventSrc)
	if len(ons) > 0 && !slices.Contains(ons, ed.eventOn) {
		ed.eventOn = ons[0]
	}
	onLabels := make([]string, len(ons))
	for index, on := range ons {
		onLabels[index] = eventOnWord(on)
	}
	if index, ok := ed.on.Changed(); ok && index < len(ons) {
		ed.eventOn = ons[index]
	}
	ed.source.Form, ed.on.Form = look.SelectChip, look.SelectChip
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			row := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(200)
				return ed.source.Layout(gtx, th, e.Overlays, labels, at)
			})}
			if len(ons) > 0 {
				row = append(row, layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(200)
					return ed.on.Layout(gtx, th, e.Overlays, onLabels, max(slices.Index(ons, ed.eventOn), 0))
				}))
			}
			if ed.eventSrc == wire.BotEventBattery && ed.eventOn == wire.BotOnLow {
				ed.below.SingleLine, ed.below.Label, ed.below.Placeholder = true, "", strconv.Itoa(wire.BotLowDefault)
				row = append(row, layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("below"))),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = gtx.Dp(64)
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return ed.below.Layout(gtx, th.Theme)
					}),
					layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, " %")))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		}),
	}
	if ed.eventSrc == wire.BotEventWebhook {
		ed.match.SingleLine, ed.match.Mono, ed.match.Label = true, true, i18n.T("Only if the payload matches")
		ed.match.Placeholder, ed.match.Help = i18n.T("a regular expression, or empty for any call"), i18n.T("What the call sends goes into the run as data, marked untrusted.")
		ed.newHook.Kind, ed.newHook.Small, ed.newHook.Icon, ed.newHook.Label = kit.PlaqueTonal, true, look.Icon.Key, i18n.T("New secret")
		url := ""
		if ev := ed.base.When.Event; ev != nil {
			url = ev.URL
		}
		children = append(children, vgap(th, th.Sp.S2), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ed.match.Layout(gtx, th.Theme) }),
			vgap(th, th.Sp.S2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				words := i18n.T("Save it first; it then gets an address and a secret.")
				if url != "" {
					words = i18n.Tf("POST to %s with the secret in the %s header. Anyone with both can start it.", url, wire.BotHookHeader)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, kit.Text(th.Theme, th.T.Caption, th.R.Fg2, words)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if creating {
							gtx = gtx.Disabled()
						}
						return ed.newHook.Layout(gtx, th.Theme)
					}),
				)
			}))
	} else {
		children = append(children, vgap(th, th.Sp.S2), layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("At most one run every 15 minutes; events in between are dropped. Nothing is watched while no schedule waits on it."))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutPolicies are what happens when the computer was away, and when the
// last run is still going.
func (ed *editor) layoutPolicies(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	away := []string{i18n.T("Skip it"), i18n.T("Run once when I am back, within 30 min"), i18n.T("Run once when I am back, within 2 h")}
	overlap := []string{i18n.T("Skip this one"), i18n.T("Queue it")}
	if index, ok := ed.away.Changed(); ok && index < len(awayChoices) {
		ed.base.Missed, ed.base.GraceMinutes = awayChoices[index].missed, awayChoices[index].grace
	}
	if index, ok := ed.overlap.Changed(); ok {
		ed.base.Overlap = [...]string{wire.BotOverlapSkip, wire.BotOverlapQueue}[index]
	}
	overlapAt := 0
	if ed.base.Overlap == wire.BotOverlapQueue {
		overlapAt = 1
	}
	return twoColumns(gtx, th,
		func(gtx layout.Context) layout.Dimensions {
			return named(gtx, th, i18n.T("If I am away"), func(gtx layout.Context) layout.Dimensions {
				return ed.away.Layout(gtx, th, e.Overlays, away, ed.awayAt())
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return named(gtx, th, i18n.T("If the last run is still going"), func(gtx layout.Context) layout.Dimensions {
				return ed.overlap.Layout(gtx, th, e.Overlays, overlap, overlapAt)
			})
		})
}

// layoutWhere is where it runs and what it reports.
func (ed *editor) layoutWhere(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	ed.runsIn.Labels = []string{i18n.T("New chat each run"), i18n.T("The bot's chat")}
	ed.report.Labels = []string{i18n.T("Inbox"), i18n.T("If changed"), i18n.T("None")}
	if index, ok := ed.runsIn.Changed(); ok {
		ed.runsIn.Selected = index
	}
	if index, ok := ed.report.Changed(); ok {
		ed.report.Selected = index
	}
	return twoColumns(gtx, th,
		func(gtx layout.Context) layout.Dimensions {
			return named(gtx, th, i18n.T("Runs in"), func(gtx layout.Context) layout.Dimensions { return ed.runsIn.Layout(gtx, th.Theme) })
		},
		func(gtx layout.Context) layout.Dimensions {
			return named(gtx, th, i18n.T("Report"), func(gtx layout.Context) layout.Dimensions { return ed.report.Layout(gtx, th.Theme) })
		})
}

// layoutMore are Only if and Limits, closed because they rarely change.
func (ed *editor) layoutMore(gtx layout.Context, e *env.Env, botTitle string) layout.Dimensions {
	th := e.Theme
	if ed.onlyIfH.Clicked(gtx) {
		ed.onlyIf.Open = !ed.onlyIf.Open
	}
	if ed.limitsH.Clicked(gtx) {
		ed.limits.Open = !ed.limits.Open
	}
	ed.check.SingleLine, ed.check.Mono, ed.check.Label, ed.check.Placeholder = true, true, i18n.T("Command"), "test -s ~/Mail/inbox/new"
	ed.check.Help = i18n.T("Runs inside the bot's computer first; the run goes only when it exits 0. Run now skips it.")
	ed.timeout.SingleLine, ed.timeout.Label, ed.timeout.Placeholder = true, i18n.T("Seconds it may take"), "60"
	bot, _ := snapshot(e).Bot(ed.base.ID)
	_ = bot
	limits := i18n.T("A run keeps to the bot's limits of turns, minutes and tokens; they are set in its Settings.")
	head := func(click *kit.Click, open bool, title, note string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				glyph := look.Icon.ChevronRight
				if open {
					glyph = look.Icon.ExpandMore
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(look.IconWidget(glyph, 16, th.R.Fg2)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(kit.RawText(th.Theme, th.T.Row, th.R.Fg, title)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S4}.Layout),
					layout.Flexed(1, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, note)),
				)
			})
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head(&ed.onlyIfH, ed.onlyIf.Open, i18n.T("Only if"), i18n.T("Run a command first; skip the run when it fails"))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ed.onlyIf.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S2, Left: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Start}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return ed.check.Layout(gtx, th.Theme) }),
						layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Max.X = gtx.Dp(140)
							return ed.timeout.Layout(gtx, th.Theme)
						}),
					)
				})
			})
		}),
		vgap(th, th.Sp.S2),
		layout.Rigid(head(&ed.limitsH, ed.limits.Open, i18n.T("Limits"), i18n.Tf("%s's defaults", botTitle))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ed.limits.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S2, Left: th.Sp.S5}.Layout(gtx, kit.Text(th.Theme, th.T.Detail, th.R.Fg2, limits))
			})
		}),
		vgap(th, th.Sp.S4),
	)
}

// twoColumns stands two blocks side by side, or one under the other when
// the pane is narrow.
func twoColumns(gtx layout.Context, th *look.Theme, left, right layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	if width < gtx.Dp(520) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(left), vgap(th, th.Sp.S3), layout.Rigid(right))
	}
	gap := gtx.Dp(th.Sp.S4)
	half := (width - gap) / 2
	l, ld := measure(gtx, func(gtx layout.Context) layout.Dimensions { gtx.Constraints.Max.X = half; return left(gtx) })
	r, rd := measure(gtx, func(gtx layout.Context) layout.Dimensions { gtx.Constraints.Max.X = half; return right(gtx) })
	place(gtx, image.Point{}, l)
	place(gtx, image.Pt(half+gap, 0), r)
	return layout.Dimensions{Size: image.Pt(width, max(ld.Size.Y, rd.Size.Y))}
}

// named is a small head over a control.
func named(gtx layout.Context, th *look.Theme, title string, control layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, title, "") }),
		vgap(th, th.Sp.S1),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			// a control under a head fills its column, as the form's fields do
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return control(gtx)
		}),
	)
}

// eventSourceWord names what an event schedule listens to.
func eventSourceWord(source string) string {
	switch source {
	case wire.BotEventWebhook:
		return i18n.T("A webhook call")
	case wire.BotEventBattery:
		return i18n.T("The battery")
	case wire.BotEventNetwork:
		return i18n.T("The network")
	case wire.BotEventUSB:
		return i18n.T("A USB device")
	case wire.BotEventSession:
		return i18n.T("The session")
	}
	return source
}

// eventChanges are the changes a source can report.
func eventChanges(source string) []string {
	switch source {
	case wire.BotEventBattery:
		return []string{wire.BotOnPlugged, wire.BotOnUnplugged, wire.BotOnLow}
	case wire.BotEventNetwork:
		return []string{wire.BotOnOnline, wire.BotOnOffline}
	case wire.BotEventUSB:
		return []string{wire.BotOnAdded, wire.BotOnRemoved}
	case wire.BotEventSession:
		return []string{wire.BotOnLocked, wire.BotOnUnlocked, wire.BotOnLogin}
	}
	return nil
}

// eventOnWord names a change.
func eventOnWord(on string) string {
	switch on {
	case wire.BotOnPlugged:
		return i18n.T("is plugged in")
	case wire.BotOnUnplugged:
		return i18n.T("is unplugged")
	case wire.BotOnLow:
		return i18n.T("runs low")
	case wire.BotOnOnline:
		return i18n.T("comes online")
	case wire.BotOnOffline:
		return i18n.T("goes offline")
	case wire.BotOnAdded:
		return i18n.T("is plugged in")
	case wire.BotOnRemoved:
		return i18n.T("is removed")
	case wire.BotOnLocked:
		return i18n.T("is locked")
	case wire.BotOnUnlocked:
		return i18n.T("is unlocked")
	case wire.BotOnLogin:
		return i18n.T("starts at login")
	}
	return on
}

// eventSentence says an event schedule's when in words.
func eventSentence(ev wire.BotEvent) string {
	if ev.Source == wire.BotEventWebhook {
		return i18n.T("When its webhook is called")
	}
	return i18n.Tf("When %s %s", lowerFirst(eventSourceWord(ev.Source)), eventOnWord(ev.On))
}

// zoneName is the computer's time zone, which schedules run in.
func zoneName() string {
	if name := time.Local.String(); name != "" && name != "Local" {
		return name
	}
	name, _ := time.Now().Zone()
	return name
}

func lowerFirst(text string) string {
	if text == "" {
		return text
	}
	return strings.ToLower(text[:1]) + text[1:]
}

var _ = op.Offset
