package control

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"unicode/utf8"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Bounds on the user's extra hidden paths.
const (
	shieldHideMax = 64
	thinkingMax   = 64
)

func settingsResult(oni settings.Oni) wire.SettingsGetResult {
	hide := oni.ShieldHide
	if hide == nil {
		hide = []string{}
	}
	return wire.SettingsGetResult{
		FullAccess: oni.FullAccess, Shield: oni.Shield,
		LogText: oni.LogText, Thinking: oni.Thinking, ShieldHide: hide, Browser: oni.Browser,
		ChatHistory: oni.Chat.History, ChatIdleStopMinutes: oni.Chat.IdleStopMinutes,
		Helper: helperSettingsResult(oni.Helper),
	}
}

// patchSetting changes one of the keys settings.patch takes. Every write
// goes through settings.Patch, under the lock the shell daemon takes too.
func (d *daemon) patchSetting(c opmux.Call) (any, error) {
	var args wire.SettingsPatchArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	var value any
	switch args.Key {
	case wire.SettingOn, wire.SettingFullAccess, wire.SettingShield, wire.SettingLogText,
		wire.SettingBrowser, wire.SettingChatHistory:
		var b bool
		if err := wire.DecodeArgs(args.Value, &b); err != nil {
			return nil, invalidSetting(args.Key, "on or off")
		}
		value = b
	case wire.SettingChatIdleStop:
		var n int
		if err := wire.DecodeArgs(args.Value, &n); err != nil || n < 0 || n > settings.MaxChatIdleStop {
			return nil, invalidSetting(args.Key, fmt.Sprintf("a number of minutes from 0 to %d", settings.MaxChatIdleStop))
		}
		value = n
	case wire.SettingThinking:
		var s string
		if err := wire.DecodeArgs(args.Value, &s); err != nil || len(s) > thinkingMax || strings.ContainsAny(s, "\n\r") {
			return nil, invalidSetting(args.Key, "a short word")
		}
		value = s
	case wire.SettingShieldHide:
		var list []string
		if err := wire.DecodeArgs(args.Value, &list); err != nil || len(list) > shieldHideMax {
			return nil, invalidSetting(args.Key, fmt.Sprintf("a list of at most %d paths", shieldHideMax))
		}
		for _, p := range list {
			if !hidePath(p) {
				return nil, wire.NewError(wire.CodeInvalid, fmt.Sprintf("%q is not a full path or a path in your home folder starting with ~/.", p))
			}
		}
		if list == nil {
			list = []string{}
		}
		value = list
	default:
		v, handled, err := helperSetting(args.Key, args.Value)
		if !handled {
			return nil, wire.NewError(wire.CodeInvalid, fmt.Sprintf("%q is not a setting Oni can change here.", args.Key))
		}
		if err != nil {
			return nil, err
		}
		value = v
	}
	if err := settings.Patch(args.Key, value); err != nil {
		return nil, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	oni, err := settings.Read()
	if err != nil {
		return nil, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	return settingsResult(oni), nil
}

func invalidSetting(key, want string) error {
	return wire.NewError(wire.CodeInvalid, fmt.Sprintf("The setting %s takes %s.", key, want))
}

// hidePath accepts an absolute clean path or one under ~/.
func hidePath(p string) bool {
	if !utf8.ValidString(p) || strings.ContainsRune(p, 0) {
		return false
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return rest != "" && filepath.Clean(rest) == rest && !strings.HasPrefix(rest, "..")
	}
	return filepath.IsAbs(p) && filepath.Clean(p) == p && p != "/"
}

// settingsChanged follows the desktop settings. Only oni.on going off ends
// the daemon, which the loop handles; everything else updates what depends
// on it: the Gate's switch and its wiring, the harness topic and the status.
func (d *daemon) settingsChanged(oni settings.Oni) {
	d.mu.Lock()
	prev := d.oni
	d.oni = oni
	d.mu.Unlock()
	if prev.Gate != oni.Gate {
		d.gate.SetSwitch(oni.Gate.On, oni.Gate.Port)
	}
	switch {
	case prev.Gate.On && !oni.Gate.On:
		// the shell closes its copies of the ports; these are closed too
		d.stopGate()
		go d.unwireAll()
	case !prev.Gate.On && oni.Gate.On, oni.Gate.On && prev.Gate.Port != oni.Gate.Port:
		// the shell hands the new listeners over the link
		go d.wireAll()
	}
	if prev.Browser != oni.Browser {
		d.browser.SetEnabled(oni.Browser)
	}
	if prev.Chat != oni.Chat {
		d.chats.SettingsChanged()
	}
	if prev.Harness != oni.Harness || !bytes.Equal(prev.Harnesses, oni.Harnesses) {
		go d.publishHarness()
	}
	if !reflect.DeepEqual(prev.Helper, oni.Helper) {
		d.publishHelperStatus()
	}
	d.status.kick()
}

// wireAll writes the Gate wiring of every connected harness.
func (d *daemon) wireAll() {
	if err := harness.WireAll(d.harnessDeps()); err != nil {
		d.link.notice("warn", "Oni could not connect every harness to the Gate.", err.Error())
	}
	d.publishHarness()
	d.status.kick()
}

// unwireAll removes every harness's Gate wiring and its durable Gate
// client, whose token no longer reaches anything.
func (d *daemon) unwireAll() {
	_, err := harness.UnwireAll()
	if list, lerr := harness.List(); lerr == nil {
		for _, rec := range list {
			err = errors.Join(err, d.gate.DropClient(rec.ID))
		}
	}
	if err != nil {
		d.link.notice("warn", "Oni could not undo every harness's Gate settings.", err.Error())
	}
	d.publishHarness()
	d.status.kick()
}

// desktopSession follows the screen: the keeper locks as its options say,
// and the approval grants given for a session end when the screen locks.
func (d *daemon) desktopSession(state string) {
	go d.keeper.desktop(state)
	if state == wire.SessionUnlocked {
		return
	}
	for _, g := range d.broker.Grants() {
		if g.Scope == wire.VerdictSession {
			_ = d.broker.Revoke(g.ID)
		}
	}
}
