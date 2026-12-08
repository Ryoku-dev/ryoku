package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/logins"
	"ryoku/oni/internal/llm"
	"ryoku/oni/wire"
)

// pictureBody is a Chat Completions request for model carrying one picture.
func pictureBody(model string) string {
	return `{"model":"` + model + `","stream":false,"messages":[{"role":"user","content":[` +
		`{"type":"text","text":"What does this say?"},` +
		`{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw0KGgo="}}]}]}`
}

// asked are the models the upstream was asked for, in order, with whether
// each request carried a picture.
func (u *upstream) asked() (models []string, pictures []bool) {
	for _, s := range u.seen() {
		if s.Path == "/models" {
			continue
		}
		var body struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(s.Body, &body)
		models = append(models, body.Model)
		pictures = append(pictures, strings.Contains(string(s.Body), "data:image/png;base64,"))
	}
	return models, pictures
}

// visionEnv is a Gate whose only providers are at the scripted upstream:
// blind ones, and the models given.
func visionEnv(t *testing.T, logins LoginRunner, providers ...catalog.Provider) *env {
	return newEnvLogins(t, func(c *config) {
		c.LocalServers = []localServer{}
		c.Custom = providers
	}, logins)
}

func chatProvider(id, base string, models ...catalog.Model) catalog.Provider {
	return catalog.Provider{ID: id, Name: strings.ToUpper(id[:1]) + id[1:], Tier: catalog.TierFree, Protocol: "chat", BaseURL: base,
		Auth: catalog.AuthNone, AllowPrivate: true, Models: models}
}

func model(id string) catalog.Model {
	return catalog.Model{ID: id, Name: id, Tools: true, Context: 200000}
}

// A request with a picture on Auto goes to a model that reads pictures,
// whatever the class the rules ask for, through the HTTP endpoint and
// through Oni Helper's in-process completion alike; one without a
// picture may go anywhere.
func TestAutoSendsPicturesToAModelThatReadsThem(t *testing.T) {
	up := newUpstream(t)
	e := visionEnv(t, nil, chatProvider("plain", up.srv.URL, model("qwen-coder"), model("qwen7b")),
		chatProvider("eyes", up.srv.URL, model("qwen2.5-vl-7b-instruct")))
	token := e.token("generic", false, nil)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/auto"))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	models, pictures := up.asked()
	if len(models) != 1 || models[0] != "qwen2.5-vl-7b-instruct" || !pictures[0] {
		t.Fatalf("Auto with a picture asked %v (pictures %v)", models, pictures)
	}
	row := e.rows(1)[0]
	if row.Model != "qwen2.5-vl-7b-instruct" || row.ModelName != "Qwen2.5 VL 7B Instruct" || row.ProviderName != "Eyes" {
		t.Fatalf("the row reads %+v", row)
	}

	// Oni Helper's own completion, on Auto light (the fast route)
	res, err := e.g.Complete(context.Background(), Completion{Class: catalog.ClassLight, Messages: []llm.Message{
		{Role: llm.RoleUser, Content: "read it", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
	}}, func(string) {})
	if err != nil || res.Provider != "eyes" || res.ModelName != "Qwen2.5 VL 7B Instruct" || res.ProviderName != "Eyes" {
		t.Fatalf("the helper's picture went to %+v, %v", res, err)
	}
	if got := e.g.Usable(""); got != "" {
		t.Fatalf("Auto is not usable: %s", got)
	}
	if model, provider := e.g.Names(""); model != "Auto" || provider != "Oni" {
		t.Fatalf("Auto is named %q by %q", model, provider)
	}
}

// A provider that lists more models than route automatically, and of which
// the person selected only blind ones, still answers a picture with one of
// its models that reads pictures, and the reason says it stood in.
func TestAutoWidensToAnUnselectedModelThatReadsPictures(t *testing.T) {
	up := newUpstream(t)
	var models []catalog.Model
	for i := range route20 {
		models = append(models, model(fmt.Sprintf("text-%02d", i)))
	}
	models = append(models, model("gemma-3-12b-it"))
	menu := chatProvider("menu", up.srv.URL, models...)
	menu.Settings = map[string]catalog.ModelSetting{"text-00": {Class: catalog.ClassLight, Tools: catalog.ToolsYes}}
	e := visionEnv(t, nil, menu)
	token := e.token("generic", false, nil)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/auto"))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	asked, _ := up.asked()
	if len(asked) != 1 || asked[0] != "gemma-3-12b-it" {
		t.Fatalf("asked %v", asked)
	}
	if row := e.rows(1)[0]; !strings.Contains(row.Reason, "no selected model reads pictures") {
		t.Fatalf("the reason is %q", row.Reason)
	}
	// a request without a picture keeps to the selected model
	resp = e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, requestBody("chat", "oni/auto", false, false))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if asked, _ = up.asked(); asked[len(asked)-1] != "text-00" {
		t.Fatalf("a text request went to %v", asked)
	}
}

