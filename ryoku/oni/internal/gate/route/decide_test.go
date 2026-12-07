package route

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/llm"
)

func user(text string) llm.Request {
	return llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: text}}}
}

// The rules answer for every request, the first that matches deciding.
func TestRuleTable(t *testing.T) {
	long := strings.Repeat("Here is more of the background for the question. ", 40) + "What should we do?"
	titled := user("Write a short title for this conversation.")
	titled.MaxTokens = 32
	housekeeping := llm.Request{Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "Summarize the conversation in one line."},
		{Role: llm.RoleUser, Content: "the whole conversation so far"},
	}, MaxTokens: 128}
	effortHigh := user("hi")
	effortHigh.Reasoning = llm.EffortHigh
	effortLow := user("what is the capital of France")
	effortLow.Reasoning = llm.EffortLow
	effortLowLong := user(strings.Repeat("tell me about the history of paper ", 10))
	effortLowLong.Reasoning = llm.EffortOff
	tools := withTool(user("look around"))
	followUp := llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}, {Role: llm.RoleAssistant, Content: "hello"}, {Role: llm.RoleUser, Content: "thanks"}}}
	for _, c := range []struct {
		name      string
		req       llm.Request
		requested string
		largest   int
		tier      string
		conf      float64
	}{
		{"the harness asked for a small model", user("refactor the whole parser"), "claude-haiku-4-5", 0, Light, Sure},
		{"the harness asked for a large model", user("hi"), "claude-opus-4-5", 0, Strong, Sure},
		{"a name with no class goes on", user("hi"), "claude-sonnet-4-5", 0, Light, Unsure},
		{"a title", titled, "", 0, Light, Sure},
		{"a summary in the system prompt", housekeeping, "", 0, Light, Sure},
		{"high effort", effortHigh, "", 0, Strong, Sure},
		{"low effort, short", effortLow, "", 0, Light, Likely},
		{"low effort, long", effortLowLong, "", 0, Standard, Likely},
		{"a request near the largest window", user(strings.Repeat("word ", 4000)), "", 6000, Strong, Likely},
		{"weighing words", user("Compare raft and paxos for us"), "", 0, Strong, Likely},
		{"a long question", user(long), "", 0, Strong, Likely},
		{"code", user("my build fails with error: undefined: foo in main.go"), "", 0, Standard, Likely},
		{"system work", user("my wifi drops after suspend"), "", 0, Standard, Likely},
		{"tools", tools, "", 0, Standard, Likely},
		{"a short chat", user("hi there"), "", 0, Light, Unsure},
		{"a short follow-up", followUp, "", 0, Standard, Unsure},
	} {
		f := features(c.req, Plan{Requested: c.requested})
		f.Largest = c.largest
		need := rules(f)
		if need.Tier != c.tier || need.Conf != c.conf || need.By != "rules" || need.Reason == "" {
			t.Errorf("%s: %+v, want %s at %.1f", c.name, need, c.tier, c.conf)
		}
	}
}

// What a decider is shown is the last message the person wrote, cut, and
// nothing of the system prompt or tool output.
func TestFeaturesShowOnlyTheLastMessage(t *testing.T) {
	req := llm.Request{Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "secret system prompt"},
		{Role: llm.RoleUser, Content: "first question"},
		{Role: llm.RoleAssistant, Content: "answer"},
		{Role: llm.RoleUser, Content: strings.Repeat("é", StateMax+50)},
		{Role: llm.RoleTool, Content: "tool output with a token"},
	}}
	f := features(req, Plan{Client: "c"})
	if f.Text != strings.Repeat("é", StateMax) || f.Turns != 2 || !f.ToolResult || f.Client != "c" {
		t.Fatalf("features = %+v", f)
	}
}

// systemOneServer answers POST /v1/systemone with answer, after delay, and
// keeps what it was asked.
type systemOneServer struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	answer string
	delay  time.Duration
	asked  []systemOneRequest
	hits   atomic.Int32
}

func newSystemOne(t *testing.T, answer string) *systemOneServer {
	s := &systemOneServer{answer: answer, status: http.StatusOK}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		var body systemOneRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.asked = append(s.asked, body)
		status, answer, delay := s.status, s.answer, s.delay
		s.mu.Unlock()
		if r.URL.Path != "/v1/systemone" {
			http.NotFound(w, r)
			return
		}
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *systemOneServer) set(status int, answer string, delay time.Duration) {
	s.mu.Lock()
	s.status, s.answer, s.delay = status, answer, delay
	s.mu.Unlock()
}

