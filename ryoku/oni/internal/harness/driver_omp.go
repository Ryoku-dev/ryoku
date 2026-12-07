package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"ryoku/oni/wire"
)

// ompDriver is Oh My Pi. Its custom providers live in models.yml beside its
// skills; Oni adds one named oni on Chat Completions.
type ompDriver struct{}

const ompSkillDir = ".omp/agent/skills"

func (ompDriver) Name() string                { return DriverOmp }
func (ompDriver) Detect(rec Record) Detection { return detect(rec) }

// skillAndHook installs the skill under the record's skill folder and the
// TypeScript hook at its hook file, both inside home.
func skillAndHook(rec Record, home string) []ManagedFile {
	var files []ManagedFile
	if rec.SkillDir != "" {
		files = append(files, ManagedFile{Path: filepath.Join(home, rec.SkillDir, "ryoku-oni", "SKILL.md"), Content: Skill})
	}
	if rec.HookFile != "" {
		files = append(files, ManagedFile{Path: filepath.Join(home, rec.HookFile), Content: oniHook})
	}
	return files
}

// agentFiles puts the skill and hook in a pi-style agent folder when the
// record keeps the default skill folder, so an agent folder moved by the
// harness's own variables is followed; other records name their own paths.
func agentFiles(rec Record, home, defaultSkillDir, dir string) []ManagedFile {
	if !isDefaultSkillDir(rec, defaultSkillDir) {
		return skillAndHook(rec, home)
	}
	files := []ManagedFile{{Path: filepath.Join(dir, "skills", "ryoku-oni", "SKILL.md"), Content: Skill}}
	if rec.HookFile != "" {
		files = append(files, ManagedFile{Path: filepath.Join(dir, "extensions", "ryoku-oni.ts"), Content: oniHook})
	}
	return files
}

func (ompDriver) Files(rec Record, home string) []ManagedFile {
	return agentFiles(rec, home, ompSkillDir, ompAgentDir(rec, home))
}

func (ompDriver) Ready(Record, string) (bool, string) { return true, "" }

func (ompDriver) RunArgs(rec Record, sel Selection) ([]string, error) {
	return baseRunArgs(rec, sel)
}

func (ompDriver) Answer(out []byte) (string, error) { return answerAgentStream(out) }

// Models asks omp over ACP, which reports every model it can use, its
// friendly name and the thinking levels it offers.
func (ompDriver) Models(ctx context.Context, rec Record) (ModelList, error) {
	if rec.ACP {
		return acpModels(ctx, rec)
	}
	return commandModels(ctx, rec)
}

// ompAgentDir is where omp keeps its agent files. omp shares pi's
// PI_CODING_AGENT_DIR override and names its own folder with PI_CONFIG_DIR.
func ompAgentDir(rec Record, home string) string {
	if isDefaultSkillDir(rec, ompSkillDir) {
		if dir := strings.TrimSpace(os.Getenv("PI_CODING_AGENT_DIR")); dir != "" {
			return dir
		}
		if name := strings.TrimSpace(os.Getenv("PI_CONFIG_DIR")); filepath.IsLocal(name) {
			return filepath.Join(home, name, "agent")
		}
	}
	return agentDir(rec, home, ompSkillDir, "")
}

func (ompDriver) StateDirs(rec Record, home string) []string {
	dir := ompAgentDir(rec, home)
	if filepath.Base(dir) == "agent" && filepath.Dir(filepath.Dir(dir)) == home {
		dir = filepath.Dir(dir)
	}
	return stateDirs(rec, home, dir)
}

func (ompDriver) SessionEnv(Record, Endpoint) []string  { return nil }
func (ompDriver) SessionArgs(Record, Endpoint) []string { return nil }

// ompEntry is providers.oni in models.yml. The token rides in the path, so
// the provider needs no key.
func ompEntry(g Endpoint, _ string) []string {
	lines := []string{
		"oni:",
		"  baseUrl: " + quote(gateBase(g)+"/v1"),
		"  api: openai-completions",
		"  auth: none",
		"  models:",
	}
	for _, m := range gateModels(g) {
		lines = append(lines, "    - id: "+quote(m), "      name: "+quote(modelName(m)))
	}
	return lines
}

func ompGateFiles(rec Record, home string) []editFile {
	return []editFile{{path: filepath.Join(ompAgentDir(rec, home), "models.yml"), format: yamlProviderFormat{entry: ompEntry}}}
}

func (ompDriver) Wire(rec Record, home string, g Endpoint) ([]Change, error) {
	return wireFiles(rec.ID, ompGateFiles(rec, home), g)
}

