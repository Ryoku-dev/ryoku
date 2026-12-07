package speak

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// cloudTimeout bounds one sentence's request.
const cloudTimeout = 60 * time.Second

// The sample rates the cloud engines answer raw sound at.
const (
	elevenLabsRate = 22050
	openAIRate     = 24000
)

// plainClient reaches a voice server that takes no key. It follows no
// redirect and goes through no proxy.
func plainClient() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 15 * time.Second,
			IdleConnTimeout:     30 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// cloud sends requests with a key through Kura and without one directly.
type cloud struct {
	kura  Kura
	plain *http.Client
}

// keyProblem is what the person must do before item can be sent to
// address, or nil when Kura holds it bound there.
func (c cloud) keyProblem(engine, item, address string) error {
	if item == "" {
		return nil
	}
	if c.kura == nil {
		return fmt.Errorf("Oni cannot reach Kura, which holds the %s key.", engine)
	}
	host := address
	if u, err := url.Parse(address); err == nil {
		host = u.Host
	}
	switch c.kura.KeyState(item, address) {
	case KeyStored:
		return nil
	case KeyLocked:
		return wire.NewError(wire.CodeLocked, "Kura is locked. Unlock it in Oni.")
	case KeyUnbound:
		return fmt.Errorf("Kura holds %s but it is not bound to %s yet. Bind it in Ryoni under Oni Helper, read aloud.", item, host)
	}
	return fmt.Errorf("Kura holds no key called %s. Add the %s key to Kura in Ryoni.", item, engine)
}

func (c cloud) send(ctx context.Context, item string, req *http.Request) (*http.Response, error) {
	if item == "" {
		return c.plain.Do(req)
	}
	return c.kura.Do(ctx, item, req)
}

// post sends body as JSON and returns the raw sound the answer carries.
func (c cloud) post(ctx context.Context, engine, item, address string, body any, accept string) ([]byte, error) {
	if err := c.keyProblem(engine, item, address); err != nil {
		return nil, err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, cloudTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", accept)
	resp, err := c.send(ctx, item, req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s could not be reached: %s", engine, sentenceOf(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s refused to read: %s", engine, refusal(resp))
	}
	out, err := io.ReadAll(io.LimitReader(resp.Body, pcmMax+1))
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s stopped sending the sound: %s", engine, sentenceOf(err))
	}
	if len(out) > pcmMax {
		return nil, fmt.Errorf("%s sent more sound for one sentence than Oni plays.", engine)
	}
	if len(out)%2 == 1 {
		out = out[:len(out)-1]
	}
	return out, nil
}

