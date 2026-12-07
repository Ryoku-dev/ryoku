package harnesses

import (
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

var iconCopy = kit.Icon(symbols.ContentCopy)

// setupText is the setup prompt of one harness as the daemon words it.
type setupText struct {
	loading bool
	loaded  bool
	text    string
	failure string
	// wanted is true when the reader asked to copy before the text arrived.
	wanted bool
}

type setupView struct {
	texts map[string]*setupText
	copy  kit.Plaque
}

func (v *setupView) text(store *conn.Store, id string) *setupText {
	if v.texts == nil {
		v.texts = map[string]*setupText{}
	}
	t := v.texts[id]
	if t == nil {
		t = &setupText{}
		v.texts[id] = t
	}
	if !t.loaded && !t.loading && t.failure == "" {
		t.loading = true
		store.HarnessSetupPrompt(id, func(result wire.Text, err error) {
			t.loading = false
			if err != nil {
				t.failure = sentence(err)
				return
			}
			t.loaded, t.text = true, result.Text
		})
	}
	return t
}

// layoutSetup offers the prompt a person pastes into the harness so that
// it sets itself up: its first lines to see what it is, and the copy.
func (p *Page) layoutSetup(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.setup
	t := v.text(env.Conn, h.ID)
	if v.copy.Clicked(gtx) {
		if t.failure != "" {
			// a second press is the reader asking again
			t.failure = ""
			t = v.text(env.Conn, h.ID)
		}
		t.wanted = true
	}
	if t.wanted && t.loaded {
		t.wanted = false
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(t.text))})
		env.Toast(i18n.T("The setup prompt is on the clipboard."))
	}

	var preview layout.Widget
	if t.loaded {
		preview = func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			pad := gtx.Dp(th.Sp.S3)
			body, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, width-2*pad)
				return kit.Label{Style: mono(th, 11), Color: th.R.Fg2, MaxLines: 3}.Layout(gtx, th, t.text)
			})
			bounds := image.Rect(0, 0, width, dims.Size.Y+2*pad)
			cut := gtx.Dp(th.Cut.Small)
			kit.Fill(gtx, th, bounds, cut, th.R.Field)
			kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Edge)
			place(gtx, image.Pt(pad, pad), body)
			return layout.Dimensions{Size: image.Pt(width, bounds.Dy()+gtx.Dp(th.Sp.S3))}
		}
	}
	v.copy.Kind, v.copy.Icon, v.copy.Label = kit.PlaqueTonal, iconCopy, i18n.T("Copy the setup prompt")
	v.copy.Busy = t.wanted && t.loading
	return column(gtx,
		prose(th, th.T.Body, th.R.Fg2, i18n.Tf("Paste this into %s and it sets itself up by hand: it installs Oni's skill, registers itself and asks which model to use.", h.Name)),
		gap(th.Sp.S3), preview,
		func(gtx layout.Context) layout.Dimensions { return v.copy.Layout(gtx, th) },
		fault(th, t.failure),
	)
}
