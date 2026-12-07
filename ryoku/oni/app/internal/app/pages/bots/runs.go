package bots

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// the ledger's filters, as its segmented control lists them
const (
	runsAll = iota
	runsNeeded
	runsFailed
	runsQuiet
)

// runs is the Runs tab: the ledger of every bot's runs with a filter and a
// bot select, and the picked run open in a drawer beside it.
type runs struct {
	filter    kit.Segmented
	bot       look.Select
	filterBot string
	scroll    look.Scroller
	rows      rows
	picked    string
	pickedBot string

	drawer  look.Scroller
	slide   anim.Spring
	slideOf string
	back    kit.Click
	chat    kit.Plaque
	again   kit.Plaque
	stop    kit.Plaque
}

func (r *runs) open(bot, run string) { r.pickedBot, r.picked = bot, run }

// shows says whether a run stands under the filter and the bot select.
func (r *runs) shows(run wire.BotRun) bool {
	if r.filterBot != "" && run.Bot != r.filterBot {
		return false
	}
	switch r.filter.Selected {
	case runsNeeded:
		return run.Status == wire.BotRunParked || run.Approval != ""
	case runsFailed:
		return run.Status == wire.BotRunFailed || run.Status == wire.BotRunBlocked
	case runsQuiet:
		return run.Status == wire.BotRunQuiet || run.Status == wire.BotRunSkipped
	}
	return true
}

func (r *runs) layout(gtx layout.Context, e *env.Env, s *state) layout.Dimensions {
	th := e.Theme
	snap := snapshot(e)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	var shown []wire.BotRun
	for _, run := range snap.Runs {
		if r.shows(run) {
			shown = append(shown, run)
		}
	}
	var picked *wire.BotRun
	for index := range shown {
		if shown[index].ID == r.picked && shown[index].Bot == r.pickedBot {
			picked = &shown[index]
		}
	}
	if picked == nil && len(shown) > 0 && size.X >= gtx.Dp(760) {
		picked = &shown[0]
	}
	narrow := size.X < gtx.Dp(760)
	drawerW := 0
	if picked != nil {
		drawerW = min(max(size.X*42/100, gtx.Dp(320)), gtx.Dp(460))
		if narrow {
			drawerW = size.X
		}
	}
	hair := max(1, gtx.Dp(1))
	ledgerW := size.X - drawerW
	if drawerW > 0 && !narrow {
		ledgerW -= hair
	}
	if ledgerW > 0 {
		look.Place(gtx, image.Rect(0, 0, ledgerW, size.Y), func(gtx layout.Context) layout.Dimensions {
			return r.layoutLedger(gtx, e, s, snap, shown, picked)
		})
	}
	if picked != nil {
		if !narrow {
			look.FillRect(gtx, image.Rect(ledgerW, 0, ledgerW+hair, size.Y), th.R.Vein)
		}
		// the drawer slides in on a spring when another run is picked, and stands still once there
		if r.slide.Omega == 0 {
			r.slide.Omega, r.slide.Rest = 24, 0.002
		}
		if r.slideOf != picked.ID {
			if r.slideOf != "" {
				r.slide.Snap(1)
			}
			r.slideOf = picked.ID
			r.slide.Set(0)
		}
		travel := int(float32(gtx.Dp(16)) * r.slide.Value(gtx))
		run := *picked
		look.Place(gtx, image.Rect(size.X-drawerW, 0, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
			offset := op.Offset(image.Pt(travel, 0)).Push(gtx.Ops)
			defer offset.Pop()
			return r.layoutDrawer(gtx, e, s, snap, run, narrow)
		})
	}
	return layout.Dimensions{Size: size}
}

