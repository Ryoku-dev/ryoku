package activity

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// tailLines is how many lines of the log the sheet asks for.
const tailLines = 200

// tail is the request log as it was written, on a sheet over the page: the
// lines the timeline is made from, in the value face, oldest first.
type tail struct {
	dialog kit.Dialog
	list   widgets.List
	rail   kit.ScrollRail

	lines             []wire.LogLine
	loading, answered bool
	problem           string
	gen               int
	// toEnd asks the next layout to show the newest line.
	toEnd bool

	copy, again, close kit.Plaque
}

// show opens the sheet and reads the log; opener gets the focus back. The
// sheet grows out of from when a click on it opened the sheet.
func (t *tail) show(gtx layout.Context, env *pages.Env, opener *widget.Clickable, from *widgets.Anchor) {
	t.dialog.Open, t.dialog.Opener = true, opener
	widgets.Grow(gtx, &t.dialog, from)
	t.list.Axis = layout.Vertical
	t.read(env)
}

func (t *tail) read(env *pages.Env) {
	t.gen++
	gen := t.gen
	t.loading, t.problem = true, ""
	env.Conn.LogTail(tailLines, func(result wire.LogTailResult, err error) {
		if gen != t.gen {
			return
		}
		t.loading = false
		if err != nil {
			t.problem = i18n.Tf("The log could not be read. %s", err.Error())
			return
		}
		t.lines, t.answered, t.toEnd = result.Lines, true, true
	})
}

// asText writes the lines as text, one request a line with what it kept
// indented under it, for the clipboard.
func asText(lines []wire.LogLine) string {
	var out strings.Builder
	for _, l := range lines {
		result := "ok"
		if !l.OK {
			result = "failed"
		}
		parts := []string{time.UnixMilli(l.Time).UTC().Format(time.RFC3339), l.Command, l.Invoker, took(l.Ms), result, l.Args}
		kept := parts[:0]
		for _, part := range parts {
			if part != "" {
				kept = append(kept, part)
			}
		}
		out.WriteString(strings.Join(kept, "  "))
		out.WriteByte('\n')
		for _, extra := range [...]struct{ mark, text string }{{"> ", l.Request}, {"< ", l.Response}, {"! ", l.Error}} {
			if extra.text != "" {
				out.WriteString("    " + extra.mark + extra.text + "\n")
			}
		}
	}
	return out.String()
}

// layout draws the sheet while it is open or on its way out. The window
// hands it the whole window.
func (t *tail) layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	if t.close.Clicked(gtx) {
		t.dialog.Dismiss(gtx)
	}
	if t.again.Clicked(gtx) {
		t.read(env)
	}
	if t.copy.Clicked(gtx) && len(t.lines) > 0 {
		copyText(gtx, asText(t.lines))
		env.Toast(i18n.Tf("Copied %d lines.", len(t.lines)))
	}
	t.dialog.Width = 920
	t.copy.Kind, t.copy.Icon, t.copy.Label = kit.PlaqueTonal, iconCopy, i18n.T("Copy")
	t.again.Kind, t.again.Label, t.again.Busy = kit.PlaqueQuiet, i18n.T("Read again"), t.loading
	t.close.Kind, t.close.Label = kit.PlaqueLine, i18n.T("Close")
	zone := env.Now().Location()
	text := env.Snap.Status.LogText
	body := func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		says := i18n.Tf("The last %d lines of the request log as they were written, oldest first. Secrets were redacted before a line was kept; nothing here was changed since.", tailLines)
		if !text {
			says = i18n.Tf("The last %d lines of the request log as they were written, oldest first. Text is off, so new lines hold facts only.", tailLines)
		}
		y := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return wrapped(gtx, th, th.T.Detail, th.R.Fg2, says)
		}).Size.Y + gtx.Dp(th.Sp.S3)
		// the actions under the sheet keep their room whatever the window's height
		height := min(gtx.Dp(440), max(gtx.Dp(120), gtx.Constraints.Max.Y-y-gtx.Dp(84)))
		room(gtx, image.Pt(0, y), width, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(width, height))
			return t.layoutSheet(gtx, th, zone)
		})
		return layout.Dimensions{Size: image.Pt(width, y+height)}
	}
	return t.dialog.Layout(gtx, th, i18n.T("The raw log"), body,
		func(gtx layout.Context) layout.Dimensions { return t.again.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return t.copy.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return t.close.Layout(gtx, th) },
	)
}

