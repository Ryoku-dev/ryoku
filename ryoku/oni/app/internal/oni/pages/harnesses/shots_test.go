package harnesses

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/look"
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

// TestShots draws the states a route cannot reach, because a hand has to
// start them: a test while it runs and after it, the list editor open. It
// runs only when ONI_HARNESS_SHOTS names the folder to write into; the
// frame around the page is the kit's, without the window's rail and header.
func TestShots(t *testing.T) {
	folder := os.Getenv("ONI_HARNESS_SHOTS")
	if folder == "" {
		t.Skip("ONI_HARNESS_SHOTS names no folder")
	}
	for _, mode := range []string{"dark", "light"} {
		t.Run(mode, func(t *testing.T) {
			choice := look.Choice{Mode: mode, Design: "lithic", Colours: "ryoku"}
			name := func(state string) string {
				return filepath.Join(folder, "harnesses-stage-"+state+"-lithic-"+mode+"-ryoku.png")
			}
			// the keyboard on a plaque at the pane's left edge: its ring must not be cut by the list. Taken
			// first, because the first picture also starts the renderer, which a running test would not wait for
			f := newStage(t, stageOptions{choice: choice})
			f.router.Source().Execute(key.FocusCmd{Tag: &f.page.work.connection.disconnect.Clickable})
			f.settle()
			f.shot(name("focus"))

			s := newStage(t, stageOptions{pace: 900 * time.Millisecond, choice: choice})
			s.use("Send a test ask", semantic.Button)
			s.wheel(image.Pt(s.size.X-200, s.size.Y/2), 280)
			// drawn at the pace of a display, so the stage's clock and the daemon's agree in the picture
			for !s.shows("Waiting for Oh My Pi to answer.") {
				time.Sleep(16 * time.Millisecond)
				s.draw()
			}
			for range 12 {
				time.Sleep(16 * time.Millisecond)
				s.draw()
			}
			s.shot(name("test-running"))
			s.await("the answer shows", func() bool { return s.shows("1.84 s") })
			s.shot(name("test-answered"))

			s.use("Add a variable", semantic.Button)
			s.typeText("HTTPS_PROXY")
			s.shot(name("shield-variable"))
		})
	}
}
