// Package bots is the Bots destination: persistent, named agents on this
// computer with their own memory, computer, tasks and schedules. Its tabs
// are the bots (a list beside one bot's page), every schedule, and the runs
// ledger. Everything it shows is onid's, read through the app's bots
// mapping; it asks nothing of onid while Oni is off.
package bots

import (
	"context"
	"image"
	"image/color"
	"io"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/conn"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/wire"
)

// snapshot is onid's bots as last read; reading it keeps them followed.
func snapshot(e *env.Env) conn.BotsSnapshot { return e.Client.Bots().Snapshot() }

// call runs one bot op away from the frame and hands its error back on the
// window's goroutine.
func call(e *env.Env, op string, args, result any, done func(error)) {
	bots := e.Client.Bots()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := bots.Call(ctx, op, args, result)
		post := func() {
			if done != nil {
				done(err)
			} else if err != nil {
				e.Report(err)
			}
		}
		if e.Post != nil {
			e.Post(post)
		} else {
			post()
		}
	}()
}

// update changes one bot and says so only when it was refused.
func update(e *env.Env, args wire.BotUpdateArgs) {
	call(e, wire.OpBotUpdate, args, new(wire.Bot), nil)
}

func open(e *env.Env, place env.BotsPlace) {
	if place.Tab == "" {
		place.Tab = env.TabBots
	}
	e.NavigateBots(place)
}

func openBot(e *env.Env, bot, view string) {
	open(e, env.BotsPlace{Tab: env.TabBots, Bot: bot, View: view})
}

// botIcon is a bot's avatar glyph.
func botIcon(avatar string) *widget.Icon {
	switch avatar {
	case "mail":
		return look.Icon.Mail
	case "research":
		return look.Icon.Index
	case "watch":
		return look.Icon.Show
	case "care":
		return look.Icon.Tune
	case "news":
		return look.Icon.File
	case "notes":
		return look.Icon.Steps
	case "dream":
		return look.Icon.Dreams
	}
	return look.Icon.Agents
}

// avatars are what a bot's picture may be, in the order the picker shows them.
var avatars = []string{"", "mail", "research", "watch", "care", "news", "notes", "dream"}

// stateOf is a bot's state as a word, its tone and the glyph its badge
// carries; the word says it, never the colour alone.
func stateOf(state string) (string, palette.Tone, *widget.Icon) {
	switch state {
	case wire.BotStateNeedsYou:
		return i18n.T("Needs you"), palette.Attention, look.Icon.Ask
	case wire.BotStateWorking:
		return i18n.T("Working"), palette.Becoming, look.Icon.Play
	case wire.BotStatePaused:
		return i18n.T("Paused"), palette.Paused, look.Icon.Pause
	case wire.BotStateDeleted:
		return i18n.T("Deleted"), palette.Failed, look.Icon.Delete
	}
	return i18n.T("Idle"), palette.Idle, nil
}

// runWord is a run's result as a word, its tone and its glyph.
func runWord(r wire.BotRun) (string, palette.Tone, *widget.Icon) {
	switch r.Status {
	case wire.BotRunRunning:
		return i18n.T("Working"), palette.Becoming, look.Icon.Retry
	case wire.BotRunParked:
		return i18n.T("Needs you"), palette.Attention, look.Icon.Ask
	case wire.BotRunQueued:
		return i18n.T("Waits its turn"), palette.Idle, look.Icon.Temporary
	case wire.BotRunDone:
		return i18n.T("Done"), palette.Alive, look.Icon.Check
	case wire.BotRunQuiet:
		return i18n.T("Quiet"), palette.Idle, look.Icon.Pin
	case wire.BotRunSkipped:
		return i18n.T("Skipped"), palette.Idle, look.Icon.Forward
	case wire.BotRunBlocked:
		return i18n.T("Blocked"), palette.Failed, look.Icon.Lock
	case wire.BotRunFailed:
		return i18n.T("Failed"), palette.Failed, look.Icon.Error
	case wire.BotRunStopped:
		return i18n.T("Stopped"), palette.Paused, look.Icon.Stop
	}
	return r.Status, palette.Idle, nil
}

