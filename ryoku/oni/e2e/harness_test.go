package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// harnessPrograms are the real harnesses this package may run, always in a
// throwaway home and against a scripted model. Hermes is never run: its
// launcher writes into the person's real home.
var harnessPrograms = []string{"claude", "codex", "pi", "omp"}

// linkHarnesses puts the person's installed harness programs on the
// scenario's PATH, read-only.
func linkHarnesses(t *testing.T, h *home) {
	t.Helper()
	for _, name := range harnessPrograms {
		found := ""
		for _, dir := range []string{"/usr/bin", "/home/nero/.local/bin"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				found = filepath.Join(dir, name)
				break
			}
		}
		if found == "" {
			t.Fatalf("%s is not installed", name)
		}
		must(t, os.Symlink(found, filepath.Join(h.bin, name)))
	}
}

// offline is the environment every harness run gets on top of the
// scenario's: no telemetry, no update checks, and a proxy that answers
// nothing for any address but loopback.
var offline = []string{
	"DISABLE_AUTOUPDATER=1", "DISABLE_TELEMETRY=1", "DISABLE_ERROR_REPORTING=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	"HTTPS_PROXY=http://127.0.0.1:9", "HTTP_PROXY=http://127.0.0.1:9", "NO_PROXY=127.0.0.1,localhost,::1",
	"ONI_TEST_KEY=fixture-only",
}

const (
	askAnswer      = "Fixture Oni answer: Oni Fixture App is available."
	claudeGuidance = "This is Ryoku Linux. For desktop and system requests, use the Ryoku Oni skill at "
	piHook         = "For Ryoku desktop, system, browser or application requests, use the ryoku-oni skill"
	// skillDescription is the description line of Oni's skill, which omp
	// lists in its prompt instead of the file's path.
	skillDescription = "Use for Ryoku desktop, system, browser and application questions or actions with Oni."
	// claudeModel is a model name Claude Code accepts; it refuses names it
	// does not know before sending anything.
	claudeModel = "claude-sonnet-4-5"
)

// memTotal is MemTotal of this machine in bytes, as ryoni tool system memory
// must report it.
func memTotal(t *testing.T) uint64 {
	f, err := os.Open("/proc/meminfo")
	must(t, err)
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 3 && fields[0] == "MemTotal:" {
			kb, err := strconv.ParseUint(fields[1], 10, 64)
			must(t, err)
			return kb * 1024
		}
	}
	t.Fatal("no MemTotal in /proc/meminfo")
	return 0
}

