package harness

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"ryoku/oni/wire"
)

// Record is one entry of the harness registry. It is wire.HarnessRecord with
// a decoder that also reads the registry rows older releases wrote.
type Record wire.HarnessRecord

// Driver names. A record chooses its behaviour by Driver, never by ID.
const (
	DriverClaude  = "claude"
	DriverCodex   = "codex"
	DriverOmp     = "omp"
	DriverPi      = "pi"
	DriverHermes  = "hermes"
	DriverGeneric = "generic"
)

// builtinDriver gives old records without a driver the one their seeded id
// always meant. Every other id is generic.
var builtinDriver = map[string]string{
	"claude": DriverClaude,
	"codex":  DriverCodex,
	"omp":    DriverOmp,
	"pi":     DriverPi,
	"hermes": DriverHermes,
}

// Defaults are the harnesses Oni offers before the user changes the list.
// They live in memory until the first write.
func Defaults() []Record {
	return []Record{
		{ID: "omp", Name: "omp", Command: "omp", Driver: DriverOmp, AcpArgs: []string{"acp"}, ModelArgs: []string{"--model={model}", "--thinking={thinking}"}, RunArgs: []string{"--print", "--mode", "json", "--no-context-files", "--no-session"}, SkillDir: ".omp/agent/skills", HookFile: ".omp/agent/extensions/ryoku-oni.ts", Recommended: true},
		{ID: "pi", Name: "pi", Command: "pi", Driver: DriverPi, AcpCommand: "pi-acp", ModelArgs: []string{"--model", "{model}"}, ModelCommand: "pi --list-models", RunArgs: []string{"--print", "--mode", "json", "--no-context-files", "--no-session"}, SkillDir: ".pi/agent/skills", HookFile: ".pi/agent/extensions/ryoku-oni.ts"},
		{ID: "codex", Name: "Codex", Command: "codex", Driver: DriverCodex, AcpCommand: "codex-acp", ModelArgs: []string{"-c", "model={model}"}, RunArgs: []string{"exec", "--skip-git-repo-check", "--json", "--ephemeral", "-"}, SkillDir: ".agents/skills"},
		{ID: "claude", Name: "Claude Code", Command: "claude", Driver: DriverClaude, AcpCommand: "claude-agent-acp", ModelArgs: []string{"--model", "{model}"}, RunArgs: []string{"--print", "--output-format", "json", "--no-session-persistence"}, SkillDir: ".claude/skills"},
		{ID: "hermes", Name: "Hermes", Command: "hermes", Driver: DriverHermes, AcpArgs: []string{"acp"}, RunACP: true, SkillDir: ".hermes/skills", Recommended: true},
	}
}

// UnmarshalJSON reads a registry row. Older releases stored runArgs and
// modelArgs as one string, and marked an ACP harness with acp: true (meaning
// "<command> acp"); both are read into the current shape here so a row
// survives the upgrade without a migration step.
func (r *Record) UnmarshalJSON(b []byte) error {
	type plain struct {
		ID           string          `json:"id"`
		Name         string          `json:"name"`
		Command      string          `json:"command"`
		Driver       string          `json:"driver"`
		ACP          bool            `json:"acp"`
		AcpCommand   string          `json:"acpCommand"`
		AcpArgs      []string        `json:"acpArgs"`
		AcpEnv       []string        `json:"acpEnv"`
		RunACP       bool            `json:"runAcp"`
		RunArgs      json.RawMessage `json:"runArgs"`
		ModelArgs    json.RawMessage `json:"modelArgs"`
		ModelCommand string          `json:"modelCommand"`
		SkillDir     string          `json:"skillDir"`
		HookFile     string          `json:"hookFile"`
		Recommended  bool            `json:"recommended"`
		Shield       *bool           `json:"shield"`
		StateDirs    []string        `json:"stateDirs"`
		Env          []string        `json:"env"`
		Wired        bool            `json:"wired"`
	}
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	run, err := argList(p.RunArgs)
	if err != nil {
		return fmt.Errorf("runArgs: %w", err)
	}
	model, err := argList(p.ModelArgs)
	if err != nil {
		return fmt.Errorf("modelArgs: %w", err)
	}
	if p.ACP && p.AcpCommand == "" && len(p.AcpArgs) == 0 {
		p.AcpArgs = []string{"acp"}
	}
	*r = Record{
		ID: p.ID, Name: p.Name, Command: p.Command, Driver: p.Driver,
		AcpCommand: p.AcpCommand, AcpArgs: p.AcpArgs, AcpEnv: p.AcpEnv, RunACP: p.RunACP,
		RunArgs: run, ModelArgs: model, ModelCommand: p.ModelCommand, SkillDir: p.SkillDir,
		HookFile: p.HookFile, Recommended: p.Recommended, Shield: p.Shield, StateDirs: p.StateDirs,
		Env: p.Env, Wired: p.Wired,
	}
	return nil
}

