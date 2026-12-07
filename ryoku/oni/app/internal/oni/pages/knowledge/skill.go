package knowledge

import (
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var (
	iconSheet = kit.Icon(symbols.Description)
	iconCopy  = kit.Icon(symbols.ContentCopy)
	iconRead  = kit.Icon(symbols.ArrowForward)
)

// skillFile is where a harness keeps the text, under its own skills folder.
const skillFile = "ryoku-oni/SKILL.md"

// skill is the text every connected harness is given about Oni.
type skill struct {
	loaded  bool
	loading bool
	text    string
	problem string

	read  kit.Plaque
	copy  kit.Plaque
	again kit.Plaque
}

// load reads the text. A daemon that came back may be a newer one with
// other words, so every connection is asked; the text already shown stays
// up if that asking fails.
func (s *skill) load(env *pages.Env) {
	if s.loading {
		return
	}
	s.loading = true
	env.Conn.HarnessSkill(func(result wire.Text, err error) {
		s.loading = false
		if err != nil {
			if !s.loaded {
				s.problem = sentence(err)
			}
			return
		}
		s.text, s.loaded, s.problem = result.Text, true, ""
	})
}

// toClipboard copies the text as a harness gets it and says so.
func (s *skill) toClipboard(gtx layout.Context, env *pages.Env) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s.text))})
	env.Toast(i18n.T("The skill text is on the clipboard."))
}

// measure says how long the text is: its lines, its words and about how
// many tokens a harness spends to read it.
func (s *skill) measure() string {
	lines := strings.Count(strings.TrimRight(s.text, "\n"), "\n") + 1
	words := len(strings.Fields(s.text))
	return i18n.Tf("%d lines · %s words · about %s tokens", lines, grouped(int64(words)), widgets.Compact(float64(len(s.text)/4)))
}

// summary is the line a harness reads to decide whether the skill applies:
// the description in the text's own header.
func (s *skill) summary() string {
	for _, row := range strings.Split(s.text, "\n") {
		if rest, ok := strings.CutPrefix(row, "description:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// holders says how many harnesses have the text now.
func holders(snap conn.Snapshot) string {
	connected := 0
	for _, h := range snap.Harnesses {
		if h.Connected == wire.ConnectedYes {
			connected++
		}
	}
	switch {
	case len(snap.Harnesses) == 0:
		return i18n.T("Connecting a harness installs this text there. None is registered yet.")
	case connected == 0:
		return i18n.T("Connecting a harness installs this text there. None is connected yet.")
	}
	return i18n.Tf("Connecting a harness installs this text there. %d of %d have it now.", connected, len(snap.Harnesses))
}

// Layout draws the section on the page: the text as one document, with the
// ways to read and to copy it. It reports a press on Read.
func (s *skill) Layout(gtx layout.Context, env *pages.Env, n int) (layout.Dimensions, bool) {
	th := env.Th
	if s.again.Clicked(gtx) {
		s.load(env)
	}
	open := s.read.Clicked(gtx) && s.loaded
	if s.copy.Clicked(gtx) && s.loaded {
		s.toClipboard(gtx, env)
	}
	dims := section(gtx, th, i18n.T("What harnesses are told"), n,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions { return s.document(gtx, env) })
		},
	)
	return dims, open
}

// document is the card that stands for the text.
func (s *skill) document(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	width := gtx.Constraints.Max.X
	switch {
	case !s.loaded && s.problem != "":
		s.again.Kind, s.again.Label, s.again.Busy = kit.PlaqueTonal, i18n.T("Try again"), s.loading
		return stack(gtx, th.Sp.S3,
			func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Body, th.R.Fg, s.problem) },
			func(gtx layout.Context) layout.Dimensions { return free(gtx, s.again.Layout, th) },
		)
	case !s.loaded:
		return kit.Skeleton{Active: true, Rows: 2}.Layout(gtx, th)
	}
	return stack(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(18)
			height := gtx.Dp(20)
			put(gtx, image.Pt(0, (height-side)/2), func(gtx layout.Context) layout.Dimensions { return glyph(gtx, iconSheet, side, th.R.Fg2) })
			x := side + gtx.Dp(th.Sp.S2)
			name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, mono(th, 12), th.R.Fg, skillFile) })
			place(gtx, image.Pt(x, (height-nameDims.Size.Y)/2), name)
			x += nameDims.Size.X + gtx.Dp(th.Sp.S4)
			measure := s.measure()
			facts, factsDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, measure) })
			// the measure gives way before it would crowd the name
			if x+factsDims.Size.X <= width {
				place(gtx, image.Pt(width-factsDims.Size.X, (height-factsDims.Size.Y)/2), facts)
			}
			named(gtx, image.Rect(0, 0, width, height), skillFile, measure)
			return layout.Dimensions{Size: image.Pt(width, height)}
		},
		func(gtx layout.Context) layout.Dimensions { return s.body(gtx, env.Snap, th) },
	)
}

// body is the card under its name: what the text is for and who has it,
// with the two things to do beside the words.
func (s *skill) body(gtx layout.Context, snap conn.Snapshot, th *theme.Theme) layout.Dimensions {
	width := gtx.Constraints.Max.X
	s.copy.Kind, s.copy.Icon, s.copy.Label = kit.PlaqueQuiet, iconCopy, i18n.T("Copy")
	s.read.Kind, s.read.Icon, s.read.Label = kit.PlaqueTonal, iconRead, i18n.T("Read it")
	read, readDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return s.read.Layout(gtx, th) })
	copied, copyDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return s.copy.Layout(gtx, th) })
	gap := gtx.Dp(th.Sp.S2)
	buttons := copyDims.Size.X + gap + readDims.Size.X
	room := width - buttons - gtx.Dp(th.Sp.S5)
	// too narrow for both on one line: the words take the width and the plaques go under them
	below := room < gtx.Dp(300)
	if below {
		room = width
	}
	words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return stack(gtx, th.Sp.S1,
			func(gtx layout.Context) layout.Dimensions {
				summary := s.summary()
				if summary == "" {
					return layout.Dimensions{}
				}
				return prose(gtx, th, th.T.Body, th.R.Fg, summary)
			},
			func(gtx layout.Context) layout.Dimensions {
				return prose(gtx, th, th.T.Detail, th.R.Fg2, holders(snap))
			},
		)
	})
	if below {
		place(gtx, image.Point{}, words)
		y := wordsDims.Size.Y + gtx.Dp(th.Sp.S3)
		place(gtx, image.Pt(0, y), copied)
		place(gtx, image.Pt(copyDims.Size.X+gap, y), read)
		return layout.Dimensions{Size: image.Pt(width, y+readDims.Size.Y)}
	}
	height := max(wordsDims.Size.Y, readDims.Size.Y)
	place(gtx, image.Pt(0, (height-wordsDims.Size.Y)/2), words)
	place(gtx, image.Pt(width-buttons, (height-copyDims.Size.Y)/2), copied)
	place(gtx, image.Pt(width-readDims.Size.X, (height-readDims.Size.Y)/2), read)
	return layout.Dimensions{Size: image.Pt(width, height)}
}
