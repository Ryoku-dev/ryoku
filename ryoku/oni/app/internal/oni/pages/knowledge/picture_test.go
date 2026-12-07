package knowledge

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// TestPictures writes the page's states as PNGs into the directory named by
// ONI_KNOWLEDGE_OUT. The window's own render cannot reach a state the demo
// has to be put in first, such as a machine without Prowl; the stage can.
func TestPictures(t *testing.T) {
	out := os.Getenv("ONI_KNOWLEDGE_OUT")
	if out == "" {
		t.Skip("set ONI_KNOWLEDGE_OUT to a directory to write the page's pictures")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	looks := map[string]look.Choice{
		"lithic-dark-ryoku":       {Mode: "dark", Design: "lithic", Colours: "ryoku"},
		"lithic-light-ryoku":      {Mode: "light", Design: "lithic", Colours: "ryoku"},
		"material-dark-wallpaper": {Mode: "dark", Design: "material", Colours: "wallpaper"},
		"adwaita-dark-wallpaper":  {Mode: "dark", Design: "adwaita", Colours: "wallpaper"},
		"fluent-dark-wallpaper":   {Mode: "dark", Design: "fluent", Colours: "wallpaper"},
	}
	shot := func(name string, options stageOptions, arrange func(s *stage)) {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, options)
			if arrange != nil {
				arrange(s)
			}
			s.settle()
			s.picture(filepath.Join(out, "knowledge-"+name+".png"))
		})
	}
	for name, choice := range looks {
		shot("projects-"+name, stageOptions{choice: choice}, nil)
	}
	for _, name := range []string{"lithic-dark-ryoku", "lithic-light-ryoku"} {
		choice := looks[name]
		shot("prowl-missing-"+name, stageOptions{choice: choice, before: func(d *demo.Daemon) { d.SetProwlInstalled(false) }}, nil)
		shot("project-gone-"+name, stageOptions{choice: choice, before: func(d *demo.Daemon) { d.LoseProwlFolder("/home/ana/Work/old-dotfiles") }}, nil)
		shot("skill-sheet-"+name, stageOptions{choice: choice, route: SheetRoute}, nil)
		shot("index-refused-"+name, stageOptions{choice: choice}, func(s *stage) {
			s.click("Index a folder", semantic.Editor)
			s.typeText("/home/ana/Work/notes.txt")
			s.click("Index", semantic.Button)
		})
		shot("indexing-"+name, stageOptions{choice: choice, pace: 30 * time.Second}, func(s *stage) {
			s.click("Index a folder", semantic.Editor)
			s.typeText("/home/ana/Work/notes")
			s.click("Index", semantic.Button)
		})
		shot("voice-off-no-asks-"+name, stageOptions{choice: choice}, func(s *stage) {
			s.click("Voice command", semantic.Switch)
			ask[wire.Empty](s, wire.OpHistoryClear, wire.Empty{})
			// the rail brings the reader back to the page, which reads the history again
			s.open("")
		})
		shot("narrow-"+name, stageOptions{choice: choice, size: image.Pt(760, 560)}, nil)
	}
	shot("skill-sheet-material-dark-wallpaper", stageOptions{choice: looks["material-dark-wallpaper"], route: SheetRoute}, nil)
}

// TestPictureMatrix writes the page, seeded and on a machine without Prowl,
// in every design, mode, set of colours and both window sizes.
func TestPictureMatrix(t *testing.T) {
	out := os.Getenv("ONI_KNOWLEDGE_MATRIX")
	if out == "" {
		t.Skip("set ONI_KNOWLEDGE_MATRIX to a directory to write the look matrix")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	sizes := map[string]image.Point{"1180x760": image.Pt(1180, 760), "760x560": image.Pt(760, 560)}
	for _, design := range []string{"lithic", "material", "adwaita", "fluent"} {
		for _, mode := range []string{"dark", "light"} {
			for _, colours := range []string{"ryoku", "wallpaper"} {
				for size, extent := range sizes {
					name := design + "-" + mode + "-" + colours + "-" + size
					choice := look.Choice{Mode: mode, Design: design, Colours: colours}
					t.Run(name, func(t *testing.T) {
						s := newStage(t, stageOptions{choice: choice, size: extent})
						s.settle()
						s.picture(filepath.Join(out, name+"-knowledge.png"))
					})
					t.Run("missing-"+name, func(t *testing.T) {
						s := newStage(t, stageOptions{choice: choice, size: extent, before: func(d *demo.Daemon) { d.SetProwlInstalled(false) }})
						s.settle()
						s.picture(filepath.Join(out, name+"-knowledge-prowl-missing.png"))
					})
				}
			}
		}
	}
}