// taskWord is a task's status as a word and its tone.
func taskWord(status string) (string, palette.Tone) {
	switch status {
	case wire.BotTaskNeedsYou:
		return i18n.T("Needs you"), palette.Attention
	case wire.BotTaskWorking:
		return i18n.T("Working"), palette.Becoming
	case wire.BotTaskWaiting:
		return i18n.T("Waiting"), palette.Paused
	case wire.BotTaskReady:
		return i18n.T("Ready"), palette.Idle
	case wire.BotTaskDone:
		return i18n.T("Done"), palette.Alive
	case wire.BotTaskBlocked:
		return i18n.T("Blocked"), palette.Failed
	case wire.BotTaskStopped:
		return i18n.T("Stopped"), palette.Paused
	}
	return status, palette.Idle
}

// harnessName is a harness as the person knows it.
func harnessName(e *env.Env, id string) string {
	if chats := e.Client.Chats(); chats != nil {
		harnesses, _ := chats.Harnesses()
		for _, h := range harnesses {
			if h.ID == id && h.Name != "" {
				return h.Name
			}
		}
	}
	return id
}

// where is a bot's computer in a few words: its first folder, or this
// computer when it has none.
func where(bot wire.Bot) string {
	if len(bot.Folders) == 0 {
		return i18n.T("this computer")
	}
	return paths.Short(bot.Folders[0].Path)
}

// facts is a bot's second line: its harness and where it works.
func facts(e *env.Env, bot wire.Bot) string {
	return harnessName(e, bot.Harness) + " · " + where(bot)
}

// dayClock is a moment as a list's time column shows it: Today 09:00,
// Yest. 18:00, or the weekday.
func dayClock(now, at time.Time) string {
	local, today := at.Local(), now.Local()
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local) }
	days := int(day(local).Sub(day(today)).Hours() / 24)
	clock := local.Format("15:04")
	switch {
	case days == 0:
		return i18n.Tf("Today %s", clock)
	case days == -1:
		return i18n.Tf("Yest. %s", clock)
	case days == 1:
		return i18n.Tf("Tomorrow %s", clock)
	case days > -7 && days < 7:
		return local.Format("Mon") + " " + clock
	}
	return local.Format("2 Jan") + " " + clock
}

// took is how long a run took, short.
func took(r wire.BotRun) string {
	if r.Status == wire.BotRunRunning {
		return i18n.T("now")
	}
	d := time.Duration(r.Duration) * time.Millisecond
	switch {
	case d < time.Minute:
		return i18n.Tf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return i18n.Tf("%d m", int(d.Minutes()))
	}
	return i18n.Tf("%d h", int(d.Hours()))
}

// scheduleTitle is the name of a run's schedule, or how the run started.
func scheduleTitle(s conn.BotsSnapshot, r wire.BotRun) string {
	for _, sch := range s.Schedules {
		if sch.Bot == r.Bot && sch.ID == r.Schedule {
			return sch.Title
		}
	}
	if r.Report != nil && r.Report.Title != "" && r.Schedule == "" {
		return r.Report.Title
	}
	// a run without a schedule is named by the task it worked on
	if detail, ok := s.Detail(r.Bot); ok && r.Task != "" {
		for _, task := range detail.Tasks {
			if task.ID == r.Task && task.Title != "" {
				return task.Title
			}
		}
	}
	switch r.Trigger {
	case wire.BotTriggerManual:
		return i18n.T("Run now")
	case wire.BotTriggerHandoff:
		return i18n.T("Handed over")
	case wire.BotTriggerEvent:
		return i18n.T("An event")
	case wire.BotTriggerDream:
		return i18n.T("A dream")
	}
	return i18n.T("A run")
}

func botName(s conn.BotsSnapshot, id string) string {
	if bot, ok := s.Bot(id); ok {
		return bot.Name
	}
	return id
}

// firstLine is the first line of a text.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

func measure(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	gtx.Constraints.Min = image.Point{}
	record := op.Record(gtx.Ops)
	dims := w(gtx)
	return record.Stop(), dims
}

