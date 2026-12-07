package shell

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"ryoku/oni/app/internal/protocol"
)

func TestSettingsModalReturnsToWorkspace(t *testing.T) {
	for _, size := range []image.Point{image.Pt(1440, 900), image.Pt(700, 760)} {
		t.Run(size.String(), func(t *testing.T) {
			s := newStage(t, size)
			s.open("ask/new")
			workspace := s.shell.router.Current()
			s.click("Settings")
			s.await("settings dialog", func() bool { return s.shell.settingsDialog.Open })
			if s.shell.workspacePlace() != workspace {
				t.Fatal("opening Settings changed the workspace")
			}
			s.click("Close settings")
			s.await("workspace restored", func() bool { return s.shell.router.Current() == workspace && !s.shell.settingsDialog.Open })
			s.press(",", key.ModShortcut)
			s.await("settings shortcut", func() bool { return s.shell.settingsDialog.Open })
			s.press(key.NameEscape, 0)
			s.await("settings dismissed", func() bool { return s.shell.router.Tab == protocol.TabAsk && !s.shell.settingsDialog.Open })
			s.press(",", key.ModShortcut)
			s.await("settings reopened", func() bool { return s.shell.settingsDialog.Open })
			s.clickAt(image.Pt(4, 4))
			s.await("backdrop dismissed settings", func() bool { return s.shell.router.Current() == workspace && !s.shell.settingsDialog.Open })
		})
	}
}

func TestSettingsMoreOptionsDisclosure(t *testing.T) {
	s := newStage(t, image.Pt(1440, 900))
	s.open("settings/ask")
	s.await("more options disclosure", func() bool { _, ok := s.named("More options"); return ok })
	if _, ok := s.named("Learn from the shell"); ok {
		t.Fatal("a secondary setting starts expanded")
	}
	s.click("More options")
	s.await("the secondary setting", func() bool { _, ok := s.named("Learn from the shell"); return ok })
}

func TestSettingsCategoriesScrollIndependently(t *testing.T) {
	s := newStage(t, image.Pt(1440, 900))
	s.open("settings/about")
	if _, shown := s.named("Prompt library"); shown {
		t.Fatal("Features content leaks into the About category")
	}
	s.click("Features")
	s.scrollToFeatureControl("Open Theia settings")
	s.click("Appearance")
	if row, shown := s.named("Style"); !shown || row.Desc.Bounds.Min.Y < 0 || row.Desc.Bounds.Max.Y > s.size.Y {
		t.Fatal("opening Appearance inherited the previous category's scroll position")
	}
	at := f32.Pt(950, 440)
	for range 12 {
		s.queue(pointer.Event{Kind: pointer.Scroll, Position: at, Scroll: f32.Pt(0, 200)})
	}
	s.settle()
	if _, shown := s.named("Search memory"); shown {
		t.Fatal("scrolling Appearance reached another category")
	}
	s.click("About Ryoni")
	if _, shown := s.named("Prompt library"); shown {
		t.Fatal("the last category in the rail did not open")
	}
	s.click("Features")
	if _, shown := s.named("0 of 24 on"); !shown {
		t.Fatal("returning to Features did not start at its top")
	}
}

func TestSettingsSearchOpensCategoryAndRestoresTheRail(t *testing.T) {
	s := newStage(t, image.Pt(1440, 900))
	s.open("settings/about")
	s.press("F", key.ModShortcut)
	s.typeText("embeddings")
	s.press(key.NameEnter, 0)
	s.await("index settings", func() bool {
		_, shown := s.named("Search by meaning")
		return shown
	})
	s.click("Appearance")
	s.await("appearance settings", func() bool {
		_, shown := s.named("Style")
		return shown
	})
}