// answerOf is a System One answer with the difficulty probabilities given,
// easiest first, and a kind.
func answerOf(p [5]float64, kind string) string {
	probabilities, _ := json.Marshal(map[string]float64{"0": p[0], "1": p[1], "2": p[2], "3": p[3], "4": p[4]})
	score := p[1] + 2*p[2] + 3*p[3] + 4*p[4]
	scoreJSON, _ := json.Marshal(score)
	return `{"model":"decider","answers":{"difficulty":{"type":"score","score":` + string(scoreJSON) + `,"confidence":0.4,"probabilities":` + string(probabilities) +
		`},"kind":{"type":"choice","choice":"` + kind + `","confidence":0.9,"probabilities":{}}},"usage":{"input_tokens":140,"output_tokens":0}}`
}

func systemOne(s *httptest.Server, local bool) SystemOne {
	return SystemOne{DeciderEndpoint: DeciderEndpoint{
		Doer: fakeDoer{}, Provider: catalog.Provider{ID: "oni-decider", Custom: true, AllowPrivate: true, Keyless: true, BaseURL: s.URL},
		Model: "jev-latest", Label: "test", OnThisComputer: local,
	}}
}

// The System One adapter asks two questions about the last message alone,
// groups the difficulty levels by class and takes the class's probability
// as its confidence; code is never light.
func TestSystemOneAdapter(t *testing.T) {
	s := newSystemOne(t, answerOf([5]float64{0.02, 0.03, 0.15, 0.5, 0.3}, "reasoning"))
	d := systemOne(s.Server, false)
	f := features(user("Compare raft and paxos"), Plan{})
	need, err := d.Decide(context.Background(), f)
	if err != nil || need.Tier != Strong || need.Conf < 0.79 || need.Conf > 0.81 || !strings.HasPrefix(need.Reason, "reasoning") {
		t.Fatalf("need %+v, %v", need, err)
	}
	asked := s.asked[0]
	if asked.State != "Compare raft and paxos" || asked.Model != "jev-latest" || len(asked.Questions) != 2 || asked.Questions["difficulty"].Type != "score" || asked.Questions["kind"].Type != "choice" {
		t.Fatalf("asked %+v", asked)
	}
	s.set(http.StatusOK, answerOf([5]float64{0.5, 0.3, 0.1, 0.05, 0.05}, "coding"), 0)
	if need, _ := d.Decide(context.Background(), f); need.Tier != Standard {
		t.Fatalf("code read as %+v", need)
	}
	for name, answer := range map[string]string{
		"no difficulty":        `{"answers":{"kind":{"type":"choice","choice":"chat"}}}`,
		"a choice for a score": `{"answers":{"difficulty":{"type":"choice","choice":"hard"}}}`,
		"too few levels":       `{"answers":{"difficulty":{"type":"score","score":1,"probabilities":{"0":0.5,"1":0.5}}}}`,
		"not adding up":        `{"answers":{"difficulty":{"type":"score","score":1,"probabilities":{"0":0.5,"1":0.5,"2":0.5,"3":0,"4":0}}}}`,
		"out of range":         `{"answers":{"difficulty":{"type":"score","score":9,"confidence":0.9}}}`,
		"not json":             `<html>`,
	} {
		s.set(http.StatusOK, answer, 0)
		if need, err := d.Decide(context.Background(), f); err == nil {
			t.Errorf("%s: read as %+v", name, need)
		}
	}
	s.set(http.StatusTooManyRequests, `{"error":"slow down"}`, 0)
	if _, err := d.Decide(context.Background(), f); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("a 429: %v", err)
	}
	d.Base = func() string { return "" }
	if _, err := d.Decide(context.Background(), f); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("a local decider that does not run: %v", err)
	}
}

// The classifier adapter asks a chat model for a JSON verdict held to a
// schema, and refuses any other answer.
func TestClassifierAdapter(t *testing.T) {
	var content atomic.Value
	content.Store(`{"tier":"strong","sure":0.8}`)
	var asked map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&asked)
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		answer, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": content.Load().(string)}}}})
		_, _ = w.Write(answer)
	}))
	t.Cleanup(srv.Close)
	d := Classifier{DeciderEndpoint: DeciderEndpoint{Doer: fakeDoer{}, Provider: catalog.Provider{ID: "oni-decider", Custom: true, AllowPrivate: true, Keyless: true, BaseURL: srv.URL + "/v1"}, Model: "qwen3-0.6b", Label: "classifier"}}
	need, err := d.Decide(context.Background(), features(user("plan the migration"), Plan{}))
	if err != nil || need.Tier != Strong || need.Conf != 0.8 {
		t.Fatalf("need %+v, %v", need, err)
	}
	if asked["model"] != "qwen3-0.6b" || asked["max_tokens"] != float64(24) || asked["temperature"] != float64(0) || asked["response_format"] == nil {
		t.Fatalf("asked %v", asked)
	}
	for _, bad := range []string{`{"tier":"huge","sure":0.9}`, `{"tier":"light"}`, `light`, `{"tier":"light","sure":2}`} {
		content.Store(bad)
		if need, err := d.Decide(context.Background(), features(user("hi"), Plan{})); err == nil {
			t.Errorf("%q read as %+v", bad, need)
		}
	}
}

