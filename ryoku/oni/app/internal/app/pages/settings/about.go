package settings

import (
	"runtime/debug"
	"strings"

	"gioui.org/layout"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

// the licence Ryoni ships under, as its package and NOTICE name it
const licence = "GPL-3.0"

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

// Version is the build in a few words, as the About row says it.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return i18n.T("Development build")
	}
	return i18n.Tf("Ryoni %s", strings.TrimPrefix(info.Main.Version, "v"))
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
