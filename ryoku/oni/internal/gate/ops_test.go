package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

type fakeCall struct {
	ctx  context.Context
	op   string
	args []byte
	who  wire.Requester

	mu     sync.Mutex
	events []string
}

func (c *fakeCall) Context() context.Context  { return c.ctx }
func (c *fakeCall) Op() string                { return c.op }
func (c *fakeCall) Side() wire.Side           { return wire.SideAdmin }
func (c *fakeCall) Requester() wire.Requester { return c.who }
func (c *fakeCall) Meta() wire.Meta           { return wire.Meta{} }
func (c *fakeCall) Stdout() io.Writer         { return io.Discard }
func (c *fakeCall) Stderr() io.Writer         { return io.Discard }
func (c *fakeCall) Stdin() io.Reader          { return bytes.NewReader(nil) }
func (c *fakeCall) Event(name string, data any) error {
	b, _ := json.Marshal(data)
	c.mu.Lock()
	c.events = append(c.events, name+" "+string(b))
	c.mu.Unlock()
	return nil
}
func (c *fakeCall) Decode(v any) error {
	d := json.NewDecoder(bytes.NewReader(c.args))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

type registrar map[string]opmux.Handler

func (r registrar) Handle(op string, h opmux.Handler) { r[op] = h }

func (r registrar) call(t *testing.T, op string, args any) (any, error) {
	t.Helper()
	got, _, err := r.callEvents(t, op, args)
	return got, err
}

func (r registrar) callEvents(t *testing.T, op string, args any) (any, []string, error) {
	t.Helper()
	return r.callAs(t, wire.Requester{Exe: "ryoni-app"}, op, args)
}

// callAs calls op as who, as the control role would after the kernel and
// the session table named the caller.
func (r registrar) callAs(t *testing.T, who wire.Requester, op string, args any) (any, []string, error) {
	t.Helper()
	h := r[op]
	if h == nil {
		t.Fatalf("%s is not registered", op)
	}
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeCall{ctx: context.Background(), op: op, args: raw, who: who}
	got, err := h(c)
	return got, c.events, err
}

func TestEveryGateOpIsRegistered(t *testing.T) {
	e := newEnv(t, nil)
	r := registrar{}
	Register(r, e.g, Deps{})
	for op := range wire.Ops {
		if (strings.HasPrefix(op, "gate.") || op == wire.OpSavedGet) && r[op] == nil {
			t.Errorf("%s has no handler", op)
		}
	}
}

func TestGateOpsAnswerInWireTypes(t *testing.T) {
	e := newEnv(t, nil)
	var switched []string
	var wiring int
	r := registrar{}
	Register(r, e.g, Deps{
		SetGateSetting: func(on *bool, port *int) error {
			if on != nil {
				switched = append(switched, "on="+strconvBool(*on))
			}
			if port != nil {
				switched = append(switched, "port")
			}
			return nil
		},
		OnWiringChange: func() { wiring++ },
	})
	// On is the switch as the settings have it, so a Gate that serves with
	// the switch on reports both
	e.g.SetSwitch(true, 0)

	st, err := r.call(t, wire.OpGateStatus, wire.Empty{})
	if status := st.(wire.GateStatus); err != nil || !status.Listening || status.Endpoint != e.url || !status.On {
		t.Fatalf("status %+v %v", st, err)
	}
	off := false
	safe := wire.SaversSafe
	st, err = r.call(t, wire.OpGateSet, wire.GateSetArgs{On: &off, Savers: &safe})
	if status := st.(wire.GateStatus); err != nil || status.Savers != wire.SaversSafe || !slices.Equal(switched, []string{"on=false"}) {
		t.Fatalf("gate.set %+v %v %v", st, err, switched)
	}
	if _, err := r.call(t, wire.OpGateSet, wire.GateSetArgs{Savers: new("loud")}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown savers level was taken: %v", err)
	}

	got, err := r.call(t, wire.OpGateProviders, wire.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	providers := got.(wire.GateProvidersResult).Providers
	i := slices.IndexFunc(providers, func(p wire.Provider) bool { return p.ID == "up-keyed" })
	if i < 0 || providers[i].Key != "UP_KEYED_API_KEY" || providers[i].KeyState != "stored" || providers[i].Kind != wire.ProviderCustom || !providers[i].Enabled || providers[i].Health != "ok" {
		t.Fatalf("up-keyed is %+v", providers)
	}
	if j := slices.IndexFunc(providers, func(p wire.Provider) bool { return p.ID == "llamacpp" }); j < 0 || providers[j].Enabled || providers[j].Kind != wire.ProviderLocal {
		t.Fatal("the local servers are missing or not off")
	}

	mine := wire.Provider{Name: "My Server", BaseURL: e.up.srv.URL, Protocol: "chat", Auth: "header:X-Token", Tier: "free", Key: "MY_SERVER_TOKEN", Enabled: true}
	if _, err := r.call(t, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: mine}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a custom provider on this computer was taken without allowPrivate: %v", err)
	}
	mine.AllowPrivate = true
	got, err = r.call(t, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: mine})
	if err != nil {
		t.Fatal(err)
	}
	created := got.(wire.Provider)
	if created.ID != "my-server" || !created.AllowPrivate || created.Auth != "header:X-Token" || created.Key != "MY_SERVER_TOKEN" || created.KeyState != "missing" {
		t.Fatalf("created %+v", created)
	}
	if _, err := r.call(t, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{ID: "my-server", Name: "x", BaseURL: "ftp://nowhere", Protocol: "chat", Enabled: true}}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a bad address was taken: %v", err)
	}
	if _, err := r.call(t, wire.OpGateProviderRemove, wire.IDArgs{ID: "my-server"}); err != nil {
		t.Fatal(err)
	}

	got, err = r.call(t, wire.OpGateModels, wire.GateModelsArgs{Query: "up-anth", Abilities: []string{"tools"}})
	if models := got.(wire.GateModelsResult); err != nil || models.Total != 1 || models.Models[0].ID != "up-anth/a1" || !models.Models[0].Available {
		t.Fatalf("models %+v %v", got, err)
	}
	if _, err := r.call(t, wire.OpGateModelFavourite, wire.GateModelFavouriteArgs{ID: "up-anth/a1", On: true}); err != nil || wiring != 1 {
		t.Fatalf("favourite %v, wiring told %d times", err, wiring)
	}
	if !slices.Equal(e.g.Favourites(), []string{"up-anth/a1"}) {
		t.Fatalf("favourites %v", e.g.Favourites())
	}

	got, err = r.call(t, wire.OpGateRoutePut, wire.GateRoutePutArgs{Route: wire.Route{ID: "coding", Name: "Coding", Targets: []string{"up-chat/m1"}}})
	if route := got.(wire.Route); err != nil || route.ID != "coding" || wiring != 2 {
		t.Fatalf("route.put %+v %v", got, err)
	}
	got, _ = r.call(t, wire.OpGateRoutes, wire.Empty{})
	if routes := got.(wire.GateRoutesResult).Routes; len(routes) != 5 || routes[4].ID != "coding" || !routes[0].Builtin {
		t.Fatalf("routes %+v", routes)
	}
	if !slices.Equal(e.g.Routes(), []string{"auto", "fast", "smart", "local", "coding"}) {
		t.Fatalf("Routes %v", e.g.Routes())
	}
	if _, err := r.call(t, wire.OpGateRouteRemove, wire.IDArgs{ID: "auto"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a built-in route was removed: %v", err)
	}
	if _, err := r.call(t, wire.OpGateRouteRemove, wire.IDArgs{ID: "coding"}); err != nil || wiring != 3 {
		t.Fatalf("route.remove %v", err)
	}

	got, err = r.call(t, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "Script", Mapping: map[string]string{"*": "route:fast"}})
	if err != nil {
		t.Fatal(err)
	}
	made := got.(wire.GateClientCreateResult)
	if _, ok := e.g.authenticate(made.Token); !ok || !made.Client.Durable || made.Client.Mapping["*"] != "route:fast" {
		t.Fatalf("client.create %+v", made)
	}
	if _, err := r.call(t, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "Bad", Mapping: map[string]string{"*": "nowhere/x"}}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a mapping to nothing was taken: %v", err)
	}
	made.Client.Passthrough = true
	got, err = r.call(t, wire.OpGateClientPut, wire.GateClientPutArgs{Client: made.Client})
	if c := got.(wire.Client); err != nil || !c.Passthrough {
		t.Fatalf("client.put %+v %v", got, err)
	}
	session := e.g.NewSession("omp")
	got, _ = r.call(t, wire.OpGateClients, wire.Empty{})
	clients := got.(wire.GateClientsResult).Clients
	if len(clients) != 2 || clients[1].Durable || clients[1].Harness != "omp" {
		t.Fatalf("clients %+v", clients)
	}
	if _, err := r.call(t, wire.OpGateClientRevoke, wire.IDArgs{ID: made.Client.ID}); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.g.authenticate(made.Token); ok {
		t.Fatal("a revoked token still works")
	}
	if _, err := r.call(t, wire.OpGateClientRevoke, wire.IDArgs{ID: clients[1].ID}); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.g.authenticate(session); ok {
		t.Fatal("a revoked session still works")
	}

	got, events, err := r.callEvents(t, wire.OpGateTest, wire.GateTestArgs{Model: "up-chat/m1"})
	if result := got.(wire.GateTestResult); err != nil || !result.OK || result.Text != upstreamText || result.Provider != "up-chat" || result.Model != "m1" || result.Input != 11 || len(events) == 0 {
		t.Fatalf("gate.test %+v %v %v", got, err, events)
	}
	got, _ = r.call(t, wire.OpGateTest, wire.GateTestArgs{Model: "oni/nowhere"})
	if result := got.(wire.GateTestResult); result.OK || !strings.Contains(result.Error, "no route nowhere") {
		t.Fatalf("a test of no route %+v", result)
	}

	got, err = r.call(t, wire.OpGateUsage, wire.GateUsageArgs{Bucket: "hour", Group: "model"})
	// the test that found no route counts as a failure of no model
	if usage := got.(wire.GateUsageResult); err != nil || usage.Totals.Requests != 2 || usage.Totals.Failures != 1 || len(usage.Series) != 2 ||
		usage.Series[1].Key != "up-chat/m1" || len(usage.Buckets) != len(usage.Series[1].Requests) {
		t.Fatalf("usage %+v %v", got, err)
	}
	if _, err := r.call(t, wire.OpGateUsage, wire.GateUsageArgs{Group: "planet"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown grouping was taken: %v", err)
	}
	got, err = r.call(t, wire.OpGateRequests, wire.GateRequestsArgs{Limit: 10})
	if rows := got.(wire.GateRequestsResult).Rows; err != nil || len(rows) != 2 || rows[0].Requested != "oni/nowhere" || rows[1].Provider != "up-chat" {
		t.Fatalf("requests %+v %v", got, err)
	}
	if _, err := r.call(t, wire.OpSavedGet, wire.IDArgs{ID: "0123456789abcdef"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("saved.get of nothing: %v", err)
	}
}

func strconvBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func TestConfigSurvivesAReopenAndKeepsOnlyTokenHashes(t *testing.T) {
	e := newEnv(t, nil)
	token, err := e.g.ClientToken("claude")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.PutRoute(wire.Route{ID: "coding", Name: "Coding", Targets: []string{"up-chat/m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.g.SetFavourite("up-resp/r1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.g.Set(wire.GateSetArgs{Savers: new(wire.SaversStrong), StickyMinutes: new(5)}, Deps{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(e.config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), token) || !strings.Contains(string(data), hashToken(token)) {
		t.Fatal("gate.json does not keep the token as only its hash")
	}
	info, err := os.Stat(e.config)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("gate.json mode %v %v", info.Mode(), err)
	}
	entries, _ := os.ReadDir(filepath.Dir(e.config))
	for _, entry := range entries {
		if entry.Name() != "gate.json" {
			t.Fatalf("a write left %s behind", entry.Name())
		}
	}

	again, err := Open(Options{ConfigPath: e.config, LedgerPath: filepath.Join(t.TempDir(), "ledger.db"), SavedDir: t.TempDir(), Kura: e.kura})
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if _, ok := again.authenticate(token); !ok {
		t.Fatal("the durable token does not work after a reopen")
	}
	st := again.Status()
	if st.Savers != wire.SaversStrong || st.StickyMinutes != 5 || !slices.Equal(st.Wired, []string{"claude"}) {
		t.Fatalf("status after a reopen %+v", st)
	}
	if !slices.Contains(again.Routes(), "coding") || !slices.Equal(again.Favourites(), []string{"up-resp/r1"}) {
		t.Fatalf("routes %v favourites %v", again.Routes(), again.Favourites())
	}
	replaced, err := again.ClientToken("claude")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := again.authenticate(token); ok {
		t.Fatal("a replaced token still works")
	}
	if _, ok := again.authenticate(replaced); !ok || len(again.Clients()) != 1 {
		t.Fatal("the replacing token does not work, or a second client was made")
	}
	if err := again.DropClient("claude"); err != nil {
		t.Fatal(err)
	}
	if _, ok := again.authenticate(replaced); ok {
		t.Fatal("a dropped harness's token still works")
	}
}

func TestBrokenConfigIsNeverOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gate.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(Options{ConfigPath: path, LedgerPath: filepath.Join(dir, "ledger.db"), SavedDir: dir}); err == nil {
		t.Fatal("a broken gate.json was accepted")
	}
	if data, _ := os.ReadFile(path); string(data) != "{not json" {
		t.Fatal("a broken gate.json was overwritten")
	}
}
