package harness

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/wire"
)

var testGate = Endpoint{URL: "http://127.0.0.1:4102", Token: "oni-AAAABBBBCCCCDDDDEEEEFFFFGGGGHHHH", Routes: []string{"auto", "fast"}, Favourites: []string{"anthropic/claude-x"}}

// wiringCases are config files as people write them: missing, with
// comments and their own providers, with CRLF line endings.
var wiringCases = map[string]map[string]string{
	"claude": {
		"absent":   "",
		"settings": "{\n    \"env\": {\n        \"KEEP\": \"1\"\n    },\n    \"theme\": \"dark\"\n}\n",
		"crlf":     "{\r\n  \"theme\": \"dark\"\r\n}\r\n",
	},
	"codex": {
		"absent":  "",
		"profile": "# my profile\nmodel_reasoning_effort = \"high\"\n\n[tools]\nweb_search = true\n",
		"crlf":    "# mine\r\nmodel_verbosity = \"low\"\r\n",
	},
	"omp": {
		"absent":    "",
		"providers": "# my models\nproviders:\n    ollama:\n        baseUrl: http://localhost:11434/v1\n        api: openai-completions\n# trailing note\nequivalence: {}\n",
		"none":      "equivalence:\n  sonnet: [anthropic/sonnet]\n",
		"crlf":      "providers:\r\n  local:\r\n    baseUrl: http://localhost:8080/v1\r\n",
		"no-eol":    "theme: x",
	},
	"pi": {
		"absent":    "",
		"providers": "{\n  \"providers\": {\n    \"ollama\": {\"baseUrl\": \"http://localhost:11434/v1\", \"api\": \"openai-completions\", \"apiKey\": \"ollama\", \"models\": [{\"id\": \"qwen\"}]}\n  }\n}\n",
		"crlf":      "{\r\n  \"providers\": {}\r\n}\r\n",
	},
	"hermes": {
		"absent":    "",
		"providers": "model:\n  provider: nous\n  default: hermes-4 # pinned\nproviders:\n  local:\n    base_url: http://localhost:8080/v1\n    models:\n      - qwen\nplugins:\n  enabled: [other]\n",
		"none":      "model:\n  default: hermes-4\n",
		"crlf":      "providers:\r\n  local:\r\n    api: http://localhost:8080/v1\r\n",
	},
}

