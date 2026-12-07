package harness

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/wire"
)

// ownEntries are files where a person already has their own value at the
// place Oni writes, with no receipt beside it. wires says whether Oni wires
// over it (keeping the value aside) or refuses with a sentence naming it.
var ownEntries = []struct {
	name, id, rel, content string
	gate                   bool
	wires                  bool
	// refusal is in the sentence when Oni refuses; spelled is the
	// person's value as written when Oni wires over it.
	refusal, spelled string
}{
	{"claude base url", "claude", ".claude/settings.json", "{\n  \"env\" : { \"ANTHROPIC_BASE_URL\":\"https://proxy.example\" , \"X\": \"1\" }\n}", true, true, "", `"ANTHROPIC_BASE_URL":"https://proxy.example" ,`},
	{"pi provider", "pi", ".pi/agent/models.json", `{"providers":{"oni":{"baseUrl":"http://mine","api":"openai-completions","apiKey":"k","models":[{"id":"m"}]}}}`, true, true, "", `"oni":{"baseUrl":"http://mine","api":"openai-completions","apiKey":"k","models":[{"id":"m"}]}`},
	{"codex profile key", "codex", ".codex/oni.config.toml", "model = \"mine\" # kept\n", true, false, "own model", ""},
	{"omp provider", "omp", ".omp/agent/models.yml", "providers:\n    oni:\n        baseUrl: http://mine\n", true, false, "own providers.oni", ""},
	{"hermes provider", "hermes", ".hermes/config.yaml", "providers:\n  oni: # mine\n    base_url: http://mine\n", true, false, "own providers.oni", ""},
	{"claude hook", "claude", ".claude/settings.json", `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"my-hook"}]}]}}`, false, false, "", ""},
	{"codex hook", "codex", ".codex/hooks.json", "{\"hooks\": {\"UserPromptSubmit\": [\n  {\"hooks\": [{\"type\": \"command\", \"command\": \"my-hook\"}]}\n]}}\n", false, false, "", ""},
}

func TestAPersonsOwnEntryIsNeverOnisWithoutAReceipt(t *testing.T) {
	for _, c := range ownEntries {
		t.Run(c.name, func(t *testing.T) {
			home := harnesstest.Home(t)
			writeFiles(t, home, map[string]string{c.rel: c.content})
			before := snapshot(t, home)
			rec := builtin(t, c.id)
			d := DriverFor(rec)
			if s := d.WireState(rec, home); s != wire.WireOff {
				t.Fatalf("wire state %q for a value Oni never wrote", s)
			}
			if h := statusOf(t, c.id); strings.Contains(h.Note, "by hand") {
				t.Fatalf("note %q", h.Note)
			}
			if _, err := d.Unwire(rec, home); err != nil {
				t.Fatalf("unwire of a value Oni never wrote: %v", err)
			}
			sameTree(t, "unwire", snapshot(t, home), before)
			mustConnect(t, c.id)
			if err := Disconnect(c.id, Deps{}); err != nil {
				t.Fatalf("disconnect: %v", err)
			}
			sameTree(t, "connect, disconnect", snapshot(t, home), before)
			if h := statusOf(t, c.id); h.Connected != wire.ConnectedNo || len(h.Files) != 0 {
				t.Fatalf("still connected: %q %v", h.Connected, h.Files)
			}
		})
	}
}

func TestWiringOverAPersonsOwnEntry(t *testing.T) {
	for _, c := range ownEntries {
		if !c.gate {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			home := harnesstest.Home(t)
			writeFiles(t, home, map[string]string{c.rel: c.content})
			before := snapshot(t, home)
			rec := builtin(t, c.id)
			d := DriverFor(rec)
			gate := newFakeGate()
			err := Connect(c.id, gate.deps())
			if !c.wires {
				if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), c.refusal) || !strings.Contains(err.Error(), "connect again") {
					t.Fatalf("refusal %v", err)
				}
				if got, _ := os.ReadFile(filepath.Join(home, c.rel)); string(got) != c.content {
					t.Fatalf("refused but changed: %s", got)
				}
				if s := d.WireState(rec, home); s != wire.WireOff {
					t.Fatalf("wire state %q", s)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if s := d.WireState(rec, home); s != wire.WireOn {
					t.Fatalf("wire state %q", s)
				}
				if _, err := UnwireAll(); err != nil {
					t.Fatal(err)
				}
				// The prompt hook stays until disconnect; the person's value is
				// back exactly as they spelled it.
				got, _ := os.ReadFile(filepath.Join(home, c.rel))
				if strings.Contains(string(got), "/s/oni-") || !strings.Contains(string(got), c.spelled) {
					t.Fatalf("unwire did not give the person's value back:\n%s", got)
				}
				if err := WireAll(gate.deps()); err != nil {
					t.Fatal(err)
				}
			}
			if err := Disconnect(c.id, gate.deps()); err != nil {
				t.Fatalf("disconnect: %v", err)
			}
			sameTree(t, "wire over, disconnect", snapshot(t, home), before)
		})
	}
}

func TestAPersonsValueComesBackAfterTheirOwnEdit(t *testing.T) {
	for _, c := range ownEntries {
		if !c.wires {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			home := harnesstest.Home(t)
			writeFiles(t, home, map[string]string{c.rel: c.content})
			if err := Connect(c.id, newFakeGate().deps()); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, c.rel)
			during, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, userEdit(during), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Disconnect(c.id, Deps{}); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != string(userEdit([]byte(c.content))) {
				t.Fatalf("got\n%s\nwant the person's value with their edit", got)
			}
		})
	}
}

func TestDisconnectRemovesOnisFilesWhenUnwireFails(t *testing.T) {
	home := harnesstest.Home(t)
	if err := Connect("claude", newFakeGate().deps()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".claude", "settings.json")
	data, _ := os.ReadFile(path)
	edited := strings.Replace(string(data), "/s/oni-", "/s/hand-", 1)
	if edited == string(data) {
		t.Fatalf("fixture did not apply: %s", data)
	}
	if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	err := Disconnect("claude", Deps{})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("an edited Gate entry was not reported: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "ryoku-oni", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatal("Oni's skill was left behind")
	}
	got, _ := os.ReadFile(path)
	if strings.Contains(string(got), "harness-hook") || !strings.Contains(string(got), "/s/hand-") {
		t.Fatalf("hook kept or the edited entry lost:\n%s", got)
	}
}
