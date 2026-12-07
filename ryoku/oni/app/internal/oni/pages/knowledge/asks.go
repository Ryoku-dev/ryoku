package knowledge

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// asks is the list of what was asked from the desktop lately, and the way
// to forget it.
type asks struct {
	loaded  bool
	loading bool
	entries []string
	problem string
	again   kit.Plaque

	clear widgets.Opener
	// clearing is true from the confirmed press until the daemon answered.
	clearing bool
	failed   string

	// seen is the newest ask on the timeline when the list was last read: a
	// newer one means the list has grown.
	seen  string
	fresh map[string]*arrival

	// gone are the entries a clear just removed, folding away.
	gone    []string
	fold    anim.Tween
	folding bool
}

// newestAsk is the id of the latest ask on the activity timeline.
func newestAsk(snap conn.Snapshot) string {
	for _, entry := range snap.Activity {
		if entry.Kind == "ask" {
			return entry.ID
		}
	}
	return ""
}

func (a *asks) load(env *pages.Env) {
	if a.loading {
		return
	}
	a.loading = true
	seen, before, had := newestAsk(env.Snap), a.entries, a.loaded
	env.Conn.HistoryList(func(result wire.HistoryListResult, err error) {
		// seen moves either way, so a failed reading is not asked for again on every frame
		a.loading, a.seen = false, seen
		if err != nil {
			if !a.loaded {
				a.problem = sentence(err)
			}
			return
		}
		a.entries, a.loaded, a.problem = result.Entries, true, ""
		if !had {
			return
		}
		known := make(map[string]bool, len(before))
		for _, entry := range before {
			known[entry] = true
		}
		for _, entry := range result.Entries {
			if known[entry] {
				continue
			}
			if a.fresh == nil {
				a.fresh = map[string]*arrival{}
			}
			a.fresh[entry] = &arrival{}
		}
	})
}

// forget clears the history once the reader has confirmed it.
func (a *asks) forget(store *conn.Store) {
	a.clearing, a.failed = true, ""
	store.HistoryClear(func(err error) {
		a.clearing = false
		if err != nil {
			a.failed = sentence(err)
			return
		}
		a.gone, a.entries, a.folding = a.entries, nil, true
	})
}

func (a *asks) Layout(gtx layout.Context, env *pages.Env, n int) layout.Dimensions {
	th := env.Th
	if a.again.Clicked(gtx) {
		a.load(env)
	}
	// an ask made while the page is open shows on the timeline first
	if a.loaded && !a.loading && newestAsk(env.Snap) != a.seen {
		a.load(env)
	}
	if a.clear.Clicked(gtx) && len(a.entries) > 0 && !a.clearing {
		store, count := env.Conn, len(a.entries)
		env.Confirm(pages.Confirm{
			From:   a.clear.Anchor(),
			Title:  i18n.T("Clear the recent asks?"),
			Body:   i18n.Tf("Oni forgets the %d asks listed here, and the bar stops offering them. The activity log is kept apart and is not touched.", count),
			Action: i18n.T("Clear the asks"),
			Danger: true,
			Do:     func() { a.forget(store) },
		})
	}

	var parts []layout.Widget
	switch {
	case !a.loaded && a.problem != "":
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			a.again.Kind, a.again.Label, a.again.Busy = kit.PlaqueTonal, i18n.T("Try again"), a.loading
			return stack(gtx, th.Sp.S3,
				func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Body, th.R.Fg, a.problem) },
				func(gtx layout.Context) layout.Dimensions { return free(gtx, a.again.Layout, th) },
			)
		})
	case !a.loaded:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: 3}.Layout(gtx, th)
		})
	default:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return a.list(gtx, th) })
		if a.failed != "" {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return prose(gtx, th, th.T.Detail, th.R.Stone(palette.Failed), a.failed)
			})
		}
	}
	return section(gtx, th, i18n.T("Recent asks"), n, parts...)
}

