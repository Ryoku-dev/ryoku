package speak

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"ryoku/oni/wire"
)

// Defaults are the read-aloud settings when oni.helper.tts says nothing.
func Defaults() wire.HelperTTSSettings {
	return wire.HelperTTSSettings{
		Speed:       1,
		LocalVoices: []string{},
		ElevenLabs:  wire.HelperTTSCloud{URL: wire.HelperElevenLabsURL, Model: wire.HelperElevenLabsModel},
		OpenAI:      wire.HelperTTSCloud{URL: wire.HelperOpenAIURL, Model: wire.HelperOpenAIModel, Voices: []string{}},
	}
}

// DecodeSettings reads oni.helper.tts as stored, keeping the default for
// every key that is missing or does not hold a value the setting takes.
func DecodeSettings(raw json.RawMessage) wire.HelperTTSSettings {
	out := Defaults()
	var f map[string]json.RawMessage
	if json.Unmarshal(raw, &f) != nil {
		return out
	}
	if v, err := voiceValue(f["voice"]); err == nil {
		out.Voice = v.(string)
	}
	if v, err := speedValue(f["speed"]); err == nil {
		out.Speed = v.(float64)
	}
	var local []string
	if json.Unmarshal(f["localVoices"], &local) == nil {
		for _, p := range local {
			if len(out.LocalVoices) < wire.HelperLocalVoicesMax && localPath(p) && !contains(out.LocalVoices, p) {
				out.LocalVoices = append(out.LocalVoices, p)
			}
		}
	}
	out.ElevenLabs = decodeCloud(f["elevenlabs"], out.ElevenLabs, false)
	out.OpenAI = decodeCloud(f["openai"], out.OpenAI, true)
	return out
}

func decodeCloud(raw json.RawMessage, def wire.HelperTTSCloud, voices bool) wire.HelperTTSCloud {
	var f map[string]json.RawMessage
	if json.Unmarshal(raw, &f) != nil {
		return def
	}
	if v, err := urlValue(f["url"]); err == nil && v.(string) != "" {
		def.URL = v.(string)
	}
	if v, err := keyValue(f["key"]); err == nil {
		def.Key = v.(string)
	}
	if v, err := modelValue(f["model"]); err == nil && v.(string) != "" {
		def.Model = v.(string)
	}
	if voices {
		if v, err := voicesValue(f["voices"]); err == nil {
			def.Voices = v.([]string)
		}
	}
	return def
}

// SettingValue checks a value for one oni.helper.tts key, as
// settings.patch takes it, and returns what to store; a wrong key or value
// is an invalid error saying what the setting takes.
func SettingValue(key string, raw json.RawMessage) (any, error) {
	check := map[string]func(json.RawMessage) (any, error){
		wire.SettingHelperTTSVoice:           voiceValue,
		wire.SettingHelperTTSSpeed:           speedValue,
		wire.SettingHelperTTSElevenLabsURL:   urlValue,
		wire.SettingHelperTTSElevenLabsKey:   keyValue,
		wire.SettingHelperTTSElevenLabsModel: modelValue,
		wire.SettingHelperTTSOpenAIURL:       urlValue,
		wire.SettingHelperTTSOpenAIKey:       keyValue,
		wire.SettingHelperTTSOpenAIModel:     modelValue,
		wire.SettingHelperTTSOpenAIVoices:    voicesValue,
	}[key]
	if check == nil {
		return nil, wire.NewError(wire.CodeInvalid, fmt.Sprintf("%q is not a read-aloud setting Oni can change here.", key))
	}
	v, err := check(raw)
	if err != nil {
		return nil, wire.NewError(wire.CodeInvalid, fmt.Sprintf("The setting %s takes %s.", key, err.Error()))
	}
	return v, nil
}

// settingError is the words after "takes".
type settingError string

func (e settingError) Error() string { return string(e) }

func str(raw json.RawMessage, max int) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", false
	}
	if len(s) > max || !utf8.ValidString(s) || strings.ContainsAny(s, "\x00\r\n") {
		return "", false
	}
	return strings.TrimSpace(s), true
}

func voiceValue(raw json.RawMessage) (any, error) {
	s, ok := str(raw, 4096)
	if !ok || (s != "" && !validVoiceID(s)) {
		return nil, settingError("a voice from the voice list")
	}
	return s, nil
}

func speedValue(raw json.RawMessage) (any, error) {
	var f float64
	if json.Unmarshal(raw, &f) != nil || math.IsNaN(f) || f < wire.HelperSpeedMin || f > wire.HelperSpeedMax {
		return nil, settingError(fmt.Sprintf("a speed from %g to %g", wire.HelperSpeedMin, wire.HelperSpeedMax))
	}
	return math.Round(f*100) / 100, nil
}

func urlValue(raw json.RawMessage) (any, error) {
	s, ok := str(raw, 2048)
	if !ok {
		return nil, settingError("an http or https address")
	}
	if s == "" {
		return s, nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, settingError("an http or https address with no query, such as https://api.openai.com/v1")
	}
	return strings.TrimRight(s, "/"), nil
}

// kuraName is how the Gate names a Kura key: capitals, digits and
// underscores, starting with a capital.
var kuraName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

func keyValue(raw json.RawMessage) (any, error) {
	s, ok := str(raw, 64)
	if !ok || (s != "" && !kuraName.MatchString(s)) {
		return nil, settingError("the name of a key Kura holds: capitals, digits and underscores, starting with a capital")
	}
	return s, nil
}

func modelValue(raw json.RawMessage) (any, error) {
	s, ok := str(raw, 200)
	if !ok {
		return nil, settingError("a model name")
	}
	return s, nil
}

func voicesValue(raw json.RawMessage) (any, error) {
	var list []string
	if json.Unmarshal(raw, &list) != nil || len(list) > wire.HelperOpenAIVoicesMax {
		return nil, settingError(fmt.Sprintf("a list of at most %d voice names", wire.HelperOpenAIVoicesMax))
	}
	out := []string{}
	for _, v := range list {
		v = strings.TrimSpace(v)
		if v == "" || len(v) > 100 || !utf8.ValidString(v) || strings.ContainsAny(v, "\x00\r\n") {
			return nil, settingError("voice names of one line each")
		}
		if !contains(out, v) {
			out = append(out, v)
		}
	}
	return out, nil
}

// localPath accepts a clean absolute path of a .onnx file.
func localPath(p string) bool {
	return p != "" && utf8.ValidString(p) && !strings.ContainsAny(p, "\x00\r\n") &&
		filepath.IsAbs(p) && filepath.Clean(p) == p && strings.HasSuffix(strings.ToLower(p), ".onnx")
}

func validVoiceID(id string) bool {
	engine, name, ok := strings.Cut(id, ":")
	if !ok || name == "" {
		return false
	}
	switch engine {
	case "piper", wire.HelperEngineElevenLabs, wire.HelperEngineOpenAI:
		return true
	case "local":
		return localPath(name)
	}
	return false
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
