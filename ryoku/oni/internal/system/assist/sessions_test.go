package assist

import (
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/wire"
)

// gateHooks records what a session table asked of the Gate and the rest
// of onid.
type gateHooks struct {
	on      bool
	minted  []string
	ended   []string
	closed  []Session
	counter int
}

func (g *gateHooks) deps() SessionDeps {
	return SessionDeps{
		Gate: func() (harness.Endpoint, bool) {
			return harness.Endpoint{URL: "http://127.0.0.1:4102", Routes: []string{"auto"}}, g.on
		},
		NewGateSession: func(h string) string {
			g.counter++
			token := "oni-GATESESSIONTOKEN" + strings.Repeat("A", 11) + string(rune('A'+g.counter))
			g.minted = append(g.minted, h+" "+token)
			return token
		},
		EndGateSession: func(token string) { g.ended = append(g.ended, token) },
		Ended:          func(s Session) { g.closed = append(g.closed, s) },
	}
}

func TestSessionOpenAndCloseCallTheHooks(t *testing.T) {
	home := harnesstest.Home(t)
	harnesstest.Settings(t, home, map[string]any{"on": true})
	hooks := &gateHooks{on: true}
	table := NewSessions(hooks.deps())
	workspace := t.TempDir()

	s, err := table.Open("claude", OpenOptions{Workspace: workspace, Unshielded: true, Gate: true, CallerEnv: []string{"PATH=/usr/bin", "ONI_SESSION=stale", "EDITOR=vi"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(hooks.minted) != 1 || hooks.minted[0] != "claude "+s.Token {
		t.Fatalf("Gate token: %q for %+v", hooks.minted, s)
	}
	for _, want := range []string{"PATH=/usr/bin", "EDITOR=vi", "ONI_SESSION=" + s.Token, "ANTHROPIC_BASE_URL=http://127.0.0.1:4102/s/" + s.Token} {
		if !slices.Contains(s.Env, want) {
			t.Fatalf("unshielded env lacks %q: %q", want, s.Env)
		}
	}
	if slices.Contains(s.Env, "ONI_SESSION=stale") || !slices.Equal(s.Argv, []string{"claude"}) || s.Shielded || s.Shield != nil {
		t.Fatalf("session: %+v", s)
	}
	if got, ok := table.Lookup(s.Token); !ok || got.ID != s.ID || got.Harness != "claude" {
		t.Fatalf("lookup: %+v %v", got, ok)
	}
	if _, ok := table.Lookup(s.ID); ok {
		t.Fatal("a session id must not work as its token")
	}

	codex, err := table.Open("codex", OpenOptions{Workspace: workspace, Unshielded: true, Gate: true, Argv: []string{"codex", "resume"}})
	if err != nil {
		t.Fatal(err)
	}
	if codex.Argv[0] != "codex" || codex.Argv[len(codex.Argv)-1] != "resume" || !slices.Contains(codex.Argv, "-c") {
		t.Fatalf("codex reaches the Gate through its arguments: %q", codex.Argv)
	}

	if err := table.Close(s.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(hooks.ended, []string{s.Token}) || len(hooks.closed) != 1 || hooks.closed[0].ID != s.ID {
		t.Fatalf("close hooks: ended %q closed %+v", hooks.ended, hooks.closed)
	}
	if _, ok := table.Lookup(s.Token); ok {
		t.Fatal("a closed session's token still names it")
	}
	if err := table.Close(s.ID); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("closing twice: %v", err)
	}

	hooks.on = false
	plain, err := table.Open("claude", OpenOptions{Workspace: workspace, Unshielded: true, Gate: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(hooks.minted) != 2 || !strings.HasPrefix(plain.Token, "oni-") {
		t.Fatalf("with the Gate off a session still gets its own token: %+v, minted %q", plain, hooks.minted)
	}
	for _, entry := range plain.Env {
		if strings.HasPrefix(entry, "ANTHROPIC_BASE_URL=") {
			t.Fatalf("with the Gate off a session is not pointed at it: %q", plain.Env)
		}
	}
	table.CloseAll()
	if table.Len() != 0 || len(hooks.ended) != 2 || len(hooks.closed) != 3 {
		t.Fatalf("close all: %d left, ended %q, closed %d", table.Len(), hooks.ended, len(hooks.closed))
	}
}

func TestSessionShieldDecision(t *testing.T) {
	home := harnesstest.Home(t)
	on, off := true, false
	for _, tc := range []struct {
		name       string
		setting    any
		record     *bool
		unshielded bool
		want       bool
	}{
		{"default", nil, nil, false, true},
		{"setting off", false, nil, false, false},
		{"record on beats setting off", false, &on, false, true},
		{"record off beats setting on", true, &off, false, false},
		{"request beats record", nil, &on, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oni := map[string]any{"on": true}
			if tc.setting != nil {
				oni["shield"] = tc.setting
			}
			harnesstest.Settings(t, home, oni)
			if tc.record != nil {
				if _, err := harness.Update(wire.HarnessUpdateArgs{ID: "pi", Shield: tc.record}); err != nil {
					t.Fatal(err)
				}
			}
			rec, err := harness.Lookup("pi")
			if err != nil {
				t.Fatal(err)
			}
			if got := shielded(rec, tc.unshielded); got != tc.want {
				t.Fatalf("shielded = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSessionOpenRefusesABadWorkspace(t *testing.T) {
	harnesstest.Home(t)
	table := NewSessions(SessionDeps{})
	for _, ws := range []string{"", "relative", "/no/such/workspace"} {
		if _, err := table.Open("pi", OpenOptions{Workspace: ws, Unshielded: true}); wire.CodeOf(err) != wire.CodeInvalid {
			t.Fatalf("workspace %q: %v", ws, err)
		}
	}
	if table.Len() != 0 {
		t.Fatal("a refused session was kept")
	}
}

func TestShieldEnvKeepsOnlyTheBaseAndNamedVariables(t *testing.T) {
	caller := []string{"PATH=/usr/bin", "HOME=/home/u", "OPENAI_API_KEY=sk-secret", "PROJECT_DIR=/p", "PWD=/x", "ONI_SESSION=stale", "TERM=xterm"}
	env := shieldEnv(caller, []string{"PROJECT_DIR", "PWD", "MISSING"}, []string{"ANTHROPIC_BASE_URL=http://gate"}, "oni-T")
	want := []string{"PATH=/usr/bin", "HOME=/home/u", "TERM=xterm", "PROJECT_DIR=/p", "ANTHROPIC_BASE_URL=http://gate", "ONI_SESSION=oni-T"}
	if !slices.Equal(env, want) {
		t.Fatalf("shield env:\n got %q\nwant %q", env, want)
	}
}
