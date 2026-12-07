package doctor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

type oniLayoutHome struct {
	home, shell, state, bin string
}

func newOniLayoutHome(t *testing.T) oniLayoutHome {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("HERMES_HOME", "")
	h := oniLayoutHome{
		home:  home,
		shell: filepath.Join(home, ".config", "ryoku", "shell.json"),
		state: filepath.Join(home, ".local", "state", "ryoku", "oni"),
		bin:   filepath.Join(home, ".local", "bin"),
	}
	for _, dir := range []string{filepath.Dir(h.shell), h.bin} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func writeOniFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func readOniFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readOniHistory(t *testing.T, path string) []string {
	t.Helper()
	var list []string
	if err := json.Unmarshal(readOniFile(t, path), &list); err != nil {
		t.Fatalf("history.json does not parse as a list of strings: %v", err)
	}
	return list
}

func wantStatus(t *testing.T, label string, res recResult, want recStatus) {
	t.Helper()
	if res.status != want {
		t.Fatalf("%s: status %v (%s), want %v", label, res.status, res.detail, want)
	}
}

// fakeRyoni puts a ryoni on PATH that logs each call and then runs script,
// which stands in for what onid's refresh does to the files.
func fakeRyoni(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	body := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> %q\n%s\n", log, script)
	writeOniFile(t, filepath.Join(dir, "ryoni"), body, 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func ryoniCalls(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

const staleOmpSkill = "<!-- ryoku-oni integration 1 -->\nSend the request to `ryoku-oni context` first.\n"

func ompSkillPath(h oniLayoutHome) string {
	return filepath.Join(h.home, ".omp", "agent", "skills", "ryoku-oni", "SKILL.md")
}

const ompHarnesses = `[{"id":"omp","name":"omp","command":"omp","skillDir":".omp/agent/skills","hookFile":".omp/agent/extensions/ryoku-oni.ts"}]`

// The bar's history moves to history.json in onid's exact shape and limits,
// the retired keys leave shell.json while every other key survives, and the
// second run finds nothing to do.
func TestOniLayoutMovesHistory(t *testing.T) {
	h := newOniLayoutHome(t)
	var history []any
	history = append(history, "  newest  ", "newest", 7, "", strings.Repeat("é", 1500))
	for i := range 30 {
		history = append(history, fmt.Sprintf("ask %d", i))
	}
	seed, _ := json.Marshal(map[string]any{
		"oni":   map[string]any{"on": true, "harness": "omp", "history": history, "screenAssistant": true, "voiceCommand": false},
		"theme": map[string]any{"theme": "Default"},
	})
	writeOniFile(t, h.shell, string(seed), 0o640)

	wantStatus(t, "fix", reconcileOniLayout(false), recFixed)

	path := filepath.Join(h.state, "history.json")
	list := readOniHistory(t, path)
	if len(list) != oniHistoryLen {
		t.Fatalf("history holds %d entries, want %d: %q", len(list), oniHistoryLen, list)
	}
	if list[0] != "newest" || list[2] != "ask 0" || list[len(list)-1] != "ask 17" {
		t.Fatalf("history lost its order or kept a repeat: %q", list)
	}
	if len(list[1]) > oniHistoryBytes || !strings.HasPrefix(strings.Repeat("é", 1500), list[1]) || !utf8.ValidString(list[1]) {
		t.Fatalf("a long entry was not cut on a character boundary within %d bytes: %d bytes", oniHistoryBytes, len(list[1]))
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("history.json mode %v (%v), want 0600", info.Mode().Perm(), err)
	}
	if info, err := os.Stat(h.state); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("state folder mode %v (%v), want 0700", info.Mode().Perm(), err)
	}

	var cfg struct {
		Oni   map[string]json.RawMessage `json:"oni"`
		Theme map[string]string          `json:"theme"`
	}
	if err := json.Unmarshal(readOniFile(t, h.shell), &cfg); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Oni["history"]; ok {
		t.Error("oni.history is still in shell.json")
	}
	if _, ok := cfg.Oni["screenAssistant"]; ok {
		t.Error("oni.screenAssistant is still in shell.json")
	}
	if _, ok := cfg.Oni["voiceCommand"]; ok {
		t.Error("oni.voiceCommand is still in shell.json")
	}
	if string(cfg.Oni["on"]) != "true" || string(cfg.Oni["harness"]) != `"omp"` || cfg.Theme["theme"] != "Default" {
		t.Errorf("unrelated settings were lost: %s", readOniFile(t, h.shell))
	}
	if info, _ := os.Stat(h.shell); info.Mode().Perm() != 0o640 {
		t.Errorf("shell.json mode became %v, want its own 0640", info.Mode().Perm())
	}

	shellBefore, historyBefore := readOniFile(t, h.shell), readOniFile(t, path)
	wantStatus(t, "second run", reconcileOniLayout(false), recOK)
	if !bytes.Equal(readOniFile(t, h.shell), shellBefore) || !bytes.Equal(readOniFile(t, path), historyBefore) {
		t.Fatal("the second run rewrote a converged box")
	}
}

// A history.json onid already wrote wins over the bar's old copy, which is
// still dropped from shell.json.
func TestOniLayoutKeepsExistingHistory(t *testing.T) {
	h := newOniLayoutHome(t)
	writeOniFile(t, h.shell, `{"oni":{"history":["old"]}}`, 0o644)
	path := filepath.Join(h.state, "history.json")
	writeOniFile(t, path, `["kept"]`, 0o600)

	wantStatus(t, "fix", reconcileOniLayout(false), recFixed)
	if got := readOniHistory(t, path); len(got) != 1 || got[0] != "kept" {
		t.Fatalf("an existing history.json was overwritten: %q", got)
	}
	if strings.Contains(string(readOniFile(t, h.shell)), "history") {
		t.Fatalf("oni.history is still in shell.json: %s", readOniFile(t, h.shell))
	}
}

// A shell.json that does not parse is never rewritten and gets no history
// file made from it; the doctor says so.
func TestOniLayoutLeavesBrokenShellJSON(t *testing.T) {
	h := newOniLayoutHome(t)
	broken := `{"oni":{"history":["a"],` + "\n"
	writeOniFile(t, h.shell, broken, 0o644)

	wantStatus(t, "fix", reconcileOniLayout(false), recWarn)
	if got := readOniFile(t, h.shell); string(got) != broken {
		t.Fatalf("a broken shell.json was rewritten:\n%s", got)
	}
	if _, err := os.Lstat(filepath.Join(h.state, "history.json")); err == nil {
		t.Fatal("history.json was made from a broken shell.json")
	}
}

// The state folder and the request log lose what others could read; a mode
// already tighter than required is left as it is.
func TestOniLayoutTightensModes(t *testing.T) {
	h := newOniLayoutHome(t)
	log := filepath.Join(h.state, "requests.jsonl")
	writeOniFile(t, log, "{}\n", 0o644)
	if err := os.Chmod(h.state, 0o755); err != nil {
		t.Fatal(err)
	}
	strict := filepath.Join(h.state, "history.json")
	writeOniFile(t, strict, "[]\n", 0o400)

	wantStatus(t, "fix", reconcileOniLayout(false), recFixed)
	for path, want := range map[string]os.FileMode{h.state: 0o700, log: 0o600, strict: 0o400} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s mode %v (%v), want %v", path, info.Mode().Perm(), err, want)
		}
	}
	wantStatus(t, "second run", reconcileOniLayout(false), recOK)
}

// Integrations that still call ryoku-oni are handed to ryoni once; once they
// call ryoni nothing runs again.
func TestOniLayoutRefreshesStaleIntegrations(t *testing.T) {
	h := newOniLayoutHome(t)
	writeOniFile(t, h.shell, `{"oni":{"on":true,"harnesses":`+ompHarnesses+`}}`, 0o644)
	skill := ompSkillPath(h)
	writeOniFile(t, skill, staleOmpSkill, 0o600)
	writeOniFile(t, skill+".ryoku-receipt", "digest", 0o600)
	calls := fakeRyoni(t, fmt.Sprintf("sed -i 's/ryoku-oni context/ryoni context/' %q", skill))

	wantStatus(t, "fix", reconcileOniLayout(false), recFixed)
	if got := ryoniCalls(t, calls); len(got) != 1 || got[0] != "harness refresh" {
		t.Fatalf("ryoni calls %q, want one harness refresh", got)
	}
	wantStatus(t, "second run", reconcileOniLayout(false), recOK)
	if got := ryoniCalls(t, calls); len(got) != 1 {
		t.Fatalf("ryoni ran again on current integrations: %q", got)
	}
}

// Claude Code's prompt hook lives in its own settings.json; an old entry
// there is enough to need a refresh.
func TestOniLayoutSeesLegacyClaudeHookEntry(t *testing.T) {
	h := newOniLayoutHome(t)
	writeOniFile(t, h.shell, `{"oni":{"on":true,"harnesses":[{"id":"claude","command":"claude","skillDir":".claude/skills"}]}}`, 0o644)
	writeOniFile(t, filepath.Join(h.home, ".claude", "settings.json"),
		`{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"ryoku-oni harness-hook claude"}]}]}}`, 0o600)
	calls := fakeRyoni(t, "")

	wantStatus(t, "fix", reconcileOniLayout(false), recFixed)
	if got := ryoniCalls(t, calls); len(got) != 1 {
		t.Fatalf("ryoni calls %q, want one refresh for the old hook entry", got)
	}
}

// A refused refresh is reported with ryoni's own reason and nothing is
// rewritten by hand.
func TestOniLayoutReportsFailedRefresh(t *testing.T) {
	h := newOniLayoutHome(t)
	writeOniFile(t, h.shell, `{"oni":{"on":true,"harnesses":`+ompHarnesses+`}}`, 0o644)
	skill := ompSkillPath(h)
	writeOniFile(t, skill, staleOmpSkill, 0o600)
	writeOniFile(t, skill+".ryoku-receipt", "digest", 0o600)
	fakeRyoni(t, "echo 'ryoni: omp changed its own skill file, so Oni leaves it alone.' >&2\nexit 1")

	res := reconcileOniLayout(false)
	wantStatus(t, "fix", res, recFailed)
	if !strings.Contains(res.detail, "omp changed its own skill file") {
		t.Fatalf("the finding does not carry ryoni's reason: %s", res.detail)
	}
	if got := readOniFile(t, skill); string(got) != staleOmpSkill {
		t.Fatalf("the skill was rewritten by hand:\n%s", got)
	}
}

// Without ryoni, or with Oni off, or with a copy the user made (no receipt),
// nothing runs and nothing is reported.
func TestOniLayoutSkipsRefreshQuietly(t *testing.T) {
	for _, c := range []struct {
		name, shell string
		ryoni       bool
		receipt     bool
	}{
		{"no ryoni", `{"oni":{"on":true,"harnesses":` + ompHarnesses + `}}`, false, true},
		{"oni off", `{"oni":{"on":false,"harnesses":` + ompHarnesses + `}}`, true, true},
		{"user copy", `{"oni":{"on":true,"harnesses":` + ompHarnesses + `}}`, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newOniLayoutHome(t)
			writeOniFile(t, h.shell, c.shell, 0o644)
			writeOniFile(t, ompSkillPath(h), staleOmpSkill, 0o600)
			if c.receipt {
				writeOniFile(t, ompSkillPath(h)+".ryoku-receipt", "digest", 0o600)
			}
			calls := filepath.Join(t.TempDir(), "calls")
			if c.ryoni {
				calls = fakeRyoni(t, "")
			}
			wantStatus(t, "run", reconcileOniLayout(false), recOK)
			if got := ryoniCalls(t, calls); len(got) != 0 {
				t.Fatalf("ryoni ran: %q", got)
			}
		})
	}
}

