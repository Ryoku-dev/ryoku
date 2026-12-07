package harnesses

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

func TestBrowserUseShowsItsEnginesAndFollowsTheSwitch(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true, pace: 5 * time.Millisecond})
	s.click("Browser use", semantic.Button)
	s.await("the state is read", func() bool { return s.page.browser.loaded })
	s.want("Off")
	s.want("Obscura, a small headless browser with its own engine. Oni uses it first. It does not open pages on this machine or on your private network.")
	s.want("/usr/bin/obscura")
	s.want("Chromium driven by agent-browser, for pages the light browser cannot run and for harnesses that ask for it.")
	if _, ok := s.control("Install agent-browser", semantic.Button); ok {
		t.Fatal("the page still offers a download")
	}

	// the switch is the daemon's setting, and the page follows it
	s.store.SettingsPatch(wire.SettingBrowser, true, nil)
	s.await("browser use is on", func() bool { s.page.readBrowser(s.store); return s.page.browser.status.On })
	s.want("On, not running. It starts with the next page request.")

	s.daemon.SetBrowser(func(on *bool, obscura, agent, chromium *wire.BrowserProgram, engine *string) {
		*engine = wire.BrowserEngineFull
	})
	s.await("the full browser runs", func() bool { s.page.readBrowser(s.store); return s.page.browser.status.Running })
	s.want("Running the full browser, using 410 MB")

	// with nothing installed the page says so and what brings it back
	s.daemon.SetBrowser(func(on *bool, obscura, agent, chromium *wire.BrowserProgram, engine *string) {
		*obscura, *agent, *engine = wire.BrowserProgram{}, wire.BrowserProgram{}, ""
	})
	s.await("nothing is installed", func() bool { s.page.readBrowser(s.store); return !s.page.browser.status.Light })
	s.want("Neither of Oni's browsers is installed. They come with Ryoku, so updating Ryoku puts them back.")
	s.want("Not available without agent-browser.")
}

func TestAcpSettingsShowReadinessAndAreEditedInTheDialog(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.want("Ready. Chats with it run in Oni and go on when the window closes.")
	s.want("omp acp")

	s.click("Claude Code", semantic.Button)
	s.want("Not ready.")
	s.want("claude-agent-acp comes with Ryoku but is missing. Update or reinstall Ryoku (ryoku update) to run Claude Code over ACP.")

	s.use("Edit ACP settings", semantic.Button)
	s.want("Edit Claude Code")
	s.click("ACP arguments", semantic.Editor)
	s.typeText("--stdio")
	s.click("Save", semantic.Button)
	s.await("the record is saved", func() bool {
		return strings.Join(s.asked("claude").AcpArgs, " ") == "--stdio"
	})
	h := s.asked("claude")
	if h.AcpCommand != "claude-agent-acp" || h.ID != "claude" || len(h.RunArgs) == 0 {
		t.Fatalf("saving changed more than the dialog shows: %+v", h.HarnessRecord)
	}
}

// TestBrowserShots draws Browser use and the ACP settings of a harness for a
// person to look at. It runs only when ONI_HARNESS_SHOTS names a folder.
func TestBrowserShots(t *testing.T) {
	folder := os.Getenv("ONI_HARNESS_SHOTS")
	if folder == "" {
		t.Skip("ONI_HARNESS_SHOTS names no folder")
	}
	choice := look.Choice{Mode: "dark", Design: "lithic", Colours: "ryoku"}
	name := func(state string) string { return filepath.Join(folder, "harnesses-"+state+"-lithic-dark-ryoku.png") }
	s := newStage(t, stageOptions{choice: choice})
	s.click("Browser use", semantic.Button)
	s.await("the state is read", func() bool { return s.page.browser.loaded })
	s.settle()
	s.shot(name("browser-running"))

	s = newStage(t, stageOptions{choice: choice})
	s.click("Claude Code", semantic.Button)
	s.reach("Edit ACP settings", semantic.Button)
	s.shot(name("acp-not-ready"))
	s.click("Edit ACP settings", semantic.Button)
	s.settle()
	s.shot(name("acp-edit"))
}
