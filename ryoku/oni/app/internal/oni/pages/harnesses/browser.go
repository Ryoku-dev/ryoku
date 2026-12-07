package harnesses

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// browserView is the Browser use pane: Oni's own browser, which agents
// drive through typed verbs. It is off until the person turns it on, and
// nothing is downloaded until they ask.
type browserView struct {
	open widgets.Opener
	list layout.List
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

	install [2]kit.Plaque
	// installing is the download on its way (wire.BrowserAgent or
	// wire.BrowserChrome) and progress how much of it came.
	installing string
	done, size int64
	installF   string

	remove  widgets.Opener
	removeB bool
	removeF string
}

// parts are the two downloads, in the order the pane lists them.
var browserParts = [2]string{wire.BrowserAgent, wire.BrowserChrome}

func browserPartName(what string) string {
	if what == wire.BrowserAgent {
		return "agent-browser"
	}
	return i18n.T("Chrome for Testing")
}

// megabytes writes a size the way a download is read: 23 MB.
func megabytes(n int64) string { return i18n.Tf("%d MB", (n+(1<<20)-1)>>20) }

func (v *browserView) part(what string) wire.BrowserPart {
	if what == wire.BrowserAgent {
		return v.status.Agent
	}
	return v.status.Chrome
}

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

// browserWords says how browser use stands, in one line.
func (v *browserView) words() string {
	st := v.status
	switch {
	case !st.On:
		return i18n.T("Off")
	case st.Running:
		return i18n.Tf("Running, using %s", megabytes(st.Memory))
	case !st.Agent.Installed:
		return i18n.T("On, agent-browser is not installed")
	case st.Ready:
		return i18n.T("On, not running. It starts with the next page request.")
	}
	return i18n.T("On, but not ready")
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
	if st.Engine != "" {
		rows = append(rows, fact{i18n.T("Browser"), line(th, mono(th, 12), th.R.Fg, st.Engine)})
	}
	var problem layout.Widget
	if v.loaded && st.On && !st.Ready && st.Problem != "" {
		problem = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S3), callout(th, palette.Attention, st.Problem))
		}
	}

	downloads := make([]fact, 0, len(browserParts))
	for i, what := range browserParts {
		label := "agent-browser"
		if what == wire.BrowserChrome {
			label = i18n.T("Chrome")
		}
		downloads = append(downloads, fact{label, func(gtx layout.Context) layout.Dimensions {
			return p.layoutDownload(gtx, env, i, what)
		}})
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
			return kit.SectionStyle{Title: name, Ruled: true, Mark: kit.Ordinal(n, 3)}.Layout(gtx, th, body)
		}
	}
	parts = append(parts, title,
		sec(1, i18n.T("Switch"), func(gtx layout.Context) layout.Dimensions {
			return column(gtx, switchRow, fault(th, v.switchF), gap(th.Sp.S2), facts(th, rows...), problem, fault(th, v.failure))
		}),
		sec(2, i18n.T("Downloads"), func(gtx layout.Context) layout.Dimensions {
			return column(gtx,
				prose(th, th.T.Body, th.R.Fg2, i18n.T("Nothing is downloaded until you ask. Each file is checked against its pinned SHA-256 before it is put in place and before every start.")),
				gap(th.Sp.S3), facts(th, downloads...), fault(th, v.installF),
			)
		}),
		sec(3, i18n.T("Remove"), func(gtx layout.Context) layout.Dimensions { return p.layoutBrowserRemove(gtx, env) }),
	)

	width := size.X - gtx.Dp(th.Sp.S4)
	v.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	widgets.Laned(gtx, &v.list, len(parts), func(gtx layout.Context, index int) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		dims := parts[index](gtx)
		return layout.Dimensions{Size: image.Pt(size.X, dims.Size.Y)}
	})
	v.rail.Layout(gtx, th, &v.list, len(parts))
	return layout.Dimensions{Size: size}
}

