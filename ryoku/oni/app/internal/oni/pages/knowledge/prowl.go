package knowledge

import (
	"image"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var iconRefresh = kit.Icon(symbols.Refresh)

// arrival is the motion of a project row an index run just added: it opens
// to its height and stays lit for a moment, so the eye finds what changed.
type arrival struct {
	open, lit anim.Tween
	started   bool
}

// prowl is the code index: whether Prowl is here, what it has indexed, what
// that spared, and the one thing to do, which is to index another folder.
type prowl struct {
	loaded  bool
	loading bool
	report  report
	// problem is why the last reading failed; the last good report stays up.
	problem string

	refresh kit.IconPlaque
	again   kit.Plaque

	saved, answers, each widgets.Rolling
	// grow draws each project's share of what was spared out to its length,
	// once, when the table first shows.
	grow  anim.Tween
	grown bool

	field kit.TextField
	index kit.Plaque
	// busy is true from a press on Index until Prowl has answered.
	busy   bool
	failed string
	note   string
	// saidOf is the field's text that failed or note speaks of: they stand
	// until the reader types something else.
	saidOf string
	fresh  map[string]*arrival

	home     string
	homeRead bool
}

func (p *prowl) load(env *pages.Env) {
	if p.loading {
		return
	}
	p.loading = true
	env.Conn.ProwlStatus(func(result wire.ProwlResult, err error) {
		p.loading = false
		p.take(result, err)
	})
}

// take puts a reading up, or says why it could not.
func (p *prowl) take(result wire.ProwlResult, err error) bool {
	if err != nil {
		p.problem = sentence(err)
		return false
	}
	read, ok := parseReport(result.Report)
	if !ok {
		p.problem = i18n.T("Prowl's report could not be read.")
		return false
	}
	p.report, p.loaded, p.problem = read, true, ""
	return true
}

// folder is the reader's home, read once: paths under it are shown and
// taken the short way.
func (p *prowl) folder() string {
	if !p.homeRead {
		p.home, _ = os.UserHomeDir()
		p.homeRead = true
	}
	return p.home
}

// submit asks Prowl to index what the field holds.
func (p *prowl) submit(env *pages.Env) {
	if p.busy {
		return
	}
	home := p.folder()
	typed := p.field.Text()
	dir := untilde(strings.TrimSpace(typed), home)
	p.failed, p.note, p.saidOf = "", "", typed
	switch {
	case dir == "":
		p.failed = i18n.T("Type the folder's path first.")
		return
	case !filepath.IsAbs(dir):
		p.failed = i18n.T("Indexing needs the folder's full path, such as /home/you/project.")
		return
	}
	dir = filepath.Clean(dir)
	before := p.report
	p.busy = true
	env.Conn.ProwlIndex(dir, nil, func(result wire.ProwlResult, err error) {
		p.busy = false
		if err != nil {
			p.failed = sentence(err)
			return
		}
		if !p.take(result, nil) {
			return
		}
		added := ""
		for _, known := range p.report.Projects {
			if before.has(known.Root) {
				continue
			}
			if p.fresh == nil {
				p.fresh = map[string]*arrival{}
			}
			p.fresh[known.Root], added = &arrival{}, known.Root
		}
		p.field.SetText("")
		p.saidOf = ""
		if added == "" {
			p.note = i18n.Tf("Prowl already keeps %s indexed.", tilde(dir, home))
		} else {
			p.note = i18n.Tf("Prowl indexed %s.", tilde(added, home))
		}
	})
}

// update reads the presses and the keys of the section before it is drawn.
func (p *prowl) update(gtx layout.Context, env *pages.Env) {
	if p.refresh.Clicked(gtx) || p.again.Clicked(gtx) {
		p.load(env)
	}
	p.field.Submit = true
	enter := false
	for {
		event, ok := p.field.Editor.Update(gtx)
		if !ok {
			break
		}
		switch event.(type) {
		case widget.SubmitEvent:
			enter = true
		case widget.ChangeEvent:
			// what was said about the last path does not hold for the one being typed
			if p.field.Text() != p.saidOf {
				p.failed, p.note = "", ""
			}
		}
	}
	if p.index.Clicked(gtx) || enter {
		p.submit(env)
	}
}

// absent reports that Prowl answered and is not on this machine.
func (p *prowl) absent() bool { return p.loaded && !p.report.Available }

func (p *prowl) Layout(gtx layout.Context, env *pages.Env, n int) layout.Dimensions {
	th := env.Th
	p.update(gtx, env)
	var parts []layout.Widget
	switch {
	case !p.loaded && p.problem != "":
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			p.again.Kind, p.again.Label, p.again.Busy = kit.PlaqueTonal, i18n.T("Try again"), p.loading
			return stack(gtx, th.Sp.S3,
				func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Body, th.R.Fg, p.problem) },
				func(gtx layout.Context) layout.Dimensions { return free(gtx, p.again.Layout, th) },
			)
		})
	case !p.loaded:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: 4}.Layout(gtx, th)
		})
	case p.absent():
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return p.missing(gtx, th) })
	default:
		parts = append(parts,
			func(gtx layout.Context) layout.Dimensions { return p.standing(gtx, th) },
			func(gtx layout.Context) layout.Dimensions {
				return prose(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Harnesses ask Prowl where code is instead of reading whole files. That saves tokens."))
			},
			func(gtx layout.Context) layout.Dimensions { return p.figures(gtx, th) },
		)
		if p.problem != "" {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return prose(gtx, th, th.T.Detail, th.R.Stone(palette.Attention), i18n.Tf("This is the last reading. A newer one failed: %s", p.problem))
			})
		}
		parts = append(parts,
			func(gtx layout.Context) layout.Dimensions { return p.table(gtx, env) },
			func(gtx layout.Context) layout.Dimensions { return p.form(gtx, th) },
		)
	}
	return section(gtx, th, i18n.T("Code index"), n, parts...)
}

