package ryokuapps

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

// The account helper has no package transaction or arbitrary app entry point.
// It replaces only a verified user release over the legacy desktop package.
func checkoutMain(args []string, stdout, stderr io.Writer) int {
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	h := Helper{
		Manager: host.Pacman, Line: apprelease.CurrentLine(),
		Stdout: stdout, Stderr: stderr, Stdin: os.Stdin, Signals: signals,
		Release: func(ctx context.Context, app apprelease.App, update bool, opts apprelease.Options) (apprelease.Status, error) {
			return app.CheckoutWith(ctx, update, opts)
		},
	}
	return h.checkout(args, apprelease.CheckoutRyoport, apprelease.UninstallCheckoutRyoport)
}

func (h *Helper) checkout(args []string, state func() (string, bool), remove func() error) int {
	args = h.start(args)
	if len(args) != 2 || args[1] != "ryoport" || (args[0] != "install" && args[0] != "update" && args[0] != "remove") {
		return h.fail(exitUsage, "usage: ryoku apps checkout [--stdin-cancel] install|update|remove ryoport")
	}
	app, _ := Lookup("ryoport")
	version, eligible := state()
	if !eligible || h.Manager != host.Pacman || !app.ReleaseOn(h.Line).Prerelease() {
		return h.fail(exitRefused, "Ryoport is not managed by this checkout")
	}
	if args[0] != "remove" {
		return h.release(app, args[0] == "update")
	}
	if version == "" {
		return h.fail(exitRefused, "Ryoport is not installed in this checkout")
	}
	select {
	case <-h.cancel:
		return h.fail(exitCancelled, "cancelled")
	case <-h.Signals:
		return h.fail(exitCancelled, "cancelled")
	default:
	}
	h.events.plan("remove", []Step{{Manager: string(LaneAppRelease), Name: app.Package, Version: version}})
	h.events.stepStart(0)
	if err := remove(); err != nil {
		h.events.stepDone(0, exitFailure)
		return h.fail(exitFailure, err.Error())
	}
	h.events.stepDone(0, exitOK)
	h.events.done(true, exitOK, "")
	return exitOK
}
