package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Oni no longer ships a fixed list of harnesses. The harnesses Oni can drive
// live in a registry the user (or a harness following Oni's setup prompt)
// writes to Ryoku settings. Ryoku seeds it once with the harnesses it knows how
// to integrate so existing installs keep working; from then on it is ordinary
// user data that the Hub edits and new harnesses join by registering.

// harnessRecord is one registry row as stored in Ryoku settings.
type harnessRecord struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Command      string `json:"command"`
	ACP          bool   `json:"acp,omitempty"`
	RunACP       bool   `json:"runAcp,omitempty"`
	ModelArgs    string `json:"modelArgs,omitempty"`
	ModelCommand string `json:"modelCommand,omitempty"`
	RunArgs      string `json:"runArgs,omitempty"`
	SkillDir     string `json:"skillDir,omitempty"`
	HookFile     string `json:"hookFile,omitempty"`
	Recommended  bool   `json:"recommended,omitempty"`
}

func (r harnessRecord) definition() harnessDefinition {
	return harnessDefinition{
		id: r.ID, name: r.Name, command: r.Command, acp: r.ACP, runACP: r.RunACP,
		modelArgs: r.ModelArgs, modelCommand: r.ModelCommand, runArgs: r.RunArgs,
		skillDir: r.SkillDir, hookFile: r.HookFile, recommended: r.Recommended,
	}
}

func (h harnessDefinition) record() harnessRecord {
	return harnessRecord{
		ID: h.id, Name: h.name, Command: h.command, ACP: h.acp, RunACP: h.runACP,
		ModelArgs: h.modelArgs, ModelCommand: h.modelCommand, RunArgs: h.runArgs,
		SkillDir: h.skillDir, HookFile: h.hookFile, Recommended: h.recommended,
	}
}

// seedDefinitions returns the built-in integration defaults without touching
// settings; tests and first-run seeding use it.
func seedDefinitions() []harnessDefinition {
	seeds := seedRecords()
	out := make([]harnessDefinition, 0, len(seeds))
	for _, r := range seeds {
		out = append(out, r.definition())
	}
	return out
}

// seedRecords are written once on first use so an existing install keeps its
// harnesses; they are then user data, not code.
func seedRecords() []harnessRecord {
	return []harnessRecord{
		{ID: "omp", Name: "omp", Command: "omp", ACP: true, ModelArgs: "--model={model} --thinking={thinking}", RunArgs: "--print --mode json --no-context-files --no-session", SkillDir: ".omp/agent/skills", HookFile: ".omp/agent/extensions/ryoku-oni.ts", Recommended: true},
		{ID: "pi", Name: "pi", Command: "pi", ModelArgs: "--model {model}", ModelCommand: "pi --list-models", RunArgs: "--print --mode json --no-context-files --no-session", SkillDir: ".pi/agent/skills", HookFile: ".pi/agent/extensions/ryoku-oni.ts"},
		{ID: "codex", Name: "Codex", Command: "codex", ModelArgs: "-c model={model}", RunArgs: "exec --skip-git-repo-check --json --ephemeral -", SkillDir: ".agents/skills"},
		{ID: "claude", Name: "Claude Code", Command: "claude", ModelArgs: "--model {model}", RunArgs: "--print --output-format json --no-session-persistence", SkillDir: ".claude/skills"},
		{ID: "hermes", Name: "Hermes", Command: "hermes", ACP: true, RunACP: true, SkillDir: ".hermes/skills", Recommended: true},
	}
}

type oniSettingsDoc struct {
	Oni struct {
		Harness   string          `json:"harness"`
		Model     string          `json:"model"`
		Provider  string          `json:"provider"`
		Thinking  string          `json:"thinking"`
		Harnesses []harnessRecord `json:"harnesses"`
	} `json:"oni"`
}

// modelCommand reads or sets the default model used for quick Alt+Space asks.
func modelCommand(args []string, out io.Writer) error {
	doc, err := readOniSettings()
	if err != nil {
		return err
	}
	if len(args) >= 1 && args[0] == "set" {
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return errors.New("usage: ryoku-oni model set <model-id>")
		}
		doc.Oni.Model = strings.TrimSpace(args[1])
		if err := writeOniSettings(doc); err != nil {
			return err
		}
		return writeJSON(out, map[string]any{"model": doc.Oni.Model})
	}
	return writeJSON(out, map[string]any{"model": doc.Oni.Model, "harness": doc.Oni.Harness})
}

func oniSettingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", errors.New("cannot locate Oni settings")
	}
	return filepath.Join(dir, "ryoku", "shell.json"), nil
}

func readOniSettings() (oniSettingsDoc, error) {
	var doc oniSettingsDoc
	path, err := oniSettingsPath()
	if err != nil {
		return doc, err
	}
	f, err := os.Open(path)
	if err != nil {
		return doc, err
	}
	defer f.Close()
	if err := json.NewDecoder(io.LimitReader(f, 4*1024*1024)).Decode(&doc); err != nil {
		return doc, errors.New("cannot read Oni settings")
	}
	return doc, nil
}

