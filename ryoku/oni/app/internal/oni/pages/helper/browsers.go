package helper

import (
	"errors"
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

// exitByHand is what the install verb exits with when a browser cannot take
// the extension by itself.
const exitByHand = 4

// the program that adds and removes the extension, as the desktop's own
// host verb names it
const installer = "ryoku-host"

// browsers is the list of browsers the extension reaches.
type browsers struct {
	autoRow kit.SettingRow
	auto    kit.Toggle
	autoOff bool
	rows    []browserRow
	// run starts the installer and returns its exit code and what it said;
	// a test stands in for it.
	run  func(argv []string) (int, string)
	busy map[string]bool
	fail map[string]string
}

type browserRow struct {
	install, remove kit.Plaque
	copy            kit.IconPlaque
}

// runProgram runs a program to its end.
func runProgram(argv []string) (int, string) {
	program, err := exec.LookPath(argv[0])
	if err != nil {
		return 1, i18n.Tf("%s is not installed, so the extension cannot be added from here.", argv[0])
	}
	out, err := exec.Command(program, argv[1:]...).CombinedOutput()
	if err == nil {
		return 0, ""
	}
	var exit *exec.ExitError
	code := 1
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	words := strings.TrimSpace(string(out))
	if at := strings.LastIndex(words, "\n"); at >= 0 {
		words = strings.TrimSpace(words[at+1:])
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

// byHand says how to add the extension to a browser yourself.
func byHand(id string) string {
	if firefoxFamily(id) {
		return i18n.T("Open about:debugging, choose This Firefox, press Load Temporary Add-on and pick manifest.json in this folder.")
	}
	return i18n.T("Open the browser's extensions page, turn on Developer mode, press Load unpacked and pick this folder.")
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
	if len(b.rows) < len(list) {
		b.rows = append(b.rows, make([]browserRow, len(list)-len(b.rows))...)
	}
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return b.autoRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return b.auto.Layout(gtx, th) })
		},
		gap(th.Sp.S3),
	}
	if len(list) == 0 {
		parts = append(parts, prose(th, th.T.Body, th.R.Fg2, i18n.T("No browser that takes the extension was found on this machine.")))
	}
	for index, browser := range list {
		parts = append(parts, p.layoutBrowser(env, &b.rows[index], browser, index == 0))
	}
	return column(gtx, parts...)
}

func (p *Page) layoutBrowser(env *pages.Env, row *browserRow, browser wire.HelperBrowser, first bool) layout.Widget {
	th, b := env.Th, &p.browsers
	return func(gtx layout.Context) layout.Dimensions {
		if row.install.Clicked(gtx) {
			p.runInstaller(env, "install", browser)
		}
		if row.remove.Clicked(gtx) {
			p.runInstaller(env, "remove", browser)
		}
		if row.copy.Clicked(gtx) {
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(browser.Manual))})
			env.Toast(i18n.T("Copied the folder's path."))
		}

		word, tone := i18n.T("Not found on this machine"), palette.Idle
		switch {
		case browser.Connected:
			word, tone = i18n.T("Connected"), palette.Alive
		case browser.Installed && browser.Manual == "":
			word, tone = i18n.T("Added. It connects when the browser next starts."), palette.Idle
		case browser.Installed:
			word, tone = i18n.T("Not added yet"), palette.Attention
		}
		busy := b.busy[browser.ID]
		row.install.Kind, row.install.Label, row.install.Small, row.install.Busy = kit.PlaqueLine, i18n.T("Install"), true, busy
		row.remove.Kind, row.remove.Label, row.remove.Small, row.remove.Busy = kit.PlaqueLine, i18n.T("Remove"), true, busy
		install := func(gtx layout.Context) layout.Dimensions { return row.install.Layout(gtx, th) }
		remove := func(gtx layout.Context) layout.Dimensions { return row.remove.Layout(gtx, th) }
		var controls []layout.Widget
		switch {
		case !browser.Installed:
		case browser.Connected || browser.Manual == "":
			controls = append(controls, remove)
		default:
			controls = append(controls, install)
		}
		parts := []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return listRow(gtx, th, first,
					line(th, th.T.Row, th.R.Fg, browser.Name),
					beside(th.Sp.S2,
						func(gtx layout.Context) layout.Dimensions {
							return widgets.Chip{Text: word, Tone: tone}.Layout(gtx, th)
						}),
					controls...)
			},
			fault(th, b.fail[browser.ID]),
		}
		if browser.Installed && browser.Manual != "" && !browser.Connected {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				row.copy.Icon, row.copy.Kind, row.copy.Small = look.Icon.Copy, kit.PlaqueQuiet, true
				row.copy.Description = i18n.Tf("Copy the folder's path for %s", browser.Name)
				return column(gtx,
					prose(th, th.T.Detail, th.R.Fg2, byHand(browser.ID)),
					gap(th.Sp.S2),
					func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, line(th, mono(th, 12), th.R.Fg, browser.Manual)),
							layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.copy.Layout(gtx, th) }),
						)
					},
					gap(th.Sp.S2),
				)
			})
		}
		return column(gtx, parts...)
	}
}

// runInstaller adds or removes the extension in one browser.
func (p *Page) runInstaller(env *pages.Env, verb string, browser wire.HelperBrowser) {
	b := &p.browsers
	if b.busy == nil {
		b.busy, b.fail = map[string]bool{}, map[string]string{}
	}
	if b.busy[browser.ID] {
		return
	}
	b.busy[browser.ID], b.fail[browser.ID] = true, ""
	var code int
	var said string
	env.Conn.Work(func() error {
		code, said = b.run([]string{installer, "oni-helper", verb, browser.ID})
		return nil
	}, func(error) {
		b.busy[browser.ID] = false
		switch {
		case code == 0:
		case code == exitByHand:
			b.fail[browser.ID] = i18n.Tf("%s cannot take the extension by itself. Add it by hand with the folder below.", browser.Name)
		default:
			b.fail[browser.ID] = said
		}
		p.reload(env)
	})
}
