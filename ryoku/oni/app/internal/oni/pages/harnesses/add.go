package harnesses

import (
	"image"
	"path/filepath"
	"regexp"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var iconCollapse = kit.Icon(symbols.ExpandLess)

// harnessID is what the daemon accepts as the id of a harness.
var harnessID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// drivers are the agents Oni knows how to run and wire, and the one for
// any other: its place in this list is its place in the dialog.
var drivers = []string{"generic", "claude", "codex", "omp", "pi", "hermes"}

func driverLabels() []string {
	return []string{i18n.T("Another agent"), "Claude Code", "Codex", "Oh My Pi", "Pi", "Hermes"}
}

// addDialog registers a harness: what it is called, how it is started and
// which agent it behaves like, with the run recipe behind a disclosure.
type addDialog struct {
	dialog  kit.Dialog
	opening bool
	list    layout.List

	name, id, command kit.TextField
	// derived is the id last written from the name; the id follows the
	// name until the reader types one of their own.
	derived string
	driver  choice
	chosen  int

	more       kit.Disclosure
	moreToggle kit.Plaque
	acp        kit.Toggle
	runACP     kit.Toggle
	runArgs    kit.TextField
	modelArgs  kit.TextField
	modelCmd   kit.TextField
	skillDir   kit.TextField
	hookFile   kit.TextField

	cancel, submit kit.Plaque
	busy           bool
	failure        string
}

func (a *addDialog) show(opener any) {
	a.dialog.Open, a.dialog.Opener, a.opening = true, opener, true
	for _, field := range []*kit.TextField{&a.name, &a.id, &a.command, &a.runArgs, &a.modelArgs, &a.modelCmd, &a.skillDir, &a.hookFile} {
		field.SetText("")
	}
	a.derived, a.chosen, a.failure, a.busy = "", 0, "", false
	a.acp.Value, a.runACP.Value, a.more.Open = false, false, false
	a.list.Position = layout.Position{}
}

// idFrom makes an id out of a name: "Claude Code" becomes "claude-code".
func idFrom(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ' && b.Len() > 0:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-._")
}

// record is the dialog's fields as the record the daemon stores.
func (a *addDialog) record() wire.HarnessRecord {
	text := func(field *kit.TextField) string { return strings.TrimSpace(field.Text()) }
	return wire.HarnessRecord{
		ID: text(&a.id), Name: text(&a.name), Command: text(&a.command), Driver: drivers[a.chosen],
		ACP: a.acp.Value, RunACP: a.acp.Value && a.runACP.Value,
		RunArgs: strings.Fields(a.runArgs.Text()), ModelArgs: strings.Fields(a.modelArgs.Text()),
		ModelCommand: text(&a.modelCmd), SkillDir: text(&a.skillDir), HookFile: text(&a.hookFile),
		StateDirs: []string{}, Env: []string{},
	}
}

// check marks what the daemon would refuse, next to the field it is in,
// and reports whether the record can be sent.
func (a *addDialog) check(p *Page) bool {
	rec := a.record()
	a.id.Error, a.command.Error, a.skillDir.Error, a.hookFile.Error = "", "", "", ""
	ok := rec.ID != "" && rec.Command != ""
	switch {
	case rec.ID == "":
	case !harnessID.MatchString(rec.ID):
		a.id.Error, ok = i18n.T("Lower-case letters, digits, dots, dashes and underscores, starting with a letter or digit."), false
	case p.reg.index(rec.ID) >= 0:
		a.id.Error, ok = i18n.Tf("A harness with the id %s is already registered.", rec.ID), false
	}
	if strings.ContainsAny(rec.Command, "\x00\n") {
		a.command.Error, ok = i18n.T("A command is one line."), false
	}
	inside := i18n.T("A path inside your home folder, written without the leading ~/.")
	if rec.SkillDir != "" && !filepath.IsLocal(rec.SkillDir) {
		a.skillDir.Error, ok = inside, false
	}
	if rec.HookFile != "" && !filepath.IsLocal(rec.HookFile) {
		a.hookFile.Error, ok = inside, false
	}
	return ok
}

func (p *Page) register(store *conn.Store, toast func(string)) {
	a := &p.add
	if a.busy || !a.check(p) {
		return
	}
	a.busy, a.failure = true, ""
	conn.Call(store, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: a.record()}, func(h wire.Harness, err error) {
		a.busy = false
		if err != nil {
			a.failure = sentence(err)
			return
		}
		p.show(h.ID)
		p.detail = true
		a.dialog.Open = false
		toast(i18n.Tf("%s is registered. Connect it next.", h.Name))
	})
}

