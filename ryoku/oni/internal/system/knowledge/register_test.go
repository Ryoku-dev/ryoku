package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

type contextCall struct {
	ctx  context.Context
	args string
}

func (c contextCall) Context() context.Context  { return c.ctx }
func (c contextCall) Op() string                { return wire.OpContext }
func (c contextCall) Side() wire.Side           { return wire.SideAgent }
func (c contextCall) Requester() wire.Requester { return wire.Requester{} }
func (c contextCall) Meta() wire.Meta           { return wire.Meta{} }
func (c contextCall) Event(string, any) error   { return nil }
func (c contextCall) Stdout() io.Writer         { return io.Discard }
func (c contextCall) Stderr() io.Writer         { return io.Discard }
func (c contextCall) Stdin() io.Reader          { return bytes.NewReader(nil) }
func (c contextCall) Decode(v any) error {
	d := json.NewDecoder(strings.NewReader(c.args))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

type handlers map[string]opmux.Handler

func (h handlers) Handle(op string, fn opmux.Handler) { h[op] = fn }

func TestContextOpKeepsTheShapeHarnessesRead(t *testing.T) {
	dir := t.TempDir()
	envLog := filepath.Join(dir, "env")
	script := "#!/bin/sh\n/usr/bin/env > \"$ONI_TEST_ENV_LOG\"\nprintf '%s\\n' '{\"name\":\"example\",\"instance\":\"live-session\"}'\n"
	if err := os.WriteFile(filepath.Join(dir, "ryoku"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	vault := t.TempDir()
	if err := os.MkdirAll(filepath.Join(vault, "wiki"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, "wiki", "wallpaper.md"), []byte("# Wallpaper\n\nChange the wallpaper with the picker.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("RYOKU_VAULT_SHARE", vault)
	t.Setenv("ONI_TEST_ENV_LOG", envLog)
	t.Setenv("GITHUB_TOKEN", "ghp_secret")

	h := handlers{}
	Register(h)
	handle := h[wire.OpContext]
	if handle == nil {
		t.Fatal("op context is not registered")
	}
	value, err := handle(contextCall{ctx: context.Background(), args: `{"text":"change the wallpaper"}`})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	local, err := Local(context.Background(), "change the wallpaper")
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("op reply\n%s\ndiffers from Local\n%s", got, want)
	}
	if local.Machine.Compositor != "example" || len(local.Knowledge) == 0 {
		t.Fatalf("fixture not used: %+v", local)
	}
	env, err := os.ReadFile(envLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(env), "ghp_secret") {
		t.Fatal("the compositor probe can read the daemon's credentials")
	}

	for _, args := range []string{`{"text":"  "}`, `{}`, `{"text":"x","extra":1}`} {
		if _, err := handle(contextCall{ctx: context.Background(), args: args}); wire.CodeOf(err) != wire.CodeInvalid {
			t.Errorf("%s: %v", args, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := handle(contextCall{ctx: ctx, args: `{"text":"x"}`}); wire.CodeOf(err) != wire.CodeCancelled {
		t.Fatalf("cancelled request: %v", err)
	}
}
