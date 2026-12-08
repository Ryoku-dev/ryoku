package logins

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/acp/acptest"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/llm"
)

// TestMain doubles as the harness's ACP program: the scripted agent.
func TestMain(m *testing.M) {
	if os.Getenv("LOGINS_TEST_AGENT") == "1" {
		a := &acptest.Agent{}
		if err := a.Serve(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// codexStub registers this test binary as Codex's ACP program in an
// isolated home, and returns the home.
func codexStub(t *testing.T) string {
	t.Helper()
	home := harnesstest.Home(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	off := false
	rec := harness.Record{ID: "codex", Name: "Codex", Command: "codex", Driver: harness.DriverCodex, AcpCommand: self, Shield: &off,
		AcpEnv: []string{"LOGINS_TEST_AGENT=1"}}
	if _, err := harness.Add(rec); err != nil {
		t.Fatal(err)
	}
	return home
}

// A sign-in is ready only with the harness, its ACP program and its
// sign-in file; then its models are the harness's own, its answers stream,
// its pictures go along, and a permission it asks for is refused.
func TestCodexSignInOverACP(t *testing.T) {
	home := codexStub(t)
	a := ACP{}
	if state, why := a.State("codex"); state != SignedOut || !strings.Contains(why, "Run codex once") {
		t.Fatalf("without a sign-in: %s, %q", state, why)
	}
	if state, _ := a.State("claude"); state != Missing {
		t.Fatalf("Claude without its ACP program reads %s", state)
	}
	if _, err := a.Models(context.Background(), "codex"); err == nil {
		t.Fatal("a harness without a sign-in listed models")
	} else if _, ok := err.(*AuthError); !ok {
		t.Fatalf("a missing sign-in failed as %T %v", err, err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "auth.json"), []byte(`{"stand-in":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if state, why := a.State("codex"); state != Ready {
		t.Fatalf("with a sign-in: %s, %q", state, why)
	}

	models, err := a.Models(context.Background(), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0].ID != "stub/fast" || models[0].Name != "Stub Fast" || !models[0].Vision || models[0].Tools {
		t.Fatalf("the models are %+v", models)
	}

	var said strings.Builder
	req := llm.Request{Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "Be brief."},
		{Role: llm.RoleUser, Content: "hello there"},
		{Role: llm.RoleAssistant, Content: "hi"},
		{Role: llm.RoleUser, Content: "what is pictured", Images: []llm.Image{{Mime: "image/png", Data: []byte("png")}}},
	}}
	if _, err := a.Ask(context.Background(), "codex", "stub/slow", req, func(s string) { said.WriteString(s) }); err != nil {
		t.Fatal(err)
	}
	got := said.String()
	for _, want := range []string{"1 pictures.", "Reply with text only", "Be brief.", "User: hello there", "Assistant: hi", "what is pictured"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the answer %q lacks %q", got, want)
		}
	}
	if _, err := a.Ask(context.Background(), "codex", "no/such", req, func(string) {}); err == nil || !strings.Contains(err.Error(), "does not offer the model no/such") {
		t.Fatalf("an unknown model gave %v", err)
	}

	// the stub reads a file only after asking; the sign-in refuses, so it
	// acts on nothing and the turn fails without an answer
	said.Reset()
	req = llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: "read the note"}}}
	_, err = a.Ask(context.Background(), "codex", "", req, func(s string) { said.WriteString(s) })
	if err == nil || !strings.Contains(err.Error(), "stopped without answering (cancelled)") || said.Len() != 0 {
		t.Fatalf("a refused permission gave %q, %v", said.String(), err)
	}
}