// list draws the asks, newest first, or what to do when there are none.
func (a *asks) list(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	width := gtx.Constraints.Max.X
	at := 0
	if a.folding {
		a.folding = false
		a.fold = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
		a.fold.Set(gtx, 1)
		a.fold.Set(gtx, 0)
	}
	if len(a.gone) > 0 {
		left := a.fold.Value(gtx)
		if left <= 0 {
			a.gone = nil
		} else {
			macro := op.Record(gtx.Ops)
			full := a.rows(gtx, th, a.gone, nil)
			call := macro.Stop()
			height := int(float32(full)*left + .5)
			area := clip.Rect(image.Rect(0, 0, width, height)).Push(gtx.Ops)
			fade := paint.PushOpacity(gtx.Ops, left)
			call.Add(gtx.Ops)
			fade.Pop()
			area.Pop()
			return layout.Dimensions{Size: image.Pt(width, height)}
		}
	}
	if len(a.entries) == 0 {
		return prose(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Nothing was asked yet. Press Alt and Space and ask Oni something."))
	}
	at = a.rows(gtx, th, a.entries, a.fresh)
	at += gtx.Dp(th.Sp.S2)
	// the list's foot: what is kept, and at its far end the way to drop it
	a.clear.Kind, a.clear.Small, a.clear.Label, a.clear.Busy = kit.PlaqueQuiet, true, i18n.T("Clear"), a.clearing
	clear, clearDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return free(gtx, a.clear.Layout, th) })
	note := gtx
	note.Constraints.Min.X = 0
	note.Constraints.Max.X = max(0, width-clearDims.Size.X-gtx.Dp(th.Sp.S3))
	kept, keptDims := record(note, func(gtx layout.Context) layout.Dimensions {
		return prose(gtx, th, th.T.Caption, th.R.Fg2, i18n.Tf("The bar can offer your last %d asks again.", historyKept))
	})
	// the foot is as tall as its sentence: the plaque beside it is taller, and
	// its bare label is centred on the sentence, so the column ends on a line
	// of text as the one beside it does
	foot := keptDims.Size.Y
	place(gtx, image.Pt(0, at), kept)
	// a quiet plaque has no plate at rest, so its label is what the eye aligns:
	// the plaque overhangs the list by its own inset and the label ends on the rule
	place(gtx, image.Pt(width-clearDims.Size.X+gtx.Dp(tokens.SizePlaqueInsetSmall), at+(foot-clearDims.Size.Y)/2), clear)
	return layout.Dimensions{Size: image.Pt(width, at+foot)}
}

// historyKept is how many asks onid keeps (logbook.HistoryLen in the core
// module).
const historyKept = 20

// rows draws entries one under another and returns their height. An entry
// in fresh opens to its height and is lit for a moment.
func (a *asks) rows(gtx layout.Context, th *theme.Theme, entries []string, fresh map[string]*arrival) int {
	width := gtx.Constraints.Max.X
	number := gtx.Dp(30)
	pad := gtx.Dp(7)
	at := 0
	for index, entry := range entries {
		macro := op.Record(gtx.Ops)
		text := gtx
		text.Constraints = layout.Constraints{Max: image.Pt(max(0, width-number), gtx.Constraints.Max.Y)}
		offset := op.Offset(image.Pt(number, pad)).Push(gtx.Ops)
		body := kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 2}.Layout(text, th, entry)
		offset.Pop()
		full := body.Size.Y + 2*pad
		put(gtx, image.Pt(0, pad+(gtx.Sp(th.T.Body.Line)-gtx.Sp(th.T.MonoSm.Line))/2), func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.MonoSm, faint(th), kit.Pad2(index+1))
		})
		if index < len(entries)-1 {
			fill(gtx, image.Rect(0, full-1, width, full), th.R.Line())
		}
		call := macro.Stop()

		height, opacity, lit := full, float32(1), float32(0)
		if arriving := fresh[entry]; arriving != nil {
			if !arriving.started {
				arriving.started = true
				arriving.open.Duration, arriving.open.Ease = th.Motion.Move, anim.EaseChisel
				arriving.open.Set(gtx, 0)
				arriving.open.Set(gtx, 1)
				arriving.lit.Duration, arriving.lit.Ease = th.Motion.Highlight, anim.EaseChisel
				arriving.lit.Set(gtx, 1)
				arriving.lit.Set(gtx, 0)
			}
			opacity, lit = arriving.open.Value(gtx), arriving.lit.Value(gtx)
			height = int(float32(full)*opacity + .5)
			if opacity >= 1 && lit <= 0 {
				delete(fresh, entry)
			}
		}
		if height > 0 {
			row := op.Offset(image.Pt(0, at)).Push(gtx.Ops)
			area := clip.Rect(image.Rect(0, 0, width, height)).Push(gtx.Ops)
			fade := paint.PushOpacity(gtx.Ops, opacity)
			if lit > 0 {
				kit.Fill(gtx, th, image.Rect(0, 0, width, full-1), gtx.Dp(th.Cut.Small), palette.WithAlpha(th.R.Select(), lit))
			}
			call.Add(gtx.Ops)
			fade.Pop()
			area.Pop()
			row.Pop()
		}
		at += height
	}
	return at
}
