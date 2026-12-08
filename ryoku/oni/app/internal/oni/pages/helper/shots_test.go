package helper

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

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
			whole := newStage(t, stageOptions{choice: choice, size: image.Pt(1000, 5400)})
			whole.want("Model setup")
			whole.shot(name("whole"))

			// the same in a narrow window
			narrow := newStage(t, stageOptions{choice: choice, size: image.Pt(560, 7600)})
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

			// the browsers and the prompts, at the two window sizes
			for _, size := range []image.Point{image.Pt(1180, 760), image.Pt(1600, 1000)} {
				at := func(state string) string {
					return name(state + "-" + strconv.Itoa(size.X))
				}
				b := newStage(t, stageOptions{choice: choice, size: size})
				b.page.Route("browsers")
				b.settle()
				b.shot(at("browsers"))

				r := newStage(t, stageOptions{choice: choice, size: size})
				r.call(wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingHelperRules, Value: []byte(`"Answer in British English.\nKeep answers short and plain; use lists only for steps.\nUse metric units."`)}, nil)
				r.call(wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: "Explain the text between the fences as a patient teacher would, with one small example.\n\n{{content}}"}, nil)
				r.page.Route("prompts")
				r.later(6 * time.Second)
				r.want("Your version")
				r.shot(at("prompts"))
				r.use("Edit", semantic.Button)
				r.await("the action editor opens", func() bool { return r.shows("Change action") })
				r.shot(at("saved-editor"))
			}

			e := newStage(t, stageOptions{choice: choice})
			e.page.Route("prompts")
			e.settle()
			e.clickFirst("Edit", semantic.Button)
			e.await("the prompt dialog opens", func() bool { return e.shows("Prompt for Translate") })
			e.shot(name("prompt-editor"))

			// an install while it runs, then how it ended
			w := newStage(t, stageOptions{choice: choice, size: image.Pt(1180, 1300)})
			release := make(chan struct{})
			w.page.browsers.run = func(argv []string) (int, string) {
				if argv[len(argv)-1] == "firefox" {
					return exitByHand, "Firefox: the native host is set up. Load the add-on in about:debugging with the steps above; it stays until Firefox restarts."
				}
				<-release
				w.daemon.SetHelper(func(_ *wire.HelperSettings, browsers *[]wire.HelperBrowser, _, _ *bool) {
					b := &(*browsers)[3]
					b.Installed, b.State = true, wire.HelperBrowserInstalled
					b.Reason, b.Next = "The extension is set up for Brave, but Brave has not loaded it yet.", "Restart Brave; Ryoku Oni Helper then appears under Extensions."
				})
				return 0, "Brave: Restart Brave; Ryoku Oni Helper then appears under Extensions."
			}
			w.page.Route("browsers")
			w.settle()
			w.click("Install", semantic.Button)
			w.await("the install runs", func() bool { return w.shows("Adding the extension to Brave") })
			w.shot(name("install-running"))
			close(release)
			w.await("the install ended", func() bool { return w.shows("Brave: Restart Brave") })
			w.clickFirst("Prepare", semantic.Button)
			w.await("Firefox is prepared", func() bool { return w.shows("the native host is set up") })
			w.shot(name("install-done"))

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