// layoutLedger is the filter row, the column heads and the runs.
func (r *runs) layoutLedger(gtx layout.Context, e *env.Env, s *state, snap snapOf, shown []wire.BotRun, picked *wire.BotRun) layout.Dimensions {
	th := e.Theme
	pad := gtx.Dp(th.Sp.S4)
	size := gtx.Constraints.Max
	r.filter.Labels = []string{i18n.T("All"), i18n.T("Needed me"), i18n.T("Failed"), i18n.T("Quiet")}
	if index, ok := r.filter.Changed(); ok {
		r.filter.Selected = index
	}
	options, at := []look.SelectOption{{Label: i18n.T("Any bot")}}, 0
	var ids []string
	for _, bot := range snap.Bots {
		if bot.State == wire.BotStateDeleted {
			continue
		}
		ids = append(ids, bot.ID)
		options = append(options, look.SelectOption{Label: bot.Name})
		if bot.ID == r.filterBot {
			at = len(options) - 1
		}
	}
	if index, ok := r.bot.Changed(); ok {
		r.filterBot = ""
		if index > 0 && index <= len(ids) {
			r.filterBot = ids[index-1]
		}
	}
	r.bot.Form = look.SelectChip
	head, headDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Dp(320), size.X-2*pad-gtx.Dp(150))
				return r.filter.Layout(gtx, th.Theme)
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(150)
				return r.bot.LayoutOptions(gtx, th, e.Overlays, options, at)
			}),
		)
	})
	place(gtx, image.Pt(pad, gtx.Dp(th.Sp.S3)), head)
	y := gtx.Dp(th.Sp.S3) + headDims.Size.Y + gtx.Dp(th.Sp.S3)
	cols := ledgerColumns(gtx, size.X-2*pad)
	heads := []string{i18n.T("Time"), i18n.T("Run"), i18n.T("Result"), i18n.T("Took")}
	for index, title := range heads {
		call, _ := measure(gtx, kit.RawText(th.Theme, th.T.Group, th.R.Fg3, strings.ToUpper(title)))
		place(gtx, image.Pt(pad+cols[index], y), call)
	}
	y += gtx.Dp(22)
	look.Place(gtx, image.Rect(gtx.Dp(th.Sp.S2), y, size.X-gtx.Dp(th.Sp.S2), size.Y), func(gtx layout.Context) layout.Dimensions {
		if len(shown) == 0 {
			return layout.Inset{Left: th.Sp.S2, Top: th.Sp.S3}.Layout(gtx, kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("No run stands under this filter.")))
		}
		return r.scroll.Layout(gtx, th, len(shown), func(gtx layout.Context, index int) layout.Dimensions {
			run := shown[index]
			selected := picked != nil && picked.ID == run.ID && picked.Bot == run.Bot
			return layoutLedgerRow(gtx, e, &r.rows, snap, run, selected, func() { r.open(run.Bot, run.ID) })
		})
	})
	return layout.Dimensions{Size: size}
}

// ledgerColumns are where the ledger's columns start, in a width.
func ledgerColumns(gtx layout.Context, width int) [4]int {
	took := max(width-gtx.Dp(44), 0)
	result := max(took-gtx.Dp(110), 0)
	return [4]int{0, gtx.Dp(84), result, took}
}

// layoutLedgerRow is one run: when, the bot's picture, the schedule and the
// bot, the result in a word and a glyph, and how long it took.
func layoutLedgerRow(gtx layout.Context, e *env.Env, list *rows, snap snapOf, run wire.BotRun, selected bool, pick func()) layout.Dimensions {
	th := e.Theme
	rw := list.get(run.Bot + "/" + run.ID)
	if rw.click.Clicked(gtx) {
		pick()
	}
	width, height := gtx.Constraints.Max.X, gtx.Dp(44)
	title, quiet := look.RowInk(th, selected)
	return rw.layout(gtx, th, scheduleTitle(snap, run), selected, func(gtx layout.Context) layout.Dimensions {
		pad := gtx.Dp(th.Sp.S2)
		cols := ledgerColumns(gtx, width-2*pad)
		when, whenDims := measure(gtx, kit.RawText(th.Theme, th.T.MonoSm, quiet, dayClock(gtx.Now, run.Started)))
		place(gtx, image.Pt(pad+cols[0], (height-whenDims.Size.Y)/2), when)
		bot, _ := snap.Bot(run.Bot)
		side := gtx.Dp(24)
		tile := image.Pt(pad+cols[1], (height-side)/2)
		offset := op.Offset(tile).Push(gtx.Ops)
		avatarTile(gtx, th, bot.Avatar, "", side)
		offset.Pop()
		text := tile.X + side + gtx.Dp(th.Sp.S2)
		room := max(0, pad+cols[2]-text-gtx.Dp(th.Sp.S2))
		name, nameDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return kit.Label{Style: th.T.Detail, Color: title, MaxLines: 1}.Layout(gtx, th.Theme, scheduleTitle(snap, run))
		})
		who, whoDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th.Theme, botName(snap, run.Bot))
		})
		top := (height - nameDims.Size.Y - whoDims.Size.Y) / 2
		place(gtx, image.Pt(text, top), name)
		place(gtx, image.Pt(text, top+nameDims.Size.Y), who)
		word, tone, glyph := runWord(run)
		result, resultDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return resultWord(gtx, th, word, tone, glyph) })
		place(gtx, image.Pt(pad+cols[2], (height-resultDims.Size.Y)/2), result)
		length, lengthDims := measure(gtx, kit.RawText(th.Theme, th.T.MonoSm, quiet, took(run)))
		place(gtx, image.Pt(pad+cols[3], (height-lengthDims.Size.Y)/2), length)
		return layout.Dimensions{Size: image.Pt(width, height)}
	})
}

