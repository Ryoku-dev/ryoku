package helper

import (
	"errors"
	"image"
	"io"
	"os/exec"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// exitByHand is what the install verb exits with when a browser can take
// the extension only by hand; for Prepare it is the expected end.
const exitByHand = 4

// the program that adds and removes the extension, as the desktop's own
// host verb names it
const installer = "ryoku-host"

// browsers is the list of browsers the extension reaches.
type browsers struct {
	autoRow kit.SettingRow
	auto    kit.Toggle
	autoOff bool
	rows    map[string]*browserRow
	// run starts the installer and returns its exit code and what it said;
	// a test stands in for it.
	run func(argv []string) (int, string)
}

// browserRow is one browser's controls and what its last run left to say.
type browserRow struct {
	install, remove kit.Plaque
	copy            kit.IconPlaque
	// busy is the verb running, "" when none is
	busy string
	// result is what the last run ended with, in words, on its tone
	result     string
	resultTone palette.Tone
}

// verbs the installer takes; prepare and repair run install, and differ
// only in how the page words them.
const (
	verbInstall = "install"
	verbPrepare = "prepare"
	verbRepair  = "repair"
	verbRemove  = "remove"
)

// runProgram runs a program to its end and returns all it said, trimmed.
func runProgram(argv []string) (int, string) {
	program, err := exec.LookPath(argv[0])
	if err != nil {
		return 1, i18n.Tf("%s is not installed, so the extension cannot be added from here.", argv[0])
	}
	out, err := exec.Command(program, argv[1:]...).CombinedOutput()
	words := strings.TrimSpace(string(out))
	if err == nil {
		return 0, words
	}
	var exit *exec.ExitError
	code := 1
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	if words == "" {
		words = err.Error()
	}
	return code, words
}

// firefoxFamily says a browser reads its extensions the way Firefox does.
func firefoxFamily(id string) bool {
	for _, prefix := range []string{"firefox", "librewolf", "zen"} {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

// stateOf is where a browser stands. Every listed browser is on this
// computer; a daemon that does not say the state yet has it read from the
// older fields.
func stateOf(b wire.HelperBrowser) string {
	if b.State != "" {
		return b.State
	}
	switch {
	case b.Connected:
		return wire.HelperBrowserConnected
	case b.Installed:
		return wire.HelperBrowserInstalled
	case b.Manual != "" && firefoxFamily(b.ID):
		return wire.HelperBrowserManual
	}
	return wire.HelperBrowserAvailable
}

// stateWords are a state's chip and tone.
func stateWords(state string) (string, palette.Tone) {
	switch state {
	case wire.HelperBrowserConnected:
		return i18n.T("Connected"), palette.Alive
	case wire.HelperBrowserInstalled:
		return i18n.T("Waiting for the browser"), palette.Attention
	case wire.HelperBrowserManual:
		return i18n.T("Add by hand"), palette.Attention
	}
	return i18n.T("Ready to add"), palette.Idle
}

// reasonOf is the sentence that says why a browser stands where it does,
// the daemon's own when it gives one.
func reasonOf(b wire.HelperBrowser, state string) string {
	if b.Reason != "" {
		return b.Reason
	}
	switch state {
	case wire.HelperBrowserConnected:
		return i18n.Tf("The extension is running in %s and talks to Oni.", b.Name)
	case wire.HelperBrowserInstalled:
		return i18n.Tf("The extension is set up for %s, but %s has not loaded it yet.", b.Name, b.Name)
	case wire.HelperBrowserManual:
		return i18n.Tf("%s takes the extension only by hand.", b.Name)
	}
	return i18n.Tf("%s is on this computer and the extension is not added yet.", b.Name)
}

// nextOf is the one step the person takes next.
func nextOf(b wire.HelperBrowser, state string) string {
	if b.Next != "" || state == wire.HelperBrowserConnected {
		return b.Next
	}
	switch state {
	case wire.HelperBrowserInstalled:
		return i18n.Tf("Restart %s; Ryoku Oni Helper then appears under its extensions.", b.Name)
	case wire.HelperBrowserManual:
		if firefoxFamily(b.ID) {
			return i18n.T("Open about:debugging, choose This Firefox, press Load Temporary Add-on and pick manifest.json in the folder below. It stays until the browser restarts.")
		}
		return i18n.T("Open the browser's extensions page, turn on Developer mode, press Load unpacked and pick the folder below.")
	}
	return i18n.Tf("Press Install, then restart %s.", b.Name)
}

func (p *Page) layoutBrowsers(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d, b := env.Th, &p.d, &p.browsers
	if !b.autoOff {
		b.auto.Value = d.settings.BrowserAuto
	}
	flipped := b.autoRow.Row.Clicked(gtx) && !b.autoOff
	if flipped {
		b.auto.Value = !b.auto.Value
	}
	if (b.auto.Changed() || flipped) && !b.autoOff {
		value := b.auto.Value
		b.autoOff = true
		d.settings.BrowserAuto = value
		env.Conn.SettingsPatch(wire.SettingHelperBrowserAuto, value, func(err error) {
			b.autoOff = false
			if err != nil {
				d.failure = sentence(err)
			}
			p.reload(env)
		})
	}
	b.autoRow.Title, b.autoRow.First, b.autoRow.NoReset, b.autoRow.Activatable = i18n.T("Add the extension by itself"), true, true, true
	b.autoRow.Detail = i18n.T("Where a browser allows it, Oni Helper puts its extension in when the helper is turned on, and takes it out again when it is turned off.")

	list := d.status.Browsers
	if b.rows == nil {
		b.rows = map[string]*browserRow{}
	}
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return b.autoRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return b.auto.Layout(gtx, th) })
		},
		gap(th.Sp.S3),
	}
	if len(list) == 0 {
		parts = append(parts, card(th, prose(th, th.T.Body, th.R.Fg2, i18n.T("No browser that takes the extension is on this computer. Chromium, Brave, Firefox, Zen and LibreWolf are the ones it knows."))))
	}
	for index, browser := range list {
		row := b.rows[browser.ID]
		if row == nil {
			row = &browserRow{}
			b.rows[browser.ID] = row
		}
		if index > 0 {
			parts = append(parts, gap(th.Sp.S3))
		}
		parts = append(parts, p.layoutBrowser(env, row, browser))
	}
	return column(gtx, parts...)
}

