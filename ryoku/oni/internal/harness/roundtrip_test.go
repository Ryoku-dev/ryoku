package harness

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// odd are config files with valid but unusual layout, the file each driver
// edits on connect or Gate wiring, as a person might have written it.
var odd = map[string]map[string]string{
	"claude": {".claude/settings.json": `{"env": {"MY_FLAG": "1"},   "theme":"dark" ,"hooks":{"Stop":[ ]}}`},
	"codex":  {".codex/hooks.json": "{ \"hooks\" : {\n\t\"UserPromptSubmit\" : [ ]\n} }\n", ".codex/config.toml": "model = \"gpt-5\" # mine\n"},
	"omp":    {".omp/agent/models.yml": "# models\r\nproviders:   # mine\r\n    local:\r\n        baseUrl: http://localhost:1/v1\r\n"},
	"pi":     {".pi/agent/models.json": `{"providers":{"a":{"baseUrl":"http://x","api":"openai-completions","apiKey":"k","models":[{"id":"m"}]}},"z" : 1e3}`},
	"hermes": {".hermes/config.yaml": "model: {default: qwen}\nproviders:\n  local:\n    base_url: http://localhost:1/v1   # mine\nplugins:\n  enabled: [other]"},
}

// edited is the file a person changes between connect and disconnect.
var edited = map[string]string{
	"claude": ".claude/settings.json",
	"codex":  ".codex/hooks.json",
	"omp":    ".omp/agent/models.yml",
	"pi":     ".pi/agent/models.json",
	"hermes": ".hermes/config.yaml",
}

func userEdit(b []byte) []byte {
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) {
		i := bytes.IndexByte(b, '{')
		return slices.Concat(b[:i+1], []byte(`"user": 1, `), b[i+1:])
	}
	return append([]byte("# user line\n"), b...)
}

// snapshot is every file and folder in a harness's part of the home: the
// test's own folders and Oni's XDG folders are left out.
func snapshot(t *testing.T, home string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(home, path)
		top, _, _ := strings.Cut(rel, string(filepath.Separator))
		if rel == "." {
			return nil
		}
		if slices.Contains([]string{"bin", "config", "state", "data", "cache"}, top) {
			return fs.SkipDir
		}
		if d.IsDir() {
			out[rel] = "dir"
			return nil
		}
		b, err := os.ReadFile(path)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func writeFiles(t *testing.T, home string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func sameTree(t *testing.T, step string, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s: %s is\n%q\nwant\n%q", step, k, got[k], v)
			}
		}
		for k := range got {
			if _, ok := want[k]; !ok {
				t.Errorf("%s: %s left behind", step, k)
			}
		}
	}
}

func TestConnectAndWiringGiveEveryByteBack(t *testing.T) {
	sequences := map[string]func(t *testing.T, id string, gate *fakeGate){
		"connect, disconnect": func(t *testing.T, id string, _ *fakeGate) {
			mustConnect(t, id)
			if err := Disconnect(id, Deps{}); err != nil {
				t.Fatal(err)
			}
		},
		"connect, wire, unwire, disconnect": func(t *testing.T, id string, gate *fakeGate) {
			mustConnect(t, id)
			if err := WireAll(gate.deps()); err != nil {
				t.Fatal(err)
			}
			if _, err := UnwireAll(); err != nil {
				t.Fatal(err)
			}
			if err := Disconnect(id, gate.deps()); err != nil {
				t.Fatal(err)
			}
		},
		"connect with the Gate on, disconnect": func(t *testing.T, id string, gate *fakeGate) {
			if err := Connect(id, gate.deps()); err != nil {
				t.Fatal(err)
			}
			if rec, _ := Lookup(id); !rec.Wired {
				t.Fatal("not wired")
			}
			if err := Disconnect(id, gate.deps()); err != nil {
				t.Fatal(err)
			}
		},
	}
	for id, files := range odd {
		for _, start := range []string{"existing", "absent"} {
			for name, run := range sequences {
				t.Run(id+"/"+start+"/"+name, func(t *testing.T) {
					home := harnesstest.Home(t)
					if start == "existing" {
						writeFiles(t, home, files)
					}
					before := snapshot(t, home)
					run(t, id, newFakeGate())
					sameTree(t, name, snapshot(t, home), before)
				})
			}
		}
	}
}

