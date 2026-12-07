package route

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/discover"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// fakeCodec speaks a line protocol: the request is a JSON summary of what
// the router sent, the answer one JSON object a line.
type fakeCodec struct{ kind proto.Kind }

// sentBody is what the fake codec puts on the wire.
type sentBody struct {
	Kind   proto.Kind        `json:"kind"`
	Model  string            `json:"model"`
	Tools  []json.RawMessage `json:"tools"`
	Images int               `json:"images"`
	Vision bool              `json:"vision"`
}

// line is one line of a fake answer.
type line struct {
	Text      string `json:"text,omitempty"`
	Reasoning string `json:"reasoning,omitempty"`
	Call      string `json:"call,omitempty"`
	Finish    string `json:"finish,omitempty"`
	Input     int    `json:"input,omitempty"`
	Output    int    `json:"output,omitempty"`
	Broken    bool   `json:"broken,omitempty"`
	Raw       string `json:"raw,omitempty"`
}

func (c fakeCodec) Kind() proto.Kind { return c.kind }

func (c fakeCodec) Upstream(req llm.Request, target proto.Target) (*http.Request, error) {
	body := sentBody{Kind: c.kind, Model: target.Model, Vision: target.Abilities.Vision}
	for _, tool := range req.Tools {
		body.Tools = append(body.Tools, tool.Parameters)
	}
	for _, m := range req.Messages {
		body.Images += len(m.Images)
	}
	data, _ := json.Marshal(body)
	r, err := http.NewRequest(http.MethodPost, target.BaseURL+"/fake/"+string(c.kind), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	for key, values := range target.Headers {
		r.Header[key] = values
	}
	return r, nil
}

func (c fakeCodec) Stream(resp *http.Response, _ llm.Request, _ proto.Target) llm.Stream {
	return &fakeStream{body: resp.Body, lines: bufio.NewScanner(resp.Body)}
}

func (fakeCodec) ErrorText(body []byte) string {
	var envelope struct {
		Error struct{ Message string } `json:"error"`
	}
	if json.Unmarshal(body, &envelope) == nil {
		return envelope.Error.Message
	}
	return ""
}

func (c fakeCodec) Decode(http.Header, []byte) (*proto.Inbound, *proto.Problem) { return nil, nil }
func (fakeCodec) Responder(http.ResponseWriter, *proto.Inbound) proto.Responder { return nil }
func (fakeCodec) WriteProblem(http.ResponseWriter, proto.Problem)               {}
func (fakeCodec) WriteCount(http.ResponseWriter, *proto.Inbound, int)           {}
func (fakeCodec) WriteModels(http.ResponseWriter, []proto.ModelInfo)            {}
func (fakeCodec) Rewrite(raw []byte, _ string, _ func(string) string) ([]byte, error) {
	return raw, nil
}
func (fakeCodec) Observe(bool) proto.Observer { return nil }

type fakeStream struct {
	body  io.Closer
	lines *bufio.Scanner
	final llm.Final
}

func (s *fakeStream) Next() (llm.Delta, error) {
	if !s.lines.Scan() {
		if err := s.lines.Err(); err != nil {
			return llm.Delta{}, err
		}
		return llm.Delta{}, io.EOF
	}
	var l line
	if err := json.Unmarshal(s.lines.Bytes(), &l); err != nil || l.Broken {
		return llm.Delta{}, fmt.Errorf("the provider sent a broken stream: %s", s.lines.Text())
	}
	if l.Finish != "" {
		s.final.Finish = l.Finish
	}
	if l.Input > 0 || l.Output > 0 {
		s.final.Usage = llm.Usage{Input: l.Input, Output: l.Output}
	}
	delta := llm.Delta{Text: l.Text, Reasoning: l.Reasoning}
	if l.Raw != "" {
		delta.Raw = []byte(l.Raw)
	}
	if l.Call != "" {
		delta.ToolCalls = []llm.ToolCall{{ID: "call_1", Name: l.Call, Arguments: "{}"}}
	}
	return delta, nil
}

func (s *fakeStream) Final() llm.Final { return s.final }
func (s *fakeStream) Close() error     { return s.body.Close() }

// answerLines writes a fake answer.
func answerLines(w http.ResponseWriter, lines ...line) {
	for _, l := range lines {
		data, _ := json.Marshal(l)
		_, _ = w.Write(append(data, '\n'))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
}

// upstream is a provider that answers with fn and keeps what it was sent.
type upstream struct {
	*httptest.Server
	mu   sync.Mutex
	sent []sentBody
}

func newUpstream(t *testing.T, fn func(w http.ResponseWriter, r *http.Request)) *upstream {
	t.Helper()
	u := &upstream{}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body sentBody
		_ = json.NewDecoder(r.Body).Decode(&body)
		u.mu.Lock()
		u.sent = append(u.sent, body)
		u.mu.Unlock()
		fn(w, r)
	}))
	t.Cleanup(u.Close)
	return u
}