// free lays a control out at its own size in a row that would stretch it.
func free(gtx layout.Context, control func(layout.Context, *theme.Theme) layout.Dimensions, th *theme.Theme) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return control(gtx, th)
}

// standing is the section's first row: where Prowl is, and directly after
// the path the way to read it again.
func (p *prowl) standing(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	width := gtx.Constraints.Max.X
	p.refresh.Kind, p.refresh.Small, p.refresh.Icon = kit.PlaqueQuiet, true, iconRefresh
	p.refresh.Description, p.refresh.Busy = i18n.T("Read Prowl again"), p.loading
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.refresh.Layout(gtx, th) })
	height := buttonDims.Size.Y
	label := i18n.T("Prowl at")
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, label) })
	place(gtx, image.Pt(0, (height-dims.Size.Y)/2), call)
	x := dims.Size.X + gtx.Dp(6)
	gap := gtx.Dp(th.Sp.S1)
	call, dims = record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-x-buttonDims.Size.X-gap)
		return line(gtx, th, th.T.MonoSm, th.R.Fg, p.report.Binary)
	})
	place(gtx, image.Pt(x, (height-dims.Size.Y)/2), call)
	named(gtx, image.Rect(0, 0, x+dims.Size.X, height), label, p.report.Binary)
	place(gtx, image.Pt(x+dims.Size.X+gap, 0), button)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// missing is the section on a machine without Prowl: what that costs and
