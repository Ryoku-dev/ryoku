package overview

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

// latestShown is how many entries of the timeline the board repeats.
const latestShown = 3

// latest is the newest activity as plain rows: when, what, and how it
// ended. A new entry pushes in at the top and the rest step down.
type latest struct {
	head  string
	begun bool
	slide anim.Tween
}

// latestRow is one row's height in dp.
const latestRow = 46

// kindModel is the timeline's kind for one request through the Gate. The
// chart already counts those, and on a busy day they would be all six rows.
const kindModel = "model"

// newestActs picks the newest entries that are not model requests, one more
// than is shown, so the row that leaves is still there while the rest step
// down.
func newestActs(entries []wire.Entry) []wire.Entry {
	out := make([]wire.Entry, 0, latestShown+1)
	for _, entry := range entries {
		if entry.Kind == kindModel {
			continue
		}
		if out = append(out, entry); len(out) > latestShown {
			break
		}
	}
	return out
}

func (l *latest) layout(gtx layout.Context, th *theme.Theme, entries []wire.Entry, now time.Time) layout.Dimensions {
	width := gtx.Constraints.Max.X
	row := gtx.Dp(latestRow)
	newest := ""
	if len(entries) > 0 {
		newest = entries[0].ID
	}
	l.slide.Duration, l.slide.Ease = th.Motion.Move, anim.EaseChisel
	if !l.begun {
		l.begun, l.head = true, newest
		l.slide.Set(gtx, 0)
	}
	if newest != l.head {
		l.head = newest
		l.slide = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
		l.slide.Set(gtx, 1)
		l.slide.Set(gtx, 0)
	}
	// 1 just after an entry arrived, 0 once the rows have stepped down
	arriving := l.slide.Value(gtx)
	height := min(len(entries), latestShown) * row
	window := clip.Rect(image.Rect(0, 0, width, height)).Push(gtx.Ops)
	shift := op.Offset(image.Pt(0, -int(float32(row)*arriving+.5))).Push(gtx.Ops)
	for i, entry := range entries {
		top := i * row
		if i > 0 {
			fill(gtx, image.Rect(0, top, width, top+1), th.R.Line())
		}
		opacity := float32(1)
		if i == 0 {
			opacity = 1 - arriving
		}
		fade := paint.PushOpacity(gtx.Ops, opacity)
		offset := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
		layoutEntry(gtx, th, entry, now, image.Pt(width, row))
		offset.Pop()
		fade.Pop()
	}
	shift.Pop()
	window.Pop()
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// outcome puts an entry's end in words when it did not go as asked, in the
// log's own vocabulary: "failed" with the error's code beside it, "denied"
// for an approval answered no, "status N" and "exit N" for a use of a
// stored item. One that went through says how long it took instead.
func outcome(entry wire.Entry) (string, bool) {
	switch entry.Outcome {
	case "denied":
		return i18n.T("Denied"), true
	case "cancelled":
		return i18n.T("Cancelled"), true
	case "failed":
		switch entry.Fields["code"] {
		case wire.CodeDenied:
			return i18n.T("Denied"), true
		case wire.CodeCancelled:
			return i18n.T("Cancelled"), true
		case wire.CodeTimeout:
			return i18n.T("Timed out"), true
		case wire.CodeLocked:
			return i18n.T("Kura was locked"), true
		}
		return i18n.T("Failed"), true
	}
	if status, ok := numbered(entry.Outcome, "status "); ok && status >= 400 {
		return i18n.Tf("Answered %d", status), true
	}
	if status, ok := numbered(entry.Outcome, "exit "); ok && status != 0 {
		return i18n.Tf("Exited %d", status), true
	}
	switch ms := entry.DurationMs; {
	case ms <= 0:
		return "", false
	case ms >= 1000:
		return fmt.Sprintf("%.1f s", float64(ms)/1000), false
	default:
		return fmt.Sprintf("%d ms", ms), false
	}
}

// numbered reads the number an outcome carries after its word.
func numbered(outcome, word string) (int, bool) {
	rest, ok := strings.CutPrefix(outcome, word)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(rest))
	return n, err == nil
}

func layoutEntry(gtx layout.Context, th *theme.Theme, entry wire.Entry, now time.Time, size image.Point) {
	at := time.UnixMilli(entry.Time).In(now.Location())
	when := at.Format("15:04")
	if at.Year() != now.Year() || at.YearDay() != now.YearDay() {
		when = at.Format("2 Jan")
	}
	timeWidth := gtx.Dp(48)
	titleLine, detailLine := gtx.Sp(th.T.Label.Line), gtx.Sp(th.T.Detail.Line)
	top := (size.Y - titleLine - detailLine) / 2
	if entry.Detail == "" {
		top = (size.Y - titleLine) / 2
	}
	stamp, stampDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.MonoSm, th.R.Fg3, when) })
	place(gtx, image.Pt(0, top+(titleLine-stampDims.Size.Y)/2), stamp)

	end, notable := outcome(entry)
	endInk := th.R.Fg3
	endStyle := th.T.MonoSm
	if notable {
		endInk, endStyle = th.R.Fg, th.T.Caption
	}
	meta, metaDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, endStyle, endInk, end) })
	place(gtx, image.Pt(size.X-metaDims.Size.X, top+(titleLine-metaDims.Size.Y)/2), meta)

	text := timeWidth + gtx.Dp(th.Sp.S3)
	room := max(0, size.X-text-metaDims.Size.X-gtx.Dp(th.Sp.S3))
	put(gtx, image.Pt(text, top), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return line(gtx, th, th.T.Label, th.R.Fg, entry.Title)
	})
	if entry.Detail != "" {
		put(gtx, image.Pt(text, top+titleLine), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, size.X-text)
			return line(gtx, th, th.T.Detail, th.R.Fg2, entry.Detail)
		})
	}
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	semantic.DescriptionOp(end).Add(gtx.Ops)
	area.Pop()
}
