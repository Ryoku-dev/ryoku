package knowledge

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

var iconBack = kit.Icon(symbols.ArrowBack)

// tone says what a run of the text is, which decides its ink.
type tone uint8

const (
	// said is the prose a harness reads.
	said tone = iota
	// literal is what the prose quotes for the harness to type: a command.
	literal
	// mark is the text's own scaffolding: its header, a comment, a backtick.
	mark
	// title is a heading's words.
	title
)

// run is a stretch of one line in one ink.
type run struct {
	text string
	tone tone
}

// row is one line of the sheet as it is set: a line of the text, or the
// part of one that fits the measure. number is the line's place in the text
// and zero on a continuation.
type row struct {
	number int
	runs   []run
}

// runs splits one line of the text into its inks.
func runs(text string, header bool) []run {
	switch {
	case header:
		if name, value, ok := strings.Cut(text, ":"); ok {
			return []run{{name + ":", mark}, {value, said}}
		}
		return []run{{text, mark}}
	case strings.HasPrefix(text, "<!--"):
		return []run{{text, mark}}
	case strings.HasPrefix(text, "#"):
		rest := strings.TrimLeft(text, "#")
		return []run{{text[:len(text)-len(rest)], mark}, {rest, title}}
	}
	var out []run
	quoted := false
	for text != "" {
		before, after, found := strings.Cut(text, "`")
		if before != "" {
			kind := said
			if quoted {
				kind = literal
			}
			out = append(out, run{before, kind})
		}
		if !found {
			break
		}
		out = append(out, run{"`", mark})
		quoted, text = !quoted, after
	}
	return out
}

// set breaks the text into rows no longer than measure characters, at its
// blanks, keeping every character: what is shown is what is copied. A row
// is broken between words whatever their ink, so a quote mark stays on the
// word it opens or closes.
func set(text string, measure int) []row {
	measure = max(measure, 8)
	var rows []row
	header := false
	for index, source := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		parts := []run{{source, mark}}
		if source == "---" && (index == 0 || header) {
			header = index == 0
		} else {
			parts = runs(source, header)
		}
		// inks holds the ink of each byte of the line
		inks := make([]tone, 0, len(source))
		for _, part := range parts {
			for range len(part.text) {
				inks = append(inks, part.tone)
			}
		}
		current := row{number: index + 1}
		filled := 0
		push := func(from, to int) {
			filled += utf8.RuneCountInString(source[from:to])
			for from < to {
				end := from + 1
				for end < to && inks[end] == inks[from] {
					end++
				}
				if last := len(current.runs) - 1; last >= 0 && current.runs[last].tone == inks[from] {
					current.runs[last].text += source[from:end]
				} else {
					current.runs = append(current.runs, run{source[from:end], inks[from]})
				}
				from = end
			}
		}
		wrap := func() {
			rows = append(rows, current)
			current, filled = row{}, 0
		}
		for at := 0; at < len(source); {
			// a piece is a word with the blanks that follow it
			end := at
			for end < len(source) && source[end] != ' ' {
				end++
			}
			word := utf8.RuneCountInString(source[at:end])
			for end < len(source) && source[end] == ' ' {
				end++
			}
			if filled > 0 && filled+word > measure {
				wrap()
			}
			for word > measure {
				// a word longer than the measure is broken where the line ends
				cut := at
				for range measure {
					_, size := utf8.DecodeRuneInString(source[cut:])
					cut += size
				}
				push(at, cut)
				wrap()
				at = cut
				word -= measure
			}
			push(at, end)
			at = end
		}
		rows = append(rows, current)
	}
	return rows
}

// reader is the sheet: the skill text set in mono with its line numbers,
// as a harness has it on disk.
type reader struct {
	back kit.IconPlaque
	copy kit.Plaque

	list widgets.List
	rail kit.ScrollRail

	rows    []row
	text    string
	measure int
}

