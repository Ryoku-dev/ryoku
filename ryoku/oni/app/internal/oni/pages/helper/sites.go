package helper

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// sites lists where Oni Helper stays away: the sites and the apps a person
// turned it off for.
type sites struct {
	site, app       kit.TextField
	addSite, addApp kit.Plaque
	siteOn, appOn   []kit.Plaque
	failSite        string
	failApp         string
}

// siteHost is the host a typed site names: a pasted address is cut to it.
func siteHost(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	if _, rest, ok := strings.Cut(text, "://"); ok {
		text = rest
	}
	text, _, _ = strings.Cut(text, "/")
	text, _, _ = strings.Cut(text, "?")
	return strings.TrimSuffix(text, ".")
}

func (p *Page) layoutSites(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, s := env.Th, &p.sites
	one := func(kind string) layout.Widget {
		sitesList := kind == "site"
		list := p.d.settings.DisabledSites
		field, add, again := &s.site, &s.addSite, &s.siteOn
		key, fail := wire.SettingHelperDisabledSites, &s.failSite
		title := i18n.T("Sites")
		detail := i18n.T("Oni Helper does not appear on these sites. Turn it off for one from the × menu of the pill.")
		placeholder, empty := "news.example.org", i18n.T("No site. Oni Helper appears on every site.")
		if !sitesList {
			list, field, add, again = p.d.settings.DisabledApps, &s.app, &s.addApp, &s.appOn
			key, fail = wire.SettingHelperDisabledApps, &s.failApp
			title = i18n.T("Apps")
			detail = i18n.T("Oni Helper does not come up for text selected in these apps. They are named by their app id.")
			placeholder, empty = "org.example.Notes", i18n.T("No app. Oni Helper comes up in every app.")
		}
		return func(gtx layout.Context) layout.Dimensions {
			text := strings.TrimSpace(field.Text())
			if sitesList {
				text = siteHost(text)
			}
			if (add.Clicked(gtx) || submitted(gtx, &field.Editor)) && text != "" {
				switch {
				case strings.ContainsAny(text, " \t\n"):
					*fail = i18n.T("A name has no spaces.")
				case slices.Contains(list, text):
					*fail = i18n.Tf("%s is already in the list.", text)
				default:
					*fail = ""
					next := append(slices.Clone(list), text)
					if sitesList {
						p.d.settings.DisabledSites = next
					} else {
						p.d.settings.DisabledApps = next
					}
					field.SetText("")
					p.patch(env, key, next)
				}
			}
			if len(*again) < len(list) {
				*again = append(*again, make([]kit.Plaque, len(list)-len(*again))...)
			}
			field.Placeholder = placeholder
			field.Label = i18n.T("Site to turn off")
			if !sitesList {
				field.Label = i18n.T("App to turn off")
			}
			add.Kind, add.Label, add.Icon = widgets.Primary(text != ""), i18n.T("Turn off"), nil
			if sitesList {
				add.Label = i18n.T("Turn off for a site")
			} else {
				add.Label = i18n.T("Turn off for an app")
			}
			parts := []layout.Widget{
				line(th, th.T.Row, th.R.Fg, title), gap(th.Sp.S1),
				prose(th, th.T.Detail, th.R.Fg2, detail), gap(th.Sp.S3),
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return field.Layout(gtx, th) }),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, add) }),
					)
				},
				fault(th, *fail), gap(th.Sp.S2),
			}
			if len(list) == 0 {
				parts = append(parts, prose(th, th.T.Detail, th.R.Fg2, empty))
			}
			for index, name := range list {
				index, name := index, name
				button := &(*again)[index]
				if button.Clicked(gtx) {
					next := slices.Delete(slices.Clone(list), index, index+1)
					if sitesList {
						p.d.settings.DisabledSites = next
					} else {
						p.d.settings.DisabledApps = next
					}
					p.patch(env, key, next)
					env.Toast(i18n.Tf("Oni Helper is on again for %s.", name))
				}
				parts = append(parts, func(gtx layout.Context) layout.Dimensions {
					button.Kind, button.Small, button.Label = kit.PlaqueLine, true, i18n.T("Turn on again")
					return listRow(gtx, th, index == 0,
						line(th, mono(th, 13), th.R.Fg, name), nil,
						func(gtx layout.Context) layout.Dimensions { return button.Layout(gtx, th) })
				})
			}
			return column(gtx, parts...)
		}
	}
	return column(gtx, one("site"), gap(th.Sp.S5), one("app"))
}