func gateFileOf(t *testing.T, rec Record, home string) string {
	t.Helper()
	gfs := gateFilesFor[rec.driverName()](rec, home)
	if len(gfs) != 1 {
		t.Fatalf("%s has %d Gate files", rec.ID, len(gfs))
	}
	return gfs[0].path
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// parsed asks Python to read the wired file and report the oni provider's
// base URL, the strictest check of the syntax available here.
func parsed(t *testing.T, driver, path string) string {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		return ""
	}
	program := map[string]string{
		"claude": `import json,sys; print(json.load(open(sys.argv[1]))["env"]["ANTHROPIC_BASE_URL"])`,
		"pi":     `import json,sys; print(json.load(open(sys.argv[1]))["providers"]["oni"]["baseUrl"])`,
		"codex":  `import tomllib,sys; d=tomllib.load(open(sys.argv[1],"rb")); assert d["model_provider"]=="oni"; print(d["model_providers"]["oni"]["base_url"])`,
		"omp":    `import yaml,sys; print(yaml.safe_load(open(sys.argv[1]))["providers"]["oni"]["baseUrl"])`,
		"hermes": `import yaml,sys; print(yaml.safe_load(open(sys.argv[1]))["providers"]["oni"]["base_url"])`,
	}[driver]
	out, err := exec.Command(python, "-c", program, path).CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "ModuleNotFoundError") {
			return ""
		}
		t.Fatalf("%s does not parse after wiring: %v\n%s", path, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestWireThenUnwireRestoresEveryByte(t *testing.T) {
	for id, cases := range wiringCases {
		for name, original := range cases {
			t.Run(id+"/"+name, func(t *testing.T) {
				home := harnesstest.Home(t)
				rec := builtin(t, id)
				d := DriverFor(rec)
				path := gateFileOf(t, rec, home)
				if original != "" {
					if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(original), 0640); err != nil {
						t.Fatal(err)
					}
				}
				before := listDir(t, filepath.Dir(path))
				changes, err := d.Wire(rec, home, testGate)
				if err != nil || len(changes) != 1 {
					t.Fatalf("wire: %v %v", changes, err)
				}
				wired, err := os.ReadFile(path)
				if err != nil || !bytes.Contains(wired, []byte("/s/"+testGate.Token)) {
					t.Fatalf("wiring missing: %s %v", wired, err)
				}
				if original != "" {
					if info, _ := os.Stat(path); info.Mode().Perm() != 0640 {
						t.Fatalf("mode changed to %v", info.Mode())
					}
				}
				if url := parsed(t, id, path); url != "" && !strings.HasPrefix(url, "http://127.0.0.1:4102/s/"+testGate.Token) {
					t.Fatalf("parsed base URL %q", url)
				}
				if s := d.WireState(rec, home); s != wire.WireOn {
					t.Fatalf("state %q", s)
				}
				if tok := currentToken(rec, home); tok != testGate.Token {
					t.Fatalf("token read back as %q", tok)
				}
				old := time.Now().Add(-time.Hour)
				_ = os.Chtimes(path, old, old)
				changes, err = d.Wire(rec, home, testGate)
				if err != nil || changes[0].Action != ChangeUnchanged {
					t.Fatalf("second wire: %v %v", changes, err)
				}
				again, _ := os.ReadFile(path)
				if info, _ := os.Stat(path); !bytes.Equal(again, wired) || !info.ModTime().Equal(old) {
					t.Fatal("second wire wrote the file")
				}
				if _, err := d.Unwire(rec, home); err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(path)
				if original == "" {
					if !os.IsNotExist(err) {
						t.Fatalf("an absent file came back as %q", got)
					}
				} else if string(got) != original {
					t.Fatalf("unwire left\n%q\nwant\n%q", got, original)
				}
				if after := listDir(t, filepath.Dir(path)); !slices.Equal(before, after) {
					t.Fatalf("files left behind: %v, was %v", after, before)
				}
				if s := d.WireState(rec, home); s != wire.WireOff {
					t.Fatalf("state after unwire %q", s)
				}
			})
		}
	}
}