// Layout draws the sheet over the whole stage. It reports a press on Back.
func (r *reader) Layout(gtx layout.Context, env *pages.Env, text *skill) (layout.Dimensions, bool) {
	th := env.Th
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	closed := r.back.Clicked(gtx)
	if r.copy.Clicked(gtx) && text.loaded {
		text.toClipboard(gtx, env)
	}
	side, width := widgets.Column(gtx, size.X, 900)
	top := gtx.Dp(th.Sp.S4)

	bar := gtx
	bar.Constraints = layout.Constraints{Max: image.Pt(width, size.Y)}
	offset := op.Offset(image.Pt(side, top)).Push(gtx.Ops)
	barDims := r.bar(bar, th, text)
	offset.Pop()

	sheet := image.Rect(side, top+barDims.Size.Y+gtx.Dp(th.Sp.S3), side+width, size.Y-gtx.Dp(th.Sp.S4))
	if sheet.Dy() > gtx.Dp(80) {
		offset := op.Offset(sheet.Min).Push(gtx.Ops)
		inner := gtx
		inner.Constraints = layout.Exact(sheet.Size())
		r.sheet(inner, env, text)
		offset.Pop()
	}
	return layout.Dimensions{Size: size}, closed
}

// bar is the line over the sheet: the way back, what this is, how long it
// is and the copy.
func (r *reader) bar(gtx layout.Context, th *theme.Theme, text *skill) layout.Dimensions {
	width := gtx.Constraints.Max.X
	r.back.Kind, r.back.Icon, r.back.Description = kit.PlaqueQuiet, iconBack, i18n.T("Back to Knowledge")
	r.copy.Kind, r.copy.Icon, r.copy.Label = kit.PlaqueTonal, iconCopy, i18n.T("Copy")
	back, backDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return r.back.Layout(gtx, th) })
	height := backDims.Size.Y
	place(gtx, image.Point{}, back)
	x := backDims.Size.X + gtx.Dp(th.Sp.S3)
	name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Title, th.R.Fg, i18n.T("What harnesses are told"))
	})
	place(gtx, image.Pt(x, (height-nameDims.Size.Y)/2), name)
	x += nameDims.Size.X + gtx.Dp(th.Sp.S4)

	control := gtx
	if !text.loaded {
		control = gtx.Disabled()
	}
	copied, copyDims := record(control, func(gtx layout.Context) layout.Dimensions { return r.copy.Layout(gtx, th) })
	right := width - copyDims.Size.X
	if text.loaded {
		measure := text.measure()
		facts, factsDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, measure) })
		if at := right - gtx.Dp(th.Sp.S4) - factsDims.Size.X; at >= x {
			place(gtx, image.Pt(at, (height-factsDims.Size.Y)/2), facts)
			named(gtx, image.Rect(at, 0, at+factsDims.Size.X, height), i18n.T("Length"), measure)
		}
	}
	place(gtx, image.Pt(right, (height-copyDims.Size.Y)/2), copied)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// inks are the sheet's four inks. The prose is the second ink and what it
// quotes the first, so the commands a harness will type stand out of the
// sentences around them without a plate under each.
func inks(th *theme.Theme) [4]color.NRGBA {
	return [4]color.NRGBA{said: th.R.Fg2, literal: th.R.Fg, mark: faint(th), title: th.R.Fg}
}

