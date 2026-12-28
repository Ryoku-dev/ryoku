package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	wm "ryoku-wm"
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

// shownDecide is what `config get decide` prints, which is the choice the Settings row marks.
func shownDecide(t *testing.T) string {
	t.Helper()
	out, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	old := os.Stdout
	os.Stdout = out
	err = runConfig([]string{"get", "decide"})
	os.Stdout = old
	body, _ := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(body))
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

// What Ember refuses, the owner's own TypeSafe key answers, with no setting to change first. The
// next question goes to Ember again: the plan may have been bought between the two.
func TestTheOwnKeyAnswersWhatEmberRefuses(t *testing.T) {
	type stand struct {
		status  int
		body    string
		asked   int
		most    int // answers yes from here on, so a loop ends
		lastKey string
	}
	serve := func(t *testing.T, s *stand) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s.asked, s.lastKey = s.asked+1, r.Header.Get("Authorization")
			if s.most > 0 && s.asked > s.most {
				_, _ = io.WriteString(w, `{"answers":{}}`)
				return
			}
			w.WriteHeader(s.status)
			_, _ = io.WriteString(w, s.body)
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	const yes = `{"answers":{"q":{"choice":"a","probabilities":{"a":1}}}}`
	refused := func(message, reason string) string {
		return `{"error":{"message":"` + message + `","type":"forbidden","reason":"` + reason + `"}}`
	}
	noPlan := refused("Ember's assistant comes with Ryoku Ember.", "not_entitled")
	setup := func(t *testing.T, ownKey string, ember *stand) *stand {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
		bin := t.TempDir()
		t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
		if err := os.WriteFile(filepath.Join(bin, "secret-tool"), []byte("#!/bin/sh\necho "+ownKey+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if ownKey != "" {
			if err := setAgentSetting("typesafe", "true"); err != nil {
				t.Fatal(err)
			}
		}
		own := &stand{status: 200, body: yes}
		oldJev, oldEmber, oldKey := jevURL, emberDecideURL, emberKey
		t.Cleanup(func() { jevURL, emberDecideURL, emberKey = oldJev, oldEmber, oldKey })
		jevURL, emberDecideURL = serve(t, own), serve(t, ember)
		emberKey = func(context.Context) (string, error) { return "emb_device", nil }
		return own
	}
	q := map[string]jevQuestion{"q": {Type: "choice"}}
	ask := func() error { _, err := decide(context.Background(), "s", q); return err }

	t.Run("their own key answers", func(t *testing.T) {
		ember := &stand{status: 403, body: noPlan}
		own := setup(t, "ts_owner", ember)
		for range 5 {
			if err := ask(); err != nil {
				t.Errorf("with an own key: %v", err)
			}
		}
		if ember.asked != 5 || own.asked != 5 || own.lastKey != "Bearer ts_owner" {
			t.Errorf("Ember was asked %d times, TypeSafe %d with %q, want 5 each", ember.asked, own.asked, own.lastKey)
		}
	})
	t.Run("without one the reason is said", func(t *testing.T) {
		ember := &stand{status: 403, body: noPlan}
		own := setup(t, "", ember)
		if err := ask(); err == nil || err.Error() != "Ember's assistant comes with Ryoku Ember" || own.asked != 0 {
			t.Errorf("said %v, TypeSafe asked %d times", err, own.asked)
		}
	})
	for _, reason := range []string{"not_entitled", "consent_required", "account_on_hold", "not_enrolled", "unsupported_country", "limit_reached", "not_configured"} {
		for _, key := range []string{"", "ts_owner"} {
			t.Run("Ember answers once "+reason+" is over, own key "+key, func(t *testing.T) {
				ember := &stand{status: 403, body: refused("No.", reason)}
				own := setup(t, key, ember)
				_ = ask()
				ember.status, ember.body, own.asked = 200, yes, 0
				if err := ask(); err != nil || ember.asked != 2 || own.asked != 0 {
					t.Errorf("Ember asked %d times, want 2; TypeSafe %d, want 0: %v", ember.asked, own.asked, err)
				}
			})
		}
	}
	t.Run("an Ember key saved as the own key asks once", func(t *testing.T) {
		ember := &stand{status: 403, body: noPlan, most: 20}
		own := setup(t, "emb_pasted", ember)
		if err := ask(); err == nil || err.Error() != "Ember's assistant comes with Ryoku Ember" || ember.asked != 1 || own.asked != 0 {
			t.Errorf("Ember was asked %d times, want 1; TypeSafe %d, want 0: %v", ember.asked, own.asked, err)
		}
	})
	t.Run("a busy moment is not a refusal", func(t *testing.T) {
		ember := &stand{status: 503, body: `{"error":{"message":"Ember is busy. Try again in a moment.","type":"upstream_unavailable"}}`}
		own := setup(t, "ts_owner", ember)
		_ = ask()
		_ = ask()
		if ember.asked != 2 || own.asked != 0 {
			t.Errorf("Ember was asked %d times, want 2; TypeSafe %d, want 0", ember.asked, own.asked)
		}
	})
}

// Turned off in Ryoni, Ember gets nothing from the desktop: no words and no picture of the screen,
// whoever calls. A person's own TypeSafe key goes on working, and turning Ember on brings it back.
func TestNothingGoesToEmberOnceItIsTurnedOff(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("RYONI_ENGINE_HOME", "")
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "secret-tool"), []byte("#!/bin/sh\necho ts_owner\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	hits := map[string]int{}
	serve := func(name string) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits[name]++
			_, _ = io.WriteString(w, `{"answers":{"q":{"choice":"a","probabilities":{"a":1}}}}`)
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	oldJev, oldEmber, oldKey := jevURL, emberDecideURL, emberKey
	t.Cleanup(func() { jevURL, emberDecideURL, emberKey = oldJev, oldEmber, oldKey })
	jevURL, emberDecideURL = serve("typesafe"), serve("ember")
	emberKey = func(context.Context) (string, error) { return "emb_device", nil }

	dir := filepath.Join(state, "ryoku", "ryoni-engine", "harness", "ryoni")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	q := map[string]jevQuestion{"q": {Type: "choice"}}
	for _, c := range []struct {
		name, ember, providers string
		off                    bool
	}{
		{"never decided", "", "", false},
		{"connected, by a Ryoni that wrote nothing down", "", `{"ember":"account"}`, false},
		{"turned off by such a Ryoni", "", "{}\n", true},
		{"turned off", `{"off":true}`, `{"openai":"key"}`, true},
		{"turned on again", `{"off":false}`, "{}", false},
		{"damaged", `{"of`, `{"ember":"account"}`, true},
		{"without the answer", `{}`, "", true},
		{"not to be opened", "a folder", `{"ember":"account"}`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			for name, body := range map[string]string{"ember.json": c.ember, "providers.json": c.providers} {
				_ = os.Remove(filepath.Join(dir, name))
				if body == "a folder" {
					if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
						t.Fatal(err)
					}
				} else if body != "" {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			clear(hits)
			_ = setAgentSetting("typesafe", "false")
			_ = setAgentSetting("decide", "ember")
			_, err := decide(context.Background(), "s", q)
			// a key read before the no came
			_, late := jevDecide(context.Background(), "emb_device", "s", q)
			if off := errors.Is(err, errEmberOff) && errors.Is(late, errEmberOff); off != c.off || (hits["ember"] == 0) != c.off {
				t.Errorf("off %v, want %v: said %v and %v, Ember asked %d times", off, c.off, err, late, hits["ember"])
			}
			clear(hits)
			_ = setAgentSetting("typesafe", "true")
			if _, err := decide(context.Background(), "s", q); err != nil || (hits["typesafe"] == 1) != c.off {
				t.Errorf("with an own key: %v, TypeSafe asked %d times", err, hits["typesafe"])
			}
			// the page marks what was saved, never what answers in its place, and Off is off with a key at hand too
			_ = setAgentSetting("decide", "")
			got := [3]string{shownDecide(t)}
			clear(hits)
			if err := runConfig([]string{"set", "decide", "off"}); err != nil {
				t.Errorf("choosing Off: %v", err)
			}
			got[1] = shownDecide(t)
			_, _ = decide(context.Background(), "s", q)
			if len(hits) != 0 {
				t.Errorf("Off: asked %v", hits)
			}
			if err := runConfig([]string{"set", "decide", "ember"}); err != nil {
				t.Errorf("choosing Ember: %v", err)
			}
			got[2] = shownDecide(t)
			if want := [3]string{"ember", "off", "ember"}; got != want {
				t.Errorf("the page shows %v, want %v", got, want)
			}
		})
	}
}

// With Off a spoken find sends nothing and takes no picture of the screen at all, and that
// stays so when Ember is turned on again. Chosen a model, the picture still goes to TypeSafe,
// and an agent finding a thing for itself is not voice's setting.
func TestSpokenFindSendsNothingWhenVoiceHasNobody(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("RYONI_ENGINE_HOME", "")
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "secret-tool"), []byte("#!/bin/sh\necho ts_owner\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(state, "ryoku", "ryoni-engine", "harness", "ryoni")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ember.json"), []byte(`{"off":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"typesafe", "computer_use"} {
		if err := setAgentSetting(name, "true"); err != nil {
			t.Fatal(err)
		}
	}
	asks, pictures := map[string]int{}, map[string]int{}
	serve := func(name string) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			asks[name]++
			if strings.Contains(string(body), "assets") {
				pictures[name]++
			}
			_, _ = io.WriteString(w, `{"answers":{"seen":{"noul":1},"where":{"box":{"left":0.2,"top":0.2,"right":0.4,"bottom":0.4}}}}`)
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	oldJev, oldEmber, oldAI, oldShot, oldDraw := jevURL, emberDecideURL, speechBase["openai"], screenshot, drawNote
	t.Cleanup(func() {
		jevURL, emberDecideURL, speechBase["openai"], screenshot, drawNote = oldJev, oldEmber, oldAI, oldShot, oldDraw
	})
	jevURL, emberDecideURL, speechBase["openai"] = serve("typesafe"), serve("ember"), serve("openai")
	drawNote = func(agentNote) error { return nil }
	seen := 0
	screenshot = func(context.Context, *wm.Client, string, int) (capture, error) {
		seen++
		runtime, err := agentRuntime()
		if err != nil {
			return capture{}, err
		}
		shot := capture{Path: filepath.Join(runtime, "screen.png"), Output: "DP-1",
			Width: 1000, Height: 800, ImageWidth: 1000, ImageHeight: 800, Scale: 1}
		if err := os.WriteFile(shot.Path, []byte("a picture of a test screen"), 0o600); err != nil {
			return capture{}, err
		}
		return shot, saveCapture(shot)
	}
	rule, m, ok := findVoiceRule("where is the save button")
	if !ok {
		t.Fatal("a spoken find matches no voice rule")
	}
	const said = "Finding things on the screen is off for voice. To use it, choose Ryoku Ember or TypeSafe Jev instead of Off in Ryoku Settings › Voice and agents"
	for _, c := range []struct {
		choice, words string
		asks, pics    int
	}{
		{"off", said, 0, 0},
		{"jev", "", 1, 1},
		{"openai", "", 1, 1},
	} {
		if err := setAgentSetting("decide", c.choice); err != nil {
			t.Fatal(err)
		}
		clear(asks)
		clear(pictures)
		seen = 0
		_, err := rule.run(context.Background(), &voiceRun{}, m)
		words := ""
		if err != nil {
			words = err.Error()
		}
		if words != c.words {
			t.Errorf("%s: voice said %q, want %q", c.choice, words, c.words)
		}
		if asks["typesafe"] != c.asks || pictures["typesafe"] != c.pics || asks["ember"]+asks["openai"] != 0 || pictures["ember"]+pictures["openai"] != 0 {
			t.Errorf("%s: asked %v, %d of them a picture, want %d with %d", c.choice, asks, pictures["typesafe"], c.asks, c.pics)
		}
		if took := seen > 0; took != (c.asks > 0) {
			t.Errorf("%s: a screenshot was taken: %v", c.choice, took)
		}
	}
	if err := setAgentSetting("decide", "off"); err != nil {
		t.Fatal(err)
	}
	clear(asks)
	clear(pictures)
	if _, err := locateOnScreen(context.Background(), []string{"the save button"}); err != nil {
		t.Fatal(err)
	}
	if asks["typesafe"] != 1 || pictures["typesafe"] != 1 || asks["ember"]+asks["openai"] != 0 {
		t.Errorf("an agent's own find asked %v, %d of them a picture", asks, pictures["typesafe"])
	}
	// Ember comes back on: the Off still holds, and only somebody who never chose gets Ember again.
	if err := os.WriteFile(filepath.Join(dir, "ember.json"), []byte(`{"off":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	oldKey := emberKey
	t.Cleanup(func() { emberKey = oldKey })
	emberKey = func(context.Context) (string, error) { return "emb_device", nil }
	for _, c := range []struct {
		choice, words string
		asks          int
	}{{"off", said, 0}, {"", "", 1}} {
		if err := setAgentSetting("decide", c.choice); err != nil {
			t.Fatal(err)
		}
		clear(asks)
		clear(pictures)
		seen = 0
		_, err := rule.run(context.Background(), &voiceRun{}, m)
		words := ""
		if err != nil {
			words = err.Error()
		}
		if words != c.words || asks["ember"] != c.asks || pictures["ember"] != c.asks || asks["typesafe"]+asks["openai"] != 0 || (seen > 0) != (c.asks > 0) {
			t.Errorf("Ember on again, chosen %q: said %q, asked %v, %v of them a picture, %d screenshots", c.choice, words, asks, pictures, seen)
		}
	}
}
