package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// execHome is a home with a secret the shielded session's hidden list covers,
// a workspace, and a folder outside the workspace.
type execHome struct {
	work, outside, secret string
	env                   Env
}

func newExecHome(t *testing.T) execHome {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	h := execHome{work: filepath.Join(home, "work"), outside: filepath.Join(home, "outside"), secret: filepath.Join(home, ".other-harness", "auth.json")}
	for _, dir := range []string{h.work, h.outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	toolTestFile(t, h.secret, "canary secret", 0o600)
	h.env = allowAll
	h.env.Requester = wire.Requester{Session: "s1", Harness: "claude", Shielded: true}
	h.env.Hidden = []string{filepath.Dir(h.secret)}
	h.env.Cwd = h.work
	return h
}

func (h execHome) run(env Env) (any, error) {
	script := `cat "$1"; echo out > "$2/written"; pwd`
	return Execute(context.Background(), []string{"exec", "/bin/sh", "-c", script, "sh", h.secret, h.outside}, env)
}

// exec is the tool by which the person lets a shielded harness act outside
// its workspace: once approved, the program runs as the user, outside the
// Shield, where it can reach what the shield hides.
func TestApprovedExecFromAShieldRunsOutsideIt(t *testing.T) {
	h := newExecHome(t)
	value, err := h.run(h.env)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(toolExecResult)
	if !strings.Contains(result.Stdout, "canary secret") {
		t.Fatalf("the approved program could not read a path the shield hides: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(h.outside, "written")); err != nil {
		t.Fatalf("the approved program could not write outside the workspace: %v", err)
	}
	if !strings.HasSuffix(strings.TrimSpace(result.Stdout), h.work) {
		t.Fatalf("the program did not run in the caller's directory: %q", result.Stdout)
	}
}

func TestDeniedExecFromAShieldRunsNothing(t *testing.T) {
	h := newExecHome(t)
	env := h.env
	env.Authorizer = &recorder{err: errors.New("no")}
	if _, err := h.run(env); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("denied exec: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.outside, "written")); !os.IsNotExist(err) {
		t.Fatalf("a denied program ran: %v", err)
	}
}

func TestExecCardSaysWhereItRuns(t *testing.T) {
	h := newExecHome(t)
	ask := func(env Env) Ask {
		t.Helper()
		auth := &recorder{err: errors.New("no")}
		env.Authorizer = auth
		_, _ = Execute(context.Background(), []string{"exec", "/bin/true"}, env)
		asks := auth.taken()
		if len(asks) != 1 {
			t.Fatalf("asked %d times", len(asks))
		}
		return asks[0]
	}
	shielded := ask(h.env)
	if !slices.Contains(shielded.Detail, "It runs outside the Shield, as you, in "+h.work+".") {
		t.Fatalf("shielded card: %v", shielded.Detail)
	}
	open := h.env
	open.Requester.Shielded = false
	unshielded := ask(open)
	if !slices.Contains(unshielded.Detail, "It runs as you, in "+h.work+".") {
		t.Fatalf("unshielded card: %v", unshielded.Detail)
	}
	if unshielded.Key != shielded.Key {
		t.Fatal("the same command in the same folder asks under a different key from a shield")
	}
	open.Cwd = ""
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if detail := ask(open).Detail; !slices.Contains(detail, "It runs as you, in "+wd+".") {
		t.Fatalf("a card without a caller directory: %v", detail)
	}
}
