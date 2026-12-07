package settings

import (
	"runtime/debug"
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

// the licence Ryoni ships under, as its package and NOTICE name it
const licence = "GPL-3.0"

// models, keys and the local endpoint are the Oni area's; Settings only leads there
func (p *Page) layoutModels(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	p.oni.Kind, p.oni.Small, p.oni.Label, p.oni.Icon = kit.PlaqueTonal, true, i18n.T("Open"), look.Icon.Forward
	if p.oni.Clicked(gtx) && e.OpenOni != nil {
		e.OpenOni("models")
	}
	rows := []look.Setting{{
		Title:   i18n.T("Set up in the Oni area"),
		Detail:  i18n.T("Models, their keys and the local endpoint other programs use are set up on Oni's Models page; the keys are kept in Kura."),
		Control: func(gtx layout.Context) layout.Dimensions { return p.oni.Layout(gtx, th.Theme) },
	}}
	return group(th, i18n.T("Models and keys"), "", rows, nil)(gtx)
}

func (p *Page) layoutAbout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	version, detail := buildVersion()
	rows := []look.Setting{
		{Title: version, Detail: detail},
		{Title: i18n.Tf("Licence %s", licence), Detail: i18n.T("Ryoni is free software: you may share and change it under the GNU General Public License, version 3.")},
		{Title: i18n.T("Credits"), Detail: i18n.T("The people and projects Ryoni builds on are credited in Ryoku Settings › About.")},
	}
	return group(th, i18n.T("About Ryoni"), "", rows, nil)(gtx)
}

// the version the binary was built as, said as a title, and the commit it came from when the build recorded one
func buildVersion() (version, detail string) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return i18n.T("Development build"), ""
	}
	return versionOf(info)
}

func versionOf(info *debug.BuildInfo) (version, detail string) {
	version = info.Main.Version
	var revision, built string
	modified := false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.time":
			built = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if version == "" || version == "(devel)" {
		version = i18n.T("Development build")
	} else {
		version = i18n.Tf("Version %s", version)
	}
	var parts []string
	if revision != "" {
		short := revision[:min(len(revision), 12)]
		if modified {
			short += "+"
		}
		parts = append(parts, i18n.Tf("commit %s", short))
	}
	if built != "" {
		parts = append(parts, built)
	}
	return version, strings.Join(parts, " · ")
}