// The retired ryoku-oni binaries leave ~/.local/bin; their replacements stay.
func TestOniLayoutRemovesRetiredBinaries(t *testing.T) {
	h := newOniLayoutHome(t)
	for _, name := range []string{"ryoku-oni", "ryoku-oni-pointer", "ryoni", "onid-keyboard"} {
		writeOniFile(t, filepath.Join(h.bin, name), "#!/bin/sh\n", 0o755)
	}
	if err := os.Symlink("/nowhere", filepath.Join(h.bin, "ryoku-oni-keyboard")); err != nil {
		t.Fatal(err)
	}

	wantStatus(t, "fix", reconcileOniLayout(false), recFixed)
	for _, name := range oniRetiredBinaries {
		if _, err := os.Lstat(filepath.Join(h.bin, name)); err == nil {
			t.Errorf("%s is still in ~/.local/bin", name)
		}
	}
	for _, name := range []string{"ryoni", "onid-keyboard"} {
		if _, err := os.Lstat(filepath.Join(h.bin, name)); err != nil {
			t.Errorf("%s was removed: %v", name, err)
		}
	}
	wantStatus(t, "second run", reconcileOniLayout(false), recOK)
}

// Check-only reports every step and changes nothing at all.
func TestOniLayoutCheckOnlyChangesNothing(t *testing.T) {
	h := newOniLayoutHome(t)
	shell := `{"oni":{"on":true,"history":["a"],"screenAssistant":false,"voiceCommand":true,"harnesses":` + ompHarnesses + `}}`
	writeOniFile(t, h.shell, shell, 0o644)
	log := filepath.Join(h.state, "requests.jsonl")
	writeOniFile(t, log, "{}\n", 0o644)
	if err := os.Chmod(h.state, 0o755); err != nil {
		t.Fatal(err)
	}
	writeOniFile(t, ompSkillPath(h), staleOmpSkill, 0o600)
	writeOniFile(t, ompSkillPath(h)+".ryoku-receipt", "digest", 0o600)
	residue := filepath.Join(h.bin, "ryoku-oni")
	writeOniFile(t, residue, "#!/bin/sh\n", 0o755)
	calls := fakeRyoni(t, "")

	res := reconcileOniLayout(true)
	wantStatus(t, "check-only", res, recWouldFix)
	for _, want := range []string{"history", "screenAssistant", "voiceCommand", "requests.jsonl", "ryoni", residue} {
		if !strings.Contains(res.detail, want) {
			t.Errorf("check-only report does not mention %q: %s", want, res.detail)
		}
	}
	if got := readOniFile(t, h.shell); string(got) != shell {
		t.Fatalf("check-only rewrote shell.json:\n%s", got)
	}
	if _, err := os.Lstat(h.shell + ".lock"); err == nil {
		t.Error("check-only created the settings lock")
	}
	if _, err := os.Lstat(filepath.Join(h.state, "history.json")); err == nil {
		t.Error("check-only wrote history.json")
	}
	for path, want := range map[string]os.FileMode{h.state: 0o755, log: 0o644} {
		if info, _ := os.Stat(path); info.Mode().Perm() != want {
			t.Errorf("check-only changed %s to %v", path, info.Mode().Perm())
		}
	}
	if _, err := os.Lstat(residue); err != nil {
		t.Error("check-only removed a retired binary")
	}
	if got := ryoniCalls(t, calls); len(got) != 0 {
		t.Errorf("check-only ran ryoni: %q", got)
	}
}
