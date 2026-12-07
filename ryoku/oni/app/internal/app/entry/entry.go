// Package entry is the ryoni-app command: its flags, Kura's passphrase
// window, the one window per user and a still render.
package entry

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	gioapp "gioui.org/app"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/shell"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/launch"
	"ryoku/oni/app/internal/oni/prompt"
)

// Run reads the command line and does what it asks: answers Kura in the
// passphrase window, renders a still, opens the window, or hands the place
// it names to the window already open. It returns the process exit code.
func Run(arguments []string) (int, error) {
	i18n.Use("")
	flags := flag.NewFlagSet("ryoni-app", flag.ContinueOnError)
	promptMode := flags.Bool("prompt", false, i18n.T("Run as Kura's passphrase window; the keeper starts this"))
	pngPath := flags.String("png", "", i18n.T("Render one frame or contact sheet to a PNG and exit"))
	size := flags.String("size", "", i18n.T("Window or PNG size as WIDTHxHEIGHT"))
	route := flags.String("route", "", i18n.T("Open this place: ask, agent, projects, index, memory, learning, settings, inbox, teams, work, routines, dreams, ledger, or oni[/<page>[/<sub>]]"))
	open := flags.String("open", "", i18n.T("Show this Oni page in the window that is already open, or open one on it"))
	session := flags.String("session", "", i18n.T("Open this session"))
	project := flags.String("project", "", i18n.T("Open this project"))
	view := flags.String("view", "", i18n.T("Project view: overview, graph, changes, tasks or activity"))
	worktree := flags.String("worktree", "", i18n.T("Open this worktree"))
	zoom := flags.Int("zoom", 0, i18n.T("App zoom percent from 80 to 150"))
	script := flags.String("script", "", i18n.T("Storyboard event script"))
	shotText := flags.String("shots", "", i18n.T("Storyboard shot times in milliseconds"))
	demoMode := flags.Bool("demo", false, i18n.T("Run the Oni area against a built-in demo daemon instead of onid"))
	demoTick := flags.Bool("demo-tick", false, i18n.T("With --demo, let the demo emit live events"))
	demoOff := flags.Bool("demo-off", false, i18n.T("With --demo, start with Oni switched off"))
	demoFresh := flags.Bool("demo-fresh", false, i18n.T("With --demo, start as a first run finds Oni: nothing chosen, connected or stored"))
	demoKura := flags.String("demo-kura", "", i18n.T("With --demo, the state Kura starts in: locked, open, fresh, backup, other or older"))
	mode := flags.String("mode", "", i18n.T("For a render or the demo: dark, light or follow"))
	design := flags.String("design", "", i18n.T("For a render or the demo: lithic, material, adwaita or fluent"))
	colours := flags.String("colours", "", i18n.T("For a render or the demo: ryoku or wallpaper"))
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

	// the passphrase window comes before anything of the main window: no runtime, no lock, no daemon
	if *promptMode {
		return run(*pngPath != "", func() error {
			return prompt.Run(prompt.Options{PNG: *pngPath, Width: width, Height: height, Look: choice, Demo: demoRun})
		})
	}

	shots, err := parseShots(*shotText)
	if err != nil {
		return 2, err
	}
	if *zoom != 0 && (*zoom < 80 || *zoom > 150 || *zoom%10 != 0) {
		return 2, errors.New(i18n.Tf("The zoom %d is not 80 to 150 in steps of 10.", *zoom))
	}
	place := Place(*route, *open, *session, *project, *view, *worktree)
	// a still that names no place shows Oni's overview, as the app showed before it held more
	if place == "" && *pngPath != "" {
		place = env.TabOni + "/overview"
	}
	options := shell.Options{
		PNG: *pngPath, Width: width, Height: height, Look: choice, ZoomPercent: *zoom, Script: *script, Shots: shots,
		Demo: demoRun, DemoTick: *demoTick, DemoOff: *demoOff, DemoFresh: *demoFresh, DemoKura: *demoKura,
	}
	options.SetTarget(shell.ParseRoute(place))
	// a render and the demo stand alone; the real window is one per user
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

// Place is the route a launch names: --open names an Oni page, the other
// flags fold into --route.
func Place(route, open, session, project, view, worktree string) string {
	if open = strings.Trim(strings.TrimSpace(open), "/"); open != "" {
		return env.TabOni + "/" + strings.TrimPrefix(open, env.TabOni+"/")
	}
	return shell.LaunchRoute(route, session, project, view, worktree)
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

func parseShots(value string) ([]int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	shots := make([]int, len(parts))
	for index, part := range parts {
		milliseconds, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || milliseconds < 0 {
			return nil, errors.New(i18n.Tf("The shots %q are not comma-separated milliseconds.", value))
		}
		shots[index] = milliseconds
	}
	return shots, nil
}