func (p *Page) layoutBrowser(env *pages.Env, row *browserRow, browser wire.HelperBrowser) layout.Widget {
	th := env.Th
	state := stateOf(browser)
	return func(gtx layout.Context) layout.Dimensions {
		if row.install.Clicked(gtx) {
			verb := verbInstall
			switch state {
			case wire.HelperBrowserManual:
				verb = verbPrepare
			case wire.HelperBrowserInstalled:
				verb = verbRepair
			}
			p.runInstaller(env, row, verb, browser)
		}
		if row.remove.Clicked(gtx) {
			p.runInstaller(env, row, verbRemove, browser)
		}
		if row.copy.Clicked(gtx) {
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(browser.Manual))})
			env.Toast(i18n.T("Copied the folder's path."))
		}

		word, tone := stateWords(state)
		busy := row.busy != ""
		// a run in progress is said under the card's text; its buttons wait
		row.install.Small, row.remove.Small = true, true
		row.remove.Kind, row.remove.Label = kit.PlaqueQuiet, i18n.T("Remove")
		var controls []layout.Widget
		install := func(gtx layout.Context) layout.Dimensions {
			if busy {
				gtx = gtx.Disabled()
			}
			return widgets.Action(gtx, th, &row.install)
		}
		remove := func(gtx layout.Context) layout.Dimensions {
			if busy {
				gtx = gtx.Disabled()
			}
			return row.remove.Layout(gtx, th)
		}
		switch state {
		case wire.HelperBrowserAvailable:
			row.install.Kind, row.install.Label = kit.PlaqueGold, i18n.T("Install")
			controls = append(controls, install)
		case wire.HelperBrowserManual:
			row.install.Kind, row.install.Label = kit.PlaqueLine, i18n.T("Prepare")
			controls = append(controls, install)
		case wire.HelperBrowserInstalled:
			row.install.Kind, row.install.Label = kit.PlaqueLine, i18n.T("Repair")
			controls = append(controls, install, remove)
		default:
			controls = append(controls, remove)
		}

		head := func(gtx layout.Context) layout.Dimensions {
			return headLine(gtx, th,
				beside(th.Sp.S3,
					func(gtx layout.Context) layout.Dimensions {
						return widgets.Mark{Name: browser.Name, Accent: state == wire.HelperBrowserConnected}.Layout(gtx, th, 32)
					},
					line(th, th.T.Row, th.R.Fg, browser.Name),
					func(gtx layout.Context) layout.Dimensions {
						return widgets.Chip{Text: word, Tone: tone}.Layout(gtx, th)
					},
				),
				controls...)
		}
		parts := []layout.Widget{
			head,
			gap(th.Sp.S2),
			prose(th, th.T.Body, th.R.Fg2, reasonOf(browser, state)),
		}
		if next := nextOf(browser, state); next != "" {
			parts = append(parts, gap(th.Sp.S3), step(th, look.Icon.Forward, next))
		}
		if state == wire.HelperBrowserManual && browser.Manual != "" {
			parts = append(parts, gap(th.Sp.S3), func(gtx layout.Context) layout.Dimensions {
				row.copy.Icon, row.copy.Kind, row.copy.Small = look.Icon.Copy, kit.PlaqueQuiet, true
				row.copy.Description = i18n.Tf("Copy the folder's path for %s", browser.Name)
				return well(gtx, th, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							dims := line(th, mono(th, 12), th.R.Fg, browser.Manual)(gtx)
							dims.Size.X = gtx.Constraints.Max.X
							return dims
						}),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.copy.Layout(gtx, th) }),
					)
				})
			})
		}
		switch {
		case busy:
			parts = append(parts, gap(th.Sp.S3), working(th, busyWords(row.busy, browser.Name)))
		case row.result != "":
			parts = append(parts, gap(th.Sp.S3), callout(th, row.resultTone, row.result))
		}
		return card(th, func(gtx layout.Context) layout.Dimensions { return column(gtx, parts...) })(gtx)
	}
}

