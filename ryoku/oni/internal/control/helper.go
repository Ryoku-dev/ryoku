package control

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ryoku/oni/internal/helper"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// openHelper builds Oni Helper's side of onid. It holds nothing but its
// own maps until a run starts, so it costs nothing while the switch is off.
func (d *daemon) openHelper() {
	d.helper = helper.New(helper.Options{
		Gate:         d.gate,
		Chats:        d.chats,
		Settings:     func() settings.Helper { return d.settings().Helper },
		Dir:          filepath.Join(paths.State(), "helper"),
		Scrub:        d.keeper.scrub,
		Publish:      d.hub.publish,
		Browsers:     helperBrowsers,
		UsedLanguage: d.helperLanguageUsed,
	})
}

// registerHelper hangs the helper ops on the mux, read-aloud included.
func (d *daemon) registerHelper() {
	d.mux.Handle(wire.OpHelperStatus, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return d.helper.Status(c.Context()), nil
	})
	d.mux.Handle(wire.OpHelperActions, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return d.helper.Actions()
	})
	d.mux.Handle(wire.OpHelperActionSave, func(c opmux.Call) (any, error) {
		var args wire.HelperActionSaveArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return d.helper.SaveAction(args)
	})
	d.mux.Handle(wire.OpHelperActionRemove, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, d.helper.RemoveAction(args.ID)
	})
	d.mux.Handle(wire.OpHelperPromptSet, func(c opmux.Call) (any, error) {
		var args wire.HelperPromptSetArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		prompt, err := helper.CheckPrompt(args.ID, args.Prompt)
		if err != nil {
			return nil, err
		}
		return d.helperPromptStore(args.ID, prompt)
	})
	d.mux.Handle(wire.OpHelperPromptReset, func(c opmux.Call) (any, error) {
		var args wire.HelperPromptResetArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if _, err := helper.Action(args.ID, nil); err != nil {
			return nil, err
		}
		return d.helperPromptStore(args.ID, "")
	})
	d.mux.Handle(wire.OpHelperRun, d.helperRun)
	d.mux.Handle(wire.OpHelperCancel, func(c opmux.Call) (any, error) {
		var args wire.HelperRunRef
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, d.helper.Cancel(args.Run)
	})
	d.mux.Handle(wire.OpHelperContinue, func(c opmux.Call) (any, error) {
		var args wire.HelperRunRef
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return d.helper.Continue(args.Run)
	})
	d.mux.Handle(wire.OpHelperKeep, func(c opmux.Call) (any, error) {
		var args wire.HelperKeepArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return d.helper.Keep(args)
	})
	d.mux.Handle(wire.OpHelperExcerpts, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return d.helper.Excerpts()
	})
	d.mux.Handle(wire.OpHelperExcerptRemove, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, d.helper.RemoveExcerpt(args.ID)
	})
	d.registerHelperSpeak()
}

// helperRun starts a run. With Wait the call holds until the run ends,
// relaying every event, and a caller that goes away stops the run.
func (d *daemon) helperRun(c opmux.Call) (any, error) {
	var args wire.HelperRunArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	var watch func(wire.HelperEvent)
	if args.Wait {
		watch = func(ev wire.HelperEvent) { _ = c.Event(wire.TopicHelper, ev) }
	}
	res, done, err := d.helper.Run(args, watch)
	if err != nil || !args.Wait {
		return res, err
	}
	// the wait keeps onid from idling out under a running answer
	d.count(&d.calls, 1)
	defer d.count(&d.calls, -1)
	select {
	case <-done:
	case <-c.Context().Done():
		_ = d.helper.Cancel(res.Run)
		<-done
	}
	return res, nil
}

// helperPromptStore writes a built-in action's rewritten prompt, or takes
// it out for "", and returns the action as it now stands. The daemon's
// copy of the settings is brought up to date at once, so the menu and the
// next run see the change without waiting for the file watch; only the
// prompts are taken, so the watch still applies every other change.
func (d *daemon) helperPromptStore(id, prompt string) (wire.HelperAction, error) {
	key := wire.SettingHelperPromptsPrefix + id
	var err error
	if prompt == "" {
		err = settings.Remove(key)
	} else {
		err = settings.Patch(key, prompt)
	}
	if err != nil {
		return wire.HelperAction{}, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	oni, err := settings.Read()
	if err != nil {
		return wire.HelperAction{}, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	d.mu.Lock()
	d.oni.Helper.Prompts = oni.Helper.Prompts
	d.mu.Unlock()
	return helper.Action(id, oni.Helper.Prompts)
}

// helperLanguageUsed puts lang first in oni.helper.languages.
func (d *daemon) helperLanguageUsed(lang string) {
	list := slices.Clone(d.settings().Helper.Languages)
	list = slices.DeleteFunc(list, func(l string) bool { return strings.EqualFold(l, lang) })
	list = append([]string{lang}, list...)
	if len(list) > wire.HelperLanguagesMax {
		list = list[:wire.HelperLanguagesMax]
	}
	if err := settings.Patch(wire.SettingHelperLanguages, list); err != nil {
		d.logf("could not keep the translation language: %v", err)
	}
}

// publishHelperStatus tells followers of helper_status where it stands.
func (d *daemon) publishHelperStatus() {
	if d.helper == nil || !d.hub.wants(wire.TopicHelperStatus) {
		return
	}
	go func() { d.hub.publish(wire.TopicHelperStatus, d.helper.Status(d.ctx)) }()
}

// helperBrowserTimeout bounds the browser report; it only reads files.
const helperBrowserTimeout = 2 * time.Second

// helperBrowsers asks ryoku-host which browsers the extension reaches.
// No ryoku-host, or one that fails, is no browsers.
func helperBrowsers(ctx context.Context) []wire.HelperBrowser {
	path, err := exec.LookPath("ryoku-host")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, helperBrowserTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "oni-helper", "status").Output()
	if err != nil {
		return nil
	}
	return parseHelperBrowsers(out)
}

func parseHelperBrowsers(out []byte) []wire.HelperBrowser {
	var report struct {
		Browsers []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Installed bool   `json:"installed"`
			Connected bool   `json:"connected"`
			Manual    string `json:"manual"`
			State     string `json:"state"`
			Reason    string `json:"reason"`
			Next      string `json:"next"`
		} `json:"browsers"`
	}
	if json.Unmarshal(out, &report) != nil {
		return nil
	}
	list := []wire.HelperBrowser{}
	for _, b := range report.Browsers {
		if b.ID == "" || !utf8.ValidString(b.ID+b.Name+b.Manual+b.State+b.Reason+b.Next) {
			continue
		}
		list = append(list, wire.HelperBrowser{ID: b.ID, Name: b.Name, Installed: b.Installed, Connected: b.Connected, Manual: b.Manual,
			State: b.State, Reason: b.Reason, Next: b.Next})
	}
	return list
}

