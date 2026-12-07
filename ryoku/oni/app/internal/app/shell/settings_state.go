package shell

import (
	"time"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	oniconn "ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/wire"
)

// browserRead is what the window last read of Oni's browser, for its row in
// Settings; the link it was read on, so a new daemon is read again.
type browserRead struct {
	status  wire.BrowserStatus
	link    uint64
	read    bool
	reading bool
}

// helperRead is what the window last read of Oni Helper, for its row in
// Settings, on the link it was read on.
type helperRead struct {
	status  wire.HelperStatus
	link    uint64
	read    bool
	reading bool
	at      time.Time
}

// settingsState says how a row of Settings stands that is Oni's: in a word
// and a tone, read from Oni's own state.
func (s *uiShell) settingsState(id string) (string, palette.Tone) {
	if s.runtime.oni == nil {
		return "", palette.Idle
	}
	snap := s.runtime.oni.Snapshot()
	switch {
	case snap.Phase == oniconn.Off:
		return i18n.T("Oni is off"), palette.Idle
	case !snap.Loaded:
		return "", palette.Idle
	}
	switch id {
	case "harnesses":
		connected := 0
		for _, harness := range snap.Harnesses {
			if harness.Connected == wire.ConnectedYes {
				connected++
			}
		}
		if connected == 0 {
			return i18n.T("None connected"), palette.Attention
		}
		return i18n.Tf("%d connected", connected), palette.Alive
	case "models":
		if !snap.Gate.On {
			return i18n.T("Gate off"), palette.Idle
		}
		return i18n.Tf("%d providers, %d wired", snap.Gate.Providers, len(snap.Gate.Wired)), palette.Alive
	case "kura":
		switch {
		case !snap.Kura.Exists:
			return i18n.T("Not set up"), palette.Idle
		case snap.Kura.Locked:
			return i18n.T("Locked"), palette.Attention
		}
		return i18n.T("Unlocked"), palette.Alive
	case "helper":
		h := &s.helper
		if (!h.read || h.link != snap.Link || time.Since(h.at) > 10*time.Second) && !h.reading && snap.Phase == oniconn.Ready {
			h.reading = true
			link := snap.Link
			oniconn.Call(s.runtime.oni, wire.OpHelperStatus, wire.Empty{}, func(status wire.HelperStatus, err error) {
				h.reading, h.read, h.link, h.at = false, true, link, time.Now()
				if err == nil {
					h.status = status
				}
			})
		}
		switch {
		case !h.read:
			return "", palette.Idle
		case !h.status.On:
			return i18n.T("Off"), palette.Idle
		case h.status.Ready:
			return i18n.T("On"), palette.Alive
		}
		return i18n.T("Needs attention"), palette.Attention
	case "browser":
		b := &s.browser
		if (!b.read || b.link != snap.Link) && !b.reading && snap.Phase == oniconn.Ready {
			b.reading = true
			link := snap.Link
			s.runtime.oni.BrowserStatus(func(status wire.BrowserStatus, err error) {
				// a failed read is not asked again on every frame; a new link asks again
				b.reading, b.read, b.link = false, true, link
				if err == nil {
					b.status = status
				}
			})
		}
		switch {
		case !b.read:
			return "", palette.Idle
		case b.status.On:
			return i18n.T("On"), palette.Alive
		}
		return i18n.T("Off"), palette.Idle
	}
	return "", palette.Idle
}