func writeOniSettings(doc oniSettingsDoc) error {
	path, err := oniSettingsPath()
	if err != nil {
		return err
	}
	// merge into the existing oni object so unrelated keys (on, fullAccess,
	// speed, ...) survive; only the keys Oni owns are rewritten
	raw, rerr := os.ReadFile(path)
	whole := map[string]json.RawMessage{}
	if rerr == nil {
		_ = json.Unmarshal(raw, &whole)
	}
	oni := map[string]json.RawMessage{}
	if r, ok := whole["oni"]; ok {
		_ = json.Unmarshal(r, &oni)
	}
	set := func(key string, value any) {
		b, e := json.Marshal(value)
		if e == nil {
			oni[key] = b
		}
	}
	set("harness", doc.Oni.Harness)
	set("model", doc.Oni.Model)
	set("provider", doc.Oni.Provider)
	set("thinking", doc.Oni.Thinking)
	if len(doc.Oni.Harnesses) > 0 {
		set("harnesses", doc.Oni.Harnesses)
	}
	oniBytes, err := json.Marshal(oni)
	if err != nil {
		return err
	}
	whole["oni"] = oniBytes
	out, err := json.MarshalIndent(whole, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
}

// registry returns the harnesses Oni can drive, seeding the settings once with
// the harnesses Ryoku knows how to integrate.
func registry() []harnessDefinition {
	doc, err := readOniSettings()
	if err != nil || len(doc.Oni.Harnesses) == 0 {
		seeds := seedRecords()
		doc.Oni.Harnesses = seeds
		_ = writeOniSettings(doc)
	}
	out := make([]harnessDefinition, 0, len(doc.Oni.Harnesses))
	for _, r := range doc.Oni.Harnesses {
		if r.ID == "" || r.Command == "" {
			continue
		}
		out = append(out, r.definition())
	}
	return out
}

func saveRegistry(list []harnessDefinition) error {
	doc, err := readOniSettings()
	if err != nil {
		doc = oniSettingsDoc{}
	}
	recs := make([]harnessRecord, 0, len(list))
	for _, h := range list {
		recs = append(recs, h.record())
	}
	doc.Oni.Harnesses = recs
	return writeOniSettings(doc)
}

func registryLookup(id string) (harnessDefinition, bool) {
	for _, h := range registry() {
		if h.id == id {
			return h, true
		}
	}
	return harnessDefinition{}, false
}

// harnessInstalled reports whether the harness binary is present.
func harnessInstalled(h harnessDefinition) bool {
	_, err := exec.LookPath(h.command)
	return err == nil
}

// registerHarness adds or updates a registry row. A harness runs this (following
// Oni's setup prompt) to make itself available to the Alt+Space bar.
func registerHarness(rec harnessRecord) error {
	rec.ID = strings.TrimSpace(rec.ID)
	rec.Command = strings.TrimSpace(rec.Command)
	if rec.ID == "" || rec.Command == "" {
		return errors.New("a harness needs an id and a command")
	}
	if rec.Name == "" {
		rec.Name = rec.ID
	}
	list := registry()
	found := false
	for i := range list {
		if list[i].id == rec.ID {
			list[i] = rec.definition()
			found = true
			break
		}
	}
	if !found {
		list = append(list, rec.definition())
	}
	return saveRegistry(list)
}

func unregisterHarness(id string) error {
	list := registry()
	next := make([]harnessDefinition, 0, len(list))
	for _, h := range list {
		if h.id != id {
			next = append(next, h)
		}
	}
	if len(next) == len(list) {
		return errors.New("that harness is not registered")
	}
	return saveRegistry(next)
}

// parseRegister reads `register <id> <command> [name] [--acp]
// [--model-args=T] [--model-command=C] [--name=N]`.
func parseRegister(args []string) (harnessRecord, error) {
	var rec harnessRecord
	var pos []string
	for _, a := range args {
		switch {
		case a == "--acp":
			rec.ACP = true
		case a == "--run-acp":
			rec.RunACP = true
		case strings.HasPrefix(a, "--run-args="):
			rec.RunArgs = strings.TrimPrefix(a, "--run-args=")
		case strings.HasPrefix(a, "--model-args="):
			rec.ModelArgs = strings.TrimPrefix(a, "--model-args=")
		case strings.HasPrefix(a, "--model-command="):
			rec.ModelCommand = strings.TrimPrefix(a, "--model-command=")
		case strings.HasPrefix(a, "--name="):
			rec.Name = strings.TrimPrefix(a, "--name=")
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) >= 1 {
		rec.ID = pos[0]
	}
	if len(pos) >= 2 {
		rec.Command = pos[1]
	}
	if len(pos) >= 3 && rec.Name == "" {
		rec.Name = pos[2]
	}
	if rec.ID == "" || rec.Command == "" {
		return rec, errors.New("usage: harness register <id> <command> [name] [--acp] [--model-args=T] [--model-command=C]")
	}
	return rec, nil
}
