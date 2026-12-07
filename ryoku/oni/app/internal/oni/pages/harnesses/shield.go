package harnesses

import (
	"image"
	"path/filepath"
	"regexp"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// envName is what the daemon accepts as the name of a variable.
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

type shieldView struct {
	row     kit.SettingRow
	toggle  kit.Toggle
	folders tokens
	env     tokens
}

// layoutShield is the harness's own switch, what this machine can enforce,
// and what the shield lets through: folders to write and variables to see.
func (p *Page) layoutShield(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.shield
	machine := env.Snap.Status.Shield
	own, folders, vars := p.reg.slot(h.ID, slotShield), p.reg.slot(h.ID, slotFolders), p.reg.slot(h.ID, slotEnv)

	on := shielded(h, machine)
	if !own.busy {
		v.toggle.Value = on
	}
	v.row.Title, v.row.First, v.row.Activatable = i18n.Tf("Run %s in the shield", h.Name), true, true
	v.row.Detail = i18n.T("Its asks run in a sandbox that hides your keys and lets it write only where it is told.")
	if h.Shield == nil {
		v.row.Detail = i18n.T("Follows Oni's default for asks, which is set under Approvals.")
	}
	// the whole row is the switch: a press anywhere on it flips it
	flipped := v.row.Row.Clicked(gtx) && !own.busy
	if flipped {
		v.toggle.Value = !v.toggle.Value
	}
	head := func(gtx layout.Context) layout.Dimensions {
		dims := v.row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.toggle.Layout(gtx, th) })
		if v.toggle.Changed() || flipped {
			value := v.toggle.Value
			p.send(env.Conn, h.ID, slotShield, wire.OpHarnessUpdate, wire.HarnessUpdateArgs{ID: h.ID, Shield: &value}, nil)
		}
		return dims
	}

	level := i18n.T("Full. Every limit of the shield is enforced here.")
	switch machine.Level {
	case wire.ShieldPartial:
		level = i18n.T("Partial. The shield runs, with these limits missing:")
	case wire.ShieldNone:
		level = i18n.T("None. A shielded run is refused here rather than run open.")
	}
	rows := []fact{
		{i18n.T("This machine"), func(gtx layout.Context) layout.Dimensions {
			parts := []layout.Widget{prose(th, th.T.Body, th.R.Fg, level)}
			for _, reason := range machine.Reasons {
				parts = append(parts, gap(2), prose(th, th.T.Detail, th.R.Fg2, reason))
			}
			return column(gtx, parts...)
		}},
		{i18n.T("May write"), func(gtx layout.Context) layout.Dimensions {
			v.folders.AddText = i18n.T("Add a folder")
			// what the driver keeps the harness's own state in comes first, as given
			v.folders.Given = h.DefaultStateDirs
			v.folders.GivenName = func(value string) string { return i18n.Tf("%s, which %s keeps its own state in", value, h.Name) }
			v.folders.Taken = func(value string) string { return i18n.Tf("Stop letting it write %s", value) }
			v.folders.field.Label, v.folders.field.Mono = i18n.T("Folder"), true
			v.folders.field.Placeholder = "~/.cache/" + h.ID
			v.folders.field.Help = i18n.T("An absolute path, or one that starts with ~/.")
			dims, next, changed := v.folders.layout(gtx, th, h.StateDirs, func(text string) string {
				if strings.HasPrefix(text, "~/") && len(text) > 2 || filepath.IsAbs(text) {
					return ""
				}
				return i18n.T("A folder is an absolute path, or one that starts with ~/.")
			})
			if changed {
				p.send(env.Conn, h.ID, slotFolders, wire.OpHarnessUpdate, wire.HarnessUpdateArgs{ID: h.ID, StateDirs: &next}, nil)
			}
			note, noteDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				return column(gtx, gap(th.Sp.S1), prose(th, th.T.Detail, th.R.Fg2, mayWriteWords(h)))
			})
			place(gtx, image.Pt(0, dims.Size.Y), note)
			dims.Size.Y += noteDims.Size.Y
			return dims
		}},
		{i18n.T("Passed in"), func(gtx layout.Context) layout.Dimensions {
			v.env.AddText = i18n.T("Add a variable")
			v.env.EmptyText = i18n.T("No variable of your session is passed into the shield.")
			v.env.Taken = func(value string) string { return i18n.Tf("Stop passing %s in", value) }
			v.env.field.Label, v.env.field.Mono = i18n.T("Variable name"), true
			v.env.field.Placeholder = "HTTPS_PROXY"
			v.env.field.Help = i18n.T("Its value is read from the session that starts the harness.")
			dims, next, changed := v.env.layout(gtx, th, h.Env, func(text string) string {
				if envName.MatchString(text) {
					return ""
				}
				return i18n.T("A variable name is letters, digits and underscores, and does not start with a digit.")
			})
			if changed {
				p.send(env.Conn, h.ID, slotEnv, wire.OpHarnessUpdate, wire.HarnessUpdateArgs{ID: h.ID, Env: &next}, nil)
			}
			return dims
		}},
	}
	return column(gtx,
		head, fault(th, own.failure), gap(th.Sp.S2),
		facts(th, rows...), fault(th, folders.failure), fault(th, vars.failure),
	)
}