func (p *Page) layoutAdd(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, a := env.Th, &p.add
	if a.cancel.Clicked(gtx) {
		a.dialog.Dismiss(gtx)
	}
	submit := a.submit.Clicked(gtx)
	// Return in a field means Add; asked before the fields are laid out, which would keep the key
	for _, field := range []*kit.TextField{&a.name, &a.id, &a.command, &a.runArgs, &a.modelArgs, &a.modelCmd, &a.skillDir, &a.hookFile} {
		for {
			raw, ok := gtx.Event(key.Filter{Focus: &field.Editor, Name: key.NameReturn}, key.Filter{Focus: &field.Editor, Name: key.NameEnter})
			if !ok {
				break
			}
			if pressed, isKey := raw.(key.Event); isKey && pressed.State == key.Press {
				submit = true
			}
		}
	}
	if a.moreToggle.Clicked(gtx) {
		a.more.Open = !a.more.Open
	}
	if derived := idFrom(a.name.Text()); derived != a.derived {
		if a.id.Text() == a.derived {
			a.id.SetText(derived)
		}
		a.derived = derived
	}
	ready := a.check(p)
	if submit && a.dialog.Open {
		p.register(env.Conn, env.Toast)
	}

	a.dialog.Width = 600
	a.cancel.Kind, a.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	a.submit.Kind, a.submit.Label, a.submit.Busy = kit.PlaqueGold, i18n.T("Add the harness"), a.busy
	return a.dialog.Layout(gtx, th, i18n.T("Add a harness"),
		func(gtx layout.Context) layout.Dimensions { return p.layoutAddBody(gtx, th) },
		func(gtx layout.Context) layout.Dimensions { return a.cancel.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions {
			if !ready {
				gtx = gtx.Disabled()
			}
			return a.submit.Layout(gtx, th)
		},
	)
}

// pair sets two fields side by side, or one under the other where there is
// no room for both.
func pair(th *theme.Theme, left, right layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		between := gtx.Dp(th.Sp.S3)
		if width < gtx.Dp(420) {
			return column(gtx, left, gap(th.Sp.S3), right)
		}
		share := (width - between) / 2
		half := gtx
		half.Constraints = layout.Constraints{Max: image.Pt(share, gtx.Constraints.Max.Y)}
		first := left(half)
		offset := op.Offset(image.Pt(share+between, 0)).Push(gtx.Ops)
		second := right(half)
		offset.Pop()
		return layout.Dimensions{Size: image.Pt(width, max(first.Size.Y, second.Size.Y))}
	}
}

func (p *Page) layoutAddBody(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	a := &p.add
	if a.opening {
		a.opening = false
		a.name.Focus(gtx)
	}
	if index, ok := a.driver.changed(); ok {
		a.chosen = index
	}
	field := func(f *kit.TextField, label, placeholder, help string, code bool) layout.Widget {
		f.Label, f.Placeholder, f.Help, f.Mono = label, placeholder, help, code
		return func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th) }
	}
	a.moreToggle.Kind, a.moreToggle.Small, a.moreToggle.Label = kit.PlaqueQuiet, true, i18n.T("Advanced")
	a.moreToggle.Icon = iconExpand
	if a.more.Open {
		a.moreToggle.Icon = iconCollapse
	}
	generic := drivers[a.chosen] == "generic"
	behaves := i18n.T("Oni runs it, lists its models and wires it to the Gate the way it does for that agent.")
	if generic {
		behaves = i18n.T("Oni runs it by the recipe under Advanced. It never writes into the settings of an agent it does not know.")
	}
	a.acp.Label, a.runACP.Label = i18n.T("Speaks the Agent Client Protocol"), i18n.T("Run asks over it too")

	parts := []layout.Widget{
		pair(th,
			field(&a.name, i18n.T("Name"), "Aider", "", false),
			field(&a.id, i18n.T("Id"), "aider", "", true),
		),
		gap(th.Sp.S3),
		field(&a.command, i18n.T("Command"), "aider", i18n.T("What you type to start it. Oni looks for it on PATH."), true),
		gap(th.Sp.S3),
		line(th, th.T.Detail, th.R.Fg2, i18n.T("Behaves like")),
		gap(6),
		func(gtx layout.Context) layout.Dimensions { return a.driver.layout(gtx, th, driverLabels(), a.chosen) },
		gap(6),
		prose(th, th.T.Detail, th.R.Fg2, behaves),
		gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return a.moreToggle.Layout(gtx, th) },
		func(gtx layout.Context) layout.Dimensions {
			return a.more.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				return column(gtx,
					gap(th.Sp.S3),
					beside(th.Sp.S4,
						func(gtx layout.Context) layout.Dimensions { return a.acp.Layout(gtx, th) },
						func(gtx layout.Context) layout.Dimensions {
							if !a.acp.Value {
								gtx = gtx.Disabled()
							}
							return a.runACP.Layout(gtx, th)
						},
					),
					gap(th.Sp.S3),
					pair(th,
						field(&a.runArgs, i18n.T("Arguments of a one-shot run"), "--print --json", "", true),
						field(&a.modelArgs, i18n.T("Arguments that pin a model"), "--model {model}", "", true),
					),
					gap(th.Sp.S3),
					field(&a.modelCmd, i18n.T("Command that prints its models"), "aider --list-models", "", true),
					gap(th.Sp.S3),
					pair(th,
						field(&a.skillDir, i18n.T("Skill folder"), ".aider/skills", "", true),
						field(&a.hookFile, i18n.T("Prompt hook file"), ".aider/hooks/ryoku-oni.sh", "", true),
					),
				)
			})
		},
		fault(th, a.failure),
	}
	// the dialog keeps its title and its actions in view; what is between them scrolls
	gtx.Constraints.Max.Y = max(gtx.Dp(160), gtx.Constraints.Max.Y-gtx.Dp(unit.Dp(40+34)))
	width := gtx.Constraints.Max.X
	a.list.Axis = layout.Vertical
	return widgets.Laned(gtx, &a.list, len(parts), func(gtx layout.Context, index int) layout.Dimensions {
		if parts[index] == nil {
			return layout.Dimensions{}
		}
		gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		dims := parts[index](gtx)
		return layout.Dimensions{Size: image.Pt(width, dims.Size.Y)}
	})
}
