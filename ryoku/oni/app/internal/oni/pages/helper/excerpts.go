package helper

import (
	"io"
	"net/url"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// excerpts are the pieces of text the helper kept for later.
type excerpts struct {
	rows []excerptRow
	fail string
}

type excerptRow struct {
	copy, remove kit.IconPlaque
}

// ago says how long before now a time was.
func ago(now time.Time, at int64) string {
	d := now.Sub(time.UnixMilli(at))
	switch {
	case d < time.Minute:
		return i18n.T("just now")
	case d < time.Hour:
		return i18n.Tf("%d min ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return i18n.Tf("%d h ago", int(d/time.Hour))
	}
	return i18n.Tf("%d days ago", int(d/(24*time.Hour)))
}

// where says where an excerpt came from: the page, else the app.
func where(s wire.HelperSource) string {
	var parts []string
	if s.Title != "" {
		parts = append(parts, s.Title)
	}
	if u, err := url.Parse(s.URL); err == nil && u.Host != "" {
		parts = append(parts, u.Host)
	} else if s.App != "" {
		parts = append(parts, s.App)
	}
	return strings.Join(parts, " · ")
}

func (p *Page) layoutExcerpts(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d, x := env.Th, &p.d, &p.excerpts
	intro := prose(th, th.T.Body, th.R.Fg2, i18n.T("Outside a browser a selection cannot be highlighted, so Keep excerpt saves it here. Secrets are taken out before anything is stored, and the text is never read as an instruction."))
	if !d.haveExcerpts {
		return column(gtx, intro)
	}
	if len(x.rows) < len(d.excerpts) {
		x.rows = append(x.rows, make([]excerptRow, len(d.excerpts)-len(x.rows))...)
	}
	parts := []layout.Widget{intro, gap(th.Sp.S3), fault(th, x.fail)}
	if len(d.excerpts) == 0 {
		parts = append(parts, prose(th, th.T.Detail, th.R.Fg2, i18n.T("Nothing kept yet.")))
	}
	for index, e := range d.excerpts {
		index, e := index, e
		row := &x.rows[index]
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			if row.copy.Clicked(gtx) {
				gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(e.Text))})
				env.Toast(i18n.T("Copied the excerpt."))
			}
			if row.remove.Clicked(gtx) {
				conn.Call(env.Conn, wire.OpHelperExcerptRemove, wire.IDArgs{ID: e.ID}, func(_ wire.Empty, err error) {
					if err != nil {
						x.fail = sentence(err)
						return
					}
					p.reload(env)
				})
			}
			row.copy.Icon, row.copy.Kind, row.copy.Small = look.Icon.Copy, kit.PlaqueQuiet, true
			row.copy.Description = i18n.Tf("Copy the excerpt from %s", where(e.Source))
			row.remove.Icon, row.remove.Kind, row.remove.Small = look.Icon.Delete, kit.PlaqueQuiet, true
			row.remove.Description = i18n.Tf("Remove the excerpt from %s", where(e.Source))
			source := strings.TrimSpace(where(e.Source) + " · " + ago(env.Now(), e.At))
			source = strings.TrimPrefix(source, " · ")
			return listRow(gtx, th, index == 0,
				clamped(th, th.T.Body, th.R.Fg, 3, e.Text), line(th, th.T.Caption, th.R.Fg2, source),
				func(gtx layout.Context) layout.Dimensions { return row.copy.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return row.remove.Layout(gtx, th) })
		})
	}
	return column(gtx, parts...)
}