// the one thing to do about it.
func (p *prowl) missing(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	p.again.Kind, p.again.Label, p.again.Busy = kit.PlaqueTonal, i18n.T("Check again"), p.loading
	return stack(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions {
			return prose(gtx, th, th.T.Body, th.R.Fg, i18n.T("Prowl is not on this machine, so harnesses read whole files to find their way through code."))
		},
		func(gtx layout.Context) layout.Dimensions {
			return prose(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Prowl comes with Ryoku as the prowl-bin package. Updating Ryoku puts it back; then check again."))
		},
		func(gtx layout.Context) layout.Dimensions { return free(gtx, p.again.Layout, th) },
	)
}

// figures are what the index spared, in Prowl's own count.
func (p *prowl) figures(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	r := p.report
	exact := func(v float64) string { return grouped(int64(v + .5)) }
	p.saved.Value, p.saved.Format = float64(r.Savings.SavedTokens), widgets.Compact
	p.answers.Value, p.answers.Format = float64(r.Savings.Queries), exact
	each := float64(0)
	if r.Savings.Queries > 0 {
		each = float64(r.Savings.SavedTokens) / float64(r.Savings.Queries)
	}
	p.each.Value, p.each.Format = each, exact
	cells := []struct {
		label, detail string
		number        *widgets.Rolling
	}{
		{i18n.T("Tokens spared"), i18n.T("Prowl's own estimate"), &p.saved},
		{i18n.T("Questions answered"), i18n.T("from the index, not from files"), &p.answers},
		{i18n.T("Per answer"), i18n.T("tokens spared, on average"), &p.each},
	}
	width := gtx.Constraints.Max.X
	gap := gtx.Dp(th.Sp.S4)
	cell := (width - gap*(len(cells)-1)) / len(cells)
	height := 0
	for index, c := range cells {
		x := index * (cell + gap)
		inner := gtx
		inner.Constraints = layout.Constraints{Max: image.Pt(cell, gtx.Constraints.Max.Y)}
		offset := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		at := caps(inner, th, th.R.Fg2, c.label).Size.Y + gtx.Dp(6)
		number := put(inner, image.Pt(0, at), func(gtx layout.Context) layout.Dimensions { return c.number.Layout(gtx, th) })
		at += number.Size.Y + gtx.Dp(2)
		detail := put(inner, image.Pt(0, at), func(gtx layout.Context) layout.Dimensions {
			return prose(gtx, th, th.T.Detail, th.R.Fg2, c.detail)
		})
		at += detail.Size.Y
		named(inner, image.Rect(0, 0, cell, at), c.label, c.number.Format(c.number.Value)+" "+c.detail)
		offset.Pop()
		height = max(height, at)
	}
	for index := 1; index < len(cells); index++ {
		x := index*(cell+gap) - gap/2
		fill(gtx, image.Rect(x, 0, x+1, height), th.R.Line())
	}
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// column is one figure column of the projects table, set from the right.
type column struct {
	label string
	width int
}

const (
	// spareColumn is the Spared column's width in dp: the figure, then to
	// its left the project's share of all that was spared as a small bar.
	spareColumn = 108
	// spareFigure is the room the figure takes at the column's right edge.
	spareFigure = 40
	// shareTrack is the length of a project's share bar in dp.
	shareTrack = 36
)

// table lists the indexed projects: each with its size, what it spared and
// its age.
func (p *prowl) table(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	width := gtx.Constraints.Max.X
	if len(p.report.Projects) == 0 {
		return prose(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Nothing is indexed yet. Index a folder below, or work in a project with a connected harness and Oni indexes it."))
	}
	columns := []column{
		{i18n.T("Files"), gtx.Dp(64)},
		{i18n.T("Symbols"), gtx.Dp(80)},
		{i18n.T("Spared"), gtx.Dp(spareColumn)},
		{i18n.T("Indexed"), gtx.Dp(100)},
	}
	if width < gtx.Dp(540) {
		// the symbol count is the one a narrow table can do without
		columns = append(columns[:1], columns[2:]...)
	}
	figures := 0
	for _, c := range columns {
		figures += c.width
	}

	headHeight := gtx.Dp(24)
	label, labelDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, i18n.T("Project")) })
	place(gtx, image.Pt(0, (headHeight-labelDims.Size.Y)/2), label)
	right := width
	for index := len(columns) - 1; index >= 0; index-- {
		c := columns[index]
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, c.label) })
		place(gtx, image.Pt(right-dims.Size.X, (headHeight-dims.Size.Y)/2), call)
		right -= c.width
	}
	fill(gtx, image.Rect(0, headHeight-1, width, headHeight), th.R.Vein)

	p.grow.Duration, p.grow.Ease = th.Motion.CountUp, anim.EaseChisel
	if !p.grown {
		p.grown = true
		p.grow.Set(gtx, 0)
	}
	p.grow.Set(gtx, 1)
	grown := p.grow.Value(gtx)
	at := headHeight
	for _, known := range p.report.Projects {
		share := float32(0)
		if total := p.report.Savings.SavedTokens; total > 0 && known.Error == "" {
			share = min(1, float32(known.Status.Savings.SavedTokens)/float32(total))
		}
		offset := op.Offset(image.Pt(0, at)).Push(gtx.Ops)
		at += p.row(gtx, env, known, columns, figures, share, grown)
		offset.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, at)}
}

