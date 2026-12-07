package models

import (
	"image"
	"os"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/demo"
)

// TestRenders draws the page's states into ONI_MODELS_RENDERS, reaching
// each one the way a person does. Without the variable it is skipped.
func TestRenders(t *testing.T) {
	if os.Getenv("ONI_MODELS_RENDERS") == "" {
		t.Skip("set ONI_MODELS_RENDERS to a directory to draw the page's states into it")
	}
	for _, tab := range tabIDs {
		s := newStage(t, stageOptions{route: tab})
		s.png("models-" + tab)
	}
	s := newStage(t, stageOptions{route: "providers/add"})
	s.png("models-provider-add")

	s = newStage(t, stageOptions{route: "providers"})
	s.click("llama.cpp at 127.0.0.1:8080", semantic.Button)
	s.png("models-provider-local")

	s = newStage(t, stageOptions{route: "routes/decider"})
	s.page.routes.decider.text.SetText("Compare two ways to store the settings and plan the move.")
	s.settle()
	s.click("Judge", semantic.Button)
	s.await("the judgement is shown", func() bool { return s.shows("Routing follows") })
	for range 6 {
		s.wheel(image.Pt(s.size.X*2/3, s.size.Y*3/4), 140)
	}
	s.png("models-routing-decider")

	s = newStage(t, stageOptions{route: "routes/decider", Options: demo.Options{Pace: 300 * time.Millisecond}})
	// a download keeps its busy button moving, so the page is drawn while it runs, not once it rests
	at := centre(s.must("Download", semantic.Button))
	position := f32.Pt(float32(at.X), float32(at.Y))
	s.queue(
		pointer.Event{Kind: pointer.Move, Position: position},
		pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: position},
		pointer.Event{Kind: pointer.Release, Position: position},
	)
	deadline := time.Now().Add(8 * time.Second)
	for s.page.routes.decider.progress.Done*4 < s.page.routes.decider.progress.Total || s.page.routes.decider.progress.Total == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the download never got under way")
		}
		time.Sleep(20 * time.Millisecond)
		s.frame()
	}
	s.png("models-routing-download")
}
