package harnesses

import (
	"image"
	"path/filepath"
	"regexp"
	"slices"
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
	list    widgets.List

	name, id, command kit.TextField
	// derived is the id last written from the name; the id follows the
	// name until the reader types one of their own.
	derived string
	driver  choice
	chosen  int

	// editing is the record the dialog changes instead of adding one: the id
	// stays, and what the dialog does not show (shield, folders, variables)
	// is kept as it is.
	editing *wire.HarnessRecord

	more       kit.Disclosure
	moreToggle kit.Plaque
	acpCommand kit.TextField
	acpArgs    kit.TextField
	acpEnv     kit.TextField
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

// fields are every text field of the dialog.
func (a *addDialog) fields() []*kit.TextField {
	return []*kit.TextField{&a.name, &a.id, &a.command, &a.acpCommand, &a.acpArgs, &a.acpEnv, &a.runArgs, &a.modelArgs, &a.modelCmd, &a.skillDir, &a.hookFile}
}

func (a *addDialog) show(opener any) {
	a.dialog.Open, a.dialog.Opener, a.opening = true, opener, true
	for _, field := range a.fields() {
		field.SetText("")
	}
	a.editing = nil
	a.derived, a.chosen, a.failure, a.busy = "", 0, "", false
	a.runACP.Value, a.more.Open = false, false
	a.list.Position = layout.Position{}
}

// edit opens the dialog on a harness that is registered, with the
// advanced part open on its Agent Client Protocol settings.
func (a *addDialog) edit(opener any, rec wire.HarnessRecord) {
	a.show(opener)
	base := rec
	a.editing = &base
	a.name.SetText(rec.Name)
	a.id.SetText(rec.ID)
	a.derived = idFrom(rec.Name)
	a.command.SetText(rec.Command)
	a.chosen = max(0, slices.Index(drivers, rec.Driver))
	a.acpCommand.SetText(rec.AcpCommand)
	a.acpArgs.SetText(strings.Join(rec.AcpArgs, " "))
	a.acpEnv.SetText(strings.Join(rec.AcpEnv, " "))
	a.runACP.Value = rec.RunACP
	a.runArgs.SetText(strings.Join(rec.RunArgs, " "))
	a.modelArgs.SetText(strings.Join(rec.ModelArgs, " "))
	a.modelCmd.SetText(rec.ModelCommand)
	a.skillDir.SetText(rec.SkillDir)
	a.hookFile.SetText(rec.HookFile)
	a.more.Open = true
}

// speaksACP is whether the dialog's ACP fields name how to start the harness
// over the protocol.
func (a *addDialog) speaksACP() bool {
	return strings.TrimSpace(a.acpCommand.Text()) != "" || len(strings.Fields(a.acpArgs.Text())) > 0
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
	rec := wire.HarnessRecord{StateDirs: []string{}, Env: []string{}}
	if a.editing != nil {
		// the shield switch, its folders and variables, and whether the harness is recommended are the work pane's to change
		rec = *a.editing
	}
	rec.ID, rec.Name, rec.Command, rec.Driver = text(&a.id), text(&a.name), text(&a.command), drivers[a.chosen]
	rec.AcpCommand, rec.AcpArgs, rec.AcpEnv = text(&a.acpCommand), strings.Fields(a.acpArgs.Text()), strings.Fields(a.acpEnv.Text())
	rec.RunACP = a.speaksACP() && a.runACP.Value
	rec.RunArgs, rec.ModelArgs = strings.Fields(a.runArgs.Text()), strings.Fields(a.modelArgs.Text())
	rec.ModelCommand, rec.SkillDir, rec.HookFile = text(&a.modelCmd), text(&a.skillDir), text(&a.hookFile)
	return rec
}

// check marks what the daemon would refuse, next to the field it is in,
// and reports whether the record can be sent.
func (a *addDialog) check(p *Page) bool {
	rec := a.record()
	a.id.Error, a.command.Error, a.skillDir.Error, a.hookFile.Error = "", "", "", ""
	a.acpCommand.Error, a.acpEnv.Error = "", ""
	ok := rec.ID != "" && rec.Command != ""
	switch {
	case rec.ID == "":
	case a.editing != nil:
		// the record keeps its id: registering it again replaces it
	case !harnessID.MatchString(rec.ID):
		a.id.Error, ok = i18n.T("Lower-case letters, digits, dots, dashes and underscores, starting with a letter or digit."), false
	case p.reg.index(rec.ID) >= 0:
		a.id.Error, ok = i18n.Tf("A harness with the id %s is already registered.", rec.ID), false
	}
	if strings.ContainsAny(rec.Command, "\x00\n") {
		a.command.Error, ok = i18n.T("A command is one line."), false
	}
	if strings.ContainsAny(rec.AcpCommand, "\x00\n") {
		a.acpCommand.Error, ok = i18n.T("A command is one line."), false
	}
	for _, entry := range rec.AcpEnv {
		name, _, _ := strings.Cut(entry, "=")
		if !envName.MatchString(name) {
			a.acpEnv.Error, ok = i18n.Tf("%s is not a variable name, or NAME=value.", entry), false
			break
		}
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
	edited := a.editing != nil
	conn.Call(store, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: a.record()}, func(h wire.Harness, err error) {
		a.busy = false
		if err != nil {
			a.failure = sentence(err)
			return
		}
		a.dialog.Open = false
		if edited {
			toast(i18n.Tf("%s was saved.", h.Name))
			return
		}
		p.show(h.ID)
		p.detail = true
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
	for _, field := range a.fields() {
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
	if derived := idFrom(a.name.Text()); derived != a.derived && a.editing == nil {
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
	heading := i18n.T("Add a harness")
	a.submit.Kind, a.submit.Label, a.submit.Busy = kit.PlaqueGold, i18n.T("Add the harness"), a.busy
	if a.editing != nil {
		heading = i18n.Tf("Edit %s", a.editing.Name)
		a.submit.Label = i18n.T("Save")
	}
	return a.dialog.Layout(gtx, th, heading,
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
	a.runACP.Label = i18n.T("Run asks over it too")

	parts := []layout.Widget{
		pair(th,
			field(&a.name, i18n.T("Name"), "Aider", "", false),
			func(gtx layout.Context) layout.Dimensions {
				// a registered harness keeps its id: everything Oni wrote into it is filed under it
				if a.editing != nil {
					gtx = gtx.Disabled()
				}
				return field(&a.id, i18n.T("Id"), "aider", "", true)(gtx)
			},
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
					prose(th, th.T.Detail, th.R.Fg2, i18n.T("Agent Client Protocol: how Oni starts it for chats. Leave both empty for a harness that does not speak it.")),
					gap(th.Sp.S3),
					pair(th,
						field(&a.acpCommand, i18n.T("ACP command"), i18n.T("same as the command"), i18n.T("The program that speaks ACP, when it is not the command itself."), true),
						field(&a.acpArgs, i18n.T("ACP arguments"), "acp", "", true),
					),
					gap(th.Sp.S3),
					field(&a.acpEnv, i18n.T("ACP environment"), "NODE_OPTIONS CLAUDE_CODE_EXECUTABLE=/usr/bin/claude", i18n.T("Names to pass on, or NAME=value to set. They name programs and paths, never secrets."), true),
					gap(th.Sp.S3),
					func(gtx layout.Context) layout.Dimensions {
						if !a.speaksACP() {
							gtx = gtx.Disabled()
						}
						return a.runACP.Layout(gtx, th)
					},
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
