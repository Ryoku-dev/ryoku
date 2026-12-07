package demo

import (
	"ryoku/oni/wire"
)

// The sentences onid says about browser use, word for word.
const (
	browserOff          = "Browser use is off. The person can turn it on in Oni's settings."
	browserNotInstalled = "agent-browser is not installed. The person can install it in Oni's settings."
	browserNoEngine     = "No Chromium-family browser was found. Install Chromium, or Chrome for Testing in Oni's settings."
	browserChanged      = "The browser files Oni downloaded no longer match their pinned SHA-256, so Oni will not run them. Remove them and install them again in Oni's settings."
	browserNoBuild      = "There is no pinned build of this for this machine."
	browserWhat         = "Name agent-browser, chrome or all."
)

// browserState is what the demo holds of browser use beyond its switch,
// which lives in the settings.
type browserState struct {
	agent, chrome wire.BrowserPart
	// engine is what the browser would run on when nothing of Chrome for
	// Testing is installed: a program found on PATH, or nothing.
	pathEngine string
	running    bool
	memory     int64
}

const (
	demoAgentSize  = 23 << 20
	demoChromeSize = 172 << 20
)

func (d *Daemon) seedBrowser() {
	b := &d.browser
	b.agent = wire.BrowserPart{Version: "0.26.0", Size: demoAgentSize, Available: true}
	b.chrome = wire.BrowserPart{Version: "148.0.7778.97", Size: demoChromeSize, Available: true}
	b.memory = 238 << 20
	if d.options.Fresh {
		// a first run: browser use is off and nothing was downloaded
		return
	}
	b.agent.Installed, b.agent.Verified = true, true
	b.chrome.Installed, b.chrome.Verified = true, true
	d.settings.Browser = true
	b.running = true
}

// browserStatus is browser use as browser.status answers it. Call it with
// the lock held.
func (d *Daemon) browserStatus() wire.BrowserStatus {
	b := &d.browser
	st := wire.BrowserStatus{On: d.settings.Browser, Agent: b.agent, Chrome: b.chrome}
	switch {
	case b.chrome.Installed && b.chrome.Verified:
		st.Engine = "chrome-for-testing"
	case b.pathEngine != "":
		st.Engine = b.pathEngine
	}
	if st.On && b.running {
		st.Running, st.Memory = true, b.memory
	}
	switch {
	case !st.On:
		st.Problem = browserOff
	case !st.Agent.Available:
		st.Problem = browserNoBuild
	case !st.Agent.Installed:
		st.Problem = browserNotInstalled
	case !st.Agent.Verified || (st.Engine == "chrome-for-testing" && !st.Chrome.Verified):
		st.Problem = browserChanged
	case st.Engine == "":
		st.Problem = browserNoEngine
	default:
		st.Ready = true
	}
	return st
}

// SetBrowser changes what the demo holds of browser use, as installing
// Chromium or editing the downloads by hand would, and tells the
// subscribers. A test drives the states a page has words for through it.
func (d *Daemon) SetBrowser(change func(on *bool, agent, chrome *wire.BrowserPart, pathEngine *string, running *bool)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b := &d.browser
	change(&d.settings.Browser, &b.agent, &b.chrome, &b.pathEngine, &b.running)
	d.publish(wire.TopicStatus)
}

func init() {
	quick(wire.OpBrowserStatus, func(c *call) (any, error) {
		if _, err := args[wire.Empty](c); err != nil {
			return nil, err
		}
		return c.d.browserStatus(), nil
	})

	slow(wire.OpBrowserInstall, func(c *call) (any, error) {
		a, err := args[wire.BrowserInstallArgs](c)
		if err != nil {
			return nil, err
		}
		var size int64
		d := c.d
		d.locked(func() {
			switch a.What {
			case wire.BrowserAgent:
				size = d.browser.agent.Size
			case wire.BrowserChrome:
				size = d.browser.chrome.Size
			}
		})
		if size == 0 {
			if a.What != wire.BrowserAgent && a.What != wire.BrowserChrome {
				return nil, invalid("%s", browserWhat)
			}
			return nil, wire.NewError(wire.CodeUnsupported, browserNoBuild)
		}
		// the download arrives in ten chunks, as a person watching would see it
		const chunks = 10
		for i := 1; i <= chunks; i++ {
			if !c.wait(1) {
				return nil, nil
			}
			c.event(wire.EventBrowserProgress, wire.BrowserProgress{What: a.What, Done: size * int64(i) / chunks, Total: size})
		}
		var st wire.BrowserStatus
		d.locked(func() {
			part := &d.browser.agent
			if a.What == wire.BrowserChrome {
				part = &d.browser.chrome
				// installing Chrome stops a running browser first
				d.browser.running = false
			}
			part.Installed, part.Verified = true, true
			d.record(wire.Entry{Kind: "control", Title: "Browser download installed", Detail: a.What, Outcome: "ok"})
			st = d.browserStatus()
			d.publish(wire.TopicStatus)
		})
		return st, nil
	})

	quick(wire.OpBrowserRemove, func(c *call) (any, error) {
		a, err := args[wire.BrowserRemoveArgs](c)
		if err != nil {
			return nil, err
		}
		d, b := c.d, &c.d.browser
		switch a.What {
		case wire.BrowserAgent:
			b.agent.Installed, b.agent.Verified = false, false
		case wire.BrowserChrome:
			b.chrome.Installed, b.chrome.Verified = false, false
		case wire.BrowserAll:
			b.agent.Installed, b.agent.Verified = false, false
			b.chrome.Installed, b.chrome.Verified = false, false
		default:
			return nil, invalid("%s", browserWhat)
		}
		b.running = false
		d.record(wire.Entry{Kind: "control", Title: "Browser downloads removed", Detail: a.What, Outcome: "ok"})
		d.publish(wire.TopicStatus)
		return d.browserStatus(), nil
	})
}