// layoutDownload is one download: what it is, its size, and the plaque that
// installs it while it is not there.
func (p *Page) layoutDownload(gtx layout.Context, env *pages.Env, index int, what string) layout.Dimensions {
	th, v := env.Th, &p.browser
	part := v.part(what)
	words := i18n.Tf("Not installed. %s to download.", megabytes(part.Size))
	switch {
	case v.installing == what:
		words = i18n.Tf("Downloading, %s of %s", megabytes(v.done), megabytes(v.size))
	case !part.Available:
		words = i18n.T("There is no pinned build of this for this machine.")
	case part.Installed && !part.Verified:
		words = i18n.Tf("Version %s, changed on disk, so Oni will not run it. Remove it and install it again.", part.Version)
	case part.Installed:
		words = i18n.Tf("Version %s, %s, checked", part.Version, megabytes(part.Size))
	}
	button := &v.install[index]
	if button.Clicked(gtx) && v.installing == "" && v.loaded && part.Available && !part.Installed {
		p.installBrowser(env.Conn, what)
	}
	button.Kind, button.Small, button.Label = kit.PlaqueTonal, true, i18n.Tf("Install %s", browserPartName(what))
	button.Busy = v.installing == what
	var action layout.Widget
	if part.Available && !part.Installed {
		action = func(gtx layout.Context) layout.Dimensions {
			if v.installing != "" && v.installing != what {
				gtx = gtx.Disabled()
			}
			return button.Layout(gtx, th)
		}
	}
	tone := th.R.Fg
	if !part.Installed {
		tone = th.R.Fg2
	}
	return column(gtx, prose(th, th.T.Body, tone, words), actionGap(th, action))
}

func actionGap(th *theme.Theme, action layout.Widget) layout.Widget {
	if action == nil {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return column(gtx, gap(th.Sp.S2), action)
	}
}

// installBrowser downloads one part; the daemon checks it against its pin.
func (p *Page) installBrowser(store *conn.Store, what string) {
	v := &p.browser
	v.installing, v.done, v.size, v.installF = what, 0, v.part(what).Size, ""
	store.BrowserInstall(what, func(progress wire.BrowserProgress) {
		v.done, v.size = progress.Done, progress.Total
	}, func(status wire.BrowserStatus, err error) {
		v.installing = ""
		if err != nil {
			v.installF = sentence(err)
			return
		}
		v.status, v.loaded = status, true
	})
}

// layoutBrowserRemove is the one way to take browser use off the machine,
// with what it deletes said before it does.
func (p *Page) layoutBrowserRemove(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, v := env.Th, &p.browser
	st := v.status
	if v.remove.Clicked(gtx) && !v.removeB {
		store := env.Conn
		env.Confirm(pages.Confirm{
			From:  v.remove.Anchor(),
			Title: i18n.T("Remove browser use?"), Body: removeWords(st), Action: i18n.T("Remove"), Danger: true,
			Do: func() {
				v.removeB, v.removeF = true, ""
				store.BrowserRemove(wire.BrowserAll, func(status wire.BrowserStatus, err error) {
					v.removeB = false
					if err != nil {
						v.removeF = sentence(err)
						return
					}
					v.status, v.loaded = status, true
				})
			},
		})
	}
	v.remove.Kind, v.remove.Label, v.remove.Busy = kit.PlaqueDangerLine, i18n.T("Remove browser use"), v.removeB
	return column(gtx,
		prose(th, th.T.Body, th.R.Fg2, i18n.T("Stops the browser and deletes what Oni downloaded for it. Pages it saved to your downloads folder stay.")),
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return v.remove.Layout(gtx, th) },
		fault(th, v.removeF),
	)
}

// removeWords names what removing deletes: the downloads that are there and
// Oni's browser profile.
func removeWords(st wire.BrowserStatus) string {
	var names []string
	if st.Agent.Installed {
		names = append(names, fmt.Sprintf("agent-browser (%s)", megabytes(st.Agent.Size)))
	}
	if st.Chrome.Installed {
		names = append(names, fmt.Sprintf("%s (%s)", i18n.T("Chrome for Testing"), megabytes(st.Chrome.Size)))
	}
	names = append(names, i18n.T("Oni's browser profile, with its cookies and history"), i18n.T("agent-browser's own files"))
	list := ""
	for i, name := range names {
		switch {
		case i == 0:
			list = name
		case i == len(names)-1:
			list += i18n.T(" and ") + name
		default:
			list += ", " + name
		}
	}
	return i18n.Tf("Oni stops the browser and deletes %s. Pages it saved to your downloads folder stay. You can install it again.", list)
}