// helperSettingsResult is oni.helper for settings.get.
func helperSettingsResult(h settings.Helper) wire.HelperSettings {
	return wire.HelperSettings{
		On: h.On, ModelQuick: h.ModelQuick, ModelAsk: h.ModelAsk, BrowserAuto: h.BrowserAuto,
		PinsRead: h.PinsRead, PinsWrite: h.PinsWrite, Languages: h.Languages,
		DisabledSites: h.DisabledSites, DisabledApps: h.DisabledApps, TTS: helperTTSSettings(),
		Rules: h.Rules, Prompts: h.Prompts,
	}
}

// helperSetting checks a value for one oni.helper key and returns what to
// store; handled is false for a key outside oni.helper.
func helperSetting(key string, raw json.RawMessage) (value any, handled bool, err error) {
	switch key {
	case wire.SettingHelperOn, wire.SettingHelperBrowserAuto:
		var b bool
		if wire.DecodeArgs(raw, &b) != nil {
			return nil, true, invalidSetting(key, "on or off")
		}
		return b, true, nil
	case wire.SettingHelperModelQuick, wire.SettingHelperModelAsk:
		var s string
		if wire.DecodeArgs(raw, &s) != nil || len(s) > 200 || strings.ContainsAny(s, "\n\r\t ") || !utf8.ValidString(s) {
			return nil, true, invalidSetting(key, "a Gate model id, or nothing for Auto")
		}
		return s, true, nil
	case wire.SettingHelperPinsRead, wire.SettingHelperPinsWrite:
		list, err := settingList(key, raw, wire.HelperPinsMax, 80, "action ids")
		return list, true, err
	case wire.SettingHelperLanguages:
		list, err := settingList(key, raw, wire.HelperLanguagesMax, 40, "languages")
		return list, true, err
	case wire.SettingHelperDisabledSites:
		list, err := settingList(key, raw, wire.HelperListMax, 253, "site names")
		for i, s := range list {
			list[i] = strings.ToLower(s)
		}
		return list, true, err
	case wire.SettingHelperDisabledApps:
		list, err := settingList(key, raw, wire.HelperListMax, 200, "app ids")
		return list, true, err
	case wire.SettingHelperRules:
		var s string
		if wire.DecodeArgs(raw, &s) != nil {
			return nil, true, invalidSetting(key, "your rules as text, at most 4 KB")
		}
		rules, err := helper.CheckRules(s)
		return rules, true, err
	}
	if id, ok := strings.CutPrefix(key, wire.SettingHelperPromptsPrefix); ok {
		var s string
		if wire.DecodeArgs(raw, &s) != nil {
			return nil, true, invalidSetting(key, "a prompt template as text, at most 4 KB")
		}
		prompt, err := helper.CheckPrompt(id, s)
		if err == nil && prompt == "" {
			err = wire.NewError(wire.CodeInvalid, "That is the default prompt already. Reset the action with helper.prompt.reset instead.")
		}
		return prompt, true, err
	}
	if strings.HasPrefix(key, "helper.tts.") {
		v, err := helperSpeakSetting(key, raw)
		return v, true, err
	}
	return nil, false, nil
}

// settingList reads a list of short one-line strings, trimmed, without
// empty or repeated entries.
func settingList(key string, raw json.RawMessage, most, length int, what string) ([]string, error) {
	var in []string
	if wire.DecodeArgs(raw, &in) != nil || len(in) > most {
		return nil, invalidSetting(key, fmt.Sprintf("a list of at most %d %s", most, what))
	}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || len(s) > length || !utf8.ValidString(s) || strings.ContainsAny(s, "\n\r") {
			return nil, invalidSetting(key, fmt.Sprintf("a list of %s, each one short line", what))
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out, nil
}
