package kura

import (
	"image"
	"image/color"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// copyText puts text on the clipboard.
func copyText(gtx layout.Context, text string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
}

// newPass is a passphrase being chosen: typed twice, with a line that
// reads its strength as it grows.
type newPass struct {
	first, again kit.TextField
	// Label names the first field; empty means "Passphrase".
	Label string
}

func (n *newPass) clear() {
	n.first.SetText("")
	n.again.SetText("")
}

// chosen returns the passphrase when it is long enough and both fields
// agree.
func (n *newPass) chosen() (string, bool) {
	first := n.first.Text()
	return first, len([]rune(first)) >= passphraseMin && first == n.again.Text()
}

// missing says what keeps the passphrase from being chosen yet, and which
// field to go to for it. Both are empty once it can be.
func (n *newPass) missing() (string, *kit.TextField) {
	switch {
	case len([]rune(n.first.Text())) < passphraseMin:
		return i18n.T("Type a passphrase of at least 8 characters first."), &n.first
	case n.first.Text() != n.again.Text():
		return i18n.T("Type the same passphrase again first."), &n.again
	}
	return "", nil
}

// strengthMeter is the kit's meter on a track one step stronger than the
// kit gives it: its own track is the field tone, which on the page's
// ground can hardly be told apart.
func strengthMeter(gtx layout.Context, th *theme.Theme, fraction float64, ink color.NRGBA) layout.Dimensions {
	height := max(1, gtx.Dp(tokens.SizeBladeTrack))
	size := gtx.Constraints.Constrain(image.Pt(gtx.Constraints.Max.X, height))
	track := image.Rectangle{Max: size}
	cut := 0
	if th.Design.Profile().Round {
		cut = max(1, size.Y/2)
	}
	kit.Fill(gtx, th, track, cut, th.R.Vein)
	if filled := int(float64(size.X) * min(max(fraction, 0), 1)); filled > 0 {
		if cut > 0 {
			area := clip.Outline{Path: kit.Shape(gtx, th, track, cut, cut, cut, cut)}.Op().Push(gtx.Ops)
			defer area.Pop()
		}
		kit.FillBlade(gtx, th, image.Rect(0, 0, filled, size.Y), ink)
	}
	return layout.Dimensions{Size: size}
}

// submitted reports a Return in either field.
func (n *newPass) submitted(gtx layout.Context) bool {
	sent := false
	for _, field := range []*kit.TextField{&n.first, &n.again} {
		for {
			event, ok := field.Update(gtx)
			if !ok {
				break
			}
			if _, submit := event.(widget.SubmitEvent); submit {
				sent = true
			}
		}
	}
	return sent
}

func (n *newPass) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	n.first.Label = n.Label
	if n.first.Label == "" {
		n.first.Label = i18n.T("Passphrase")
	}
	n.first.Secret, n.first.Submit = true, true
	n.again.Label, n.again.Secret, n.again.Submit = i18n.T("Type it again"), true, true
	n.again.Error = ""
	if again := n.again.Text(); again != "" && again != n.first.Text() {
		n.again.Error = i18n.T("The two are not the same yet.")
	}
	reading := judge(n.first.Text())
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return n.first.Layout(gtx, th) }),
		space(th.Sp.S2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return strengthMeter(gtx, th, reading.Fraction, th.R.Stone(reading.Tone))
		}),
		space(th.Sp.S1),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := prose(th, th.T.Caption, th.R.Fg2, reading.Words)(gtx)
			dims.Size.Y = max(dims.Size.Y, gtx.Sp(th.T.Caption.Line))
			return dims
		}),
		space(th.Sp.S3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return n.again.Layout(gtx, th) }),
	)
}

// codeCard shows a recovery code the one time Kura gives it out.
type codeCard struct {
	code  string
	copy  kit.Plaque
	saved kit.Toggle
}

func (c *codeCard) show(code string) {
	c.code, c.saved.Value = code, false
}

func (c *codeCard) clear() { c.code, c.saved.Value = "", false }

func (c *codeCard) Layout(gtx layout.Context, th *theme.Theme, toast func(string)) layout.Dimensions {
	if c.copy.Clicked(gtx) {
		copyText(gtx, c.code)
		toast(i18n.T("Recovery code copied. Clear the clipboard once it is stored."))
	}
	c.copy.Kind, c.copy.Label, c.copy.Icon, c.copy.Small = kit.PlaqueTonal, i18n.T("Copy the code"), iconCopy, true
	c.saved.Label = i18n.T("I saved it somewhere safe")
	groups := strings.Split(c.code, "-")
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			pad := gtx.Dp(th.Sp.S4)
			style := mono(th, 17)
			// two rows of four, so a group is never split and the whole code reads in one look
			per := (len(groups) + 1) / 2
			cell := (width - 2*pad) / max(1, per)
			lineHeight := gtx.Sp(style.Line) + gtx.Dp(th.Sp.S2)
			height := 2*pad + 2*lineHeight - gtx.Dp(th.Sp.S2)
			bounds := image.Rectangle{Max: image.Pt(width, height)}
			cut := gtx.Dp(th.Cut.Mid)
			kit.Fill(gtx, th, bounds, cut, th.R.Field)
			kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Vein)
			for i, group := range groups {
				call, dims := record(gtx, kit.Text(th, style, th.R.Fg, group))
				x := pad + (i%per)*cell + (cell-dims.Size.X)/2
				place(gtx, image.Pt(x, pad+(i/per)*lineHeight), call)
			}
			named(gtx, bounds, i18n.T("Recovery code"), c.code)
			return layout.Dimensions{Size: bounds.Max}
		}),
		space(th.Sp.S3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.copy.Layout(gtx, th) }),
				gapX(th.Sp.S4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.saved.Layout(gtx, th) }),
			)
		}),
	)
}