// The router asks the decider only when the rules are unsure (in the
// ambiguous mode), within its time, takes a verdict above the floor, keeps
// it for the same text, and falls back to the rules on any failure; after
// three failures in a row it rests the decider; a remote one is never
// asked for a request that must stay local.
func TestDecidePolicy(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	c := &clock{now: now}
	r, _ := newRouter(t, setup{now: c.Now})
	s := newSystemOne(t, answerOf([5]float64{0.05, 0.05, 0.1, 0.5, 0.3}, "reasoning"))
	r.SetDecider(systemOne(s.Server, false), DeciderOptions{Mode: DecideAmbiguous, Timeout: 300 * time.Millisecond})
	short := features(user("hi there"), Plan{Client: "a"})

	need := r.decide(context.Background(), short, false)
	if need.Tier != Strong || need.By != "decider:test" || s.hits.Load() != 1 {
		t.Fatalf("an unsure rule was not refined: %+v after %d asks", need, s.hits.Load())
	}
	if again := r.decide(context.Background(), short, false); again != need || s.hits.Load() != 1 {
		t.Fatalf("the same text was asked again: %+v, %d asks", again, s.hits.Load())
	}
	if other := r.decide(context.Background(), features(user("hi there"), Plan{Client: "b"}), false); s.hits.Load() != 2 || other.By != "decider:test" {
		t.Fatalf("another client shared a verdict: %d asks", s.hits.Load())
	}
	sure := features(user("Write a short title for this."), Plan{})
	sure.MaxTokens = 20
	if need := r.decide(context.Background(), sure, false); need.By != "rules" || s.hits.Load() != 2 {
		t.Fatalf("a sure rule was second-guessed: %+v", need)
	}
	if need := r.decide(context.Background(), features(user("hello again"), Plan{}), true); need.By != "rules" || s.hits.Load() != 2 {
		t.Fatalf("a remote decider was asked for a local-only request: %+v", need)
	}

	s.set(http.StatusOK, answerOf([5]float64{0.3, 0.1, 0.3, 0.2, 0.1}, "chat"), 0)
	if need := r.decide(context.Background(), features(user("what now"), Plan{}), false); need.By != "rules" || !strings.Contains(need.Reason, "unsure") {
		t.Fatalf("a verdict under the floor was taken: %+v", need)
	}

	s.set(http.StatusOK, answerOf([5]float64{0, 0, 0, 1, 0}, "chat"), time.Second)
	started := time.Now()
	if need := r.decide(context.Background(), features(user("slow one"), Plan{}), false); need.By != "rules" || !strings.Contains(need.Reason, "failed") {
		t.Fatalf("a slow decider: %+v", need)
	}
	if time.Since(started) > 900*time.Millisecond {
		t.Fatalf("the decider's time was not kept: %v", time.Since(started))
	}
	s.set(http.StatusTooManyRequests, `{}`, 0)
	r.decide(context.Background(), features(user("one"), Plan{}), false)
	r.decide(context.Background(), features(user("two"), Plan{}), false)
	asks := s.hits.Load()
	s.set(http.StatusOK, answerOf([5]float64{0, 0, 0, 1, 0}, "chat"), 0)
	if need := r.decide(context.Background(), features(user("three"), Plan{}), false); !strings.Contains(need.Reason, "resting") || s.hits.Load() != asks {
		t.Fatalf("three failures did not rest the decider: %+v, %d asks", need, s.hits.Load())
	}
	c.Add(breakerRest)
	if need := r.decide(context.Background(), features(user("four"), Plan{}), false); need.By != "decider:test" {
		t.Fatalf("the rest did not end: %+v", need)
	}

	r.SetDecider(systemOne(s.Server, true), DeciderOptions{Mode: DecideAlways, Timeout: time.Second})
	if need := r.decide(context.Background(), sure, true); need.By != "decider:test" {
		t.Fatalf("a local decider in the always mode was not asked for a sure, local-only request: %+v", need)
	}
	r.SetDecider(systemOne(s.Server, true), DeciderOptions{Mode: DecideOff})
	if need := r.decide(context.Background(), short, false); need.By != "rules" {
		t.Fatalf("a decider switched off was asked: %+v", need)
	}
}

// The cache holds 512 verdicts and drops the least recently used.
func TestVerdictCacheIsBounded(t *testing.T) {
	v := newVerdicts()
	now := time.Now()
	for i := range cacheSize + 1 {
		v.put(verdictKey("c", strings.Repeat("x", i)), Need{Tier: Light}, now)
	}
	if len(v.m) != cacheSize || len(v.order) != cacheSize {
		t.Fatalf("cache holds %d", len(v.m))
	}
	if _, ok := v.get(verdictKey("c", ""), now); ok {
		t.Fatal("the oldest verdict was kept")
	}
	if _, ok := v.get(verdictKey("c", strings.Repeat("x", 3)), now.Add(cacheKept)); ok {
		t.Fatal("a verdict outlived ten minutes")
	}
}