const route20 = 20

// When no model in use reads pictures, a picture fails at once, in words
// that say what to add, and no provider is asked.
func TestPictureWithNoModelThatReadsThemFailsInWords(t *testing.T) {
	up := newUpstream(t)
	e := visionEnv(t, nil, chatProvider("plain", up.srv.URL, model("qwen-coder"), model("qwen7b")))
	token := e.token("generic", false, nil)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/auto"))
	body := readBody(t, resp)
	message, _ := errorMessage("chat", body)
	if resp.StatusCode < 400 || !strings.HasPrefix(message, "No model in use reads pictures") || !strings.Contains(message, "set Vision on a model") || !strings.Contains(message, "--mmproj") {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if asked, _ := up.asked(); len(asked) != 0 {
		t.Fatalf("a provider was asked: %v", asked)
	}
	_, err := e.g.Complete(context.Background(), Completion{Messages: []llm.Message{
		{Role: llm.RoleUser, Content: "read it", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
	}}, func(string) {})
	if err == nil || !strings.HasPrefix(err.Error(), "No model in use reads pictures") {
		t.Fatalf("the helper got %v", err)
	}
	// a named route whose models are blind says so of the route
	if _, err := e.g.PutRoute(wire.Route{ID: "writers", Name: "Writers", Targets: []string{"plain/qwen-coder"}}); err != nil {
		t.Fatal(err)
	}
	resp = e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/writers"))
	body = readBody(t, resp)
	if message, _ = errorMessage("chat", body); !strings.HasPrefix(message, "None of the models in route writers reads pictures") {
		t.Fatalf("a blind route said %d %s", resp.StatusCode, body)
	}
}

// Failing over from a model that reads pictures goes only to another that
// does: a blind model is never asked, though it would answer, and when
// every model that reads pictures failed the request fails.
func TestFailoverKeepsToModelsThatReadPictures(t *testing.T) {
	up := newUpstream(t)
	// vision from three places: the saved listing, the person's setting and
	// the name table; and a "vl" name the person says is blind. Each is a
	// provider of its own, as a failed provider rests whole.
	listed := model("seer")
	listed.Vision = true
	third := chatProvider("eyes3", up.srv.URL, model("llava-13b"), model("pseudo-vl"))
	third.Settings = map[string]catalog.ModelSetting{"pseudo-vl": {Vision: catalog.VisionNo}}
	providers := []catalog.Provider{
		chatProvider("plain", up.srv.URL, model("qwen-coder")),
		chatProvider("eyes1", up.srv.URL, listed), chatProvider("eyes2", up.srv.URL, model("lens")), third,
	}
	e := visionEnv(t, nil, providers...)
	if m, err := e.g.SetModel(context.Background(), wire.GateModelSetArgs{ID: "eyes2/lens", Vision: catalog.VisionYes}); err != nil || !m.Vision || m.VisionBy != catalog.VisionBySetting {
		t.Fatalf("setting vision gave %+v, %v", m, err)
	}
	got, err := e.g.Models(context.Background(), wire.GateModelsArgs{Abilities: []string{"vision"}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]string{}
	for _, m := range got.Models {
		by[m.ID] = m.VisionBy
	}
	want := map[string]string{"eyes1/seer": catalog.VisionByListing, "eyes2/lens": catalog.VisionBySetting, "eyes3/llava-13b": catalog.VisionByName}
	if fmt.Sprint(by) != fmt.Sprint(want) {
		t.Fatalf("the models that read pictures are %v, want %v", by, want)
	}

	token := e.token("generic", false, nil)
	up.refuseNext(http.StatusServiceUnavailable, http.StatusServiceUnavailable)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/auto"))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		asked, _ := up.asked()
		t.Fatalf("status %d: %s (asked %v)", resp.StatusCode, body, asked)
	}
	asked, pictures := up.asked()
	if len(asked) != 3 || slices.Contains(asked, "qwen-coder") || slices.Contains(asked, "pseudo-vl") || slices.Contains(pictures, false) {
		t.Fatalf("failover asked %v (pictures %v)", asked, pictures)
	}
	row := e.rows(1)[0]
	if row.Attempts != 3 || !strings.Contains(row.Reason, "failed over") {
		t.Fatalf("the row reads %+v", row)
	}

	// every model that reads pictures refuses: the blind one still is not asked
	up.mu.Lock()
	up.requests = nil
	up.mu.Unlock()
	// the earlier refusals rest eyes; a fresh Gate starts clean
	providers[2].Settings = map[string]catalog.ModelSetting{"lens": {Vision: catalog.VisionYes}}
	e2 := visionEnv(t, nil, providers...)
	up.refuseNext(http.StatusServiceUnavailable, http.StatusServiceUnavailable, http.StatusServiceUnavailable)
	token = e2.token("generic", false, nil)
	resp = e2.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/auto"))
	body := readBody(t, resp)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("every sighted model failed, yet: %s", body)
	}
	if asked, _ := up.asked(); slices.Contains(asked, "qwen-coder") {
		t.Fatalf("the blind model was asked: %v", asked)
	}
}

// fakeLogins is a harness sign-in runner: Codex signed in with one model
// that reads pictures, Claude signed out.
type fakeLogins struct {
	mu    sync.Mutex
	asked []llm.Request
}

func (f *fakeLogins) State(id string) (string, string) {
	if id == wire.LoginCodex {
		return logins.Ready, ""
	}
	return logins.SignedOut, "Claude Code is not signed in. Run claude once and sign in with your Claude account, then try again."
}

func (f *fakeLogins) Models(_ context.Context, id string) ([]catalog.Model, error) {
	return []catalog.Model{
		{ID: "gpt-5.1-codex", Name: "GPT-5.1 Codex", ToolsBy: catalog.ToolsByServer, Vision: true, VisionBy: catalog.VisionByServer},
	}, nil
}

func (f *fakeLogins) Ask(_ context.Context, id, model string, req llm.Request, text func(string)) (llm.Usage, error) {
	f.mu.Lock()
	f.asked = append(f.asked, req)
	f.mu.Unlock()
	text("seen through " + id + "/" + model)
	return llm.Usage{}, nil
}

// Codex and Claude sign-ins are added and removed as providers, listed
// with their state and models and no Kura key; a signed-out one names
// the fix; Auto routes to one only after its model is selected, and then
// sends it pictures.
func TestHarnessSignInsAreProviders(t *testing.T) {
	up := newUpstream(t)
	fake := &fakeLogins{}
	e := visionEnv(t, fake, chatProvider("plain", up.srv.URL, model("qwen-coder")))
	ctx := context.Background()
	list := e.g.Logins()
	if len(list.Logins) != 2 || list.Logins[0].ID != wire.LoginCodex || !list.Logins[0].Ready || list.Logins[0].Added ||
		list.Logins[1].Ready || !strings.Contains(list.Logins[1].Why, "sign in") {
		t.Fatalf("the sign-ins are %+v", list)
	}
	codex, err := e.g.PutProvider(ctx, wire.Provider{Kind: wire.ProviderLogin, Login: wire.LoginCodex})
	if err != nil {
		t.Fatal(err)
	}
	if codex.ID != wire.LoginCodex || codex.Kind != wire.ProviderLogin || codex.Name != "Codex (ChatGPT login)" || !codex.Enabled ||
		codex.Health != "ok" || codex.Key != "" || !strings.Contains(codex.Note, "Oni keeps no key") {
		t.Fatalf("the Codex sign-in reads %+v", codex)
	}
	claude, err := e.g.PutProvider(ctx, wire.Provider{Kind: wire.ProviderLogin, Login: wire.LoginClaude})
	if err != nil || claude.Health != "signed out" || !strings.Contains(claude.Refused, "Run claude once") {
		t.Fatalf("the signed-out Claude sign-in reads %+v, %v", claude, err)
	}
	if _, err := e.g.PutProvider(ctx, wire.Provider{Kind: wire.ProviderLogin, Login: "gemini"}); err == nil {
		t.Fatal("an unknown sign-in was added")
	}
	// the models are read in the background
	var m wire.Model
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		got, err := e.g.Models(ctx, wire.GateModelsArgs{Provider: wire.LoginCodex, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Models) == 1 {
			m = got.Models[0]
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the Codex sign-in never listed its models")
		}
	}
	if m.ID != "codex/gpt-5.1-codex" || m.DisplayName != "GPT-5.1 Codex" || m.ProviderName != "Codex (ChatGPT login)" || !m.Vision || m.Tools {
		t.Fatalf("the Codex model reads %+v", m)
	}

	// not selected, so a picture on Auto still fails
	token := e.token("generic", false, nil)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/auto"))
	if body := readBody(t, resp); resp.StatusCode == http.StatusOK || !strings.Contains(body, "mark it as a favourite") {
		t.Fatalf("an unselected sign-in answered Auto: %d %s", resp.StatusCode, body)
	}
	if err := e.g.SetFavourite("codex/gpt-5.1-codex", true); err != nil {
		t.Fatal(err)
	}
	resp = e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, pictureBody("oni/auto"))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || !strings.Contains(body, "seen through codex/gpt-5.1-codex") {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	fake.mu.Lock()
	sent := fake.asked
	fake.mu.Unlock()
	if len(sent) != 1 || len(sent[0].Messages) == 0 || len(sent[0].Messages[len(sent[0].Messages)-1].Images) != 1 {
		t.Fatalf("the sign-in was sent %+v", sent)
	}
	// a request with tools never goes to a sign-in: it calls none
	resp = e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, requestBody("chat", "codex/gpt-5.1-codex", false, true))
	if body := readBody(t, resp); resp.StatusCode == http.StatusOK {
		t.Fatalf("a request with tools reached the sign-in: %s", body)
	}

	if err := e.g.RemoveProvider(wire.LoginCodex); err != nil {
		t.Fatal(err)
	}
	for _, p := range e.g.Providers(ctx) {
		if p.ID == wire.LoginCodex {
			t.Fatalf("the removed sign-in is still listed: %+v", p)
		}
	}
	if slices.Contains(e.g.Favourites(), "codex/gpt-5.1-codex") {
		t.Fatal("a removed sign-in's model stayed a favourite")
	}
	if list := e.g.Logins(); list.Logins[0].Added || !list.Logins[1].Added {
		t.Fatalf("after removing Codex the sign-ins are %+v", list)
	}
	if err := e.g.RemoveProvider(wire.LoginClaude); err != nil {
		t.Fatal(err)
	}
	// the config keeps no sign-in
	cfg, err := loadConfig(e.config)
	if err != nil || len(cfg.Logins) != 0 {
		t.Fatalf("gate.json keeps %+v, %v", cfg.Logins, err)
	}
}
