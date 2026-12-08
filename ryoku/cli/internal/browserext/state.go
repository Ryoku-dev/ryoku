package browserext

import (
	"os"
	"path/filepath"
	"time"
)

// The states a browser can be in, for Ryoni and helper.status.
const (
	StateConnected = "connected" // the extension runs and talks to the desktop
	StateInstalled = "installed" // set up; waiting for the browser
	StateAvailable = "available" // Install adds it
	StateManual    = "manual"    // only by hand, in developer mode
)

// extensionsPage is the address of each Chromium-family browser's extension
// manager.
var extensionsPage = map[string]string{
	"chromium":       "chrome://extensions",
	"google-chrome":  "chrome://extensions",
	"brave":          "brave://extensions",
	"vivaldi":        "vivaldi://extensions",
	"microsoft-edge": "edge://extensions",
}

// ManualSteps is how a person adds the extension to b by hand.
func (e Env) ManualSteps(b Browser) string {
	if b.Gecko {
		return "In " + b.Name + ", open about:debugging, choose \"This " + b.Name + "\", press \"Load Temporary Add-on…\" and pick " + e.Manual(b) + ". It stays until " + b.Name + " restarts."
	}
	page := extensionsPage[b.ID]
	if page == "" {
		page = "the extensions page"
	}
	return "In " + b.Name + ", open " + page + ", turn on Developer mode, press \"Load unpacked\" and pick " + e.Manual(b) + "."
}

// describe puts b's state into words: the state, why, and what to do next.
func (e Env) describe(b Browser, p Plan, installed, connected bool) (state, reason, next string) {
	name := b.Name
	switch {
	case connected:
		return StateConnected, "Ryoku's extension is running in " + name + " and connected to the desktop.", ""
	case p.Method == MethodNone:
		return StateManual, p.Reason, e.ManualSteps(b)
	case !installed:
		next = "Press Install."
		if e.NeedsSystem(b) {
			next = "Press Install; it asks for your password once."
		}
		return StateAvailable, availableReason(b, p), next
	}
	running, started := e.Running(b)
	switch {
	case running && started.Before(e.installedAt(b, p)):
		return StateInstalled, "Ryoku added the extension while " + name + " was open; " + name + " takes new extensions when it starts.", "Restart " + name + "."
	case !running:
		return StateInstalled, "The extension is set up; " + name + " loads it the next time it starts.", "Open " + name + "; Ryoku then shows among its extensions."
	case p.Method == MethodExternal && !e.inChromiumProfile(b):
		return StateInstalled, name + " started after Ryoku added the extension but did not take it; this happens when it was removed from " + extensionsPage[b.ID] + " before.", e.ManualSteps(b)
	case b.Gecko:
		return StateInstalled, "The extension is set up but has not connected to the desktop yet; " + name + " can take one more start after adding it.", "Restart " + name + "; if Ryoku stays missing, check that it is turned on in about:addons."
	default:
		return StateInstalled, "The extension is in " + name + " but has not connected to the desktop.", "Check that Ryoku is turned on in " + extensionsPage[b.ID] + ", then restart " + name + "."
	}
}

func availableReason(b Browser, p Plan) string {
	switch p.Method {
	case MethodPolicy:
		return "Ryoku can add Mozilla's signed copy of its extension to " + b.Name + " through a browser policy."
	case MethodUnsigned:
		return b.Name + " accepts add-ons without Mozilla's signature; Install adds Ryoku's extension and turns off " + b.Name + "'s add-on signature check (" + SignaturePref + ")."
	case MethodAppScope:
		return "This " + b.Name + " loads add-ons from its own install folder without Mozilla's signature; Install places Ryoku's extension there."
	default:
		return "Ryoku can add its extension to " + b.Name + " for you."
	}
}

// installedAt is when the newest file of b's method was written.
func (e Env) installedAt(b Browser, p Plan) time.Time {
	var at time.Time
	ts, _ := e.targets(b, p)
	for _, t := range ts {
		if fi, err := os.Stat(t.Path); err == nil && fi.ModTime().After(at) {
			at = fi.ModTime()
		}
	}
	return at
}

// inChromiumProfile reports whether a profile of b holds the extension, so
// the browser took it.
func (e Env) inChromiumProfile(b Browser) bool {
	for _, p := range b.ConfigProfiles {
		if e.ConfigHome == "" {
			break
		}
		matches, _ := filepath.Glob(filepath.Join(e.ConfigHome, p, "*", "Extensions", ChromiumID))
		if len(matches) > 0 {
			return true
		}
	}
	return false
}