func (ompDriver) Unwire(rec Record, home string) ([]Change, error) {
	return unwireFiles(ompGateFiles(rec, home))
}

func (ompDriver) WireState(rec Record, home string) string {
	return filesWireState(rec.ID, ompGateFiles(rec, home))
}

// piDriver is pi. Its custom providers live in models.json in its agent
// folder (PI_CODING_AGENT_DIR when set).
type piDriver struct{}

const piSkillDir = ".pi/agent/skills"

func piAgentDir(rec Record, home string) string {
	return agentDir(rec, home, piSkillDir, "PI_CODING_AGENT_DIR")
}

func (piDriver) Name() string                { return DriverPi }
func (piDriver) Detect(rec Record) Detection { return detect(rec) }

func (piDriver) Files(rec Record, home string) []ManagedFile {
	return agentFiles(rec, home, piSkillDir, piAgentDir(rec, home))
}

func (piDriver) Ready(Record, string) (bool, string) { return true, "" }

func (piDriver) RunArgs(rec Record, sel Selection) ([]string, error) {
	return baseRunArgs(rec, sel)
}

func (piDriver) Answer(out []byte) (string, error) { return answerAgentStream(out) }

func (piDriver) Models(ctx context.Context, rec Record) (ModelList, error) {
	if rec.ACP {
		return acpModels(ctx, rec)
	}
	return commandModels(ctx, rec)
}

func (piDriver) StateDirs(rec Record, home string) []string {
	return stateDirs(rec, home, piAgentDir(rec, home))
}

func (piDriver) SessionEnv(Record, Endpoint) []string  { return nil }
func (piDriver) SessionArgs(Record, Endpoint) []string { return nil }

// piEntry is providers.oni in models.json. pi needs a key to offer a
// provider, so the token is also the key.
func piEntry(g Endpoint, _ string) any {
	models := make([]map[string]string, 0)
	for _, m := range gateModels(g) {
		models = append(models, map[string]string{"id": m, "name": modelName(m)})
	}
	return map[string]any{
		"baseUrl": gateBase(g) + "/v1",
		"api":     "openai-completions",
		"apiKey":  g.Token,
		"models":  models,
	}
}

func piGateFiles(rec Record, home string) []editFile {
	return []editFile{{
		path:   filepath.Join(piAgentDir(rec, home), "models.json"),
		format: jsonKeyFormat{path: []string{"providers", "oni"}, value: piEntry},
	}}
}

func (piDriver) Wire(rec Record, home string, g Endpoint) ([]Change, error) {
	return wireFiles(rec.ID, piGateFiles(rec, home), g)
}

func (piDriver) Unwire(rec Record, home string) ([]Change, error) {
	return unwireFiles(piGateFiles(rec, home))
}

func (piDriver) WireState(rec Record, home string) string {
	return filesWireState(rec.ID, piGateFiles(rec, home))
}

// commandModels runs the record's model command.
func commandModels(ctx context.Context, rec Record) (ModelList, error) {
	if strings.TrimSpace(rec.ModelCommand) == "" {
		return ModelList{Source: SourceNone}, nil
	}
	opts, err := runModelCommand(ctx, rec.ModelCommand)
	if err != nil {
		return ModelList{}, unavailablef("Oni could not list the models of %s: %v.", rec.Name, err)
	}
	return ModelList{Models: opts, Source: SourceCommand}, nil
}

// acpModels reads the model and thinking selectors a harness reports over
// ACP.
func acpModels(ctx context.Context, rec Record) (ModelList, error) {
	opts, err := acpConfigOptions(ctx, []string{rec.Command, "acp"}, "")
	if errors.Is(err, errACPNoConfig) {
		return ModelList{}, unavailablef("%s reported no model choices over ACP.", rec.Name)
	}
	if err != nil {
		return ModelList{}, unavailablef("Oni could not reach %s over ACP.", rec.Name)
	}
	list := ModelList{Source: SourceACP}
	for _, o := range opts {
		switch {
		case o.Category == "model" || o.ID == "model":
			for _, c := range o.Options {
				list.Models = append(list.Models, wire.ModelOption{ID: c.Value, Name: c.Name, Provider: acpProvider(c.Value), Note: c.Description})
			}
		case o.Category == "thought_level" || o.ID == "thinking" || o.ID == "thought_level":
			for _, c := range o.Options {
				list.Thinking = append(list.Thinking, c.Value)
			}
		}
	}
	return list, nil
}