func TestUserEditBetweenConnectAndDisconnectSurvives(t *testing.T) {
	for id, files := range odd {
		for _, gateOn := range []bool{false, true} {
			t.Run(id+map[bool]string{false: "", true: "/wired"}[gateOn], func(t *testing.T) {
				home := harnesstest.Home(t)
				writeFiles(t, home, files)
				want := snapshot(t, home)
				rel := edited[id]
				want[rel] = string(userEdit([]byte(want[rel])))
				deps := Deps{}
				if gateOn {
					deps = newFakeGate().deps()
				}
				if err := Connect(id, deps); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(home, rel)
				during, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, userEdit(during), 0600); err != nil {
					t.Fatal(err)
				}
				if err := Disconnect(id, deps); err != nil {
					t.Fatal(err)
				}
				sameTree(t, "after the user's edit", snapshot(t, home), want)
			})
		}
	}
}

func TestConnectTouchesOnlyWhatItAdds(t *testing.T) {
	home := harnesstest.Home(t)
	writeFiles(t, home, odd["claude"])
	mustConnect(t, "claude")
	got, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if !bytes.HasPrefix(got, []byte(`{"env": {"MY_FLAG": "1"},   "theme":"dark" ,"hooks":{"Stop":[ ]`)) {
		t.Fatalf("connect rewrote the user's part: %s", got)
	}
}

func TestStatusListsInstalledFilesAndStateFolders(t *testing.T) {
	home := harnesstest.Home(t)
	h := statusOf(t, "hermes")
	if len(h.Files) != 0 || !slices.Equal(h.DefaultStateDirs, []string{"~/.hermes"}) {
		t.Fatalf("before connect: %+v %v", h.Files, h.DefaultStateDirs)
	}
	mustConnect(t, "hermes")
	if err := os.WriteFile(filepath.Join(home, ".hermes", "plugins", "ryoku-oni", "plugin.yaml"), []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, ".hermes", "plugins", "ryoku-oni", "skill", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, f := range statusOf(t, "hermes").Files {
		states[f.Path] = f.State
	}
	want := map[string]string{
		"~/.hermes":                                  wire.FileIntact,
		"~/.hermes/plugins":                          wire.FileIntact,
		"~/.hermes/plugins/ryoku-oni":                wire.FileIntact,
		"~/.hermes/plugins/ryoku-oni/plugin.yaml":    wire.FileChanged,
		"~/.hermes/plugins/ryoku-oni/__init__.py":    wire.FileIntact,
		"~/.hermes/plugins/ryoku-oni/skill":          wire.FileIntact,
		"~/.hermes/plugins/ryoku-oni/skill/SKILL.md": wire.FileChanged,
	}
	if !maps.Equal(states, want) {
		t.Fatalf("files %v", states)
	}
}

func TestSelectKeepsTheModelOnlyWhereItIsOffered(t *testing.T) {
	home := harnesstest.Home(t)
	lister := filepath.Join(home, "bin", "list-models")
	if err := os.WriteFile(lister, []byte("#!/bin/sh\nprintf 'provider model\\nanthropic sonnet\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(Record{ID: "lister", Command: "pi", Driver: DriverPi, ModelCommand: lister, SkillDir: ".lister/agent/skills"}); err != nil {
		t.Fatal(err)
	}
	if err := SetSelection("lister", Selection{Model: "anthropic/sonnet", Provider: "anthropic", Thinking: "high"}); err != nil {
		t.Fatal(err)
	}
	out, err := models(t.Context(), "", Deps{})
	if err != nil || out.Selected != "anthropic/sonnet" || out.Provider != "anthropic" {
		t.Fatalf("models: %+v %v", out, err)
	}
	if err := Select(t.Context(), "lister", Deps{}); err != nil {
		t.Fatal(err)
	}
	if sel := ModelSettings(); sel.Model != "anthropic/sonnet" || sel.Thinking != "high" {
		t.Fatalf("an offered model was cleared: %+v", sel)
	}
	if err := Select(t.Context(), "claude", Deps{}); err != nil {
		t.Fatal(err)
	}
	if sel := ModelSettings(); sel != (Selection{}) {
		t.Fatalf("a model the harness does not offer was kept: %+v", sel)
	}
	if s, _ := Selected(); s.ID != "claude" {
		t.Fatal("not selected")
	}
}

func TestOldHomeLockGoesAndTheLockStaysInOnisState(t *testing.T) {
	home := harnesstest.Home(t)
	old := filepath.Join(home, ".ryoni-harness.lock")
	if err := os.WriteFile(old, nil, 0600); err != nil {
		t.Fatal(err)
	}
	mustConnect(t, "claude")
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatalf("the old lock in the home is still there: %v", err)
	}
	if info, err := os.Stat(filepath.Join(paths.State(), "harness.lock")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("no lock in Oni's state folder: %v", err)
	}
}
