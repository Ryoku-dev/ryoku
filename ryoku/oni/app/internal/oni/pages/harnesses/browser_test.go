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

func TestBrowserUseIsInstalledTurnedOnAndRemovedFromThePage(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true, pace: 5 * time.Millisecond})
	s.click("Browser use", semantic.Button)
	s.await("the state is read", func() bool { return s.page.browser.loaded })
	s.want("Off")
	s.want("Not installed. 23 MB to download.")

	s.use("Install agent-browser", semantic.Button)
	s.await("agent-browser is installed", func() bool { return s.page.browser.status.Agent.Verified })
	s.want("Version 0.26.0, 23 MB, checked")
	if _, ok := s.control("Install agent-browser", semantic.Button); ok {
		t.Fatal("an installed download still offers to be installed")
	}

	// the switch is the daemon's setting, and the page follows it
	s.store.SettingsPatch(wire.SettingBrowser, true, nil)
	s.await("browser use is on", func() bool { s.page.readBrowser(s.store); return s.page.browser.status.On })
	s.await("the page says what is missing", func() bool {
		return s.shows("No Chromium-family browser was found. Install Chromium, or Chrome for Testing in Oni's settings.")
	})
	s.use("Install Chrome for Testing", semantic.Button)
	s.await("Chrome is installed", func() bool { return s.page.browser.status.Chrome.Verified })
	s.await("it is ready", func() bool { s.page.readBrowser(s.store); return s.page.browser.status.Ready })
	s.want("On, not running. It starts with the next page request.")

	// removing names what goes before anything goes
	s.use("Remove browser use", semantic.Button)
	s.want("Remove browser use?")
	s.want("agent-browser (23 MB)")
	if !s.page.browser.status.Agent.Installed {
		t.Fatal("the downloads were deleted before the reader confirmed")
	}
	s.click("Remove", semantic.Button)
	s.await("everything is removed", func() bool {
		st := s.page.browser.status
		return !st.Agent.Installed && !st.Chrome.Installed
	})
}

func TestAcpSettingsShowReadinessAndAreEditedInTheDialog(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.want("Ready. Chats with it run in Oni and go on when the window closes.")
	s.want("omp acp")

	s.click("Claude Code", semantic.Button)
	s.want("Not ready.")
	s.want("Install claude-agent-acp (npm install -g @agentclientprotocol/claude-agent-acp) to run Claude Code over ACP.")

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