// rowHeight is a project row's height in dp: a name over its path.
const rowHeight = 44

// row draws one project and returns the height it takes, which is less than
// a row's while it arrives. Its project's share of everything spared stands
// as a small bar in the Spared column, drawn out to its length by grown;
// the divider under the row is the same hairline for every row.
func (p *prowl) row(gtx layout.Context, env *pages.Env, known project, columns []column, figures int, share, grown float32) int {
	th := env.Th
	width, full := gtx.Constraints.Max.X, gtx.Dp(rowHeight)
	height, opacity, lit := full, float32(1), float32(0)
	if a := p.fresh[known.Root]; a != nil {
		if !a.started {
			a.started = true
			a.open.Duration, a.open.Ease = th.Motion.Move, anim.EaseChisel
			a.open.Set(gtx, 0)
			a.open.Set(gtx, 1)
			a.lit.Duration, a.lit.Ease = th.Motion.Highlight, anim.EaseChisel
			a.lit.Set(gtx, 1)
			a.lit.Set(gtx, 0)
		}
		opacity, lit = a.open.Value(gtx), a.lit.Value(gtx)
		height = int(float32(full)*opacity + .5)
		if opacity >= 1 && lit <= 0 {
			delete(p.fresh, known.Root)
		}
	}
	if height <= 0 {
		return 0
	}
	area := clip.Rect(image.Rect(0, 0, width, height)).Push(gtx.Ops)
	defer area.Pop()
	fade := paint.PushOpacity(gtx.Ops, opacity)
	defer fade.Pop()
	if lit > 0 {
		kit.Fill(gtx, th, image.Rect(0, 0, width, full-1), gtx.Dp(th.Cut.Small), palette.WithAlpha(th.R.Select(), lit))
	}

	home := p.folder()
	name := known.Name
	if name == "" {
		name = filepath.Base(known.Root)
	}
	room := max(0, width-figures-gtx.Dp(th.Sp.S3))
	text := gtx
	text.Constraints.Max.X = room
	nameDims := put(text, image.Pt(0, gtx.Dp(5)), func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, mono(th, 12), th.R.Fg, name)
	})
	put(text, image.Pt(0, gtx.Dp(5)+nameDims.Size.Y), func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Mono, th.R.Fg2, tilde(known.Root, home))
	})

	said := ""
	if known.Error != "" {
		said = unreadable(known.Error)
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = figures
			return line(gtx, th, th.T.Detail, th.R.Stone(palette.Attention), said)
		})
		place(gtx, image.Pt(width-dims.Size.X, (full-dims.Size.Y)/2), call)
	} else {
		values := map[string]string{
			i18n.T("Files"):   grouped(int64(known.Status.Counts.Files)),
			i18n.T("Symbols"): grouped(int64(known.Status.Counts.Symbols)),
			i18n.T("Spared"):  widgets.Compact(float64(known.Status.Savings.SavedTokens)),
			i18n.T("Indexed"): known.age(env.Now()),
		}
		right := width
		for index := len(columns) - 1; index >= 0; index-- {
			c := columns[index]
			value := values[c.label]
			call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = c.width
				return line(gtx, th, mono(th, 11), th.R.Fg, value)
			})
			place(gtx, image.Pt(right-dims.Size.X, (full-dims.Size.Y)/2), call)
			if c.label == i18n.T("Spared") {
				shareBar(gtx, th, right, full, share, grown)
			}
			right -= c.width
		}
		said = i18n.Tf("%s files, %s symbols, indexed %s", values[i18n.T("Files")], values[i18n.T("Symbols")], values[i18n.T("Indexed")])
	}
	named(gtx, image.Rect(0, 0, width, full), name, said)
	fill(gtx, image.Rect(0, full-1, width, full), th.R.Line())
	return height
}