// MarshalJSON writes the current shape.
func (r Record) MarshalJSON() ([]byte, error) {
	return json.Marshal(wire.HarnessRecord(r))
}

// argList accepts an array of strings, a legacy string of space-separated
// arguments, or nothing.
func argList(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return list, nil
	}
	var line string
	if err := json.Unmarshal(raw, &line); err != nil {
		return nil, fmt.Errorf("expected a list of arguments")
	}
	return strings.Fields(line), nil
}

// driverName is the driver a record runs with: its own when it names a known
// one, the built-in default for the five seeded ids, and generic otherwise.
func (r Record) driverName() string {
	if _, ok := drivers[r.Driver]; ok {
		return r.Driver
	}
	if r.Driver == "" {
		if d, ok := builtinDriver[r.ID]; ok {
			return d
		}
	}
	return DriverGeneric
}

// normalized fills the driver and the name so a stored row is complete.
func (r Record) normalized() Record {
	r.ID = strings.TrimSpace(r.ID)
	r.Command = strings.TrimSpace(r.Command)
	if r.Name == "" {
		r.Name = r.ID
	}
	if r.Driver == "" {
		r.Driver = r.driverName()
	}
	return r
}

var (
	idPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	envPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

// validate refuses a record Oni could not run or that would make Oni write
// outside the home directory.
func (r Record) validate() error {
	if !idPattern.MatchString(r.ID) {
		return invalidf("A harness id uses lower-case letters, digits, dots, dashes and underscores, and starts with a letter or digit.")
	}
	if r.Command == "" || strings.ContainsAny(r.Command, "\x00\n") {
		return invalidf("A harness needs the command that starts it.")
	}
	for _, rel := range []string{r.SkillDir, r.HookFile} {
		if rel != "" && !filepath.IsLocal(rel) {
			return invalidf("The skill folder and hook file of a harness must be paths inside the home folder.")
		}
	}
	for _, dir := range r.StateDirs {
		if !strings.HasPrefix(dir, "~/") && !filepath.IsAbs(dir) {
			return invalidf("A state folder of a harness must be an absolute path or start with ~/.")
		}
	}
	for _, name := range r.Env {
		if !envPattern.MatchString(name) {
			return invalidf("%q is not an environment variable name.", name)
		}
	}
	if strings.ContainsAny(r.AcpCommand, "\x00\n") {
		return invalidf("The ACP command of a harness must be one line.")
	}
	for _, arg := range r.AcpArgs {
		if strings.ContainsRune(arg, 0) {
			return invalidf("An ACP argument of a harness holds a character Oni cannot pass on.")
		}
	}
	if r.RunACP && !r.SpeaksACP() {
		return invalidf("A harness that runs asks over ACP needs its ACP command or arguments.")
	}
	for _, entry := range r.AcpEnv {
		name, _, _ := strings.Cut(entry, "=")
		if !envPattern.MatchString(name) || strings.ContainsAny(entry, "\x00\n") {
			return invalidf("%q is not an environment variable or NAME=value.", entry)
		}
	}
	return nil
}

// SpeaksACP reports a record Oni can run as an ACP agent.
func (r Record) SpeaksACP() bool {
	return strings.TrimSpace(r.AcpCommand) != "" || len(r.AcpArgs) > 0
}

func (r Record) wire() wire.HarnessRecord { return wire.HarnessRecord(r) }