// layoutDrawer is one run in full: its report, what it did, what it asked
// and how it was answered, its files, and Open chat and Run again.
func (r *runs) layoutDrawer(gtx layout.Context, e *env.Env, s *state, snap snapOf, run wire.BotRun, narrow bool) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	pad := gtx.Dp(th.Sp.S4)
	foot := gtx.Dp(52)
	kit.Fill(gtx, th.Theme, image.Rectangle{Max: size}, 0, th.Planes().Pane)
	r.chat.Kind, r.chat.Small, r.chat.Icon, r.chat.Label = kit.PlaqueLine, true, look.Icon.Ask, i18n.T("Open chat")
	r.again.Kind, r.again.Small, r.again.Icon, r.again.Label = kit.PlaqueQuiet, true, look.Icon.Retry, i18n.T("Run again")
	if r.chat.Clicked(gtx) && run.Chat != "" {
		e.Attach(run.Chat, nil)
		e.Navigate(protocol.TabAgent, run.Chat)
	}
	bot, _ := snap.Bot(run.Bot)
	brief := runBriefOf(snap, run)
	if r.again.Clicked(gtx) {
		switch {
		case run.Schedule != "":
			runSchedule(e, run.Bot, wire.BotSchedule{ID: run.Schedule, Title: scheduleTitle(snap, run)})
		case brief != "":
			runBrief(e, bot.Bot, brief)
		}
	}
	live := run.Status == wire.BotRunRunning || run.Status == wire.BotRunParked
	r.stop.Kind, r.stop.Small, r.stop.Icon, r.stop.Label = kit.PlaqueQuiet, true, look.Icon.Stop, i18n.T("Stop")
	if r.stop.Clicked(gtx) && live {
		stopRun(e, run)
	}
	if r.back.Clicked(gtx) {
		r.picked = ""
	}
	word, tone, glyph := runWord(run)
	facts := []string{bot.Name, dayClock(gtx.Now, run.Started)}
	if run.Status != wire.BotRunRunning {
		facts = append(facts, took(run))
	}
	if run.Tokens > 0 {
		facts = append(facts, i18n.Tf("%s tokens", teamsui.Tokens(run.Tokens)))
	}
	var blocks []layout.Widget
	if narrow {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return r.back.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(look.IconWidget(look.Icon.Back, 14, th.R.Fg2)),
					layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("All runs"))),
				)
			})
		})
	}
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Start}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Text(th.Theme, th.T.Title, th.R.Fg, scheduleTitle(snap, run))),
					layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, strings.Join(facts, " · "))),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.Tag(gtx, th, tone, glyph, word) }),
		)
	})
	said, did := splitReport(run.Report)
	if said != "" {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("Report"), "") }),
				vgap(th, th.Sp.S2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return reportBox(gtx, th, said) }),
			)
		})
	}
	if len(did) > 0 {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("What it did"), "") }), vgap(th, th.Sp.S2)}
			for index, step := range did {
				glyph, ink := look.Icon.Check, th.R.Jade
				if index == len(did)-1 && run.Status == wire.BotRunParked {
					glyph, ink = look.Icon.Ask, th.R.Amber
				}
				step := step
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(look.IconWidget(glyph, 14, ink)),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Flexed(1, kit.Text(th.Theme, th.T.Detail, th.R.Fg, step)),
					)
				}), vgap(th, th.Sp.S1))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
	if asked := askedWords(gtx, snap, run); asked != "" {
		blocks = append(blocks, labelled(th, i18n.T("Asked and answered"), asked))
	}
	if run.Reason != "" {
		blocks = append(blocks, labelled(th, i18n.T("Why"), run.Reason))
	}
	if run.Event != "" {
		blocks = append(blocks, labelled(th, i18n.T("What started it"), run.Event))
	}
	if run.Report != nil && len(run.Report.Files) > 0 {
		blocks = append(blocks, labelled(th, i18n.T("Files"), strings.Join(shortPaths(run.Report.Files), "\n")))
	}
	look.Place(gtx, image.Rect(0, 0, size.X, size.Y-foot), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		return r.drawer.Layout(gtx, th, len(blocks), func(gtx layout.Context, index int) layout.Dimensions {
			top := th.Sp.S4
			if index == 0 {
				top = th.Sp.S3
			}
			return layout.Inset{Left: unitOf(pad, gtx), Right: unitOf(pad, gtx), Top: top}.Layout(gtx, blocks[index])
		})
	})
	look.FillRect(gtx, image.Rect(0, size.Y-foot, size.X, size.Y-foot+max(1, gtx.Dp(1))), th.R.Vein)
	look.Place(gtx, image.Rect(pad, size.Y-foot, size.X-pad, size.Y), func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if run.Chat == "" {
						gtx = gtx.Disabled()
					}
					return r.chat.Layout(gtx, th.Theme)
				}),
				layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if bot.Paused || (run.Schedule == "" && brief == "") {
						gtx = gtx.Disabled()
					}
					return r.again.Layout(gtx, th.Theme)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !live {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return r.stop.Layout(gtx, th.Theme) })
				}),
			)
		})
	})
	return layout.Dimensions{Size: size}
}

