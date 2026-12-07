package approvals

import (
	"image"
	"strings"
	"unicode"

	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

const (
	// capLines is how many lines a command may take before the middle is folded away.
	capLines = 6
	// headLines and tailLines are what stays in view of a folded command:
	// the start says what runs, the end says what it finally does.
	headLines = 3
	tailLines = 2
	// wordReach is how many characters a fold may move to land on a word break.
	wordReach = 16
)

// command shows the exact subject of an approval in the value face, wrapped
// over as many lines as it needs and never cut sideways. Past capLines lines
// it keeps the head and the tail in view with a plain "Show all" between
// them: the end of a command is the part that decides, so it is never the
// part that is hidden. The text is drawn as the daemon sent it, never read.
type command struct {
	// open is true while the whole command is shown.
	open bool
	more kit.Plaque

	// cut is the fold of the text last measured, kept until the text or the
	// width it is laid out in changes.
	cutFor     cutKey
	cutDone    bool
	head, tail string
	hidden     int
}

// cutKey is what a fold was made for.
type cutKey struct {
	subject      string
	width, lineH int
}

// lines counts the lines text takes in room pixels.
func lines(gtx layout.Context, th *theme.Theme, style theme.TextStyle, room int, text string) int {
	lineH := max(1, gtx.Sp(style.Line))
	macro := op.Record(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(room, 1<<20)}
	dims := kit.Label{Style: style, Color: th.R.Fg}.Layout(gtx, th, text)
	macro.Stop()
	return (dims.Size.Y + lineH/2) / lineH
}

// measure finds the head and the tail of a command that is longer than
// capLines lines in room pixels, and how many characters stand between them.
// It reports false when the command is not long enough to fold.
func (c *command) measure(gtx layout.Context, th *theme.Theme, style theme.TextStyle, room int, subject string) bool {
	key := cutKey{subject, room, gtx.Sp(style.Line)}
	if !c.cutDone || c.cutFor != key {
		c.cutFor, c.cutDone = key, true
		c.head, c.tail, c.hidden = "", "", 0
		if lines(gtx, th, style, room, subject) > capLines {
			c.head, c.tail, c.hidden = split(gtx, th, style, room, subject)
		}
	}
	return c.hidden > 0
}

// split finds the longest head that fits headLines and the longest tail
// that fits tailLines, each ending on a word break where one is near.
func split(gtx layout.Context, th *theme.Theme, style theme.TextStyle, room int, subject string) (head, tail string, hidden int) {
	runes := []rune(subject)
	fits := func(part []rune, most int) bool { return lines(gtx, th, style, room, string(part)) <= most }

	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(runes[:mid], headLines) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	end := lo
	for end > 0 && end < len(runes) && joins(runes, end) {
		end--
	}
	for back := 1; back <= wordReach && end-back > 0; back++ {
		if unicode.IsSpace(runes[end-back]) {
			end -= back
			break
		}
	}

	lo, hi = end, len(runes)
	for lo < hi {
		mid := (lo + hi) / 2
		if fits(runes[mid:], tailLines) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	start := lo
	for start < len(runes) && joins(runes, start) {
		start++
	}
	for ahead := 0; ahead <= wordReach && start+ahead < len(runes); ahead++ {
		if unicode.IsSpace(runes[start+ahead]) {
			start += ahead + 1
			break
		}
	}
	if start-end <= 0 {
		return "", "", 0
	}
	return strings.TrimRightFunc(string(runes[:end]), unicode.IsSpace), string(runes[start:]), start - end
}

// joins reports whether the character at index is part of the one before
// it: a mark, a joiner or a variation selector, which a fold must not part.
func joins(runes []rune, index int) bool {
	r := runes[index]
	return index > 0 && (unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc) || r == 0x200D || runes[index-1] == 0x200D || (r >= 0xFE00 && r <= 0xFE0F))
}

// layout draws the command as wide as it is allowed. A tone dyes the plate
// with that tone's mineral field.
func (c *command) layout(gtx layout.Context, th *theme.Theme, subject string, tone palette.Tone) layout.Dimensions {
	width := gtx.Constraints.Max.X
	padX, padY := gtx.Dp(14), gtx.Dp(10)
	room := max(0, width-2*padX)
	style := mono(th, 12)
	long := c.measure(gtx, th, style, room, subject)
	if c.more.Clicked(gtx) {
		c.open = !c.open
	}

	text := func(value string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, style, th.R.Fg, value) }
	}
	var parts []layout.Widget
	switch {
	case long && !c.open:
		c.more.Label = i18n.T("Show all")
		parts = []layout.Widget{text(c.head), c.control(th, i18n.Tf("%d more characters are not shown.", c.hidden)), text(c.tail)}
	case long:
		c.more.Label = i18n.T("Show less")
		parts = []layout.Widget{text(subject), c.control(th, "")}
	default:
		parts = []layout.Widget{text(subject)}
	}

	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(room, gtx.Constraints.Max.Y)}
	body, bodyDims := record(inner, func(gtx layout.Context) layout.Dimensions {
		return stack(gtx, gtx.Dp(th.Sp.S2), parts...)
	})
	size := image.Pt(width, bodyDims.Size.Y+2*padY)
	bounds := image.Rectangle{Max: size}
	plane := th.R.Field
	if tone != palette.Idle {
		plane = th.R.MineralField(tone)
	}
	kit.FieldSurface(gtx, th, bounds, gtx.Dp(th.Cut.Small), plane, 0, false)
	named(gtx, bounds, subject, i18n.T("The exact subject"))
	place(gtx, image.Pt(padX, padY), body)
	return layout.Dimensions{Size: size}
}

// control is a row with a plaque at its end and, when words is not empty,
// the sentence it belongs to at its start.
func (c *command) control(th *theme.Theme, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		c.more.Kind, c.more.Small = kit.PlaqueLine, true
		button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return c.more.Layout(gtx, th) })
		height := buttonDims.Size.Y
		if words != "" {
			note, noteDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, width-buttonDims.Size.X-gtx.Dp(th.Sp.S3))
				return prose(gtx, th, th.T.Detail, th.R.Fg2, words)
			})
			height = max(height, noteDims.Size.Y)
			place(gtx, image.Pt(0, (height-noteDims.Size.Y)/2), note)
		}
		place(gtx, image.Pt(width-buttonDims.Size.X, (height-buttonDims.Size.Y)/2), button)
		return layout.Dimensions{Size: image.Pt(width, height)}
	}
}
