package control

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"ryoku/oni/internal/helper/speak"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// helperTTSLocalVoices is where the person's added voice files are kept.
const helperTTSLocalVoices = "helper.tts.localVoices"

// helperTTSSettings is oni.helper.tts as it stands, with every default
// filled in. It reads the desktop settings itself, so it is always the
// file's word, not a copy a change has not reached yet.
func helperTTSSettings() wire.HelperTTSSettings {
	b, err := os.ReadFile(paths.ShellJSON())
	if err != nil {
		return speak.Defaults()
	}
	var file struct {
		Oni struct {
			Helper struct {
				TTS json.RawMessage `json:"tts"`
			} `json:"helper"`
		} `json:"oni"`
	}
	if json.Unmarshal(b, &file) != nil {
		return speak.Defaults()
	}
	return speak.DecodeSettings(file.Oni.Helper.TTS)
}

// helperSpeakSetting checks a value settings.patch was given for an
// oni.helper.tts key and returns what to store.
func helperSpeakSetting(key string, raw json.RawMessage) (any, error) {
	return speak.SettingValue(key, raw)
}

// registerHelperSpeak hangs the read-aloud ops on the mux. A reading keeps
// onid running while it lasts, and ends when onid ends.
func (d *daemon) registerHelperSpeak() {
	sp := speak.New(speak.Options{
		Settings: helperTTSSettings,
		Kura:     d.keeper,
		Notify:   func(ev wire.HelperSpeakEvent) { d.notify(wire.TopicHelperSpeak, ev) },
		Hold:     func(delta int) { d.count(&d.calls, delta) },
	})
	go func() {
		<-d.ctx.Done()
		sp.Close()
	}()

	d.mux.Handle(wire.OpHelperSpeak, func(c opmux.Call) (any, error) {
		var args wire.HelperSpeakArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if !args.Wait {
			run, _, err := sp.Speak(args, nil)
			if err != nil {
				return nil, err
			}
			return wire.HelperSpeakResult{Run: run}, nil
		}
		// the events of this reading travel on the call too; they are few
		// (one a sentence), so the queue never holds the reading up
		events := make(chan wire.HelperSpeakEvent, 64)
		run, done, err := sp.Speak(args, func(ev wire.HelperSpeakEvent) {
			select {
			case events <- ev:
			default:
			}
		})
		if err != nil {
			return nil, err
		}
		for {
			select {
			case ev := <-events:
				if err := c.Event(wire.TopicHelperSpeak, ev); err != nil {
					sp.Stop(run)
					return nil, err
				}
			case <-done:
				for {
					select {
					case ev := <-events:
						if err := c.Event(wire.TopicHelperSpeak, ev); err != nil {
							return nil, err
						}
					default:
						return wire.HelperSpeakResult{Run: run}, nil
					}
				}
			case <-c.Context().Done():
				sp.Stop(run)
				return nil, c.Context().Err()
			}
		}
	})
	d.mux.Handle(wire.OpHelperSpeakStop, func(c opmux.Call) (any, error) {
		var args wire.HelperSpeakStopArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		sp.Stop(args.Run)
		return wire.Empty{}, nil
	})
	d.mux.Handle(wire.OpHelperVoices, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return sp.Voices(c.Context()), nil
	})
	d.mux.Handle(wire.OpHelperVoiceAdd, func(c opmux.Call) (any, error) {
		var args wire.HelperVoiceAddArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		v, err := speak.CheckLocal(args.Path)
		if err != nil {
			return nil, err
		}
		list := helperTTSSettings().LocalVoices
		if !slices.Contains(list, args.Path) {
			if len(list) >= wire.HelperLocalVoicesMax {
				return nil, wire.NewError(wire.CodeInvalid, "Oni keeps at most 32 added voices. Remove one first.")
			}
			if err := settings.Patch(helperTTSLocalVoices, append(list, args.Path)); err != nil {
				return nil, wire.NewError(wire.CodeUnavailable, err.Error())
			}
		}
		return v.HelperVoice, nil
	})
	d.mux.Handle(wire.OpHelperVoiceRemove, func(c opmux.Call) (any, error) {
		var args wire.HelperVoiceRemoveArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		set := helperTTSSettings()
		path, ok := strings.CutPrefix(args.ID, "local:")
		if !ok || !slices.Contains(set.LocalVoices, path) {
			return nil, wire.NewError(wire.CodeNotFound, "That is not a voice you added.")
		}
		list := slices.DeleteFunc(slices.Clone(set.LocalVoices), func(p string) bool { return p == path })
		if err := settings.Patch(helperTTSLocalVoices, list); err != nil {
			return nil, wire.NewError(wire.CodeUnavailable, err.Error())
		}
		if set.Voice == args.ID {
			// reading falls back to the default voice
			if err := settings.Patch(wire.SettingHelperTTSVoice, ""); err != nil {
				return nil, wire.NewError(wire.CodeUnavailable, err.Error())
			}
		}
		return wire.Empty{}, nil
	})
}
