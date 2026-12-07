package harness

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// codexDriver is OpenAI's Codex CLI. Its ChatGPT sign-in stays direct: the
// Gate wiring is a separate profile, oni.config.toml, that a run selects
// with --profile oni, and the default profile is never touched. A profile
// table inside config.toml would break --profile, so it is not used.
type codexDriver struct{}

const codexHookCommand = "ryoni harness-hook"

var codexHook = promptHook{label: "Codex hooks", command: codexHookCommand, legacy: []string{"ryoku-oni harness-hook"}}

// codexProfile is the profile name, and so the file name, Oni wires.
const codexProfile = "oni"

func codexHome(home string) string {
	if dir := strings.TrimSpace(os.Getenv("CODEX_HOME")); dir != "" {
		return dir
	}
	return filepath.Join(home, ".codex")
}

// Codex does not discover this skill on its own; the prompt hook names it.
func codexSkill(home string) ManagedFile {
	return ManagedFile{Path: filepath.Join(codexHome(home), "ryoku-oni", "skill", "SKILL.md"), Content: Skill}
}

func (codexDriver) Name() string                { return DriverCodex }
func (codexDriver) Detect(rec Record) Detection { return detect(rec) }

func (codexDriver) Files(_ Record, home string) []ManagedFile {
	return []ManagedFile{
		codexSkill(home),
		{Path: filepath.Join(codexHome(home), "hooks.json"), entry: hookEntry{codexHook}},
	}
}

func (codexDriver) Ready(Record, string) (bool, string) {
	return true, ""
}

// RunArgs selects the oni profile when the model is one of the Gate's.
func (codexDriver) RunArgs(rec Record, sel Selection) ([]string, error) {
	args, err := baseRunArgs(rec, sel)
	if err != nil || !isGateModel(sel) {
		return args, err
	}
	if !rec.Wired {
		return nil, unavailablef("%s is not wired to the Gate; connect it while the Gate is on, or choose one of its own models.", rec.Name)
	}
	at := 0
	if len(args) > 0 && (args[0] == "exec" || args[0] == "e") {
		at = 1
	}
	return slices.Insert(args, at, "--profile", codexProfile), nil
}

func (codexDriver) Answer(out []byte) (string, error) { return answerCodex(out) }

func (codexDriver) Models(context.Context, Record) (ModelList, error) {
	return ModelList{Source: SourceNone}, nil
}

func (codexDriver) StateDirs(rec Record, home string) []string {
	return stateDirs(rec, home, codexHome(home))
}

func (codexDriver) SessionEnv(Record, Endpoint) []string { return nil }

// SessionArgs points one session at the Gate on the command line, so it
// works whether or not the durable profile is written.
func (codexDriver) SessionArgs(_ Record, g Endpoint) []string {
	return []string{
		"-c", "model_provider=" + quote(codexProfile),
		"-c", "model_providers." + codexProfile + "=" + codexProvider(g),
		"-c", "model=" + quote(defaultGateModel(g)),
	}
}

// codexProvider is the provider as a TOML inline table on the Responses API.
// With pass-through on it asks for Codex's own sign-in, which Codex sends to
// a custom provider only with requires_openai_auth; off, it leaves that out,
// since it makes Codex show its login screen to a person who never signed
// in. The name stays Oni: "OpenAI" would switch on compressed bodies and
// ChatGPT routing headers the Gate cannot read.
func codexProvider(g Endpoint) string {
	table := "{ name = " + quote("Oni") + ", base_url = " + quote(gateBase(g)+"/v1") + ", wire_api = " + quote("responses")
	if g.Passthrough {
		table += ", requires_openai_auth = true"
	}
	return table + " }"
}

func codexGateFiles(home string) []editFile {
	return []editFile{{
		path: filepath.Join(codexHome(home), codexProfile+".config.toml"),
		format: tomlRootFormat{
			keys: []string{"model", "model_provider", "model_providers." + codexProfile},
			lines: func(g Endpoint, _ string) []string {
				return []string{
					"model = " + quote(defaultGateModel(g)),
					"model_provider = " + quote(codexProfile),
					"model_providers." + codexProfile + " = " + codexProvider(g),
				}
			},
		},
	}}
}

func (codexDriver) Wire(rec Record, home string, g Endpoint) ([]Change, error) {
	return wireFiles(rec.ID, codexGateFiles(home), g)
}

func (codexDriver) Unwire(_ Record, home string) ([]Change, error) {
	return unwireFiles(codexGateFiles(home))
}

func (codexDriver) WireState(rec Record, home string) string {
	return filesWireState(rec.ID, codexGateFiles(home))
}

// CodexHookSkill returns the absolute path of Codex's private Oni skill when
// the prompt hook and the skill of the built-in record are both current.
func CodexHookSkill(home string) (string, bool) {
	return hookSkill(DriverCodex, home)
}
