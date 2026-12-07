package demo

import (
	"ryoku/oni/wire"
)

// The sentences onid says about browser use, word for word.
const (
	browserOff    = "Browser use is off. The person can turn it on in Oni's settings."
	browserNoBoth = "Neither of Oni's browsers is installed. They come with Ryoku, so updating Ryoku puts them back."
)

// browserState is what the demo holds of browser use beyond its switch,
// which lives in the settings: the programs found on PATH and the engine
// running.
type browserState struct {
	obscura, agent, chromium wire.BrowserProgram
	// engine is the engine running, "" when none does.
	engine string
	memory int64
}

func (d *Daemon) seedBrowser() {
	b := &d.browser
	b.obscura = wire.BrowserProgram{Present: true, Path: "/usr/bin/obscura"}
	b.agent = wire.BrowserProgram{Present: true, Path: "/usr/bin/agent-browser"}
	b.chromium = wire.BrowserProgram{Present: true, Path: "/usr/bin/chromium"}
	if d.options.Fresh {
		// a first run: browser use is off and nothing runs
		return
	}
	d.settings.Browser = true
	b.engine, b.memory = wire.BrowserEngineLight, 46<<20
}

// browserStatus is browser use as browser.status answers it. Call it with
// the lock held.
func (d *Daemon) browserStatus() wire.BrowserStatus {
	b := &d.browser
	st := wire.BrowserStatus{
		On: d.settings.Browser, Obscura: b.obscura, AgentBrowser: b.agent, Chromium: b.chromium,
		Light: b.obscura.Present, Full: b.agent.Present && b.chromium.Present,
	}
	if st.On && b.engine != "" {
		st.Running, st.Engine, st.Memory = true, b.engine, b.memory
	}
	switch {
	case !st.On:
		st.Problem = browserOff
	case !st.Light && !st.Full:
		st.Problem = browserNoBoth
	default:
		st.Ready = true
	}
	return st
}

// SetBrowser changes what the demo holds of browser use, as installing or
// removing a program or a page request would, and tells the subscribers. A
// test drives the states a page has words for through it.
func (d *Daemon) SetBrowser(change func(on *bool, obscura, agent, chromium *wire.BrowserProgram, engine *string)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b := &d.browser
	change(&d.settings.Browser, &b.obscura, &b.agent, &b.chromium, &b.engine)
	if b.engine == wire.BrowserEngineFull {
		b.memory = 410 << 20
	} else {
		b.memory = 46 << 20
	}
	d.publish(wire.TopicStatus)
}

func init() {
	quick(wire.OpBrowserStatus, func(c *call) (any, error) {
		if _, err := args[wire.Empty](c); err != nil {
			return nil, err
		}
		return c.d.browserStatus(), nil
	})
}