func (u *upstream) hits() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.sent)
}

func (u *upstream) last() sentBody {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.sent[len(u.sent)-1]
}

// says answers with text.
func says(text string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		answerLines(w, line{Text: text, Finish: llm.FinishStop, Input: 10, Output: 5})
	}
}

// refuses answers with status and an error body.
func refuses(status int, message string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"error":{"message":%q}}`, message)
	}
}

// fakeDoer sends requests as they are, or answers with a fixed error.
type fakeDoer struct {
	err error
}

func (d fakeDoer) Do(_ context.Context, _ catalog.Provider, req *http.Request) (*http.Response, error) {
	if d.err != nil {
		return nil, d.err
	}
	// no test may reach a real provider
	if req.URL.Hostname() != "127.0.0.1" {
		return nil, fmt.Errorf("a test tried to reach %s", req.URL.Host)
	}
	return http.DefaultClient.Do(req)
}

// clock is a clock a test moves.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// free is a keyless free provider with one standard chat model. rank
// orders providers a test treats alike, highest first: within a class the
// router keeps the table's order, which is by name, so the name carries it.
func free(id, baseURL string, rank int) catalog.Provider {
	return catalog.Provider{ID: id, Name: fmt.Sprintf("%03d %s", 1000-rank, id), Tier: catalog.TierFree, Auth: catalog.AuthNone, BaseURL: baseURL,
		Models: []catalog.Model{{ID: "chat", Name: id + " chat", Context: 128000, Tools: true}}}
}

type setup struct {
	providers []catalog.Provider
	keys      map[string]KeyState
	doer      Doer
	now       func() time.Time
	codecs    []proto.Kind
	// discover reads the providers' own listings
	discover bool
	// selected are the person's favourites; nil when none
	selected func() []string
}

// newRouter routes over only the given providers.
func newRouter(t *testing.T, s setup) (*Router, *ledger.DB) {
	t.Helper()
	for i := range s.providers {
		// the test servers listen on this computer
		s.providers[i].AllowPrivate = true
	}
	table, err := catalog.Build(s.providers)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range s.providers {
		ids = append(ids, p.ID)
	}
	db, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if s.doer == nil {
		s.doer = fakeDoer{}
	}
	kinds := s.codecs
	if kinds == nil {
		kinds = []proto.Kind{proto.Chat, proto.Anthropic, proto.Responses}
	}
	codecs := make(map[proto.Kind]proto.Codec, len(kinds))
	for _, k := range kinds {
		codecs[k] = fakeCodec{kind: k}
	}
	keyState := func(id string) KeyState {
		if state, ok := s.keys[id]; ok {
			return state
		}
		return catalog.KeyMissing
	}
	var lister *discover.Lister
	if s.discover {
		lister = discover.New(discover.Options{Store: db, Doer: s.doer, KeyState: keyState, Now: s.now})
		t.Cleanup(lister.Close)
	}
	r, err := New(Options{
		Catalog: table, Ledger: db, Codecs: codecs, Doer: s.doer, Now: s.now, Discover: lister, KeyState: keyState, Selected: s.selected,
		Disabled: func(id string) bool {
			return !slices.Contains(ids, id) && !catalog.LocalID(id)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, db
}

// helloReason is why a standard model answers hello(): the rules ask for a
// light one, and none is in the test's table.
const helloReason = "light: a short chat (rules); no light model available, used standard"

func hello() llm.Request {
	return llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hello"}}}
}

func withTool(req llm.Request) llm.Request {
	req.Tools = []llm.Tool{{Name: "search", Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"q":{"type":"string"}}}`)}}
	return req
}

// collect reads a stream to its end.
func collect(t *testing.T, stream llm.Stream) (string, error) {
	t.Helper()
	defer stream.Close()
	var text strings.Builder
	for {
		delta, err := stream.Next()
		text.WriteString(delta.Text)
		if errors.Is(err, io.EOF) {
			return text.String(), nil
		}
		if err != nil {
			return text.String(), err
		}
	}
}

// ask routes req and reads the whole answer, failing the test on any error.
func ask(t *testing.T, r *Router, req llm.Request, plan Plan) (string, llm.Final) {
	t.Helper()
	stream, err := r.Stream(context.Background(), req, plan)
	if err != nil {
		t.Fatal(err)
	}
	text, err := collect(t, stream)
	if err != nil {
		t.Fatal(err)
	}
	return text, stream.Final()
}