func TestRewireFollowsRouteChangesAndKeepsUserEdits(t *testing.T) {
	for _, id := range []string{"claude", "codex", "omp", "pi", "hermes"} {
		t.Run(id, func(t *testing.T) {
			home := harnesstest.Home(t)
			rec := builtin(t, id)
			d := DriverFor(rec)
			path := gateFileOf(t, rec, home)
			if original := wiringCases[id]["providers"]; original != "" {
				_ = os.MkdirAll(filepath.Dir(path), 0700)
				_ = os.WriteFile(path, []byte(original), 0600)
			}
			if _, err := d.Wire(rec, home, testGate); err != nil {
				t.Fatal(err)
			}
			changed := testGate
			changed.Routes = []string{"smart"}
			if _, err := d.Wire(rec, home, changed); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			if id != "claude" && (!bytes.Contains(data, []byte("oni/smart")) || bytes.Contains(data, []byte("oni/fast"))) {
				t.Fatalf("routes not refreshed: %s", data)
			}
			// The user edits another part of the file after Oni wrote it.
			edit := map[string][2]string{
				"claude": {"\"env\": {", "\"user\": true,\n  \"env\": {"},
				"pi":     {"\"providers\": {", "\"user\": true,\n  \"providers\": {"},
			}[id]
			if edit[0] != "" {
				data = bytes.Replace(data, []byte(edit[0]), []byte(edit[1]), 1)
			} else {
				data = append(data, []byte("# user line\n")...)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := d.Unwire(rec, home); err != nil {
				t.Fatal(err)
			}
			left, _ := os.ReadFile(path)
			if bytes.Contains(left, []byte(testGate.Token)) || bytes.Contains(left, []byte(markerBegin)) {
				t.Fatalf("Oni's part survived: %s", left)
			}
			if !bytes.Contains(left, []byte("user")) {
				t.Fatalf("the user's edit was lost: %s", left)
			}
		})
	}
}

func TestHandEditedWiringIsAConflict(t *testing.T) {
	for _, id := range []string{"claude", "codex", "omp", "pi", "hermes"} {
		t.Run(id, func(t *testing.T) {
			home := harnesstest.Home(t)
			rec := builtin(t, id)
			d := DriverFor(rec)
			path := gateFileOf(t, rec, home)
			if _, err := d.Wire(rec, home, testGate); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			edited := bytes.Replace(data, []byte("127.0.0.1:4102"), []byte("127.0.0.1:9999"), 1)
			if err := os.WriteFile(path, edited, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := d.Unwire(rec, home); !errors.Is(err, ErrConflict) {
				t.Fatalf("unwire of an edited part: %v", err)
			}
			if _, err := d.Wire(rec, home, testGate); !errors.Is(err, ErrConflict) {
				t.Fatalf("wire over an edited part: %v", err)
			}
			if got, _ := os.ReadFile(path); !bytes.Equal(got, edited) {
				t.Fatal("an edited file was written")
			}
			if s := d.WireState(rec, home); s != wire.WireConflict {
				t.Fatalf("state %q", s)
			}
		})
	}
}

// The text formats keep Oni's part between markers and cannot hold a
// person's entry aside, so they refuse with a sentence naming the entry.
// The JSON keys wire over the person's value; see roundtrip_test.go.
func TestWiringRefusesForeignEntriesAndSymlinks(t *testing.T) {
	foreign := map[string][2]string{
		"claude": {`{"env":{"ANTHROPIC_BASE_URL":"https://proxy.example"}}`},
		"codex":  {"model = \"gpt-5\"\n", "own model, which Oni does not write over; rename or remove model there"},
		"omp":    {"providers:\n  oni:\n    baseUrl: http://elsewhere\n", "own providers.oni"},
		"pi":     {`{"providers":{"oni":{"baseUrl":"http://elsewhere"}}}`},
		"hermes": {"providers:\n  oni: {api: http://x}\n", "own providers.oni"},
	}
	for id, c := range foreign {
		content := c[0]
		t.Run(id, func(t *testing.T) {
			home := harnesstest.Home(t)
			rec := builtin(t, id)
			d := DriverFor(rec)
			path := gateFileOf(t, rec, home)
			_ = os.MkdirAll(filepath.Dir(path), 0700)
			if err := os.WriteFile(path, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			if c[1] != "" {
				_, err := d.Wire(rec, home, testGate)
				if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), c[1]) {
					t.Fatalf("wired over someone else's entry: %v", err)
				}
				if got, _ := os.ReadFile(path); string(got) != content {
					t.Fatal("file changed")
				}
				if s := d.WireState(rec, home); s != wire.WireOff {
					t.Fatalf("state %q for a file Oni never wrote", s)
				}
			}
			target := filepath.Join(home, "elsewhere")
			if err := os.Rename(path, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			if _, err := d.Wire(rec, home, testGate); err == nil {
				t.Fatal("wired through a symlink")
			}
			if got, _ := os.ReadFile(target); string(got) != content {
				t.Fatal("symlink target changed")
			}
			if names := listDir(t, filepath.Dir(path)); len(names) != 1 {
				t.Fatalf("files left beside the link: %v", names)
			}
		})
	}
}

func TestSecondRecordWithOmpDriverIsWiredLikeOmp(t *testing.T) {
	home := harnesstest.Home(t)
	work := Record{ID: "omp-work", Name: "omp work", Command: "omp", Driver: DriverOmp, AcpArgs: []string{"acp"}, SkillDir: ".omp-work/agent/skills"}
	if _, err := Add(work); err != nil {
		t.Fatal(err)
	}
	if _, err := DriverFor(builtin(t, "omp")).Wire(builtin(t, "omp"), home, testGate); err != nil {
		t.Fatal(err)
	}
	other := testGate
	other.Token = "oni-ZZZZYYYYXXXXWWWWVVVVUUUUTTTTSSSS"
	if _, err := DriverFor(work).Wire(work, home, other); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".omp-work", "agent", "models.yml"))
	if err != nil || !bytes.Contains(data, []byte(other.Token)) || !bytes.Contains(data, []byte("api: openai-completions")) {
		t.Fatalf("second omp not wired like omp: %s %v", data, err)
	}
	if first, _ := os.ReadFile(filepath.Join(home, ".omp", "agent", "models.yml")); !bytes.Contains(first, []byte(testGate.Token)) {
		t.Fatal("the first omp lost its wiring")
	}
	// Two records sharing one file: the second may not take the first's entry.
	shared := Record{ID: "omp-alias", Command: "omp", Driver: DriverOmp}
	if _, err := DriverFor(shared).Wire(shared, home, other); !errors.Is(err, ErrConflict) {
		t.Fatalf("a second record took over the first's wiring: %v", err)
	}
}