// layoutSheet is the sheet itself: a field-coloured plane the lines scroll in.
func (t *tail) layoutSheet(gtx layout.Context, th *theme.Theme, zone *time.Location) layout.Dimensions {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	cut := gtx.Dp(th.Cut.Mid)
	kit.Fill(gtx, th, bounds, cut, th.R.Field)
	kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Vein)
	pad := gtx.Dp(th.Sp.S3)
	inner := image.Pt(size.X-2*pad, size.Y-2*pad)
	offset := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	defer offset.Pop()
	window := clip.Rect(image.Rectangle{Max: inner}).Push(gtx.Ops)
	defer window.Pop()
	gtx.Constraints = layout.Exact(inner)
	switch {
	case t.problem != "":
		wrapped(gtx, th, th.T.Body, th.R.Fg, t.problem)
	case !t.answered:
		for index := range 9 {
			top := index * gtx.Dp(24)
			fill(gtx, image.Rect(0, top+gtx.Dp(6), gtx.Dp(96), top+gtx.Dp(13)), th.R.Stone3)
			fill(gtx, image.Rect(gtx.Dp(120), top+gtx.Dp(6), gtx.Dp(120)+min(inner.X-gtx.Dp(120), gtx.Dp(unit.Dp(220+(index*71)%260))), top+gtx.Dp(13)), th.R.Stone3)
		}
	case len(t.lines) == 0:
		wrapped(gtx, th, th.T.Body, th.R.Fg2, i18n.T("The log is empty. A line is written each time Oni is asked to do something."))
	default:
		if t.toEnd {
			t.toEnd = false
			t.list.Position = layout.Position{First: len(t.lines) - 1, Offset: 1 << 20}
		}
		t.list.Layout(gtx, len(t.lines), func(gtx layout.Context, index int) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(inner.X-pad, 0), Max: image.Pt(inner.X-pad, 1<<20)}
			return layoutLine(gtx, th, t.lines[index], zone)
		})
		t.rail.Layout(gtx, th, &t.list.List, len(t.lines))
	}
	return layout.Dimensions{Size: size}
}

// layoutLine sets one log line in columns: when, the op, who called, how
// long, how it ended and the arguments it kept, with the request, the
// answer and the error it kept under them.
func layoutLine(gtx layout.Context, th *theme.Theme, l wire.LogLine, zone *time.Location) layout.Dimensions {
	width := gtx.Constraints.Max.X
	style := th.T.Mono
	rowHeight := gtx.Dp(22)
	when, name, by, long := gtx.Dp(128), gtx.Dp(132), gtx.Dp(92), gtx.Dp(60)
	result := gtx.Dp(52)
	cell := func(x, room int, ink color.NRGBA, text string, right bool) {
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return line(gtx, th, style, ink, text)
		})
		at := x
		if right {
			at = x + room - dims.Size.X
		}
		place(gtx, image.Pt(at, (rowHeight-dims.Size.Y)/2), call)
	}
	gap := gtx.Dp(th.Sp.S3)
	x := 0
	cell(x, when, th.R.Fg2, time.UnixMilli(l.Time).In(zone).Format("02 Jan 15:04:05"), false)
	x += when + gap
	cell(x, name, th.R.Fg, l.Command, false)
	x += name + gap
	cell(x, by, th.R.Fg2, l.Invoker, false)
	x += by + gap
	cell(x, long, th.R.Fg2, took(l.Ms), true)
	x += long + gap
	if l.OK {
		cell(x, result, th.R.Fg2, "ok", false)
	} else {
		cell(x, result, toneInk(th, palette.Failed), "failed", false)
	}
	x += result + gap
	cell(x, max(0, width-x), th.R.Fg, l.Args, false)
	y := rowHeight
	for _, extra := range [...]struct {
		mark, text string
		tone       palette.Tone
	}{{">", l.Request, palette.Idle}, {"<", l.Response, palette.Idle}, {"!", l.Error, palette.Failed}} {
		if extra.text == "" {
			continue
		}
		ink := th.R.Fg2
		if extra.tone != palette.Idle {
			ink = toneInk(th, extra.tone)
		}
		put(gtx, image.Pt(when+gap, y), func(gtx layout.Context) layout.Dimensions { return line(gtx, th, style, ink, extra.mark) })
		y += put(gtx, image.Pt(when+gap+gtx.Dp(th.Sp.S3), y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-when-gap-gtx.Dp(th.Sp.S3))
			return wrapped(gtx, th, style, ink, extra.text)
		}).Size.Y + gtx.Dp(2)
	}
	area := clip.Rect(image.Rect(0, 0, width, y)).Push(gtx.Ops)
	semantic.LabelOp(strings.TrimSpace(l.Command + " " + l.Args)).Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(2))}
}
