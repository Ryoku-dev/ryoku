package agentdesktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each provider gets its own endpoint, auth header and form, and every one
// answers a transcript as {"text": ...}.
func TestTranscribeWithEachProvider(t *testing.T) {
	cases := map[string]struct{ path, auth, model string }{
		"openai":     {"/v1/audio/transcriptions", "Bearer k", "gpt-transcribe"},
		"groq":       {"/openai/v1/audio/transcriptions", "Bearer k", "whisper-large-v3-turbo"},
		"xai":        {"/v1/stt", "Bearer k", ""},
		"elevenlabs": {"/v1/speech-to-text", "k", "scribe_v2"},
	}
	for provider, want := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := r.Header.Get("Authorization")
			if provider == "elevenlabs" {
				auth = r.Header.Get("xi-api-key")
			}
			model := r.FormValue("model") + r.FormValue("model_id")
			file, _, err := r.FormFile("file")
			if r.URL.Path != want.path || auth != want.auth || model != want.model || err != nil {
				t.Errorf("%s: %s auth=%q model=%q file=%v", provider, r.URL.Path, auth, model, err)
			} else if body, _ := io.ReadAll(file); string(body) != "RIFFwav" {
				t.Errorf("%s: sent %q", provider, body)
			}
			_, _ = io.WriteString(w, `{"text":" open firefox "}`)
		}))
		speechBase[provider] = server.URL
		got, err := transcribeWith(context.Background(), provider, "k", []byte("RIFFwav"))
		server.Close()
		if err != nil || got != "open firefox" {
			t.Errorf("%s: %q, %v", provider, got, err)
		}
	}
	if _, err := transcribeWith(context.Background(), "local", "k", nil); err == nil {
		t.Error("an unknown provider must be refused")
	}
}

func TestSpeakWithEachProvider(t *testing.T) {
	for _, provider := range []string{"openai", "elevenlabs", "xai"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			said, _ := body["input"].(string)
			if said == "" {
				said, _ = body["text"].(string)
			}
			if said != "Volume 60%" {
				t.Errorf("%s: body %v", provider, body)
			}
			_, _ = io.WriteString(w, "AUDIO")
		}))
		speechBase[provider] = server.URL
		audio, err := speakWith(context.Background(), provider, "k", "Volume 60%")
		server.Close()
		if err != nil || string(audio) != "AUDIO" {
			t.Errorf("%s: %q, %v", provider, audio, err)
		}
	}
}

// OpenAI's Decisions model answers the same choice questions Jev does.
func TestOpenAIDecide(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			Model     string `json:"model"`
			Input     string `json:"input"`
			Questions []struct {
				Type, Name, Instructions string
				Choices                  []struct{ Value, Description string }
			} `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		if r.Header.Get("Authorization") != "Bearer k" || got.Model != "gpt-6-luna" || !strings.Contains(got.Input, "crank it") ||
			len(got.Questions) != 1 || got.Questions[0].Name != "command" || len(got.Questions[0].Choices) != 2 {
			t.Errorf("request %+v", got)
		}
		_, _ = io.WriteString(w, `{"answers":[{"type":"choice","name":"command","choice":"volume up","probabilities":{"volume up":0.9,"none":0.1}}]}`)
	}))
	defer server.Close()
	speechBase["openai"] = server.URL
	answers, err := openaiDecide(context.Background(), "k", map[string]string{"said": "crank it"}, map[string]jevQuestion{
		"command": {Type: "choice", Instructions: "?", Criteria: map[string]string{"volume up": "louder", "none": "none"}}})
	if err != nil || answers["command"].sure() != "volume up" {
		t.Errorf("answers %+v, %v", answers, err)
	}
}

func TestKeyProvidersAreKnown(t *testing.T) {
	for _, provider := range []string{"typesafe", "openai", "groq", "xai", "elevenlabs"} {
		if _, ok := keyProviders[provider]; !ok {
			t.Errorf("%s has no keyring entry", provider)
		}
	}
	if err := runAgentKey([]string{"set", "nobody"}, strings.NewReader(""), io.Discard); err == nil {
		t.Error("an unknown provider must be refused")
	}
}

// Settings picks the decision model with `ryoku agent config set decide`.
func TestDecideSetting(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := runConfig([]string{"set", "decide", "openai"}); err != nil || agentSetting("decide") != "openai" {
		t.Fatalf("decide not saved: %v", err)
	}
	if runConfig([]string{"set", "decide", "siri"}) == nil {
		t.Error("an unknown decision model was accepted")
	}
	if runAgentKey([]string{"set", "all"}, strings.NewReader("k"), io.Discard) == nil {
		t.Error("one key cannot be saved for every provider")
	}
}

// Each Jev call leaves its tokens and time in jev-usage.jsonl, so a run can
// say how much of its cost was Jev and how much the thinking model.
func TestJevUsageIsRecorded(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"answers":{"q":{"choice":"a","probabilities":{"a":1}}},"usage":{"input_tokens":321,"output_tokens":4}}`)
	}))
	defer server.Close()
	jevURL = server.URL
	defer func() { jevURL = jevEndpoint }()
	if _, err := jevDecide(context.Background(), "k", "s", map[string]jevQuestion{"q": {Type: "choice"}}); err != nil {
		t.Fatal(err)
	}
	dir, _ := agentRuntime()
	body, err := os.ReadFile(filepath.Join(dir, "jev-usage.jsonl"))
	var line struct {
		InputTokens int   `json:"input_tokens"`
		Ms          int64 `json:"ms"`
	}
	if err != nil || json.Unmarshal(body, &line) != nil || line.InputTokens != 321 {
		t.Errorf("usage line %q, %v", body, err)
	}
}

// One Ember sign-in covers Jev: without the owner's own TypeSafe key, or with
// decide=ember, questions go to Ryoku Ember with the account's key, and a
// TypeSafe key still goes to TypeSafe.
func TestJevGoesThroughEmberWithoutAnOwnKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	hit := map[string]string{}
	answer := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hit[name] = r.Header.Get("Authorization")
			_, _ = io.WriteString(w, `{"answers":{"q":{"choice":"a","probabilities":{"a":1}}}}`)
		}))
	}
	typesafe, ember := answer("typesafe"), answer("ember")
	defer typesafe.Close()
	defer ember.Close()
	oldJev, oldEmber, oldKey := jevURL, emberDecideURL, emberKey
	t.Cleanup(func() { jevURL, emberDecideURL, emberKey = oldJev, oldEmber, oldKey })
	jevURL, emberDecideURL = typesafe.URL, ember.URL
	emberKey = func(context.Context) (string, error) { return "emb_device", nil }

	q := map[string]jevQuestion{"q": {Type: "choice"}}
	if _, err := decide(context.Background(), "s", q); err != nil {
		t.Fatal(err)
	}
	if hit["ember"] != "Bearer emb_device" || hit["typesafe"] != "" {
		t.Fatalf("no TypeSafe key went %v", hit)
	}
	if _, err := jevDecide(context.Background(), "ts_owner", "s", q); err != nil || hit["typesafe"] != "Bearer ts_owner" {
		t.Fatalf("a TypeSafe key went %v (%v)", hit, err)
	}
	if err := runConfig([]string{"set", "decide", "ember"}); err != nil || agentSetting("decide") != "ember" {
		t.Fatalf("decide ember not saved: %v", err)
	}
}