func TestUnwireAllNeedsOnlyRecordsAndReceipts(t *testing.T) {
	home := harnesstest.Home(t)
	originals := map[string]string{}
	for _, id := range []string{"claude", "codex", "omp", "pi", "hermes"} {
		rec := builtin(t, id)
		path := gateFileOf(t, rec, home)
		if c := wiringCases[id]["providers"]; c != "" {
			_ = os.MkdirAll(filepath.Dir(path), 0700)
			_ = os.WriteFile(path, []byte(c), 0600)
			originals[path] = c
		} else {
			originals[path] = ""
		}
		if _, err := DriverFor(rec).Wire(rec, home, testGate); err != nil {
			t.Fatal(err)
		}
	}
	// The desktop settings are unreadable, as they may be when Oni retires.
	if err := os.MkdirAll(filepath.Dir(shellJSON(home)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shellJSON(home), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	changes, err := UnwireAll()
	if err != nil || len(changes) != 5 {
		t.Fatalf("unwire all: %v %v", changes, err)
	}
	for path, want := range originals {
		got, err := os.ReadFile(path)
		if want == "" && !os.IsNotExist(err) || want != "" && string(got) != want {
			t.Errorf("%s not restored: %q %v", path, got, err)
		}
	}
	if got, _ := os.ReadFile(shellJSON(home)); string(got) != "{broken" {
		t.Fatal("the unreadable settings were overwritten")
	}
}

// Codex's durable profile asks for Codex's own sign-in exactly when its
// Gate client passes it through, and unwiring still restores every byte.
func TestCodexProfileFollowsPassthrough(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is needed to read TOML")
	}
	const check = `import tomllib,sys; p=tomllib.load(open(sys.argv[1],"rb"))["model_providers"]["oni"]; print(p["name"], p.get("requires_openai_auth", "absent"))`
	for _, pass := range []bool{false, true} {
		home := harnesstest.Home(t)
		rec := builtin(t, "codex")
		path := gateFileOf(t, rec, home)
		g := testGate
		g.Passthrough = pass
		if _, err := DriverFor(rec).Wire(rec, home, g); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(python, "-c", check, path).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		want := "Oni absent"
		if pass {
			want = "Oni True"
		}
		if got := strings.TrimSpace(string(out)); got != want {
			t.Fatalf("pass-through %v: provider reads %q, want %q", pass, got, want)
		}
		if _, err := DriverFor(rec).Unwire(rec, home); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("pass-through %v: unwire left the profile: %v", pass, err)
		}
	}
}
