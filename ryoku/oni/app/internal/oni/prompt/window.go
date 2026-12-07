package prompt

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/app/internal/app/look"
)

// ApplicationID is the prompt window's Wayland app id.
const ApplicationID = "dev.ryoku.oni.prompt"

// The prompt's fixed size in dp.
const (
	Width  = 460
	Height = 320
)

// Options are what a prompt launch asks for.
type Options struct {
	// PNG renders the prompt once to this file and exits.
	PNG           string
	Width, Height int
	Look          look.Choice
	// Demo plays against a scripted keeper instead of the inherited channel.
	Demo bool
}

// Run shows the prompt for the question on the inherited channel and
// returns when it was answered, cancelled or lost.
func Run(options Options) error {
	if options.Width <= 0 {
		options.Width = Width
	}
	if options.Height <= 0 {
		options.Height = Height
	}
	link, err := channel(options.Demo)
	if err != nil {
		return err
	}
	th := look.NewFor(look.Read(options.Look), nil)
	if options.PNG != "" {
		return render(link, th, options)
	}

	gioapp.ID = ApplicationID
	window := new(gioapp.Window)
	// one size, so a tiling compositor floats it as the dialog it is
	creation := []gioapp.Option{
		gioapp.Title(i18n.T("Kura")), gioapp.Decorated(false),
		gioapp.Size(unit.Dp(options.Width), unit.Dp(options.Height)),
		gioapp.MinSize(unit.Dp(options.Width), unit.Dp(options.Height)),
		gioapp.MaxSize(unit.Dp(options.Width), unit.Dp(options.Height)),
	}
	window.Option(creation...)
	reissued := false
	session, err := Start(link, window.Invalidate)
	if err != nil {
		return err
	}
	screen := newView(session)
	var operations op.Ops
	for {
		switch event := window.Event().(type) {
		case gioapp.ConfigEvent:
			// Gio pads the first map with a fallback title bar; sending the sizes again after the first configure clears it
			if !reissued {
				reissued = true
				window.Option(creation...)
			}
		case gioapp.FrameEvent:
			if session.State().Outcome != Open {
				return nil
			}
			gtx := gioapp.NewContext(&operations, event)
			screen.Layout(gtx, th.Theme)
			event.Frame(&operations)
		case gioapp.DestroyEvent:
			// a window closed by the compositor is a cancel the keeper must hear
			session.Cancel()
			deadline := time.Now().Add(time.Second)
			for session.State().Outcome == Open && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			return event.Err
		}
	}
}

// channel is the keeper's end: the descriptor it handed down, or the script.
func channel(demo bool) (*Link, error) {
	if demo {
		return scripted(), nil
	}
	text := os.Getenv("ONI_PROMPT_FD")
	fd, err := strconv.Atoi(text)
	if text == "" || err != nil || fd < 3 {
		return nil, errors.New("the prompt window is started by Kura, not by hand")
	}
	return NewLink(os.NewFile(uintptr(fd), "kura-prompt")), nil
}

// render draws the prompt at rest and writes it to a file.
func render(link *Link, th *look.Theme, options Options) error {
	window, err := headless.NewWindow(options.Width, options.Height)
	if err != nil {
		return fmt.Errorf("create the headless renderer: %w", err)
	}
	defer window.Release()
	anim.SetReduce(true)
	session, err := Start(link, nil)
	if err != nil {
		return err
	}
	screen := newView(session)
	var operations op.Ops
	var router input.Router
	now := time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)
	// the second frame holds what the first one asked for: focus in the field
	for range 3 {
		operations.Reset()
		gtx := layout.Context{
			Ops: &operations, Now: now, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(options.Width, options.Height)),
		}
		screen.Layout(gtx, th.Theme)
		router.Frame(&operations)
		if err := window.Frame(&operations); err != nil {
			return fmt.Errorf("render a frame: %w", err)
		}
	}
	frame := image.NewRGBA(image.Rect(0, 0, options.Width, options.Height))
	if err := window.Screenshot(frame); err != nil {
		return fmt.Errorf("capture the frame: %w", err)
	}
	file, err := os.Create(options.PNG)
	if err != nil {
		return fmt.Errorf("create the PNG: %w", err)
	}
	if err := png.Encode(file, frame); err != nil {
		_ = file.Close()
		return fmt.Errorf("encode the PNG: %w", err)
	}
	return file.Close()
}