// sheet draws the document: a strip with the file's name, then its rows.
func (r *reader) sheet(gtx layout.Context, env *pages.Env, text *skill) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	cut := gtx.Dp(th.Cut.Mid)
	kit.SlabSurface(gtx, th, bounds, cut, th.R.Slab)
	inset := gtx.Dp(th.Sp.S4)

	strip := gtx.Dp(36)
	// a file's name is set as it is spelled, not in capitals
	put(gtx, image.Pt(inset, (strip-gtx.Sp(th.T.Mono.Line))/2), func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Mono, th.R.Fg2, skillFile)
	})
	fill(gtx, image.Rect(inset, strip-1, size.X-inset, strip), th.R.Vein)

	body := image.Rect(0, strip, size.X, size.Y-gtx.Dp(th.Sp.S2))
	offset := op.Offset(body.Min).Push(gtx.Ops)
	defer offset.Pop()
	area := clip.Rect(image.Rectangle{Max: body.Size()}).Push(gtx.Ops)
	defer area.Pop()
	gtx.Constraints = layout.Exact(body.Size())

	switch {
	case !text.loaded && text.problem != "":
		return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return prose(gtx, th, th.T.Body, th.R.Fg, text.problem)
		})
	case !text.loaded:
		return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: 4}.Layout(gtx, th)
		})
	}

	style := mono(th, 11)
	// ten figures measured as one, so the measure comes from the face itself
	probe, probeDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, style, th.R.Fg, "0000000000") })
	_ = probe
	advance := max(float32(probeDims.Size.X)/10, 1)
	gutter := int(advance*4+.5) + gtx.Dp(th.Sp.S3)
	measure := min(int(float32(body.Dx()-2*inset-gutter)/advance), 96)
	if measure != r.measure || text.text != r.text {
		r.rows, r.measure, r.text = set(text.text, measure), measure, text.text
	}
	r.keys(gtx)

	colours := inks(th)
	rowHeight := gtx.Sp(style.Line)
	r.list.Axis = layout.Vertical
	r.list.Layout(gtx, len(r.rows)+2, func(gtx layout.Context, index int) layout.Dimensions {
		// a blank row above and below, so the text starts and ends clear of the sheet's edge
		if index == 0 || index == len(r.rows)+1 {
			return layout.Dimensions{Size: image.Pt(body.Dx(), gtx.Dp(th.Sp.S3))}
		}
		set := r.rows[index-1]
		if set.number > 0 {
			number, numberDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				return line(gtx, th, th.T.MonoSm, faint(th), strconv.Itoa(set.number))
			})
			place(gtx, image.Pt(inset+gutter-gtx.Dp(th.Sp.S3)-numberDims.Size.X, (rowHeight-numberDims.Size.Y)/2), number)
		}
		x := inset + gutter
		for _, part := range set.runs {
			dims := put(gtx, image.Pt(x, 0), func(gtx layout.Context) layout.Dimensions {
				return line(gtx, th, style, colours[part.tone], part.text)
			})
			x += dims.Size.X
		}
		return layout.Dimensions{Size: image.Pt(body.Dx(), rowHeight)}
	})
	r.rail.Layout(gtx, th, &r.list.List, len(r.rows)+2)
	return layout.Dimensions{Size: body.Size()}
}

// keys scrolls the sheet from the keyboard. The sheet is the only thing on
// the stage that reads these keys, so they work wherever the focus is.
func (r *reader) keys(gtx layout.Context) {
	page := max(1, r.list.Position.Count-2)
	for {
		raw, ok := gtx.Event(
			key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NamePageDown}, key.Filter{Name: key.NamePageUp},
			key.Filter{Name: key.NameHome}, key.Filter{Name: key.NameEnd},
		)
		if !ok {
			return
		}
		pressed, isKey := raw.(key.Event)
		if !isKey || pressed.State != key.Press {
			continue
		}
		switch pressed.Name {
		case key.NameDownArrow:
			r.list.ScrollBy(3)
		case key.NameUpArrow:
			r.list.ScrollBy(-3)
		case key.NamePageDown:
			r.list.ScrollBy(float32(page))
		case key.NamePageUp:
			r.list.ScrollBy(float32(-page))
		case key.NameHome:
			r.list.ScrollTo(0)
		case key.NameEnd:
			r.list.ScrollTo(len(r.rows) + 1)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// rewind puts the sheet back at its first line, for the next time it opens.
func (r *reader) rewind() { r.list.ScrollTo(0) }
