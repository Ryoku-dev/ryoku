// Command ryoni-app is the Oni app: the window where Oni is set up, watched
// and answered, and the small window Kura asks its passphrase in.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	gioapp "gioui.org/app"
	"ryoku-i18n"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/harden"
	"ryoku/oni/app/internal/oni/launch"
	"ryoku/oni/app/internal/oni/look"
	"ryoku/oni/app/internal/oni/prompt"
	"ryoku/oni/app/internal/oni/shell"
)

func main() {
	// first of all, in the window and in the passphrase window alike: both show secrets
	if err := harden.NoDumps(); err != nil {
		fmt.Fprintln(os.Stderr, i18n.Tf("ryoni-app: %v", err))
	}
	code, err := execute(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.Tf("ryoni-app: %v", err))
	}
	if code != 0 {
		os.Exit(code)
	}
}

func execute(arguments []string) (int, error) {
	i18n.Use("")
	flags := flag.NewFlagSet("ryoni-app", flag.ContinueOnError)
	route := flags.String("route", "", i18n.T("Open this place: a page, or page/sub"))
	open := flags.String("open", "", i18n.T("Show this page in the window that is already open, or open one on it"))
	demoMode := flags.Bool("demo", false, i18n.T("Run against a built-in demo daemon instead of onid"))
	demoTick := flags.Bool("demo-tick", false, i18n.T("With --demo, let the demo emit live events"))
	demoOff := flags.Bool("demo-off", false, i18n.T("With --demo, start with Oni switched off"))
	demoFresh := flags.Bool("demo-fresh", false, i18n.T("With --demo, start as a first run finds Oni: nothing chosen, connected or stored"))
	demoKura := flags.String("demo-kura", "", i18n.T("With --demo, the state Kura starts in: locked, open, fresh, backup, other or older"))
	pngPath := flags.String("png", "", i18n.T("Render one frame to this PNG file and exit"))
	size := flags.String("size", "", i18n.T("Window or PNG size as WIDTHxHEIGHT"))
	mode := flags.String("mode", "", i18n.T("For a render: dark, light or follow"))
	design := flags.String("design", "", i18n.T("For a render: lithic, material, adwaita or fluent"))
	colours := flags.String("colours", "", i18n.T("For a render: ryoku or wallpaper"))
	promptMode := flags.Bool("prompt", false, i18n.T("Run as Kura's passphrase window; the keeper starts this"))
	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		return 2, nil
	}
	if flags.NArg() > 0 {
		return 2, errors.New(i18n.Tf("%q is not an option of ryoni-app.", flags.Arg(0)))
	}
	width, height, err := parseSize(*size)
	if err != nil {
		return 2, err
	}
	choice := look.Choice{Mode: *mode, Design: *design, Colours: *colours}
	if err := choice.Validate(); err != nil {
		return 2, err
	}
	place := *route
	if *open != "" {
		place = *open
	}
	switch *demoKura {
	case "", demo.KuraLocked, demo.KuraOpen, demo.KuraFresh, demo.KuraBackup, demo.KuraOther, demo.KuraOlder:
	default:
		return 2, errors.New(i18n.Tf("The Kura state %q is not locked, open, fresh, backup, other or older.", *demoKura))
	}
	demoRun := *demoMode || *demoTick || *demoOff || *demoFresh || *demoKura != ""
	// the window wears the desktop's look and nothing else; only a render or the demo may be told what to wear
	if choice.Pinned() && *pngPath == "" && !demoRun {
		return 2, errors.New(i18n.T("The look can be set only for a render or the demo. The window follows the desktop."))
	}

	if *promptMode {
		return run(*pngPath != "", func() error {
			return prompt.Run(prompt.Options{PNG: *pngPath, Width: width, Height: height, Look: choice, Demo: demoRun})
		})
	}
	options := shell.Options{
		PNG: *pngPath, Width: width, Height: height, Route: place, Look: choice,
		Demo: demoRun, DemoTick: *demoTick, DemoOff: *demoOff, DemoFresh: *demoFresh, DemoKura: *demoKura,
	}
	// a render and a demo stand alone; the real window is one per user
	if options.PNG == "" && !options.Demo {
		instance, primary, err := launch.Acquire(place)
		if err != nil {
			return 1, err
		}
		if !primary {
			return 0, nil
		}
		// the lock is this process's until it exits; the next launch clears the socket it leaves
		options.Opens = instance.Routes()
	}
	return run(options.PNG != "", func() error { return shell.Run(options) })
}

// run runs a window or a render. Gio's Main never returns on Linux, so a
// window ends the process itself once its loop is over.
func run(still bool, work func() error) (int, error) {
	if still {
		if err := work(); err != nil {
			return 1, err
		}
		return 0, nil
	}
	go func() {
		if err := work(); err != nil {
			fmt.Fprintln(os.Stderr, i18n.Tf("ryoni-app: %v", err))
			os.Exit(1)
		}
		os.Exit(0)
	}()
	gioapp.Main()
	return 0, nil
}

// parseSize reads WIDTHxHEIGHT; an empty size leaves both zero, for the default.
func parseSize(value string) (int, int, error) {
	if value == "" {
		return 0, 0, nil
	}
	widthText, heightText, ok := strings.Cut(strings.ToLower(strings.TrimSpace(value)), "x")
	width, widthErr := strconv.Atoi(widthText)
	height, heightErr := strconv.Atoi(heightText)
	if !ok || widthErr != nil || heightErr != nil || width <= 0 || height <= 0 {
		return 0, 0, errors.New(i18n.Tf("The size %q is not WIDTHxHEIGHT.", value))
	}
	return width, height, nil
}
