package helper

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

// shot draws the stage as it stands into a PNG.
func (s *stage) shot(path string) {
	s.t.Helper()
	window, err := headless.NewWindow(s.size.X, s.size.Y)
	if err != nil {
		s.t.Fatalf("create the headless renderer: %v", err)
	}
	defer window.Release()
	s.draw()
	if err := window.Frame(&s.ops); err != nil {
		s.t.Fatal(err)
	}
	frame := image.NewRGBA(image.Rectangle{Max: s.size})
	if err := window.Screenshot(frame); err != nil {
		s.t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		s.t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, frame); err != nil {
		s.t.Fatal(err)
	}
}

// looks are the four designs the page is drawn in: Lithic and Material
// dark, Adwaita and Fluent light.
var looks = []struct{ design, mode string }{
	{"lithic", "dark"}, {"material", "dark"}, {"adwaita", "light"}, {"fluent", "light"},
}

// TestShots draws the page in the four designs, whole and in dialogs. It
// runs only when ONI_HELPER_SHOTS names the folder to write into.
func TestShots(t *testing.T) {
	folder := os.Getenv("ONI_HELPER_SHOTS")
	if folder == "" {
		t.Skip("ONI_HELPER_SHOTS names no folder")
	}
	for _, l := range looks {
		t.Run(l.design, func(t *testing.T) {
			choice := look.Choice{Mode: l.mode, Design: l.design, Colours: "ryoku"}
			name := func(state string) string {
				return filepath.Join(folder, "helper-"+state+"-"+l.design+"-"+l.mode+".png")
			}
			// whole page, as a tall window shows it
			whole := newStage(t, stageOptions{choice: choice, size: image.Pt(1000, 3300)})
			whole.want("Model setup")
			whole.shot(name("whole"))

			// the same in a narrow window
			narrow := newStage(t, stageOptions{choice: choice, size: image.Pt(560, 4300)})
			narrow.want("Model setup")
			narrow.shot(name("narrow"))

			// a window as it opens, with the dialogs the page owns
			s := newStage(t, stageOptions{choice: choice})
			s.want("Oni Helper")
			s.shot(name("top"))
			s.use("Auto", semantic.Button)
			s.want("Search the Gate's models")
			s.shot(name("models"))

			v := newStage(t, stageOptions{choice: choice})
			v.use("Lessac · English (US)", semantic.Button)
			v.shot(name("voices"))

			k := newStage(t, stageOptions{choice: choice})
			k.use("ElevenLabs", semantic.Button)
			k.use("Store key", semantic.Button)
			k.shot(name("key"))

			a := newStage(t, stageOptions{choice: choice})
			a.use("Add action", semantic.Button)
			a.shot(name("editor"))

			// off, and on with nothing that can answer
			off := newStage(t, stageOptions{choice: choice, fresh: true})
			off.want("Oni Helper")
			off.shot(name("off"))

			stuck := newStage(t, stageOptions{choice: choice})
			stuck.daemon.SetHelper(func(s *wire.HelperSettings, _ *[]wire.HelperBrowser, _, _ *bool) { s.ModelQuick = "nowhere/none" })
			stuck.await("the helper cannot answer", func() bool { return stuck.shows("cannot answer") })
			stuck.shot(name("stuck"))
		})
	}
}