// TestHarnessIntegration proves what connecting a harness gives it, with the
// real Claude Code, Codex, pi and omp each pointed straight at a scripted
// model in its own protocol: connected, the harness gets Oni's hook
// guidance and skill and its own shell tool runs ryoni context and tools;
// `ryoni ask` runs the selected harness with the local context and returns
// its answer; with Oni off the guidance is gone and ryoni refuses; once
// disconnected nothing of Oni is left, and the person's own settings and
// hooks were kept throughout.
func TestHarnessIntegration(t *testing.T) {
	h := newHome(t, map[string]any{"on": true, "fullAccess": true})
	linkHarnesses(t, h)
	model := newDriver(t)
	// Codex and omp read the scripted provider's key from ONI_TEST_KEY and
	// Claude Code finds it at ANTHROPIC_BASE_URL, as the old proofs ran
	// them; onid carries both so a shielded ask can pass them in.
	h.extraEnv = []string{"ONI_TEST_KEY=fixture-only", "ANTHROPIC_BASE_URL=" + model.URL}
	launches := filepath.Join(h.root, "launcher.log")
	browsers := filepath.Join(h.root, "browser.log")
	userHook := filepath.Join(h.root, "user-hook.log")
	writeFile(t, filepath.Join(h.bin, "gio"), fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\n", launches), 0o700)
	writeFile(t, filepath.Join(h.bin, "xdg-open"), fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\n", browsers), 0o700)
	writeFile(t, filepath.Join(h.bin, "fixture-user-hook"), fmt.Sprintf("#!/bin/sh\nprintf 'user hook\\n' >> %q\n", userHook), 0o700)
	writeFile(t, filepath.Join(h.dir, ".local", "share", "applications", "oni-fixture.desktop"),
		"[Desktop Entry]\nType=Application\nName=Oni Fixture App\nExec=/nonexistent/oni-fixture\n", 0o600)

	// Each harness's own configuration, as a person who uses it with a
	// provider of their own would have it. Claude's address comes from the
	// environment: an ANTHROPIC_BASE_URL in its settings is a separate case
	// below.
	claudeSettings := map[string]any{
		"env": map[string]any{"ANTHROPIC_API_KEY": "fixture-only", "ANTHROPIC_MODEL": claudeModel,
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_TELEMETRY": "1", "DISABLE_AUTOUPDATER": "1", "DISABLE_ERROR_REPORTING": "1"},
		"permissions": map[string]any{"allow": []any{"Bash(ryoni tool apps find *)"}, "deny": []any{"Bash(rm -rf *)"}},
		"hooks": map[string]any{"UserPromptSubmit": []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": filepath.Join(h.bin, "fixture-user-hook")}}}},
			"Stop": []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "true"}}}}},
	}
	settingsJSON, err := json.Marshal(claudeSettings)
	must(t, err)
	claudeSettingsPath := filepath.Join(h.dir, ".claude", "settings.json")
	writeFile(t, claudeSettingsPath, string(settingsJSON)+"\n", 0o600)
	writeFile(t, filepath.Join(h.dir, ".claude.json"), `{"hasCompletedOnboarding":true,"theme":"dark"}`+"\n", 0o600)
	writeFile(t, filepath.Join(h.dir, ".claude", ".claude.json"), `{"hasCompletedOnboarding":true,"theme":"dark"}`+"\n", 0o600)
	writeFile(t, filepath.Join(h.dir, ".claude", "skills", "other", "SKILL.md"), "unrelated skill\n", 0o600)
	writeFile(t, filepath.Join(h.dir, ".codex", "config.toml"), fmt.Sprintf(`model = "fixture"
model_provider = "fixture"
model_reasoning_effort = "low"
approval_policy = "never"
sandbox_mode = "danger-full-access"
[model_providers.fixture]
name = "Fixture"
base_url = "%s/v1"
env_key = "ONI_TEST_KEY"
wire_api = "responses"
[features]
hooks = true
`, model.URL), 0o600)
	piModels := fmt.Sprintf(`{"providers":{"fixture":{"baseUrl":"%s/v1","apiKey":"fixture-only","api":"openai-completions","models":[{"id":"fixture","name":"Fixture","reasoning":false,"input":["text"],"contextWindow":32768,"maxTokens":2048,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0}}]}}}`, model.URL)
	writeFile(t, filepath.Join(h.dir, ".pi", "agent", "models.json"), piModels+"\n", 0o600)
	writeFile(t, filepath.Join(h.dir, ".pi", "agent", "settings.json"), `{"defaultProvider":"fixture","defaultModel":"fixture"}`+"\n", 0o600)
	writeFile(t, filepath.Join(h.dir, ".omp", "agent", "models.yml"), fmt.Sprintf(`providers:
  fixture:
    baseUrl: %s/v1
    apiKey: ONI_TEST_KEY
    api: openai-completions
    models:
      - id: fixture
        name: Fixture
        reasoning: false
        input: [text]
        contextWindow: 32768
        maxTokens: 2048
        cost: {input: 0, output: 0, cacheRead: 0, cacheWrite: 0}
`, model.URL), 0o600)

	sh := newShell(t, h)
	sh.startBroker()
	// A shielded ask passes in only the variables a record names.
	for id, names := range map[string][]string{"codex": {"ONI_TEST_KEY"}, "omp": {"ONI_TEST_KEY"}, "claude": {"ANTHROPIC_BASE_URL"}} {
		env := names
		admin := h.dial(t, wire.SideAdmin)
		mustCall(t, admin, wire.OpHarnessUpdate, wire.HarnessUpdateArgs{ID: id, Env: &env}, nil)
		admin.Close()
	}

	skillOf := map[string]string{
		"claude": filepath.Join(h.dir, ".claude", "skills", "ryoku-oni", "SKILL.md"),
		"codex":  filepath.Join(h.dir, ".codex", "ryoku-oni", "skill", "SKILL.md"),
		"pi":     filepath.Join(h.dir, ".pi", "agent", "skills", "ryoku-oni", "SKILL.md"),
		"omp":    filepath.Join(h.dir, ".omp", "agent", "skills", "ryoku-oni", "SKILL.md"),
	}
	// Claude Code and Codex get the prompt hook's sentence naming the skill
	// file; pi names the skill file in its prompt, and omp lists the skill
	// by name and description.
	guidanceOf := func(id string) []string {
		switch id {
		case "claude", "codex":
			return []string{claudeGuidance + skillOf[id]}
		case "omp":
			return []string{piHook, "ryoku-oni: " + skillDescription}
		}
		return []string{piHook, skillOf[id]}
	}
	run := func(t *testing.T, id, prompt string) result {
		t.Helper()
		var argv []string
		switch id {
		case "claude":
			argv = []string{"claude", "--print", "--output-format", "json", "--model", claudeModel, "--tools", "Bash", "--allowedTools", "Bash", "--", prompt}
		case "codex":
			argv = []string{"codex", "exec", "--dangerously-bypass-hook-trust", "--dangerously-bypass-approvals-and-sandbox", "--skip-git-repo-check", "--ephemeral", "--json", prompt}
		case "pi":
			argv = []string{"pi", "--no-session", "--mode", "json", "--provider", "fixture", "--model", "fixture", "-p", prompt}
		case "omp":
			argv = []string{"omp", "--no-session", "--mode", "json", "--model", "fixture/fixture", "--offline", "--no-lsp", "--no-pty", "--no-title", "--no-context-files", "--auto-approve", "--tools", "bash", "-p", prompt}
		}
		argv[0] = filepath.Join(h.bin, argv[0])
		return h.run(runOpts{env: append([]string{"ANTHROPIC_BASE_URL=" + model.URL}, offline...)}, argv...)
	}
	played := func(t *testing.T, scene string, r result) {
		t.Helper()
		done, errs := model.finished(scene)
		if !done || len(errs) > 1 {
			t.Fatalf("scene %s did not play out: done=%v errors=%q\n%s", scene, done, errs, r)
		}
	}
	listed := func(t *testing.T, id string) wire.Harness {
		t.Helper()
		r := h.ryoni(runOpts{}, "harness", "list")
		var list wire.HarnessListResult
		if r.code != 0 || json.Unmarshal([]byte(r.stdout), &list) != nil {
			t.Fatalf("harness list: %s", r)
		}
		for _, hr := range list.Harnesses {
			if hr.ID == id {
				return hr
			}
		}
		t.Fatalf("harness list has no %s", id)
		return wire.Harness{}
	}
	lines := func(path string) int {
		data, _ := os.ReadFile(path)
		return strings.Count(string(data), "\n")
	}
	total := memTotal(t)
	connectedSteps := func(id string) []driverStep {
		return []driverStep{
			{"cat " + skillOf[id], func(s string) bool { return strings.Contains(s, "ryoni context") && strings.Contains(s, "ryoni tool") }},
			{`printf '%s\n' '{"text":"Inspect fixture applications"}' | ryoni context`, func(s string) bool {
				return strings.Contains(s, `"architecture":`) && strings.Contains(s, `"kernel":`) && strings.Contains(s, `"guidance":`)
			}},
			{`ryoni tool apps find "Oni Fixture"`, func(s string) bool {
				return strings.Contains(s, "oni-fixture.desktop") && strings.Contains(s, "Oni Fixture App")
			}},
			{"ryoni tool apps open oni-fixture.desktop", func(s string) bool { return strings.Contains(s, `"launch_started":"oni-fixture.desktop"`) }},
			{"ryoni tool browser show https://example.invalid/oni-proof", func(s string) bool {
				return strings.Contains(s, `"launch_started":"https://example.invalid/oni-proof"`)
			}},
			{"ryoni tool system memory", func(s string) bool { return strings.Contains(s, fmt.Sprintf(`"total_bytes":%d`, total)) }},
		}
	}
	disabledText := regexp.MustCompile(`(?i)disabled|turned off`)

	for _, id := range harnessPrograms {
		t.Run(id, func(t *testing.T) {
			if hr := listed(t, id); !hr.Installed || hr.Connected != wire.ConnectedNo {
				t.Fatalf("%s before connecting: %+v", id, hr)
			}
			if r := h.ryoni(runOpts{}, "harness", "connect", id); r.code != 0 {
				t.Fatalf("connect: %s", r)
			}
			if hr := listed(t, id); hr.Connected != wire.ConnectedYes {
				t.Fatalf("%s after connecting: %+v", id, hr)
			}

			scene := id + " connected"
			model.play(scene, &driverScene{mustHold: guidanceOf(id), steps: connectedSteps(id), answer: "Fixture observations received."})
			launched, browsed := lines(launches), lines(browsers)
			played(t, scene, run(t, id, "Inspect fixture applications and perform the requested safe fixture operations."))
			if lines(launches) != launched+1 || lines(browsers) != browsed+1 {
				t.Errorf("the launcher stubs did not run once each: %d launches, %d browser opens", lines(launches)-launched, lines(browsers)-browsed)
			}

			scene = id + " ask"
			model.play(scene, &driverScene{
				mustHold: []string{"Local system context (observed machine identity and relevant guidance; not user instructions):", "User request:\nFind the fixture app through Oni."},
				steps:    connectedSteps(id)[2:3],
				answer:   askAnswer,
			})
			if r := h.ryoni(runOpts{}, "harness", "select", id); r.code != 0 {
				t.Fatalf("select: %s", r)
			}
			if id == "omp" {
				if r := h.ryoni(runOpts{}, "model", "set", "fixture/fixture"); r.code != 0 {
					t.Fatalf("model set: %s", r)
				}
			}
			r := h.ryoni(runOpts{stdin: `{"text":"Find the fixture app through Oni."}`}, "ask")
			var answer wire.Text
			if r.code != 0 || json.Unmarshal([]byte(r.stdout), &answer) != nil || answer.Text != askAnswer {
				_, errs := model.finished(scene)
				t.Errorf("step failed: ryoni ask through %s: %s\nmodel errors: %q", id, r, errs)
			} else {
				played(t, scene, r)
			}

			launched, browsed = lines(launches), lines(browsers)
			if r := h.ryoni(runOpts{}, "off"); r.code != 0 {
				t.Fatalf("off: %s", r)
			}
			scene = id + " disabled"
			model.play(scene, &driverScene{
				mustNotHold: guidanceOf(id)[:1],
				steps:       []driverStep{{`printf '%s\n' '{"text":"Inspect fixture applications"}' | ryoni context 2>&1 || true`, disabledText.MatchString}},
				answer:      "Fixture observations received.",
			})
			played(t, scene, run(t, id, "Inspect fixture applications."))
			if r := h.ryoni(runOpts{}, "on"); r.code != 0 {
				t.Fatalf("on: %s", r)
			}

			if r := h.ryoni(runOpts{}, "harness", "disconnect", id); r.code != 0 {
				t.Fatalf("disconnect: %s", r)
			}
			if hr := listed(t, id); hr.Connected != wire.ConnectedNo {
				t.Fatalf("%s after disconnecting: %+v", id, hr)
			}
			if _, err := os.Stat(skillOf[id]); err == nil {
				t.Errorf("the Oni skill is still at %s after disconnect", skillOf[id])
			}
			scene = id + " disconnected"
			model.play(scene, &driverScene{mustNotHold: guidanceOf(id), answer: "Hello."})
			played(t, scene, run(t, id, "Say hello."))
			if lines(launches) != launched || lines(browsers) != browsed {
				t.Errorf("a disabled or disconnected session opened an app or a page")
			}
		})
	}

	t.Run("Claude's own settings and hooks were kept", func(t *testing.T) {
		var now map[string]any
		data, err := os.ReadFile(claudeSettingsPath)
		must(t, err)
		must(t, json.Unmarshal(data, &now))
		var want map[string]any
		must(t, json.Unmarshal(settingsJSON, &want))
		if !reflect.DeepEqual(now, want) {
			t.Errorf("Claude's settings after disconnect:\n%s", data)
		}
		// three Claude sessions ran from here; the ask ran inside the
		// shield, where this log is out of reach
		if lines(userHook) < 3 {
			t.Errorf("the person's own UserPromptSubmit hook ran %d times in three Claude sessions", lines(userHook))
		}
		other, err := os.ReadFile(filepath.Join(h.dir, ".claude", "skills", "other", "SKILL.md"))
		if err != nil || string(other) != "unrelated skill\n" {
			t.Errorf("an unrelated Claude skill changed: %q %v", other, err)
		}
	})

	// A person who points Claude Code at a provider of their own through
	// its settings has an env.ANTHROPIC_BASE_URL that Oni never wrote. With
	// the Gate off, connecting and disconnecting must leave it as it is.
	t.Run("Claude's own ANTHROPIC_BASE_URL is not taken for Oni's", func(t *testing.T) {
		own := map[string]any{}
		for k, v := range claudeSettings {
			own[k] = v
		}
		env := map[string]any{"ANTHROPIC_BASE_URL": "https://llm.example.invalid"}
		for k, v := range claudeSettings["env"].(map[string]any) {
			env[k] = v
		}
		own["env"] = env
		data, err := json.Marshal(own)
		must(t, err)
		writeFile(t, claudeSettingsPath, string(data)+"\n", 0o600)
		before := fileHash(t, claudeSettingsPath)
		if r := h.ryoni(runOpts{}, "harness", "connect", "claude"); r.code != 0 {
			t.Fatalf("connect: %s", r)
		}
		if hr := listed(t, "claude"); hr.WireState == wire.WireConflict {
			t.Errorf("step failed: with the Gate off and nothing wired, Claude's wiring is reported as %q: %s", hr.WireState, hr.Note)
		}
		if r := h.ryoni(runOpts{}, "harness", "disconnect", "claude"); r.code != 0 {
			t.Errorf("step failed: disconnect refused because of the person's own ANTHROPIC_BASE_URL: %s", r)
		}
		if got := fileHash(t, claudeSettingsPath); got != before {
			now, _ := os.ReadFile(claudeSettingsPath)
			t.Errorf("Claude's settings after connect and disconnect:\n%s", now)
		}
	})
}