// busyWords say what a run is doing while it runs.
func busyWords(verb, name string) string {
	switch verb {
	case verbPrepare:
		return i18n.Tf("Preparing %s for the extension…", name)
	case verbRepair:
		return i18n.Tf("Setting the extension up for %s again…", name)
	case verbRemove:
		return i18n.Tf("Taking the extension out of %s…", name)
	}
	return i18n.Tf("Adding the extension to %s…", name)
}

// runInstaller adds or removes the extension in one browser, says how it
// went in words and reads the browsers again.
func (p *Page) runInstaller(env *pages.Env, row *browserRow, verb string, browser wire.HelperBrowser) {
	b := &p.browsers
	if row.busy != "" {
		return
	}
	row.busy, row.result = verb, ""
	argument := verb
	if verb == verbPrepare || verb == verbRepair {
		argument = verbInstall
	}
	var code int
	var said string
	env.Conn.Work(func() error {
		code, said = b.run([]string{installer, "oni-helper", argument, browser.ID})
		return nil
	}, func(error) {
		row.busy = ""
		row.result, row.resultTone = resultWords(verb, browser.Name, code, said)
		p.reload(env)
	})
}

// resultWords say how a run ended, with what the installer said.
func resultWords(verb, name string, code int, said string) (string, palette.Tone) {
	said = strings.TrimSpace(said)
	switch {
	case code == 0:
		if said == "" {
			switch verb {
			case verbRemove:
				said = i18n.Tf("Took the extension out of %s.", name)
			case verbRepair:
				said = i18n.Tf("Set the extension up for %s again. Restart %s to load it.", name, name)
			default:
				said = i18n.Tf("Added the extension to %s. Restart %s to load it.", name, name)
			}
		}
		return said, palette.Alive
	case code == exitByHand && verb == verbPrepare:
		if said == "" {
			said = i18n.Tf("%s is ready. Load the add-on by hand with the steps above.", name)
		}
		return said, palette.Idle
	case code == exitByHand:
		if said == "" {
			said = i18n.Tf("%s cannot take the extension by itself. Add it by hand with the steps above.", name)
		}
		return said, palette.Attention
	}
	if said == "" {
		said = i18n.Tf("The extension could not be added to %s.", name)
	}
	return said, palette.Failed
}

// step is the one thing to do next: an arrow in the accent and the
// sentence beside it.
func step(th *themeT, icon iconT, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		side := gtx.Dp(18)
		between := gtx.Dp(th.Sp.S2)
		width := gtx.Constraints.Max.X
		body, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-side-between)
			return prose(th, th.T.Body, th.R.Fg, text)(gtx)
		})
		rise := max(0, (gtx.Sp(th.T.Body.Line)-side)/2)
		place(gtx, image.Pt(0, rise), iconCall(gtx, icon, 18, th.R.Sel))
		place(gtx, image.Pt(side+between, 0), body)
		return layout.Dimensions{Size: image.Pt(width, max(dims.Size.Y, side+rise))}
	}
}

// working is a run in progress: the kit's waiting seal and what it does.
func working(th *themeT, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		side := gtx.Dp(18)
		between := gtx.Dp(th.Sp.S2)
		seal, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			return kit.Working{Active: true}.Layout(gtx, th)
		})
		words, dims := record(gtx, line(th, th.T.Body, th.R.Fg, text))
		height := max(side, dims.Size.Y)
		place(gtx, image.Pt(0, (height-side)/2), seal)
		place(gtx, image.Pt(side+between, (height-dims.Size.Y)/2), words)
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
	}
}
