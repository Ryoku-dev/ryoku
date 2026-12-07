package harnesses

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

var iconFolder = kit.Icon(symbols.FolderOpen)

// backupSuffix is what the daemon adds to a config file's name for the
// copy it keeps of the file before its first change.
const backupSuffix = ".oni-backup"

// revealInFiles opens the folder a file lies in. Ryoku's own launcher
// knows the reader's file manager; elsewhere the desktop's opener does.
func revealInFiles(path string) error {
	folder := filepath.Dir(path)
	for _, argv := range [][]string{{"ryoku-app", "files", "--", folder}, {"xdg-open", folder}} {
		program, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		command := exec.Command(program, argv[1:]...)
		if err := command.Start(); err != nil {
			continue
		}
		go func() { _ = command.Wait() }()
		return nil
	}
	return errors.New(i18n.T("No file manager could be started for that folder."))
}

type gateView struct {
	show, wire, open, check kit.Plaque
	// showFailure is why the file's folder could not be opened.
	showFailure string
}

func (p *Page) layoutGate(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.gate
	gate := env.Snap.Gate
	wiring, check := p.reg.slot(h.ID, slotWire), p.reg.slot(h.ID, slotCheck)
	if v.show.Clicked(gtx) {
		v.showFailure = ""
		if err := p.reveal(h.GateFile); err != nil {
			v.showFailure = err.Error()
		}
	}
	if v.wire.Clicked(gtx) {
		// connecting again is how the daemon wires a harness that already holds Oni's files
		p.send(env.Conn, h.ID, slotWire, wire.OpHarnessConnect, wire.IDArgs{ID: h.ID}, nil)
	}
	if v.open.Clicked(gtx) {
		env.Navigate(pages.Models, "")
	}
	if v.check.Clicked(gtx) {
		p.check(env.Conn, h.ID)
	}

	file := shortPath(h.GateFile)
	var words, more string
	var rows []fact
	var actions []layout.Widget
	plaque := func(b *kit.Plaque) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, th) }
	}
	v.show.Kind, v.show.Icon, v.show.Label = kit.PlaqueTonal, iconFolder, i18n.T("Show file")
	switch h.WireState {
	case wire.WireOn:
		words = i18n.Tf("Wired. What %s sends to a model goes through the Gate.", h.Name)
		rows = []fact{
			{i18n.T("File"), line(th, mono(th, 12), th.R.Fg, file)},
			{i18n.T("Backup"), func(gtx layout.Context) layout.Dimensions {
				return column(gtx,
					line(th, mono(th, 12), th.R.Fg, file+backupSuffix), gap(4),
					line(th, th.T.Detail, th.R.Fg2, i18n.T("The file as it was before Oni's first change. Disconnecting puts it back.")),
				)
			}},
		}
		actions = append(actions, plaque(&v.show))
	case wire.WireConflict:
		words = i18n.Tf("Oni's Gate entry in %s was changed by hand, so Oni leaves the file alone.", file)
		more = i18n.T("Take the entry out of the file, or put it back as Oni wrote it, then check again.")
		v.check.Kind, v.check.Icon, v.check.Label, v.check.Busy = kit.PlaqueQuiet, iconRefresh, i18n.T("Check again"), check.busy
		actions = append(actions, plaque(&v.show), plaque(&v.check))
	case wire.WireUnsupported:
		words = i18n.T("Oni does not know how this harness keeps its settings, so it never writes into them.")
		more = i18n.T("A session Oni starts for it still reaches the Gate while the Gate is on.")
	default:
		switch {
		case !gate.On:
			words = i18n.T("The Gate is off, so nothing is written into this harness's settings.")
			v.open.Kind, v.open.Label = kit.PlaqueTonal, i18n.T("Open Models")
			actions = append(actions, plaque(&v.open))
		case h.Connected == wire.ConnectedNo:
			words = i18n.Tf("Connect %s and Oni writes its Gate entry into %s, keeping the file as it was beside it.", h.Name, file)
		default:
			words = i18n.Tf("Not wired yet. Oni would write its Gate entry into %s and keep the file as it was beside it.", file)
			v.wire.Kind, v.wire.Label, v.wire.Busy = kit.PlaqueTonal, i18n.T("Wire it now"), wiring.busy
			actions = append(actions, plaque(&v.wire))
		}
	}
	if h.Driver == "codex" && h.GateFile != "" {
		// what to do comes first; what the file is follows it
		more = strings.TrimSpace(more + " " + i18n.T("The file is a profile of Oni's own: Codex's default profile and its ChatGPT sign-in are never touched."))
	}

	var detail, table, buttons layout.Widget
	if more != "" {
		detail = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S1), prose(th, th.T.Detail, th.R.Fg2, more))
		}
	}
	if len(rows) > 0 {
		table = func(gtx layout.Context) layout.Dimensions { return column(gtx, gap(th.Sp.S2), facts(th, rows...)) }
	}
	if len(actions) > 0 {
		buttons = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S3), beside(th.Sp.S2, actions...))
		}
	}
	sentence := prose(th, th.T.Body, th.R.Fg, words)
	if h.WireState == wire.WireConflict {
		sentence = callout(th, palette.Attention, words)
	}
	return column(gtx,
		sentence, detail, table, buttons,
		fault(th, v.showFailure), fault(th, wiring.failure),
	)
}
