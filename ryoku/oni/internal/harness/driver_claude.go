package harness

import (
	"context"
	"path/filepath"
)

// claudeDriver is Claude Code. It speaks Anthropic Messages only and keeps
// its own sign-in; the Gate passes that through, so wiring changes only
// where requests go.
type claudeDriver struct{}

const (
	claudeSkillDir = ".claude/skills"
	// claudeHookCommand checks the Oni switch and prints static guidance;
	// it never reads or forwards Claude's prompt.
	claudeHookCommand = "ryoni harness-hook claude"
)

var claudeHook = promptHook{label: "Claude Code settings", command: claudeHookCommand, legacy: []string{"ryoku-oni harness-hook claude"}}

func claudeConfigDir(rec Record, home string) string {
	return agentDir(rec, home, claudeSkillDir, "CLAUDE_CONFIG_DIR")
}

func claudeSkill(rec Record, home string) ManagedFile {
	return ManagedFile{Path: filepath.Join(claudeConfigDir(rec, home), "skills", "ryoku-oni", "SKILL.md"), Content: Skill}
}

func (claudeDriver) Name() string                { return DriverClaude }
func (claudeDriver) Detect(rec Record) Detection { return detect(rec) }

func (claudeDriver) Files(rec Record, home string) []ManagedFile {
	return []ManagedFile{
		claudeSkill(rec, home),
		{Path: filepath.Join(claudeConfigDir(rec, home), "settings.json"), entry: hookEntry{claudeHook}},
	}
}

func (claudeDriver) Ready(Record, string) (bool, string) { return true, "" }

func (claudeDriver) RunArgs(rec Record, sel Selection) ([]string, error) {
	return baseRunArgs(rec, sel)
}

func (claudeDriver) Answer(out []byte) (string, error) { return answerClaude(out) }

func (claudeDriver) Models(context.Context, Record) (ModelList, error) {
	return ModelList{Source: SourceNone}, nil
}

func (claudeDriver) StateDirs(rec Record, home string) []string {
	dir := claudeConfigDir(rec, home)
	own := []string{dir}
	if dir == filepath.Join(home, ".claude") {
		own = append(own, filepath.Join(home, ".claude.json"))
	}
	return stateDirs(rec, home, own...)
}

func (claudeDriver) SessionEnv(_ Record, g Endpoint) []string {
	return []string{"ANTHROPIC_BASE_URL=" + gateBase(g)}
}

func (claudeDriver) SessionArgs(Record, Endpoint) []string { return nil }

func claudeGateFiles(rec Record, home string) []editFile {
	return []editFile{{
		path: filepath.Join(claudeConfigDir(rec, home), "settings.json"),
		format: jsonKeyFormat{
			path:  []string{"env", "ANTHROPIC_BASE_URL"},
			value: func(g Endpoint, _ string) any { return gateBase(g) },
		},
	}}
}

func (claudeDriver) Wire(rec Record, home string, g Endpoint) ([]Change, error) {
	return wireFiles(rec.ID, claudeGateFiles(rec, home), g)
}

func (claudeDriver) Unwire(rec Record, home string) ([]Change, error) {
	return unwireFiles(claudeGateFiles(rec, home))
}

func (claudeDriver) WireState(rec Record, home string) string {
	return filesWireState(rec.ID, claudeGateFiles(rec, home))
}

// ClaudeHookSkill returns the absolute path of Claude Code's Oni skill when
// the skill and the prompt hook of the built-in record are both current.
func ClaudeHookSkill(home string) (string, bool) {
	return hookSkill(DriverClaude, home)
}
