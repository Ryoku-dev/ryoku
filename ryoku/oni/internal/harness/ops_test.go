package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

type registrar map[string]opmux.Handler

func (r registrar) Handle(op string, h opmux.Handler) { r[op] = h }

type call struct {
	ctx  context.Context
	op   string
	args []byte
}

func (c call) Context() context.Context  { return c.ctx }
func (c call) Op() string                { return c.op }
func (c call) Side() wire.Side           { return wire.SideAdmin }
func (c call) Requester() wire.Requester { return wire.Requester{} }
func (c call) Meta() wire.Meta           { return wire.Meta{} }
func (c call) Event(string, any) error   { return nil }
func (c call) Stdout() io.Writer         { return io.Discard }
func (c call) Stderr() io.Writer         { return io.Discard }
func (c call) Stdin() io.Reader          { return strings.NewReader("") }
func (c call) Decode(v any) error {
	dec := json.NewDecoder(bytes.NewReader(c.args))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// fakeGate is the Gate as the harness ops see it.
type fakeGate struct {
	on      bool
	routes  []string
	minted  map[string]int
	dropped map[string]int
}

func newFakeGate() *fakeGate {
	return &fakeGate{on: true, routes: []string{"auto"}, minted: map[string]int{}, dropped: map[string]int{}}
}

func (g *fakeGate) deps() Deps {
	return Deps{
		Gate: func() (Endpoint, bool) {
			return Endpoint{URL: "http://127.0.0.1:4102", Routes: g.routes}, g.on
		},
		NewClientToken: func(id string) (string, error) {
			g.minted[id]++
			return "oni-" + strings.Repeat(strings.ToUpper(id[:1]), 31) + string(rune('A'+g.minted[id])), nil
		},
		DropClientToken: func(id string) error {
			g.dropped[id]++
			return nil
		},
	}
}

func do(t *testing.T, r registrar, op string, args any) (any, error) {
	t.Helper()
	b, _ := json.Marshal(args)
	return r[op](call{ctx: t.Context(), op: op, args: b})
}

func TestConnectWiresWhenTheGateIsOnAndDisconnectUndoesIt(t *testing.T) {
	home := harnesstest.Home(t)
	gate := newFakeGate()
	r := registrar{}
	Register(r, gate.deps())
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\"theme\": \"dark\"}\n")
	if err := os.WriteFile(settings, original, 0600); err != nil {
		t.Fatal(err)
	}
	out, err := do(t, r, wire.OpHarnessConnect, wire.IDArgs{ID: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	h := out.(wire.Harness)
	if h.Connected != wire.ConnectedYes || h.WireState != wire.WireOn || !h.Wired || gate.minted["claude"] != 1 {
		t.Fatalf("after connect: %+v minted %v", h, gate.minted)
	}
	gate.routes = []string{"auto", "smart"}
	if _, err := do(t, r, wire.OpHarnessRefresh, wire.IDArgs{ID: "claude"}); err != nil {
		t.Fatal(err)
	}
	if gate.minted["claude"] != 1 {
		t.Fatal("refresh minted a second token instead of keeping the first")
	}
	out, err = do(t, r, wire.OpHarnessModels, wire.IDArgs{ID: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if models := out.(wire.HarnessModelsResult).Models; len(models) != 2 || models[1].ID != "oni/smart" {
		t.Fatalf("Gate models not offered: %+v", models)
	}
	out, err = do(t, r, wire.OpHarnessDisconnect, wire.IDArgs{ID: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	h = out.(wire.Harness)
	if h.Connected != wire.ConnectedNo || h.WireState != wire.WireOff || h.Wired || gate.dropped["claude"] != 1 {
		t.Fatalf("after disconnect: %+v dropped %v", h, gate.dropped)
	}
	// The prompt hook rewrites the file's layout; the Gate wiring itself
	// restores bytes, which wiring_test proves.
	var got map[string]any
	if data, _ := os.ReadFile(settings); json.Unmarshal(data, &got) != nil || len(got) != 1 || got["theme"] != "dark" {
		t.Fatalf("settings not restored: %v", got)
	}
}

func TestWireAllAndUnwireAllFollowTheGate(t *testing.T) {
	home := harnesstest.Home(t)
	gate := newFakeGate()
	gate.on = false
	for _, id := range []string{"omp", "pi", "codex"} {
		mustConnect(t, id)
	}
	if err := WireAll(gate.deps()); err != nil {
		t.Fatal(err)
	}
	if len(gate.minted) != 0 {
		t.Fatal("wired while the Gate is off")
	}
	gate.on = true
	if err := WireAll(gate.deps()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"omp", "pi", "codex"} {
		if gate.minted[id] != 1 {
			t.Errorf("%s minted %d tokens", id, gate.minted[id])
		}
		if rec, _ := Lookup(id); !rec.Wired {
			t.Errorf("%s not marked wired", id)
		}
	}
	if gate.minted["claude"] != 0 || gate.minted["hermes"] != 0 {
		t.Fatal("wired a harness that is not connected")
	}
	if _, err := os.Stat(filepath.Join(home, ".codex", "oni.config.toml")); err != nil {
		t.Fatal(err)
	}
	if _, err := UnwireAll(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".codex/oni.config.toml", ".omp/agent/models.yml", ".pi/agent/models.json"} {
		if _, err := os.Stat(filepath.Join(home, path)); !os.IsNotExist(err) {
			t.Errorf("%s left behind: %v", path, err)
		}
	}
	for _, id := range []string{"omp", "pi", "codex"} {
		if rec, _ := Lookup(id); rec.Wired {
			t.Errorf("%s still marked wired", id)
		}
	}
}

func TestOpsRefuseWithProtocolCodes(t *testing.T) {
	harnesstest.Home(t)
	r := registrar{}
	Register(r, Deps{})
	if _, err := do(t, r, wire.OpHarnessSelect, wire.IDArgs{ID: "nobody"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("unknown harness: %v", err)
	}
	if _, err := do(t, r, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: wire.HarnessRecord{ID: "x", Command: "x", SkillDir: "../../etc"}}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("escaping skill folder: %v", err)
	}
	out, err := do(t, r, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: wire.HarnessRecord{ID: "mine", Command: "mine-cli"}})
	if err != nil || out.(wire.Harness).Driver != DriverGeneric || out.(wire.Harness).WireState != wire.WireUnsupported {
		t.Fatalf("register: %+v %v", out, err)
	}
	if _, err := do(t, r, wire.OpHarnessConnect, wire.IDArgs{ID: "mine"}); wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("connect of a missing program: %v", err)
	}
	if _, err := do(t, r, wire.OpHarnessModelSet, wire.HarnessModelSetArgs{ID: "claude", Model: "opus"}); err != nil {
		t.Fatal(err)
	}
	if sel, _ := Selected(); sel.ID != "claude" || ModelSettings().Model != "opus" {
		t.Fatal("model choice not stored with its harness")
	}
	out, err = do(t, r, wire.OpHarnessSetupPrompt, wire.IDArgs{ID: "mine"})
	if err != nil || !strings.Contains(out.(wire.Text).Text, "ryoni harness register") {
		t.Fatalf("setup prompt: %v", err)
	}
}
