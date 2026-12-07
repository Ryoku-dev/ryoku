package overview

import (
	"strconv"
	"strings"
	"time"

	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

var (
	iconOni      = kit.Icon(symbols.SmartToy)
	iconGate     = kit.Icon(symbols.DeviceHub)
	iconSealed   = kit.Icon(symbols.Lock)
	iconUnsealed = kit.Icon(symbols.LockOpen)
)

// activeFor is how long after a request the Gate still counts as active.
const activeFor = 15 * time.Second

// oniStanding is Oni itself: whether it is on, who answers its asks with
// which model, and how far this machine can shield them.
func oniStanding(snap conn.Snapshot) standing {
	st := snap.Status
	out := standing{name: i18n.T("Oni"), icon: iconOni, word: i18n.T("On"), page: pages.Harnesses}
	if snap.Switching {
		out.word = i18n.T("Turning off")
	}
	switch {
	case st.Harness.ID == "":
		out.fact, out.caution, out.tone = i18n.T("No harness is chosen yet."), true, palette.Attention
		out.says = i18n.T("Oni is on and no harness is chosen.")
		out.action = i18n.T("Connect a harness")
	case !st.Harness.Connected:
		out.fact, out.caution, out.tone = i18n.Tf("%s is not connected.", st.Harness.Name), true, palette.Attention
		out.says = i18n.Tf("Oni is on and %s is not connected.", st.Harness.Name)
		out.action = i18n.Tf("Connect %s", st.Harness.Name)
	default:
		out.fact, out.value = st.Harness.Name, st.Harness.Model
		out.says = i18n.Tf("Oni is on. Asks go to %s with the model %s.", st.Harness.Name, st.Harness.Model)
	}
	shield := i18n.T("off")
	if st.Shield.Default {
		switch st.Shield.Level {
		case wire.ShieldFull:
			shield = i18n.T("full")
		case wire.ShieldPartial:
			shield = i18n.T("partial")
		default:
			shield = i18n.T("none")
			out.tone = palette.Attention
		}
	}
	out.specs = []spec{{i18n.T("Shield"), shield}}
	if st.Version != "" {
		out.specs = append(out.specs, spec{i18n.T("Version"), st.Version})
	}
	out.says += " " + i18n.Tf("The shield is %s.", shield)
	return out
}

// gateStanding is the Gate: off, waiting, or answering right now.
func gateStanding(snap conn.Snapshot, now time.Time) standing {
	g := snap.Gate
	out := standing{name: i18n.T("Gate"), icon: iconGate, page: pages.Models}
	port := strconv.Itoa(g.Port)
	switch {
	case !g.On:
		out.word, out.dormant = i18n.T("Off"), true
		out.fact, out.brief = i18n.T("Harnesses talk to their own providers."), i18n.T("Not in use.")
		out.specs = []spec{{i18n.T("Port"), port}}
		out.says = i18n.T("The Gate is off.")
		return out
	case !g.Listening:
		out.word, out.tone, out.caution = i18n.T("Not listening"), palette.Failed, true
		out.fact = g.BindError
		if out.fact == "" {
			out.fact = i18n.Tf("Port %s could not be opened.", port)
		}
		out.says = i18n.Tf("The Gate is on and is not listening. %s", out.fact)
		return out
	}
	out.word = i18n.T("Idle")
	if len(snap.Requests) > 0 && now.Sub(time.UnixMilli(snap.Requests[0].Time)) < activeFor {
		out.word, out.tone = i18n.T("Active"), palette.Alive
	}
	out.value = strings.TrimPrefix(strings.TrimPrefix(g.Endpoint, "http://"), "https://")
	if g.KuraLocked {
		out.fact, out.value, out.caution = i18n.T("Kura is locked, so providers that need a key wait."), "", true
		out.brief = i18n.T("Keys wait for Kura.")
	}
	if g.Providers == 0 {
		// the address means little while nothing can answer behind it
		out.fact, out.brief, out.value, out.caution = i18n.T("No provider is added yet."), "", "", false
	}
	out.specs = []spec{
		{i18n.T("Providers"), strconv.Itoa(g.Providers)},
		{i18n.T("Wired"), strconv.Itoa(len(g.Wired))},
	}
	out.says = i18n.Tf("The Gate is on at %s with %d providers and %d harnesses wired to it.", g.Endpoint, g.Providers, len(g.Wired))
	return out
}

// activeUntil is when an active Gate turns idle, so the board can ask for
// the one frame that shows it. The zero time means nothing is due.
func activeUntil(snap conn.Snapshot, now time.Time) time.Time {
	if !snap.Gate.On || !snap.Gate.Listening || len(snap.Requests) == 0 {
		return time.Time{}
	}
	if until := time.UnixMilli(snap.Requests[0].Time).Add(activeFor); until.After(now) {
		return until
	}
	return time.Time{}
}

// kuraStanding is the secure store: not there yet, sealed, or open.
func kuraStanding(snap conn.Snapshot) standing {
	k := snap.Kura
	out := standing{name: i18n.T("Kura"), icon: iconSealed, page: pages.Kura}
	login := i18n.T("off")
	if k.AutoUnlock {
		login = i18n.T("on")
	}
	switch {
	case !k.Exists:
		out.word, out.dormant = i18n.T("Not set up"), true
		out.fact, out.brief = i18n.T("Set it up to keep keys out of config files."), i18n.T("No store yet.")
		out.says = i18n.T("Kura is not set up.")
		out.action = i18n.T("Set up")
	case k.Locked:
		out.word, out.dormant = i18n.T("Locked"), true
		out.fact = i18n.T("Sealed until you unlock it.")
		out.specs = []spec{{i18n.T("Unlock at login"), login}}
		out.says = i18n.Tf("Kura is locked. Unlock at login is %s.", login)
		out.action = i18n.T("Unlock")
	default:
		out.word, out.icon, out.tone = i18n.T("Unlocked"), iconUnsealed, palette.Alive
		out.fact, out.brief = i18n.T("Keys, variables and logins can be used."), i18n.T("Open for use.")
		out.specs = []spec{{i18n.T("Items"), strconv.Itoa(k.Items)}, {i18n.T("Unlock at login"), login}}
		out.says = i18n.Tf("Kura is unlocked with %d items. Unlock at login is %s.", k.Items, login)
	}
	return out
}
