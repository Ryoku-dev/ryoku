package shell

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"sync/atomic"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"ryoku/oni/app/internal/oni/conn"
)

// renderPNG draws the window once it has come to rest and writes it to a
// file. A still shows the look, so motion is reduced for it.
func (r *runtime) renderPNG(options Options) error {
	window, err := headless.NewWindow(options.Width, options.Height)
	if err != nil {
		return fmt.Errorf("create the headless renderer: %w", err)
	}
	defer window.Release()
	anim.SetReduce(true)

	shell := newShell(r, ParseRoute(options.Route))
	var dirty atomic.Bool
	dirty.Store(true)
	defer r.hub.Add(func() { dirty.Store(true) })()

	var operations op.Ops
	var router input.Router
	// again means the last frame asked for one more right away, as a list settling does
	again := false
	render := func() error {
		operations.Reset()
		gtx := layout.Context{
			Ops: &operations, Now: renderTime, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(options.Width, options.Height)),
		}
		shell.Frame(gtx)
		router.Frame(&operations)
		at, wake := router.WakeupTime()
		again = wake && !at.After(renderTime)
		if err := window.Frame(&operations); err != nil {
			return fmt.Errorf("render a frame: %w", err)
		}
		return nil
	}

	// first until the daemon has answered or said it is off, then until the pages' own calls stop arriving
	if options.Demo {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if phase := r.store.Snapshot().Phase; phase == conn.Ready || phase == conn.Off {
				break
			}
			time.Sleep(2 * time.Millisecond)
		}
	} else if err := r.awaitOni(); err != nil {
		return err
	}
	granted := 0
	for quiet := 0; quiet < 12; {
		redraw := dirty.Swap(false)
		if again && granted < 8 {
			redraw, granted = true, granted+1
		}
		if !redraw {
			quiet++
			time.Sleep(4 * time.Millisecond)
			continue
		}
		quiet = 0
		if err := render(); err != nil {
			return err
		}
	}
	if err := render(); err != nil {
		return err
	}
	frame := image.NewRGBA(image.Rect(0, 0, options.Width, options.Height))
	if err := window.Screenshot(frame); err != nil {
		return fmt.Errorf("capture the frame: %w", err)
	}
	return writePNG(options.PNG, frame)
}

// realWait only guards against a store that never settles: the first dial
// ends on its own limits, a few seconds, and the first fill within ten.
const realWait = 30 * time.Second

// awaitOni waits for the store's first answer from the real Oni. A render
// that never reached it would picture only the wait, which says nothing of
// Oni, so it fails with what stopped the dial instead.
func (r *runtime) awaitOni() error {
	deadline := time.Now().Add(realWait)
	snap := r.store.Snapshot()
	for snap.Phase == conn.Connecting && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
		snap = r.store.Snapshot()
	}
	switch snap.Phase {
	case conn.Ready, conn.Off:
		return nil
	case conn.Lost:
		return errors.New(i18n.Tf("Oni was not reached, so no PNG was written. %s", snap.Reason))
	}
	return errors.New(i18n.T("Oni was not reached in time, so no PNG was written."))
}

func writePNG(path string, frame image.Image) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create the PNG: %w", err)
	}
	if err := png.Encode(file, frame); err != nil {
		_ = file.Close()
		return fmt.Errorf("encode the PNG: %w", err)
	}
	return file.Close()
}
