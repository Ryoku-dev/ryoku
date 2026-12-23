package agentdesktop

import (
	"context"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestTypingStopsWhenAnotherWindowComesToTheFront(t *testing.T) {
	windows := func(ids ...string) wm.Frame {
		frame := wm.Frame{Kind: wm.FrameWindows}
		for i, id := range ids {
			frame.Windows = append(frame.Windows, wm.Window{ID: id, FocusOrder: i})
		}
		return frame
	}
	for name, test := range map[string]struct {
		frames []wm.Frame
		stops  bool
	}{
		"a dialog opens":            {[]wm.Frame{windows("editor"), windows("dialog", "editor")}, true},
		"one opens behind":          {[]wm.Frame{windows("editor"), windows("editor", "mail")}, false},
		"the desktop has no window": {[]wm.Frame{windows("editor"), windows()}, false},
		"it opens from nothing":     {[]wm.Frame{windows(), windows("dialog")}, true},
		"no answer":                 {nil, false},
	} {
		ctx, cancel := context.WithCancelCause(context.Background())
		done := make(chan struct{})
		stopWhenFrontChanges(ctx, cancel, func(_ context.Context, _ []wm.FrameKind, on func(wm.Frame)) error {
			defer close(done)
			for _, frame := range test.frames {
				on(frame)
			}
			return nil
		})
		<-done
		if stopped := context.Cause(ctx) == errFrontChanged; stopped != test.stops {
			t.Errorf("%s: stopped %v", name, stopped)
		}
		cancel(nil)
	}
	began := time.Now()
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	stopWhenFrontChanges(ctx, cancel, func(ctx context.Context, _ []wm.FrameKind, _ func(wm.Frame)) error { <-ctx.Done(); return nil })
	if took := time.Since(began); took > time.Second {
		t.Errorf("waited %v for a desktop that says nothing", took)
	}
}