// splitReport parts a report into what it says and the steps it lists as
// "- " lines.
func splitReport(report *wire.BotReport) (string, []string) {
	if report == nil {
		return "", nil
	}
	var said, did []string
	for _, line := range strings.Split(report.Body, "\n") {
		if step, ok := strings.CutPrefix(strings.TrimSpace(line), "- "); ok {
			did = append(did, step)
			continue
		}
		said = append(said, line)
	}
	return strings.TrimSpace(strings.Join(said, "\n")), did
}

// reportBox is a report's words on a field.
func reportBox(gtx layout.Context, th *look.Theme, text string) layout.Dimensions {
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(12)
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-2*pad)
		return kit.Label{Style: th.T.Detail, Color: th.R.Fg}.Layout(gtx, th.Theme, text)
	})
	height := dims.Size.Y + 2*gtx.Dp(10)
	kit.Fill(gtx, th.Theme, image.Rect(0, 0, width, height), gtx.Dp(th.Cut.Small), th.R.Field)
	place(gtx, image.Pt(pad, gtx.Dp(10)), call)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// askedWords say what a run asked the reader and how it was answered.
func askedWords(gtx layout.Context, snap snapOf, run wire.BotRun) string {
	var lines []string
	if detail, ok := snap.Detail(run.Bot); ok {
		for _, task := range detail.Tasks {
			if task.ID != run.Task || task.Question == nil {
				continue
			}
			if task.Question.Answer != "" {
				lines = append(lines, i18n.Tf("%s You chose: %s.", task.Question.Ask, task.Question.Answer))
			} else {
				lines = append(lines, i18n.Tf("%s Waiting in your Inbox.", task.Question.Ask))
			}
		}
	}
	if run.Approval != "" && run.Expires != nil && len(lines) == 0 {
		lines = append(lines, i18n.Tf("Waiting in your Inbox until %s; no answer counts as no.", look.When(gtx.Now, *run.Expires)))
	}
	return strings.Join(lines, "\n")
}

// runBriefOf is what a run without a schedule was asked to do: its task's
// title and brief.
func runBriefOf(snap snapOf, run wire.BotRun) string {
	if detail, ok := snap.Detail(run.Bot); ok {
		for _, task := range detail.Tasks {
			if task.ID == run.Task {
				return strings.TrimSpace(task.Title + "\n" + task.Brief)
			}
		}
	}
	return ""
}