// shareBar draws a project's share of everything spared as a short meter
// in the Spared column, to the left of the figure it belongs to. The kit
// draws the track and the fill in each design's own shape. Its meter turns
// amber near full, which would say "alert" about a project that merely
// keeps most of the savings, so the meter draws the track alone and the
// fill is the kit's plain blade in the ink of the figures.
func shareBar(gtx layout.Context, th *theme.Theme, right, full int, share, grown float32) {
	track := gtx.Dp(shareTrack)
	left := right - gtx.Dp(spareFigure) - gtx.Dp(th.Sp.S2) - track
	height := max(1, gtx.Dp(tokens.SizeBladeTrack))
	top := (full - height) / 2
	meter := gtx
	meter.Constraints = layout.Constraints{Max: image.Pt(track, height)}
	offset := op.Offset(image.Pt(left, top)).Push(gtx.Ops)
	dims := kit.BladeMeter{}.Layout(meter, th)
	offset.Pop()
	filled := int(float32(track)*share*grown + .5)
	if filled > 0 {
		kit.FillBlade(gtx, th, image.Rect(left, top, left+filled, top+dims.Size.Y), th.R.Fg2)
	}
	named(gtx, image.Rect(left, top, left+track, top+dims.Size.Y), i18n.T("Share of tokens spared"), i18n.Tf("%d percent", int(share*100+.5)))
}

// form is the one thing to do here: index another folder.
func (p *prowl) form(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	width := gtx.Constraints.Max.X
	p.field.Label, p.field.Mono, p.field.Placeholder = i18n.T("Index a folder"), true, i18n.T("/home/you/project")
	p.field.Error = p.failed
	p.index.Kind, p.index.Label = kit.PlaqueTonal, i18n.T("Index")

	// while Prowl works the plaque is held, not marked: the plaque keeps its
	// width when busy and has no room for a mark beside so short a word,
	// and the working mark already stands with the sentence under the field
	held := gtx
	if p.busy {
		held = gtx.Disabled()
	}
	button, buttonDims := record(held, func(gtx layout.Context) layout.Dimensions { return p.index.Layout(gtx, th) })
	gap := gtx.Dp(th.Sp.S2)
	field := held
	field.Constraints = layout.Constraints{Min: image.Pt(max(0, width-buttonDims.Size.X-gap), 0), Max: image.Pt(max(0, width-buttonDims.Size.X-gap), gtx.Constraints.Max.Y)}
	fieldDims := p.field.Layout(field, th)
	// the plaque stands beside the field's box, which starts under the field's label
	box := gtx.Sp(th.T.Detail.Line) + gtx.Dp(tokens.SizeTextFieldLabelGap)
	place(gtx, image.Pt(width-buttonDims.Size.X, box+(gtx.Dp(tokens.SizeTextFieldHeight)-buttonDims.Size.Y)/2), button)
	height := fieldDims.Size.Y
	if p.failed != "" {
		return layout.Dimensions{Size: image.Pt(width, height)}
	}

	height += gtx.Dp(tokens.SizeTextFieldHelpGap)
	x := 0
	said := i18n.T("Rarely needed: a connected harness gets its project indexed the first time it works there.")
	ink := th.R.Fg2
	switch {
	case p.busy:
		said = i18n.T("Prowl is reading the folder. A first index can take half a minute.")
		mark := put(gtx, image.Pt(0, height+gtx.Dp(1)), func(gtx layout.Context) layout.Dimensions {
			return kit.Working{Active: true, Size: 14}.Layout(gtx, th)
		})
		x = mark.Size.X + gtx.Dp(th.Sp.S2)
	case p.note != "":
		said, ink = p.note, th.R.Fg
	}
	message := gtx
	message.Constraints.Max.X = max(0, width-x)
	dims := put(message, image.Pt(x, height), func(gtx layout.Context) layout.Dimensions {
		return prose(gtx, th, th.T.Caption, ink, said)
	})
	return layout.Dimensions{Size: image.Pt(width, height+dims.Size.Y)}
}