// A user turn is decided once; its tool steps keep the class and the model
// without asking again; the next user turn is decided anew; and when no
// model of the class is there, the nearest answers and the reason says so.
func TestATurnIsDecidedOnce(t *testing.T) {
	lightUp := newUpstream(t, says("light"))
	strongUp := newUpstream(t, says("strong"))
	small := free("small", lightUp.URL, 50)
	small.Settings = map[string]catalog.ModelSetting{"chat": {Class: Light}}
	big := free("big", strongUp.URL, 50)
	big.Settings = map[string]catalog.ModelSetting{"chat": {Class: Strong}}
	r, _ := newRouter(t, setup{providers: []catalog.Provider{small, big}})
	s := newSystemOne(t, answerOf([5]float64{0, 0, 0, 0.2, 0.8}, "reasoning"))
	r.SetDecider(systemOne(s.Server, false), DeciderOptions{Mode: DecideAlways, Timeout: time.Second})
	plan := Plan{Client: "a", Conversation: "c1", Sticky: time.Hour}

	turn := withTool(user("why does it crash"))
	if text, final := ask(t, r, turn, plan); text != "strong" || !strings.HasPrefix(final.Reason, "strong:") || !strings.Contains(final.Reason, "decider:test") {
		t.Fatalf("first request of the turn: %q, %q", text, final.Reason)
	}
	s.set(http.StatusOK, answerOf([5]float64{1, 0, 0, 0, 0}, "chat"), 0)
	step := turn
	step.Messages = append(step.Messages, llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "1", Name: "search", Arguments: "{}"}}}, llm.Message{Role: llm.RoleTool, ToolCallID: "1", Content: "found it"})
	for range 3 {
		if text, final := ask(t, r, step, plan); text != "strong" || final.Reason != "kept for this conversation (strong for this turn)" {
			t.Fatalf("a tool step: %q, %q", text, final.Reason)
		}
	}
	if s.hits.Load() != 1 {
		t.Fatalf("tool steps asked the decider: %d", s.hits.Load())
	}
	next := step
	next.Messages = append(next.Messages, llm.Message{Role: llm.RoleAssistant, Content: "fixed"}, llm.Message{Role: llm.RoleUser, Content: "thanks, all good"})
	if text, final := ask(t, r, next, plan); text != "light" || !strings.HasPrefix(final.Reason, "light:") {
		t.Fatalf("a new turn that needs another class: %q, %q", text, final.Reason)
	}

	r2, _ := newRouter(t, setup{providers: []catalog.Provider{free("middle", lightUp.URL, 50)}})
	if _, final := ask(t, r2, user("Compare raft and paxos"), Plan{}); final.Reason != "strong: weighing, planning or a long question (rules); no strong model available, used standard" {
		t.Fatalf("the nearest class was not named: %q", final.Reason)
	}
}

// A model whose listing does not say whether it calls tools is passed by
// for a request with tools until a tools test says it does; a tools test
// plan sends the tools to the model it names whatever is known.
func TestToolsTestsOpenUnknownModels(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	up := newUpstream(t, says("ok"))
	p := free("mystery", up.URL, 50)
	p.Models[0].Tools, p.Models[0].ToolsUnknown = false, true
	r, db := newRouter(t, setup{providers: []catalog.Provider{p}, now: func() time.Time { return now }})
	_, err := r.Stream(context.Background(), withTool(hello()), Plan{})
	var none *llm.NoRoute
	if !errors.As(err, &none) || !strings.Contains(none.Reason, "nobody knows whether it calls tools") {
		t.Fatalf("an unknown model took tools: %v", err)
	}
	if text, _ := ask(t, r, withTool(hello()), Plan{Candidates: []string{"mystery/chat"}, Strict: true, TestTools: true}); text != "ok" || len(up.last().Tools) != 1 {
		t.Fatalf("a tools test did not send the tools: %q %+v", text, up.last())
	}
	if err := db.PutToolsTest("mystery", "chat", ledger.ToolsTest{Tools: true, At: now}); err != nil {
		t.Fatal(err)
	}
	if text, _ := ask(t, r, withTool(hello()), Plan{}); text != "ok" {
		t.Fatalf("a model a tools test opened answered %q", text)
	}
	views := r.Models(context.Background(), false)
	if len(views) != 1 || !views[0].Tools || !views[0].ToolsKnown || views[0].ToolsBy != catalog.ToolsByTest || !views[0].ToolsTested.Equal(now) || views[0].Class != Standard {
		t.Fatalf("view = %+v", views)
	}
}
