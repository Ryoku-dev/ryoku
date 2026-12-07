package assist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/shield"
	"ryoku/oni/wire"
)

// reportMode is the role in which the test binary stands in for a harness
// and reports what it can reach.
const reportMode = "assist-report"

// TestMain lets the test binary stand in for onid's shield-exec role and
// for a harness that probes its surroundings.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 {
		switch os.Args[1] {
		case "shield-exec":
			os.Exit(shield.ExecMain(os.Args[2:]))
		case reportMode:
			os.Exit(reportFromHarness(os.Args[2]))
		}
	}
	os.Exit(m.Run())
}

// probePlan tells the stand-in harness what to look at.
type probePlan struct {
	Home    string
	Canary  string
	Agent   string
	Control string
	Secret  string
}

// probeReport is what the stand-in harness found.
type probeReport struct {
	WorkspaceWrite string
	HomeWrite      string
	Canary         string
	Session        string
	Secret         string
	Agent          string
	Control        string
	Prompt         string
	Image          string
}

func reportFromHarness(planJSON string) int {
	var plan probePlan
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	prompt, _ := io.ReadAll(os.Stdin)
	cwd, _ := os.Getwd()
	r := probeReport{Session: os.Getenv(sessionVar), Prompt: string(prompt)}
	r.WorkspaceWrite = outcome(os.WriteFile(filepath.Join(cwd, "made"), []byte("x"), 0o600))
	r.HomeWrite = outcome(os.WriteFile(filepath.Join(plan.Home, "escaped"), []byte("x"), 0o600))
	r.Canary = "hidden"
	if data, err := os.ReadFile(plan.Canary); err == nil && len(data) > 0 {
		r.Canary = "readable"
	}
	r.Secret = "absent"
	if os.Getenv(plan.Secret) != "" {
		r.Secret = "present"
	}
	r.Agent = dial(plan.Agent)
	r.Control = dial(plan.Control)
	if _, path, ok := strings.Cut(string(prompt), "image file at "); ok {
		path = strings.Fields(path)[0]
		path = strings.TrimSuffix(path, ".")
		if data, err := os.ReadFile(path); err == nil {
			r.Image = fmt.Sprintf("%d bytes", len(data))
		}
	}
	text, err := json.Marshal(r)
	if err != nil {
		return 1
	}
	line, err := json.Marshal(map[string]any{
		"type":    "message_end",
		"message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": string(text)}}},
	})
	if err != nil {
		return 1
	}
	fmt.Println(string(line))
	return 0
}

func outcome(err error) string {
	if err != nil {
		return "refused"
	}
	return "done"
}

func dial(path string) string {
	if path == "" {
		return ""
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		return "failed"
	}
	conn.Close()
	return "connected"
}

// fixture is an isolated home with Oni on, id selected and connected, and
// its program replaced by script. Its runtime directory lies outside the
// home, as the user's does.
func fixture(t *testing.T, id, script string) string {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	return harnesstest.Selected(t, id, script, func(id string) error { return harness.Connect(id, harness.Deps{}) })
}

// unshieldedFixture is fixture with the desktop's shield switch off.
func unshieldedFixture(t *testing.T, id, script string) string {
	t.Helper()
	home := fixture(t, id, script)
	if err := settings.Patch("shield", false); err != nil {
		t.Fatal(err)
	}
	return home
}

// probeFixture selects omp, replaced by the test binary in report mode,
// with a canary under a hidden path, a credential in onid's environment
// and onid's two sockets listening.
func probeFixture(t *testing.T) (string, probePlan) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := harnesstest.Home(t)
	runtime := t.TempDir()
	plan := probePlan{
		Home:    home,
		Canary:  filepath.Join(home, ".ssh", "canary"),
		Agent:   filepath.Join(runtime, "onid", "onid.sock"),
		Control: filepath.Join(runtime, "onid", "control.sock"),
		Secret:  "OPENAI_API_KEY",
	}
	if err := os.MkdirAll(filepath.Dir(plan.Canary), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan.Canary, []byte("private key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(runtime, "onid"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{plan.Agent, plan.Control} {
		l, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
	}
	planJSON, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv(plan.Secret, "sk-proj-assistTestSecretValue0123456789")
	harnesstest.Settings(t, home, map[string]any{"on": true, "harness": "omp"})
	if err := harness.Connect("omp", harness.Deps{}); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nexec '" + self + "' " + reportMode + " '" + string(planJSON) + "'\n"
	if err := os.WriteFile(filepath.Join(home, "bin", "omp"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return home, plan
}

// probe asks through a and reads the stand-in harness's report.
func probe(t *testing.T, a *Assist) probeReport {
	t.Helper()
	answer, err := a.Ask(context.Background(), "what can you see")
	if err != nil {
		t.Fatal(err)
	}
	var r probeReport
	if err := json.Unmarshal([]byte(answer), &r); err != nil {
		t.Fatalf("report %q: %v", answer, err)
	}
	return r
}

// fakeCall is one request as the control role would hand it over.
type fakeCall struct {
	ctx    context.Context
	op     string
	side   wire.Side
	args   any
	meta   wire.Meta
	who    wire.Requester
	events []wire.Text
}

func (c *fakeCall) Context() context.Context {
	if c.ctx == nil {
		return context.Background()
	}
	return c.ctx
}
func (c *fakeCall) Op() string      { return c.op }
func (c *fakeCall) Side() wire.Side { return c.side }
func (c *fakeCall) Decode(v any) error {
	raw, err := json.Marshal(c.args)
	if err != nil {
		return err
	}
	return wire.DecodeArgs(raw, v)
}
func (c *fakeCall) Requester() wire.Requester { return c.who }
func (c *fakeCall) Meta() wire.Meta           { return c.meta }
func (c *fakeCall) Event(name string, data any) error {
	if t, ok := data.(wire.Text); ok && name == wire.EventStep {
		c.events = append(c.events, t)
	}
	return nil
}
func (c *fakeCall) Stdout() io.Writer { return io.Discard }
func (c *fakeCall) Stderr() io.Writer { return io.Discard }
func (c *fakeCall) Stdin() io.Reader  { return bytes.NewReader(nil) }

// ops is what Register hangs, keyed by op.
type ops map[string]opmux.Handler

func (o ops) Handle(op string, h opmux.Handler) { o[op] = h }

// registered returns the handlers Register hangs for deps.
func registered(deps Deps) ops {
	o := ops{}
	Register(o, deps)
	return o
}