// get reads a JSON answer, as a voice list.
func (c cloud) get(ctx context.Context, engine, item, address string, into any) error {
	if err := c.keyProblem(engine, item, address); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.send(ctx, item, req)
	if err != nil {
		return fmt.Errorf("%s could not be reached: %s", engine, sentenceOf(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s refused the voice list: %s", engine, refusal(resp))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(into); err != nil {
		return fmt.Errorf("%s sent a voice list Oni cannot read.", engine)
	}
	return nil
}

// refusal is the reason a server gave, from the shapes ElevenLabs and
// OpenAI-compatible servers answer with.
func refusal(resp *http.Response) string {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	var shaped struct {
		Error  json.RawMessage `json:"error"`
		Detail json.RawMessage `json:"detail"`
	}
	msg := ""
	if json.Unmarshal(raw, &shaped) == nil {
		for _, field := range []json.RawMessage{shaped.Error, shaped.Detail} {
			var s string
			var obj struct {
				Message string `json:"message"`
			}
			switch {
			case json.Unmarshal(field, &s) == nil && s != "":
				msg = s
			case json.Unmarshal(field, &obj) == nil && obj.Message != "":
				msg = obj.Message
			}
			if msg != "" {
				break
			}
		}
	}
	msg = strings.Join(strings.Fields(msg), " ")
	if len(msg) > 300 {
		msg = msg[:300]
	}
	if msg == "" {
		return fmt.Sprintf("status %d", resp.StatusCode)
	}
	return fmt.Sprintf("%s (status %d)", strings.TrimSuffix(msg, "."), resp.StatusCode)
}

func sentenceOf(err error) string {
	if e, ok := err.(*url.Error); ok {
		err = e.Err
	}
	return err.Error()
}

// ElevenLabs reads with ElevenLabs voices.
type ElevenLabs struct{ c cloud }

func (e ElevenLabs) Synthesize(ctx context.Context, j Job) (PCM, error) {
	s := j.Settings.ElevenLabs
	if s.Key == "" {
		return PCM{}, errors.New("Name the Kura key that holds the ElevenLabs key in Ryoni under Oni Helper, read aloud.")
	}
	address := s.URL + "/v1/text-to-speech/" + url.PathEscape(j.Voice.Remote) + "?output_format=pcm_" + fmt.Sprint(elevenLabsRate)
	body := map[string]any{
		"text":           j.Text,
		"model_id":       s.Model,
		"voice_settings": map[string]any{"speed": clamp(j.Speed, 0.7, 1.2)},
	}
	data, err := e.c.post(ctx, "ElevenLabs", s.Key, address, body, "audio/pcm")
	if err != nil {
		return PCM{}, err
	}
	return PCM{Rate: elevenLabsRate, Data: data}, nil
}

// voices lists the ElevenLabs voices the key may use.
func (e ElevenLabs) voices(ctx context.Context, s wire.HelperTTSCloud) ([]Voice, error) {
	var list struct {
		Voices []struct {
			ID     string            `json:"voice_id"`
			Name   string            `json:"name"`
			Labels map[string]string `json:"labels"`
		} `json:"voices"`
	}
	if err := e.c.get(ctx, "ElevenLabs", s.Key, s.URL+"/v1/voices", &list); err != nil {
		return nil, err
	}
	var out []Voice
	for _, v := range list.Voices {
		if v.ID == "" || strings.ContainsAny(v.ID, "/?#") {
			continue
		}
		name := strings.TrimSpace(v.Name)
		if name == "" {
			name = v.ID
		}
		lang := v.Labels["language"]
		out = append(out, Voice{
			HelperVoice: wire.HelperVoice{
				ID: wire.HelperEngineElevenLabs + ":" + v.ID, Engine: wire.HelperEngineElevenLabs,
				Name: name, Language: lang, Installed: true, Sample: sampleFor(lang),
			},
			Remote: v.ID,
		})
	}
	return out, nil
}

// OpenAI reads with a server that answers OpenAI's /v1/audio/speech.
type OpenAI struct{ c cloud }

// openAIVoices are OpenAI's own voices, offered when the settings name none.
var openAIVoices = []string{"alloy", "ash", "ballad", "coral", "echo", "fable", "nova", "onyx", "sage", "shimmer", "verse"}

func (o OpenAI) Synthesize(ctx context.Context, j Job) (PCM, error) {
	s := j.Settings.OpenAI
	body := map[string]any{
		"model":           s.Model,
		"input":           j.Text,
		"voice":           j.Voice.Remote,
		"response_format": "pcm",
		"speed":           clamp(j.Speed, 0.25, 4),
	}
	data, err := o.c.post(ctx, "The speech server", s.Key, s.URL+"/audio/speech", body, "audio/pcm")
	if err != nil {
		return PCM{}, err
	}
	return PCM{Rate: openAIRate, Data: data}, nil
}

func (o OpenAI) voices(s wire.HelperTTSCloud) []Voice {
	names := s.Voices
	if len(names) == 0 {
		names = openAIVoices
	}
	var out []Voice
	for _, n := range names {
		out = append(out, Voice{
			HelperVoice: wire.HelperVoice{
				ID: wire.HelperEngineOpenAI + ":" + n, Engine: wire.HelperEngineOpenAI,
				Name: strings.ToUpper(n[:1]) + n[1:], Sample: sampleFor(""),
			},
			Remote: n,
		})
	}
	return out
}

func clamp(v, lo, hi float64) float64 {
	if v <= 0 {
		v = 1
	}
	return min(max(v, lo), hi)
}
