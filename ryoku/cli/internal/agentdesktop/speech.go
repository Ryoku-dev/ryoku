package agentdesktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"
)

// Speech and decisions by API key, for owners who want a hosted model
// over the free ones on the machine (Parakeet, Piper, TypeSafe Jev).

// keyProviders are the keys Ryoku keeps in the keyring, and what each sends.
var keyProviders = map[string]struct{ attr, name, sends string }{
	"typesafe":   {"typesafe-jev", "TypeSafe", "what you say, with the names of the focused window's controls, to TypeSafe,\nand a screenshot when an agent asks where something is on screen"},
	"openai":     {"openai", "OpenAI", "your voice to OpenAI to write it down, answers to read aloud,\nand what you say to its decision model when you choose it"},
	"groq":       {"groq", "Groq", "your voice to Groq to write it down"},
	"xai":        {"xai", "xAI", "your voice to xAI to write it down, and answers to read aloud"},
	"elevenlabs": {"elevenlabs", "ElevenLabs", "your voice to ElevenLabs to write it down, and answers to read aloud"},
}

// speechBase is each provider's API root; tests point it at a fake.
var speechBase = map[string]string{
	"openai": "https://api.openai.com", "groq": "https://api.groq.com", "xai": "https://api.x.ai",
	"elevenlabs": "https://api.elevenlabs.io",
}

func keyAttrs(provider string) []string {
	return []string{"service", "ryoku-agent", "provider", keyProviders[provider].attr}
}

// runAgentSpeech: `ryoku agent speech transcribe <provider> <wav>` prints
// the words; `say <provider> <text> <out>` writes the audio to <out>.
func runAgentSpeech(args []string, out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if len(args) == 3 && args[0] == "transcribe" {
		key, err := providerKey(ctx, args[1])
		if err != nil {
			return err
		}
		wav, err := os.ReadFile(args[2])
		if err != nil {
			return err
		}
		text, err := transcribeWith(ctx, args[1], key, wav)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, text)
		return err
	}
	if len(args) == 4 && args[0] == "say" {
		key, err := providerKey(ctx, args[1])
		if err != nil {
			return err
		}
		audio, err := speakWith(ctx, args[1], key, args[2])
		if err != nil {
			return err
		}
		return os.WriteFile(args[3], audio, 0o600)
	}
	return errors.New("usage: ryoku agent speech transcribe <openai|groq|xai|elevenlabs> <wav> | say <openai|elevenlabs|xai> <text> <out>")
}

// transcribeWith sends a recording to a hosted speech-to-text model.
func transcribeWith(ctx context.Context, provider, key string, wav []byte) (string, error) {
	spec, ok := map[string][3]string{ // path, model field, model
		"openai":     {"/v1/audio/transcriptions", "model", "gpt-transcribe"},
		"groq":       {"/openai/v1/audio/transcriptions", "model", "whisper-large-v3-turbo"},
		"xai":        {"/v1/stt", "", ""},
		"elevenlabs": {"/v1/speech-to-text", "model_id", "scribe_v2"},
	}[provider]
	if !ok {
		return "", fmt.Errorf("%q does not write speech down", provider)
	}
	path := spec[0]
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if spec[1] != "" {
		_ = form.WriteField(spec[1], spec[2])
	}
	part, _ := form.CreateFormFile("file", "speech.wav") // xAI wants the file last
	_, _ = part.Write(wav)
	_ = form.Close()
	raw, err := speechPost(ctx, provider, key, path, form.FormDataContentType(), &body)
	if err != nil {
		return "", err
	}
	var reply struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &reply) != nil {
		return "", fmt.Errorf("%s sent an answer Ryoku could not read", keyProviders[provider].name)
	}
	return strings.TrimSpace(reply.Text), nil
}

// speakWith asks a hosted voice to read text aloud and returns the audio.
func speakWith(ctx context.Context, provider, key, text string) ([]byte, error) {
	var path string
	var request map[string]any
	switch provider {
	case "openai":
		path, request = "/v1/audio/speech", map[string]any{"model": "gpt-4o-mini-tts", "input": text, "voice": "coral", "response_format": "wav"}
	case "elevenlabs":
		// ponytail: one stock voice ("Rachel"); a voice choice when someone asks
		path, request = "/v1/text-to-speech/21m00Tcm4TlvDq8ikWAM?output_format=mp3_44100_128", map[string]any{"text": text, "model_id": "eleven_flash_v2_5"}
	case "xai":
		path, request = "/v1/tts", map[string]any{"text": text, "voice_id": "eve", "language": "en"}
	default:
		return nil, fmt.Errorf("%q does not read aloud", provider)
	}
	body, _ := json.Marshal(request)
	return speechPost(ctx, provider, key, path, "application/json", bytes.NewReader(body))
}

func speechPost(ctx context.Context, provider, key, path, kind string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, speechBase[provider]+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", kind)
	if provider == "elevenlabs" {
		req.Header.Set("xi-api-key", key)
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	name := keyProviders[provider].name
	if err != nil {
		return nil, fmt.Errorf("%s did not answer", name)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("%s refused the key. Add a new one in Ryoku Settings › Voice and agents", name)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s answered %d", name, resp.StatusCode)
	}
	return raw, nil
}

// decide asks the owner's decision model: TypeSafe Jev (on their own key or
// through Ryoku Ember), or OpenAI's Decisions model when decide=openai.
func decide(ctx context.Context, state any, questions map[string]jevQuestion) (map[string]jevAnswer, error) {
	if agentSetting("decide") == "openai" {
		key, err := providerKey(ctx, "openai")
		if err != nil {
			return nil, err
		}
		return openaiDecide(ctx, key, state, questions)
	}
	if agentSetting("decide") == "off" && emberTurnedOff() {
		return nil, errEmberOff
	}
	key, err := jevAccess(ctx)
	if err != nil {
		return nil, err
	}
	return jevDecide(ctx, key, state, questions)
}

// openaiDecide sends Jev's choice questions to OpenAI's Decisions API, whose
// choices are a list where Jev's are a map, and answers a list by name.
func openaiDecide(ctx context.Context, key string, state any, questions map[string]jevQuestion) (map[string]jevAnswer, error) {
	input, _ := json.Marshal(state)
	type choice struct {
		Value       string `json:"value"`
		Description string `json:"description"`
	}
	var asked []map[string]any
	for name, q := range questions {
		var choices []choice
		for value, description := range q.Criteria {
			choices = append(choices, choice{value, description})
		}
		asked = append(asked, map[string]any{"type": q.Type, "name": name, "instructions": q.Instructions, "choices": choices})
	}
	body, _ := json.Marshal(map[string]any{"model": "gpt-6-luna", "input": string(input), "questions": asked})
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	raw, err := speechPost(ctx, "openai", key, "/v1/decisions", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var reply struct {
		Answers []struct {
			Name string `json:"name"`
			jevAnswer
		} `json:"answers"`
	}
	if json.Unmarshal(raw, &reply) != nil {
		return nil, errors.New("OpenAI sent an answer Ryoku could not read")
	}
	answers := map[string]jevAnswer{}
	for _, a := range reply.Answers {
		answers[a.Name] = a.jevAnswer
	}
	return answers, nil
}
