package speak

import (
	"encoding/json"
	"testing"

	"ryoku/oni/wire"
)

func TestDecodeSettingsKeepsDefaultsForWrongValues(t *testing.T) {
	got := DecodeSettings(json.RawMessage(`{
		"voice": "local:relative.onnx",
		"speed": 9,
		"localVoices": ["/a/v.onnx", "/a/v.onnx", "rel.onnx", "/a/not-a-voice.txt"],
		"elevenlabs": {"key": "lower_case", "model": "eleven_turbo_v2_5"},
		"openai": {"url": "http://localhost:8880/v1/", "key": "", "voices": ["af_bella"]}
	}`))
	if got.Voice != "" || got.Speed != 1 {
		t.Errorf("voice %q speed %v kept bad values", got.Voice, got.Speed)
	}
	if len(got.LocalVoices) != 1 || got.LocalVoices[0] != "/a/v.onnx" {
		t.Errorf("local voices %v", got.LocalVoices)
	}
	if got.ElevenLabs.Key != "" || got.ElevenLabs.Model != "eleven_turbo_v2_5" || got.ElevenLabs.URL != wire.HelperElevenLabsURL {
		t.Errorf("elevenlabs %+v", got.ElevenLabs)
	}
	if got.OpenAI.URL != "http://localhost:8880/v1" || got.OpenAI.Model != wire.HelperOpenAIModel || len(got.OpenAI.Voices) != 1 {
		t.Errorf("openai %+v", got.OpenAI)
	}
	if d := DecodeSettings(nil); d.Speed != 1 || d.LocalVoices == nil || d.OpenAI.Voices == nil {
		t.Errorf("defaults %+v", d)
	}
}

func TestSettingValueChecksEachKey(t *testing.T) {
	ok := map[string]string{
		wire.SettingHelperTTSVoice:         `"elevenlabs:abc"`,
		wire.SettingHelperTTSSpeed:         `1.25`,
		wire.SettingHelperTTSOpenAIURL:     `"https://speech.example/v1"`,
		wire.SettingHelperTTSOpenAIKey:     `"SPEECH_KEY"`,
		wire.SettingHelperTTSElevenLabsKey: `""`,
		wire.SettingHelperTTSOpenAIVoices:  `["alloy","alloy","nova"]`,
	}
	for key, raw := range ok {
		if _, err := SettingValue(key, json.RawMessage(raw)); err != nil {
			t.Errorf("%s=%s refused: %v", key, raw, err)
		}
	}
	if v, _ := SettingValue(wire.SettingHelperTTSOpenAIVoices, json.RawMessage(`["alloy","alloy"]`)); len(v.([]string)) != 1 {
		t.Errorf("repeated voice names kept: %v", v)
	}
	bad := map[string]string{
		wire.SettingHelperTTSVoice:         `"mystery:x"`,
		wire.SettingHelperTTSSpeed:         `0.1`,
		wire.SettingHelperTTSOpenAIURL:     `"ftp://x"`,
		wire.SettingHelperTTSElevenLabsKey: `"has space"`,
		"helper.tts.localVoices":           `[]`,
		"helper.tts.unknown":               `1`,
	}
	for key, raw := range bad {
		if _, err := SettingValue(key, json.RawMessage(raw)); wire.CodeOf(err) != wire.CodeInvalid {
			t.Errorf("%s=%s gave %v, want an invalid refusal", key, raw, err)
		}
	}
}
