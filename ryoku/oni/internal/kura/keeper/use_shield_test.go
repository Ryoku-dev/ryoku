package keeper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/shield"
	"ryoku/oni/wire"
)

func TestShieldedRunHidesSecretsAndKeepsThePin(t *testing.T) {
	if level := shield.Probe(); level.Name == shield.LevelNone {
		t.Skip(strings.Join(level.Reasons, " "))
	}
	h := newHarness(t)
	admin := h.unlock()
	ssh := filepath.Join(os.Getenv("HOME"), ".ssh")
	canary := filepath.Join(ssh, "canary")
	ws := filepath.Join(h.dir, "ws")
	for _, d := range []string{ssh, ws} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(canary, []byte("canary\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(ws, "probe.sh")
	script := "#!/bin/sh\nif cat \"$1\" >/dev/null 2>&1; then echo canary=readable; else echo canary=hidden; fi\necho \"var=$SHIELD_VAR\"\nprintf '%s' \"$SHIELD_VAR\" > \"$2\"\n"
	if err := os.WriteFile(probe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	bindings := []wire.Binding{{Kind: "program", Mode: "allow", Program: "/bin/sh"}, {Kind: "program", Mode: "allow", Program: probe}}
	put := wire.ItemInput{Kind: "variable", Name: "SHIELD_VAR", Value: new(shieldVar), Bindings: bindings}
	var item wire.Item
	admin.call(wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: put}, nil).decode(t, &item)
	if item.Bindings[0].Pinned || !item.Bindings[1].Pinned {
		t.Fatalf("pins are %v and %v; want only the workspace program pinned", item.Bindings[0].Pinned, item.Bindings[1].Pinned)
	}
	link := h.mustDial(wire.SideLink)
	run := func(shielded bool, out string, argv ...string) (string, string) {
		t.Helper()
		args := wire.LinkUseRunArgs{Env: []wire.EnvRef{{Item: "SHIELD_VAR"}}, Argv: argv, Cwd: ws, Requester: requester("s1")}
		if shielded {
			args.Shield = &wire.ShieldProfile{Workspace: ws}
		}
		var res wire.UseRunResult
		a := link.call(wire.OpLinkUseRun, args, []byte{})
		a.decode(t, &res)
		if res.Exit != 0 {
			t.Fatalf("the program exited %d: %s", res.Exit, a.stderr)
		}
		if readFile(out) != shieldVar {
			t.Fatal("the program's environment did not hold the value")
		}
		return string(a.stdout), string(a.stderr)
	}

	inside := "canary=hidden\nvar=[SHIELD_VAR]\n"
	if got, notes := run(true, filepath.Join(ws, "out1"), "/bin/sh", probe, canary, filepath.Join(ws, "out1")); got != inside || notes != "" {
		t.Fatalf("the shielded run printed %q and %q", got, notes)
	}
	if got, _ := run(true, filepath.Join(ws, "out2"), probe, canary, filepath.Join(ws, "out2")); got != inside {
		t.Fatalf("the shielded pinned run printed %q", got)
	}
	if got, _ := run(false, filepath.Join(ws, "out3"), probe, canary, filepath.Join(ws, "out3")); got != "canary=readable\nvar=[SHIELD_VAR]\n" {
		t.Fatalf("the same run without the shield printed %q", got)
	}

	// a workspace too deep to search for .env files whole makes the shield
	// leave a note, which reaches the caller before the program's output
	if err := os.MkdirAll(filepath.Join(ws, "a", "b", "c", "d", "e", "f", "g"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, notes := run(true, filepath.Join(ws, "out4"), probe, canary, filepath.Join(ws, "out4"))
	if got != inside || !strings.HasPrefix(notes, "Shield: ") || !strings.HasSuffix(notes, "\n") || strings.Count(notes, "\n") != 1 {
		t.Fatalf("the shield's note came out as %q", notes)
	}
}
