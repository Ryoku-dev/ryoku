package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

type fakeCall struct {
	ctx  context.Context
	args string
	who  wire.Requester
	meta wire.Meta
}

func (c fakeCall) Context() context.Context  { return c.ctx }
func (c fakeCall) Op() string                { return wire.OpTool }
func (c fakeCall) Side() wire.Side           { return wire.SideAgent }
func (c fakeCall) Requester() wire.Requester { return c.who }
func (c fakeCall) Meta() wire.Meta           { return c.meta }
func (c fakeCall) Event(string, any) error   { return nil }
func (c fakeCall) Stdout() io.Writer         { return io.Discard }
func (c fakeCall) Stderr() io.Writer         { return io.Discard }
func (c fakeCall) Stdin() io.Reader          { return bytes.NewReader(nil) }
func (c fakeCall) Decode(v any) error {
	d := json.NewDecoder(bytes.NewReader([]byte(c.args)))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

type registrar map[string]opmux.Handler

func (r registrar) Handle(op string, h opmux.Handler) { r[op] = h }

func TestToolOpRepliesInTheProtocol(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	toolTestFile(t, user+"/applications/editor.desktop", "[Desktop Entry]\nType=Application\nName=Editor\n", 0o644)
	dir := t.TempDir()
	who := wire.Requester{Session: "s1", Harness: "codex", Pid: 7}
	auth := &recorder{}
	r := registrar{}
	Register(r, Deps{Authorizer: auth})
	handle := r[wire.OpTool]
	if handle == nil {
		t.Fatal("op tool is not registered")
	}
	call := func(args string, deny bool) (any, error) {
		auth.err = nil
		if deny {
			auth.err = errors.New("no")
		}
		return handle(fakeCall{ctx: context.Background(), args: args, who: who, meta: wire.Meta{Cwd: dir}})
	}

	value, err := call(`{"argv":["exec","/bin/sh","-c","printf out; pwd >&2; exit 3"]}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var got toolExecResult
	if err := json.Unmarshal(value.(wire.ToolResult).Value, &got); err != nil {
		t.Fatal(err)
	}
	if got.Stdout != "out" || got.Stderr != dir+"\n" || got.ExitCode != 3 {
		t.Fatalf("result %+v", got)
	}
	asks := auth.taken()
	if len(asks) != 1 || asks[0].Requester != who || !slices.Contains(asks[0].Detail, "It runs as you, in "+dir+".") {
		t.Fatalf("the caller did not reach the approval: %+v", asks)
	}

	unrunnable := filepath.Join(dir, "not-executable")
	toolTestFile(t, unrunnable, "#!/bin/sh\n", 0o644)
	for _, tc := range []struct {
		args string
		deny bool
		code string
	}{
		{`{"argv":["exec","/bin/true"]}`, true, wire.CodeDenied},
		{`{"argv":["apps","list","extra"]}`, false, wire.CodeInvalid},
		{`{"argv":["apps","inspect","missing"]}`, false, wire.CodeNotFound},
		{`{"argv":[]}`, false, wire.CodeInvalid},
		{`{"argv":["apps","list"],"extra":1}`, false, wire.CodeInvalid},
		{`{"argv":["exec","/nonexistent/program"]}`, false, wire.CodeNotFound},
		{`{"argv":["exec","` + unrunnable + `"]}`, false, wire.CodeDenied},
		{`{"argv":["system","disk-usage","--","` + filepath.Join(dir, "missing") + `"]}`, false, wire.CodeNotFound},
	} {
		_, err := call(tc.args, tc.deny)
		if wire.CodeOf(err) != tc.code {
			t.Errorf("%s: %v, want code %s", tc.args, err, tc.code)
		}
		// System text names paths; the caller gets a fixed sentence.
		if err != nil && (strings.Contains(err.Error(), "/nonexistent") || strings.Contains(err.Error(), dir)) {
			t.Errorf("%s: the reply carries a path: %v", tc.args, err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := handle(fakeCall{ctx: ctx, args: `{"argv":["system","memory"]}`}); wire.CodeOf(err) != wire.CodeCancelled {
		t.Fatalf("cancelled request: %v", err)
	}
}
