package speak

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"ryoku/oni/wire"
)

// fakeKura holds one key and attaches it the way a binding would. The
// engines only ever see the item's name.
type fakeKura struct {
	item, value, header string
	state               string
	mu                  sync.Mutex
	used                []string
}

func (k *fakeKura) KeyState(item, address string) string {
	if item != k.item {
		return KeyMissing
	}
	return k.state
}

func (k *fakeKura) Do(ctx context.Context, item string, req *http.Request) (*http.Response, error) {
	k.mu.Lock()
	k.used = append(k.used, item)
	k.mu.Unlock()
	if k.header == "Authorization" {
		req.Header.Set("Authorization", "Bearer "+k.value)
	} else {
		req.Header.Set(k.header, k.value)
	}
	return http.DefaultClient.Do(req)
}

func TestElevenLabsReadsThroughKura(t *testing.T) {
	var got struct {
		path, query, key string
		body             map[string]any
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.path, got.query, got.key = r.URL.Path, r.URL.RawQuery, r.Header.Get("xi-api-key")
		_ = json.NewDecoder(r.Body).Decode(&got.body)
		_, _ = w.Write([]byte{1, 2, 3, 4, 5})
	}))
	defer srv.Close()
	kura := &fakeKura{item: "ELEVENLABS_KEY", value: "secret", header: "xi-api-key", state: KeyStored}
	set := Defaults()
	set.ElevenLabs.URL, set.ElevenLabs.Key = srv.URL, "ELEVENLABS_KEY"
	e := ElevenLabs{c: cloud{kura: kura, plain: plainClient()}}
	pcm, err := e.Synthesize(context.Background(), Job{Voice: Voice{Remote: "v123"}, Text: "Hello.", Speed: 2, Settings: set})
	if err != nil {
		t.Fatal(err)
	}
	if got.path != "/v1/text-to-speech/v123" || got.query != "output_format=pcm_22050" || got.key != "secret" {
		t.Errorf("request %+v", got)
	}
	if got.body["text"] != "Hello." || got.body["model_id"] != wire.HelperElevenLabsModel {
		t.Errorf("body %v", got.body)
	}
	if speed := got.body["voice_settings"].(map[string]any)["speed"]; speed != 1.2 {
		t.Errorf("speed %v, want ElevenLabs' highest, 1.2", speed)
	}
	if pcm.Rate != 22050 || len(pcm.Data) != 4 {
		t.Errorf("sound %+v, want 22050 Hz and whole samples", pcm)
	}
}

func TestOpenAICompatibleReadsAndReportsRefusals(t *testing.T) {
	var body map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["voice"] == "nope" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unknown voice."}}`)
			return
		}
		_, _ = w.Write(make([]byte, 480))
	}))
	defer srv.Close()
	kura := &fakeKura{item: "SPEECH_KEY", value: "sk-1", header: "Authorization", state: KeyStored}
	set := Defaults()
	set.OpenAI.URL, set.OpenAI.Key = srv.URL+"/v1", "SPEECH_KEY"
	o := OpenAI{c: cloud{kura: kura, plain: plainClient()}}
	pcm, err := o.Synthesize(context.Background(), Job{Voice: Voice{Remote: "alloy"}, Text: "Hi.", Speed: 1, Settings: set})
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer sk-1" || body["response_format"] != "pcm" || body["input"] != "Hi." || body["model"] != wire.HelperOpenAIModel {
		t.Errorf("auth %q body %v", auth, body)
	}
	if pcm.Rate != 24000 || len(pcm.Data) != 480 {
		t.Errorf("sound %+v", pcm)
	}
	_, err = o.Synthesize(context.Background(), Job{Voice: Voice{Remote: "nope"}, Text: "Hi.", Settings: set})
	if err == nil || !strings.Contains(err.Error(), "Unknown voice (status 400)") {
		t.Errorf("refusal reads %v", err)
	}
}

func TestACloudKeyKuraCannotSendIsNamed(t *testing.T) {
	set := Defaults()
	set.ElevenLabs.Key = "ELEVENLABS_KEY"
	for state, want := range map[string]string{
		KeyLocked:  "Kura is locked",
		KeyUnbound: "not bound to api.elevenlabs.io",
		KeyMissing: "Kura holds no key called ELEVENLABS_KEY",
	} {
		kura := &fakeKura{item: "ELEVENLABS_KEY", state: state}
		e := ElevenLabs{c: cloud{kura: kura, plain: plainClient()}}
		_, err := e.Synthesize(context.Background(), Job{Voice: Voice{Remote: "v"}, Text: "Hi.", Settings: set})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", state, err, want)
		}
		if len(kura.used) != 0 {
			t.Errorf("%s: the request went to Kura anyway", state)
		}
	}
}

func TestElevenLabsVoicesAreListedWhenTheKeyIsBound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/voices" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"voices":[{"voice_id":"abc","name":"Rachel","labels":{"language":"en"}},{"voice_id":"bad/id","name":"X"}]}`)
	}))
	defer srv.Close()
	set := Defaults()
	set.ElevenLabs.URL, set.ElevenLabs.Key = srv.URL, "ELEVENLABS_KEY"
	kura := &fakeKura{item: "ELEVENLABS_KEY", value: "k", header: "xi-api-key", state: KeyStored}
	s := New(Options{Settings: func() wire.HelperTTSSettings { return set }, Kura: kura, Lookup: lookAll, VoiceDirs: func() []string { return nil }})
	res := s.Voices(context.Background())
	if res.ElevenLabsKey != KeyStored {
		t.Errorf("key state %q", res.ElevenLabsKey)
	}
	found := 0
	for _, v := range res.Voices {
		if v.Engine == wire.HelperEngineElevenLabs {
			found++
			if v.ID != "elevenlabs:abc" || v.Name != "Rachel" || !v.Installed {
				t.Errorf("voice %+v", v)
			}
		}
	}
	if found != 1 {
		t.Errorf("listed %d ElevenLabs voices, want 1", found)
	}
}
