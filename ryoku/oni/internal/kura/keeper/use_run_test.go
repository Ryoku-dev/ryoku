package keeper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// runArgs starts show.sh, or another program, with show.sh's two leading
// arguments: where to log its argv and where to write the value it got.
func (h *harness) runArgs(env []wire.EnvRef, set, envText string, program string, args ...string) wire.LinkUseRunArgs {
	return wire.LinkUseRunArgs{
		Env: env, Set: set, EnvText: envText, Argv: append([]string{program, h.runArgv, h.runOut}, args...), Cwd: h.dir,
		CallerEnv: []string{"TERM=xterm", "LD_PRELOAD=/nowhere/evil.so", "PWD=" + h.dir},
		Requester: requester("s1"),
	}
}

// ranWith checks a run's scrubbed output and what its environment held.
func (h *harness) ranWith(a answer, stdout, envValue string) {
	h.t.Helper()
	var res wire.UseRunResult
	a.decode(h.t, &res)
	if res.Exit != 0 {
		h.t.Fatalf("the program exited %d: %s", res.Exit, a.stderr)
	}
	if string(a.stdout) != stdout {
		h.t.Fatalf("the output is %q, want %q", a.stdout, stdout)
	}
	if readFile(h.runOut) != envValue {
		h.t.Fatal("the program's environment did not hold the value")
	}
}

func TestRunTakesEveryVariableOfASet(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	link := h.mustDial(wire.SideLink)
	a := link.call(wire.OpLinkUseRun, h.runArgs(nil, "web", "", fixture.show, "first", "second"), []byte{})
	h.ranWith(a, "db=[DB_PASSWORD] user=[DB_USER]\n", dbPassword)
	if h.control.approvalCount() != 0 || h.prompts() != nil {
		t.Fatal("a run inside allow bindings asked")
	}
	if !strings.Contains(readFile(h.runArgv), " first second") {
		t.Fatal("the program did not get its arguments")
	}
	e := h.events(admin)[0]
	if e.Kind != "run" || e.Target != fixture.show || e.Outcome != "exit 0" || e.Item != "DB_PASSWORD, DB_USER" {
		t.Fatalf("the event is %+v", e)
	}
	if h.item(admin, "DB_PASSWORD").Uses != 1 || h.item(admin, "DB_USER").Uses != 1 {
		t.Fatal("the run was not counted as a use of its items")
	}
}

func TestRunReadsEnvTextOfReferences(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	refs := "# kept with the project\nDB_PASSWORD=oni://set/web/DB_PASSWORD\nexport DB_USER=oni://set/web/DB_USER\n"
	relative, err := filepath.Rel(h.dir, fixture.show)
	if err != nil {
		t.Fatal(err)
	}
	a := link.call(wire.OpLinkUseRun, h.runArgs(nil, "", refs, relative), []byte{})
	h.ranWith(a, "db=[DB_PASSWORD] user=[DB_USER]\n", dbPassword)

	// text that holds a value instead of a reference is refused by its line
	// number, without the value ever being repeated
	a = link.call(wire.OpLinkUseRun, h.runArgs(nil, "", "DB_PASSWORD="+dbPassword+"\n", fixture.show), []byte{})
	if a.code() != wire.CodeInvalid || !strings.Contains(a.reply.Error.Message, "Line 1") {
		t.Fatalf("a literal value answered %q", a.code())
	}
}

func TestRunOfAProgramAnItemIsNotBoundToAsksForThePassphrase(t *testing.T) {
	h := newHarness(t)
	admin := h.unlock()
	link := h.mustDial(wire.SideLink)
	env := []wire.EnvRef{{Name: "DB_PASSWORD", Item: "web/DB_PASSWORD"}, {Name: "DB_USER", Item: "UNBOUND_VAR"}}

	h.setPrompt(scriptAnswer{Choice: choiceDeny})
	if code := link.call(wire.OpLinkUseRun, h.runArgs(env, "", "", fixture.show), []byte{}).code(); code != wire.CodeDenied {
		t.Fatalf("a denied run answered %q", code)
	}
	if _, err := os.Stat(h.runOut); err == nil {
		t.Fatal("a denied run started the program")
	}
	ask := h.prompts()[0].Asks[0]
	if ask.Item != "UNBOUND_VAR" || ask.Target != fixture.show {
		t.Fatalf("the prompt named %q for %q", ask.Item, ask.Target)
	}

	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceOnce})
	a := link.call(wire.OpLinkUseRun, h.runArgs(env, "", "", fixture.show), []byte{})
	h.ranWith(a, "db=[DB_PASSWORD] user=[DB_USER]\n", dbPassword)
	if len(h.item(admin, "UNBOUND_VAR").Bindings) != 0 {
		t.Fatal("allow once bound the program")
	}

	h.setPrompt(scriptAnswer{Passphrase: testPassphrase, Choice: choiceBind})
	link.call(wire.OpLinkUseRun, h.runArgs(env, "", "", fixture.show), []byte{}).decode(t, &wire.UseRunResult{})
	b := h.item(admin, "UNBOUND_VAR").Bindings
	if len(b) != 1 || b[0].Kind != "program" || b[0].Program != fixture.show || b[0].Mode != "ask" || !b[0].Pinned {
		t.Fatalf("the new binding is %+v", b)
	}
}

// A caller must not learn whether a path exists by asking to run it: a
// program no binding names reaches the same prompt whether it is there or
// not, and nothing is looked up before the person answered.
func TestAnUnboundProgramTellsTheCallerNothingAboutTheFilesystem(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	missing := filepath.Join(h.dir, "no", "such", "program")
	for _, program := range []string{missing, "/usr/bin/env", "no-such-program-anywhere"} {
		h.setPrompt(scriptAnswer{Choice: choiceDeny})
		before := len(h.prompts())
		a := link.call(wire.OpLinkUseRun, h.runArgs([]wire.EnvRef{{Item: "web/DB_PASSWORD"}}, "", "", program), []byte{})
		if a.code() != wire.CodeDenied || len(h.prompts()) != before+1 {
			t.Fatalf("%s answered %q without the prompt", program, a.code())
		}
		if ask := h.prompts()[before].Asks[0]; ask.Target != program {
			t.Fatalf("the prompt named %q for %s", ask.Target, program)
		}
	}
}

func TestLockingEndsARunningUseWithTheLockedCode(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	other := h.mustDial(wire.SideLink)
	args := h.runArgs([]wire.EnvRef{{Item: "SLOW_VAR"}}, "", "", fixture.slow)
	link.send(wire.OpLinkUseRun, args)
	locked := false
	a, err := link.read(func(out []byte) {
		if !locked && strings.Contains(string(out), "started") {
			locked = true
			other.call(wire.OpLinkLock, wire.Empty{}, nil)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.code() != wire.CodeLocked {
		t.Fatalf("the running use ended with %q", a.code())
	}
}
