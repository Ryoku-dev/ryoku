package browser

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Status reports browser use in full. A download is hashed again only when
// its file changed since the last status; a start always hashes it.
func (m *Manager) Status() wire.BrowserStatus {
	m.mu.Lock()
	st := wire.BrowserStatus{On: m.enabled && !m.closed, Running: m.cur != nil}
	inst := m.cur
	m.mu.Unlock()
	if inst != nil {
		st.Memory = m.memory(inst)
	}
	if m.hasAgent {
		st.Agent.Available, st.Agent.Version, st.Agent.Size = true, m.agentPin.Version, m.agentPin.Size
		st.Agent.Installed, st.Agent.Verified = m.checked(m.lay.agent(), m.agentPin.SHA256)
	}
	if m.hasChrome {
		st.Chrome.Available, st.Chrome.Version, st.Chrome.Size = true, m.chromePin.Version, m.chromePin.Size
		st.Chrome.Installed, st.Chrome.Verified = m.checked(m.lay.chromeExe(m.chromePin), m.chromePin.ExeSHA256)
	}
	if e, err := findEngine(m.lay, m.chromePin, m.hasChrome, m.opts.LookPath); err == nil {
		st.Engine = e.name
	}
	switch {
	case !st.On:
		st.Problem = errOff.Message
	case !st.Agent.Available:
		st.Problem = errNoPin.Message
	case !st.Agent.Installed:
		st.Problem = errNotInstalled.Message
	case !st.Agent.Verified || (st.Engine == EngineChrome && !st.Chrome.Verified):
		st.Problem = errChanged.Message
	case st.Engine == "":
		st.Problem = errNoEngine.Message
	default:
		st.Ready = true
	}
	return st
}

// Install downloads what (wire.BrowserAgent or wire.BrowserChrome) and
// checks it against its pin before it is put in place. progress, when not
// nil, hears every chunk. Installing Chrome stops a running browser first.
func (m *Manager) Install(ctx context.Context, what string, progress func(done, total int64)) error {
	m.install.Lock()
	defer m.install.Unlock()
	if err := os.MkdirAll(m.lay.dir, 0o700); err != nil {
		return err
	}
	switch what {
	case wire.BrowserAgent:
		if !m.hasAgent {
			return errNoPin
		}
		return installAgent(ctx, m.opts.Client, m.lay, m.agentPin, progress, m.logf)
	case wire.BrowserChrome:
		if !m.hasChrome {
			return errNoPin
		}
		m.Stop()
		return installChrome(ctx, m.opts.Client, m.lay, m.chromePin, progress, m.logf)
	}
	return errWhat
}

// Remove stops the browser and deletes what (agent-browser, chrome or
// all). All also deletes Oni's browser profile and agent-browser's home;
// pages saved to the downloads folder stay with the person.
func (m *Manager) Remove(what string) error {
	var targets []string
	switch what {
	case wire.BrowserAgent:
		targets = []string{m.lay.agent()}
	case wire.BrowserChrome:
		targets = []string{m.lay.chromeDir()}
	case wire.BrowserAll:
		targets = []string{m.lay.agent(), m.lay.chromeDir(), m.lay.profile(), m.lay.home(), m.lay.config()}
	default:
		return errWhat
	}
	m.install.Lock()
	defer m.install.Unlock()
	m.Stop()
	var first error
	for _, p := range targets {
		if err := os.RemoveAll(p); err != nil && !errors.Is(err, os.ErrNotExist) && first == nil {
			first = err
		}
	}
	return first
}

// Register answers the person's browser ops on r.
func (m *Manager) Register(r opmux.Registrar) {
	r.Handle(wire.OpBrowserStatus, func(c opmux.Call) (any, error) {
		var args wire.Empty
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return m.Status(), nil
	})
	r.Handle(wire.OpBrowserInstall, func(c opmux.Call) (any, error) {
		var args wire.BrowserInstallArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		var last time.Time
		progress := func(done, total int64) {
			if now := time.Now(); done == total || now.Sub(last) >= 250*time.Millisecond {
				last = now
				c.Event(wire.EventBrowserProgress, wire.BrowserProgress{What: args.What, Done: done, Total: total})
			}
		}
		if err := m.Install(c.Context(), args.What, progress); err != nil {
			return nil, m.adminError("install", err)
		}
		return m.Status(), nil
	})
	r.Handle(wire.OpBrowserRemove, func(c opmux.Call) (any, error) {
		var args wire.BrowserRemoveArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := m.Remove(args.What); err != nil {
			return nil, m.adminError("remove", err)
		}
		return m.Status(), nil
	})
}

// adminError keeps fixed sentences and logs anything else.
func (m *Manager) adminError(op string, err error) error {
	if wire.CodeOf(err) != "" || errors.Is(err, context.Canceled) {
		return err
	}
	m.logf("%s: %v", op, err)
	if op == "install" {
		return wire.NewError(wire.CodeUnavailable, "Oni could not put the download in place. The details are in Oni's own log.")
	}
	return wire.NewError(wire.CodeUnavailable, "Oni could not delete every browser file. The details are in Oni's own log.")
}

// fileStamp is what changes when a file is written or replaced.
type fileStamp struct {
	ino, size     int64
	mtime, ctime  syscall.Timespec
	want          string
	installed, ok bool
}

// checked is checkFile, remembered for as long as the file's inode, size
// and times stay the same.
func (m *Manager) checked(p, sum string) (installed, verified bool) {
	var st syscall.Stat_t
	if err := syscall.Stat(p, &st); err != nil {
		return checkFile(p, sum)
	}
	stamp := fileStamp{ino: int64(st.Ino), size: st.Size, mtime: st.Mtim, ctime: st.Ctim, want: sum}
	m.mu.Lock()
	if prev, ok := m.stamps[p]; ok && prev.ino == stamp.ino && prev.size == stamp.size && prev.mtime == stamp.mtime && prev.ctime == stamp.ctime && prev.want == sum {
		m.mu.Unlock()
		return prev.installed, prev.ok
	}
	m.mu.Unlock()
	stamp.installed, stamp.ok = checkFile(p, sum)
	m.mu.Lock()
	if m.stamps == nil {
		m.stamps = map[string]fileStamp{}
	}
	m.stamps[p] = stamp
	m.mu.Unlock()
	return stamp.installed, stamp.ok
}
