package activity

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/look"
	"ryoku/oni/wire"
)

// shot writes the stage's current frame to a PNG in the directory the
// ONI_ACTIVITY_SHOTS variable names.
func (s *stage) shot(name string) {
	s.t.Helper()
	window, err := headless.NewWindow(s.size.X, s.size.Y)
	if err != nil {
		s.t.Fatalf("create the headless renderer: %v", err)
	}
	defer window.Release()
	// the frame drawn is the one the router last saw, so the picture is what a press would land on
	s.now = s.now.Add(-16e6)
	s.frame()
	if err := window.Frame(&s.ops); err != nil {
		s.t.Fatalf("render a frame: %v", err)
	}
	frame := image.NewRGBA(image.Rectangle{Max: s.size})
	if err := window.Screenshot(frame); err != nil {
		s.t.Fatalf("capture the frame: %v", err)
	}
	file, err := os.Create(filepath.Join(os.Getenv("ONI_ACTIVITY_SHOTS"), name+".png"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, frame); err != nil {
		s.t.Fatal(err)
	}
}

// TestShots draws the page's states for a person to look at. It runs only
// when ONI_ACTIVITY_SHOTS names a directory, and every state is reached the
// way a reader reaches it: by pressing what is on the stage.
func TestShots(t *testing.T) {
	if os.Getenv("ONI_ACTIVITY_SHOTS") == "" {
		t.Skip("ONI_ACTIVITY_SHOTS names no directory")
	}
	looks := map[string]look.Choice{
		"lithic-dark":   {Mode: "dark", Design: "lithic", Colours: "ryoku"},
		"lithic-light":  {Mode: "light", Design: "lithic", Colours: "ryoku"},
		"material-dark": {Mode: "dark", Design: "material", Colours: "wallpaper"},
		"adwaita-dark":  {Mode: "dark", Design: "adwaita", Colours: "wallpaper"},
		"fluent-dark":   {Mode: "dark", Design: "fluent", Colours: "wallpaper"},
	}
	for name, choice := range looks {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, stageOptions{look: choice})
			s.shot("activity-stage-mixed-" + name)
			if choice.Design != "lithic" {
				return
			}
			s.clickAt(centre(s.rows()[0]))
			s.shot("activity-stage-bundle-open-" + name)
			s.clickAt(centre(s.rows()[0]))
			s.click("Model requests", semantic.Button)
			s.await("the model requests are read", func() bool { return s.page.feed.answered && s.page.feed.filter == filterModels })
			s.clickAt(centre(s.rows()[1]))
			s.shot("activity-stage-models-open-" + name)

			s.click("Tools", semantic.Button)
			s.await("the tool calls are read", func() bool { return s.page.feed.answered })
			s.click("Ran a command", semantic.Button)
			s.shot("activity-stage-tool-open-" + name)

			s.click("Kura", semantic.Button)
			s.await("Kura's entries are read", func() bool { return s.page.feed.answered })
			s.shot("activity-stage-kura-sealed-" + name)

			s.click("Search", semantic.Editor)
			s.typeText("zeppelin")
			s.await("the search is read", func() bool { return s.page.feed.answered && s.page.feed.query == "zeppelin" })
			s.shot("activity-stage-nomatch-" + name)
			s.click("Show everything", semantic.Button)
			s.await("everything is read", func() bool { return s.page.feed.answered && s.page.feed.filter == filterAll })

			s.click("Keep text of tool calls and asks in the log", semantic.Switch)
			s.await("text is off", func() bool { return !s.store.Snapshot().Status.LogText })
			s.demo.Happen(6)
			s.await("the new lines arrive", func() bool { return len(s.page.feed.entries) > 0 && s.page.feed.entries[0].Kind != kindModel })
			s.click("Took a screenshot", semantic.Button)
			s.shot("activity-stage-text-off-" + name)

			s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 900)
			s.demo.Happen(3)
			s.await("entries wait above", func() bool { return len(s.page.feed.held) == 3 })
			s.shot("activity-stage-new-marker-" + name)

			s.click("Open the raw log", semantic.Button)
			s.await("the log is read", func() bool { return s.page.tail.answered })
			s.shot("activity-stage-raw-log-" + name)
			s.press(key.NameEscape, 0)

			s.demo.FailActivity(wire.OpActivityList, "The log file could not be opened.")
			s.click("Asks", semantic.Button)
			s.await("the read fails", func() bool { return s.page.feed.problem != "" })
			s.shot("activity-stage-failed-" + name)
		})
	}
	for name, mode := range map[string]string{"lithic-dark": "dark", "lithic-light": "light"} {
		t.Run("quiet-"+name, func(t *testing.T) {
			s := newStage(t, stageOptions{quiet: true, look: look.Choice{Mode: mode, Design: "lithic", Colours: "ryoku"}})
			s.shot("activity-stage-empty-" + name)
		})
	}
	t.Run("narrow", func(t *testing.T) {
		s := newStage(t, stageOptions{size: image.Pt(688, 504)})
		s.clickAt(centre(s.rows()[1]))
		s.shot("activity-stage-narrow-lithic-dark")
	})
}