func place(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

// gutter is how far content stands in from the pane's sides.
func gutter(gtx layout.Context, th *look.Theme) int {
	if gtx.Constraints.Max.X >= gtx.Dp(600) {
		return gtx.Dp(look.PlaceBarInset)
	}
	return gtx.Dp(th.Sp.S4)
}

// avatarTile is a bot's picture with a small badge for its state: a
// question, work or a pause, never colour alone.
func avatarTile(gtx layout.Context, th *look.Theme, avatar, state string, side int) layout.Dimensions {
	bounds := image.Rect(0, 0, side, side)
	kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), th.R.Field)
	glyph := side * 11 / 20
	look.PlaceIcon(gtx, botIcon(avatar), image.Pt((side-glyph)/2, (side-glyph)/2), dpOf(gtx, glyph), th.R.Fg2)
	_, tone, badge := stateOf(state)
	if badge != nil && tone != palette.Idle {
		b := side * 9 / 20
		box := image.Rect(side-b+gtx.Dp(3), side-b+gtx.Dp(3), side+gtx.Dp(3), side+gtx.Dp(3))
		kit.Fill(gtx, th.Theme, box, b/2, th.R.MineralField(tone))
		kit.Stroke(gtx, th.Theme, box, b/2, max(1, gtx.Dp(1)), th.Planes().Card)
		inner := b * 2 / 3
		look.PlaceIcon(gtx, badge, image.Pt(box.Min.X+(b-inner)/2, box.Min.Y+(b-inner)/2), dpOf(gtx, inner), th.R.Stone(tone))
	}
	return layout.Dimensions{Size: bounds.Max}
}

// dpOf turns pixels back into dp for a helper that takes dp.
func dpOf(gtx layout.Context, px int) unitDp {
	if gtx.Metric.PxPerDp == 0 {
		return unitDp(px)
	}
	return unitDp(float32(px) / gtx.Metric.PxPerDp)
}

// rise is a spring that carries what arrives up into place: a new key
// starts it from below, and it stands still once it is there.
type rise struct {
	key    string
	spring anim.Spring
}

func (r *rise) layout(gtx layout.Context, key string, w layout.Widget) layout.Dimensions {
	if r.spring.Omega == 0 {
		r.spring.Omega, r.spring.Rest = 22, 0.002
	}
	if key != r.key {
		if r.key != "" && !anim.Reduced() {
			r.spring.Snap(1)
		}
		r.key = key
		r.spring.Set(0)
	}
	v := r.spring.Value(gtx)
	if v <= 0.001 {
		return w(gtx)
	}
	offset := op.Offset(image.Pt(0, int(float32(gtx.Dp(10))*v))).Push(gtx.Ops)
	dims := w(gtx)
	offset.Pop()
	return dims
}

// section is a small caps head over a block, with a quiet note after it.
func section(gtx layout.Context, th *look.Theme, title, note string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(kit.RawText(th.Theme, th.T.Group, th.R.Fg3, strings.ToUpper(title))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: th.Sp.S3}.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, note))
		}),
	)
}

// card is a plate on the pane: the card plane with its stroke.
func card(gtx layout.Context, th *look.Theme, pad int, w layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	record := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Constraints{Min: image.Pt(max(0, width-2*pad), 0), Max: image.Pt(max(0, width-2*pad), gtx.Constraints.Max.Y)}
	offset := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	dims := w(inner)
	offset.Pop()
	body := record.Stop()
	height := max(dims.Size.Y+2*pad, gtx.Constraints.Min.Y)
	bounds := image.Rect(0, 0, width, height)
	planes := th.Planes()
	cut := gtx.Dp(th.Cut.Mid)
	kit.Fill(gtx, th.Theme, bounds, cut, planes.Card)
	stroke := planes.CardStroke
	if stroke.A == 0 {
		stroke = palette.WithAlpha(th.R.Vein, .6)
	}
	kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), stroke)
	body.Add(gtx.Ops)
	return layout.Dimensions{Size: bounds.Max}
}

// vgap is a vertical space.
func vgap(th *look.Theme, size unitDp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: size}.Layout)
}

type (
	unitDp  = unit.Dp
	snapOf  = conn.BotsSnapshot
	colorOf = color.NRGBA
)

// resultWord is a result as a glyph and a word in its tone.
func resultWord(gtx layout.Context, th *look.Theme, word string, tone palette.Tone, glyph *widget.Icon) layout.Dimensions {
	ink := th.R.Fg2
	if toneInk, ok := look.ToneInk(th, tone); ok {
		ink = toneInk
	}
	children := []layout.FlexChild{}
	if glyph != nil {
		children = append(children, layout.Rigid(look.IconWidget(glyph, 14, ink)), layout.Rigid(layout.Spacer{Width: unit.Dp(5)}.Layout))
	}
	children = append(children, layout.Rigid(kit.RawText(th.Theme, th.T.Caption, ink, word)))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func readCloser(text string) io.ReadCloser { return io.NopCloser(strings.NewReader(text)) }

func homeDir() string { return paths.Home() }
