package harnesses

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// browserView is the Browser use pane: Oni's own browser, which agents
// drive through typed verbs. It is off until the person turns it on. Its
// programs come with Ryoku; the pane says which are there.
type browserView struct {
	open widgets.Opener
	list widgets.List
	rail kit.ScrollRail
	back kit.Plaque

	status wire.BrowserStatus
	// read is when the status was last asked for.
	read    time.Time
	loaded  bool
	reading bool
	failure string

	row     kit.SettingRow
	toggle  kit.Toggle
	switchy bool
	switchF string
}

// megabytes writes a size the way memory is read: 46 MB.
func megabytes(n int64) string { return i18n.Tf("%d MB", (n+(1<<20)-1)>>20) }

// read asks for browser use again.
func (p *Page) readBrowser(store *conn.Store) {
	v := &p.browser
	if v.reading {
		return
	}
	v.reading = true
	store.BrowserStatus(func(status wire.BrowserStatus, err error) {
		v.reading = false
		if err != nil {
			v.failure = sentence(err)
			return
		}
		v.status, v.loaded, v.failure = status, true, ""
	})
}

// engineName names an engine the way the pane does.
func engineName(engine string) string {
	if engine == wire.BrowserEngineFull {
		return i18n.T("the full browser")
	}
	return i18n.T("the light browser")
}

// browserWords says how browser use stands, in one line.
func (v *browserView) words() string {
	st := v.status
	switch {
	case !st.On:
		return i18n.T("Off")
	case st.Running:
		return i18n.Tf("Running %s, using %s", engineName(st.Engine), megabytes(st.Memory))
	case st.Ready:
		return i18n.T("On, not running. It starts with the next page request.")
	}
	return i18n.T("On, but not ready")
}

// lightWords says what the light engine is and whether it is there.
func lightWords(st wire.BrowserStatus) string {
	if !st.Light {
		return i18n.T("Obscura is not installed. It comes with Ryoku, so updating Ryoku puts it back.")
	}
	return i18n.T("Obscura, a small headless browser with its own engine. Oni uses it first. It does not open pages on this machine or on your private network.")
}

// fullWords says what the full engine is and, when it cannot start, what
// is missing.
func fullWords(st wire.BrowserStatus) string {
	if st.Full {
		return i18n.T("Chromium driven by agent-browser, for pages the light browser cannot run and for harnesses that ask for it.")
	}
	var missing []string
	if !st.AgentBrowser.Present {
		missing = append(missing, "agent-browser")
	}
	if !st.Chromium.Present {
		missing = append(missing, i18n.T("a Chromium-family browser"))
	}
	if len(missing) == 0 {
		return i18n.T("Not available without nsenter, from util-linux.")
	}
	return i18n.Tf("Not available without %s.", strings.Join(missing, i18n.T(" and ")))
}

// paths are the programs an engine runs, one per line.
func paths(programs ...wire.BrowserProgram) string {
	var out []string
	for _, p := range programs {
		if p.Present {
			out = append(out, p.Path)
		}
	}
	return strings.Join(out, "\n")
}

func (p *Page) layoutBrowser(gtx layout.Context, env *pages.Env, narrow bool) layout.Dimensions {
	th, v := env.Th, &p.browser
	size := gtx.Constraints.Max
	if v.back.Clicked(gtx) {
		p.detail = false
	}
	st := v.status

	// the switch
	if v.loaded && !v.switchy {
		v.toggle.Value = st.On
	}
	v.row.Title, v.row.First, v.row.NoReset, v.row.Activatable = i18n.T("Browser use"), true, true, true
	// the whole row is the switch: a press anywhere on it flips it
	flipped := v.row.Row.Clicked(gtx) && v.loaded && !v.switchy
	if flipped {
		v.toggle.Value = !v.toggle.Value
	}
	v.row.Detail = i18n.T("Lets a harness read and use web pages in a browser of Oni's own. Your browser, its logins and its history are never used. Oni asks once for each site.")
	switchRow := func(gtx layout.Context) layout.Dimensions {
		if !v.loaded {
			gtx = gtx.Disabled()
		}
		dims := v.row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.toggle.Layout(gtx, th) })
		if (v.toggle.Changed() || flipped) && !v.switchy {
			value := v.toggle.Value
			v.switchy, v.switchF = true, ""
			env.Conn.SettingsPatch(wire.SettingBrowser, value, func(err error) {
				v.switchy = false
				if err != nil {
					v.switchF = sentence(err)
					return
				}
				p.readBrowser(env.Conn)
			})
		}
		return dims
	}

	rows := []fact{
		{i18n.T("State"), line(th, th.T.Body, th.R.Fg, v.words())},
	}
	var problem layout.Widget
	if v.loaded && st.On && !st.Ready && st.Problem != "" {
		problem = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S3), callout(th, palette.Attention, st.Problem))
		}
	}

	engine := func(words string, present bool, programs ...wire.BrowserProgram) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			tone := th.R.Fg
			if !present {
				tone = th.R.Fg2
			}
			parts := []layout.Widget{prose(th, th.T.Body, tone, words)}
			if where := paths(programs...); where != "" {
				parts = append(parts, gap(th.Sp.S1), prose(th, mono(th, 12), th.R.Fg2, where))
			}
			return column(gtx, parts...)
		}
	}
	engines := []fact{
		{i18n.T("Light"), engine(lightWords(st), st.Light, st.Obscura)},
		{i18n.T("Full"), engine(fullWords(st), st.Full, st.AgentBrowser, st.Chromium)},
	}

	parts := []layout.Widget{gap(th.Sp.S4)}
	if narrow {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			v.back.Kind, v.back.Small, v.back.Icon, v.back.Label = kit.PlaqueQuiet, true, iconBack, i18n.T("All harnesses")
			return column(gtx, func(gtx layout.Context) layout.Dimensions { return v.back.Layout(gtx, th) }, gap(th.Sp.S3))
		})
	}
	title := func(gtx layout.Context) layout.Dimensions {
		return column(gtx,
			line(th, th.T.Sentence, th.R.Fg, i18n.T("Browser use")),
			gap(th.Sp.S1),
			line(th, mono(th, 12), th.R.Fg2, v.words()),
			gap(th.Sp.S4),
		)
	}
	sec := func(n int, name string, body layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return kit.SectionStyle{Title: name, Ruled: true, Mark: kit.Ordinal(n, 2)}.Layout(gtx, th, body)
		}
	}
	parts = append(parts, title,
		sec(1, i18n.T("Switch"), func(gtx layout.Context) layout.Dimensions {
			return column(gtx, switchRow, fault(th, v.switchF), gap(th.Sp.S2), facts(th, rows...), problem, fault(th, v.failure))
		}),
		sec(2, i18n.T("Engines"), func(gtx layout.Context) layout.Dimensions {
			return column(gtx,
				prose(th, th.T.Body, th.R.Fg2, i18n.T("Their programs come with Ryoku; nothing is downloaded. One runs at a time, and it stops when browser use goes off or after ten minutes with nothing to do.")),
				gap(th.Sp.S3), facts(th, engines...),
			)
		}),
	)

	width := size.X - gtx.Dp(th.Sp.S4)
	v.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	widgets.Laned(gtx, &v.list, len(parts), func(gtx layout.Context, index int) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		dims := parts[index](gtx)
		return layout.Dimensions{Size: image.Pt(size.X, dims.Size.Y)}
	})
	v.rail.Layout(gtx, th, &v.list.List, len(parts))
	return layout.Dimensions{Size: size}
}
