package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Oni lets the Alt+Space bar pick a provider and model for the request. The
// mechanism differs per harness: pi, omp, codex and claude take a per-call
// --model/--provider, while hermes runs over ACP and reads its model from
// ~/.hermes/config.yaml. So the override is applied only where the harness
// accepts it, and discovery reports what each harness actually exposes.

type modelChoice struct {
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
	Thinking string `json:"thinking,omitempty"`
}

type modelOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider,omitempty"`
	Harness  string `json:"harness,omitempty"`
	Reason   bool   `json:"reasoning,omitempty"`
	Current  bool   `json:"current,omitempty"`
}

type modelReport struct {
	Harness    string          `json:"harness"`
	Selectable bool            `json:"selectable"`
	Note       string          `json:"note,omitempty"`
	Current    modelChoice     `json:"current"`
	Options    []modelOption   `json:"options"`
	Harnesses  []harnessOption `json:"harnesses,omitempty"`
	Config     []configOption  `json:"config,omitempty"`
}

// harnessOption is one selectable harness in the picker's rail.
type harnessOption struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Connected bool   `json:"connected"`
	Current   bool   `json:"current"`
	Pickable  bool   `json:"pickable"`
	ACP       bool   `json:"acp,omitempty"`
}

// harnessPickable reports whether a harness can offer any models at all. Codex
// and Claude keep no discoverable catalog here, so the picker omits them rather
// than showing an empty list.
func harnessPickable(h harnessDefinition) bool {
	if h.acp && h.id != "hermes" {
		return true
	}
	if h.modelCommand != "" {
		return len(runModelCommand(h.modelCommand)) > 0
	}
	if h.id == "hermes" {
		_, opts := hermesModels()
		return len(opts) > 0
	}
	return len(catalogModels(filepath.Join(homeOrEmpty(), "."+h.id), h.id)) > 0
}

// configOption is a non-model ACP selector (thinking, mode, speed) with its
// real values, straight from the harness.
type configOption struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Category string         `json:"category,omitempty"`
	Current  string         `json:"current"`
	Options  []configChoice `json:"options"`
}

type configChoice struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// assistantModelSettings reads the selected provider/model from Oni settings.
func assistantModelSettings() modelChoice {
	dir, err := os.UserConfigDir()
	if err != nil {
		return modelChoice{}
	}
	f, err := os.Open(filepath.Join(dir, "ryoku", "shell.json"))
	if err != nil {
		return modelChoice{}
	}
	defer f.Close()
	var config struct {
		Oni struct {
			Model    string `json:"model"`
			Provider string `json:"provider"`
			Thinking string `json:"thinking"`
		} `json:"oni"`
	}
	if json.NewDecoder(io.LimitReader(f, 1024*1024)).Decode(&config) != nil {
		return modelChoice{}
	}
	return modelChoice{Model: strings.TrimSpace(config.Oni.Model), Provider: strings.TrimSpace(config.Oni.Provider), Thinking: strings.TrimSpace(config.Oni.Thinking)}
}

// expandModelArgs fills a registry model-args template ({model}, {thinking})
// with the chosen values, dropping placeholders that have no value, so any
// harness's flag style works without per-harness code.
func expandModelArgs(template string, c modelChoice) []string {
	if strings.TrimSpace(template) == "" {
		return nil
	}
	model := qualifiedModel(c)
	thinking := c.Thinking
	isBareFlag := func(t string) bool {
		return strings.HasPrefix(t, "-") && !strings.Contains(t, "=") && !strings.Contains(t, "{")
	}
	var out []string
	for _, tok := range strings.Fields(template) {
		hasModel := strings.Contains(tok, "{model}")
		hasThink := strings.Contains(tok, "{thinking}")
		val := strings.ReplaceAll(tok, "{model}", model)
		val = strings.ReplaceAll(val, "{thinking}", thinking)
		drop := (hasModel && model == "") || (hasThink && (thinking == "" || thinking == "auto"))
		if drop {
			// a space-separated flag loses its value: drop the flag too
			if len(out) > 0 && isBareFlag(out[len(out)-1]) {
				out = out[:len(out)-1]
			}
			continue
		}
		if val == "" {
			continue
		}
		out = append(out, val)
	}
	return out
}

// qualifiedModel folds the provider into omp/pi's "provider/id" model syntax.
func qualifiedModel(c modelChoice) string {
	if c.Provider != "" && !strings.Contains(c.Model, "/") {
		return c.Provider + "/" + c.Model
	}
	return c.Model
}

// modelsCommand backs `ryoku-oni models [harness]`. For a harness that speaks
// ACP (omp) it reads the real model, thinking, mode and speed selectors from
// the running harness; the rest keep their own discovery. Without an argument
// it reports the harness currently selected in Oni settings.
func modelsCommand(args []string, out io.Writer) error {
	want := ""
	if len(args) > 0 {
		want = strings.TrimSpace(args[0])
	}
	selected, err := assistantSelection()
	if err != nil && want == "" {
		return err
	}
	id := selected.id
	if want != "" {
		id = want
	}
	report := modelReport{Harness: id, Selectable: true, Current: assistantModelSettings()}
	report.Harnesses = installedHarnesses(id)

	entry, hasEntry := registryLookup(id)
	if hasEntry && entry.acp && id != "hermes" {
		opts, aerr := acpConfigOptions([]string{entry.command, "acp"}, "")
		if aerr != nil {
			report.Selectable = false
			report.Note = "Could not reach " + id + " over ACP: " + aerr.Error()
			report.Options = []modelOption{}
			return writeJSON(out, report)
		}
		var models []modelOption
		var config []configOption
		for _, o := range opts {
			if o.Category == "model" || o.ID == "model" {
				for _, c := range o.Options {
					models = append(models, modelOption{
						ID: c.Value, Name: c.Name, Provider: acpProvider(c.Value), Harness: id,
						Current: c.Value == o.CurrentValue,
					})
				}
				if report.Current.Model == "" {
					report.Current = modelChoice{Model: o.CurrentValue}
				}
				continue
			}
			co := configOption{ID: o.ID, Name: o.Name, Category: o.Category, Current: o.CurrentValue}
			for _, c := range o.Options {
				co.Options = append(co.Options, configChoice{Value: c.Value, Name: c.Name, Description: c.Description})
			}
			config = append(config, co)
		}
		report.Options = models
		report.Config = config
		if report.Options == nil {
			report.Options = []modelOption{}
		}
		return writeJSON(out, report)
	}

	var opts []modelOption
	switch {
	case id == "hermes":
		_, opts = hermesModels()
		report.Selectable = false
		report.Note = "Hermes selects its model in its own config; run `hermes model` to change it."
	case hasEntry && entry.modelCommand != "":
		opts = runModelCommand(entry.modelCommand)
	default:
		opts = catalogModels(filepath.Join(homeOrEmpty(), "."+id), id)
	}
	for i := range opts {
		opts[i].Harness = id
		opts[i].Current = opts[i].ID == report.Current.Model
	}
	report.Options = opts
	if report.Options == nil {
		report.Options = []modelOption{}
	}
	return writeJSON(out, report)
}

// installedHarnesses lists every harness Oni knows, flagging which are present,
// which are connected, which speak ACP, and which is selected. The picker only
// lets you switch to a connected harness, so choosing one never breaks chat.
func installedHarnesses(current string) []harnessOption {
	connected := map[string]bool{}
	if v, err := harnessCommand([]string{"list"}); err == nil {
		if data, merr := json.Marshal(v); merr == nil {
			var wrapper struct {
				Harnesses []harnessStatus `json:"harnesses"`
			}
			if json.Unmarshal(data, &wrapper) == nil {
				for _, s := range wrapper.Harnesses {
					connected[s.ID] = s.Connected
				}
			}
		}
	}
	regs := registry()
	list := make([]harnessOption, 0, len(regs))
	for _, h := range regs {
		_, err := exec.LookPath(h.command)
		list = append(list, harnessOption{ID: h.id, Name: h.name, Installed: err == nil, Connected: connected[h.id], Current: h.id == current, Pickable: harnessPickable(h), ACP: h.acp})
	}
	return list
}

func homeOrEmpty() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// hermesModels reads the current model and the configured provider models from
// ~/.hermes/config.yaml with a minimal line scan (no YAML dependency).
func hermesModels() (modelChoice, []modelOption) {
	home := homeOrEmpty()
	if home == "" {
		return modelChoice{}, nil
	}
	f, err := os.Open(filepath.Join(home, ".hermes", "config.yaml"))
	if err != nil {
		return modelChoice{}, nil
	}
	defer f.Close()
	var current modelChoice
	var options []modelOption
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	section := ""  // "model" or "providers"
	provider := "" // current provider under providers:
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		key := strings.TrimSpace(strings.SplitN(strings.TrimLeft(line, " "), ":", 2)[0])
		value := ""
		if parts := strings.SplitN(strings.TrimLeft(line, " "), ":", 2); len(parts) == 2 {
			value = strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		}
		switch {
		case indent == 0 && key == "model":
			section, provider = "model", ""
		case indent == 0 && key == "providers":
			section, provider = "providers", ""
		case indent == 0 && key != "model" && key != "providers":
			section = ""
		case section == "model" && indent == 2 && key == "provider":
			current.Provider = value
		case section == "model" && indent == 2 && key == "default":
			current.Model = value
		case section == "providers" && indent == 2 && value == "":
			provider = key
		case section == "providers" && indent >= 4 && key == "-":
			if m := strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimLeft(line, " "), "-")), `"'`); m != "" && provider != "" {
				options = append(options, modelOption{ID: m, Name: m, Provider: provider, Current: provider == current.Provider && m == current.Model})
			}
		}
	}
	if current.Model != "" {
		options = append(options, modelOption{ID: current.Model, Name: current.Model, Provider: current.Provider, Current: true})
	}
	return current, options
}

// runModelCommand asks a harness to list its models. It accepts either JSON
// ({options:[{id,name,provider,reasoning}]}) or a whitespace table whose first
// two columns are provider and model (pi's --list-models shape).
func runModelCommand(cmdline string) []modelOption {
	parts := strings.Fields(cmdline)
	if len(parts) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, parts[0], parts[1:]...).Output()
	if err != nil {
		return nil
	}
	var doc struct {
		Options []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Provider  string `json:"provider"`
			Reasoning bool   `json:"reasoning"`
		} `json:"options"`
	}
	if json.Unmarshal(out, &doc) == nil && len(doc.Options) > 0 {
		opts := make([]modelOption, 0, len(doc.Options))
		for _, o := range doc.Options {
			name := o.Name
			if name == "" {
				name = o.ID
			}
			opts = append(opts, modelOption{ID: o.ID, Name: name, Provider: o.Provider, Reason: o.Reasoning})
		}
		return opts
	}
	return parseModelTable(out)
}

func parseModelTable(out []byte) []modelOption {
	var opts []modelOption
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 5 || f[0] == "provider" {
			continue
		}
		provider, model := f[0], f[1]
		key := provider + "/" + model
		if seen[key] {
			continue
		}
		seen[key] = true
		opts = append(opts, modelOption{ID: model, Name: model, Provider: provider, Reason: strings.EqualFold(f[4], "yes")})
	}
	return opts
}

// ompModels best-effort scans omp's models.yml for "id:" / "name:" pairs under
// providers. omp keeps a mixed inline-JSON and block YAML format, so this reads
// identifiers and provider keys line by line rather than fully parsing YAML.
func ompModels(path string) []modelOption {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var options []modelOption
	seen := map[string]bool{}
	provider := ""
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 256*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || trimmed == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 2 && strings.HasSuffix(trimmed, ":") && !strings.Contains(trimmed, "models") && !strings.Contains(trimmed, "baseUrl") {
			provider = strings.TrimSuffix(trimmed, ":")
		}
		if id := extractID(trimmed); id != "" {
			key := provider + "/" + id
			if !seen[key] {
				seen[key] = true
				options = append(options, modelOption{ID: id, Name: id, Provider: provider})
			}
		}
	}
	return options
}

// extractID pulls a model id from either `"id":"x"` (inline JSON) or `- id: x`
// / `id: x` (block) without a YAML dependency.
func extractID(trimmed string) string {
	if i := strings.Index(trimmed, `"id"`); i >= 0 {
		rest := trimmed[i+len(`"id"`):]
		if c := strings.Index(rest, ":"); c >= 0 {
			rest = strings.TrimSpace(rest[c+1:])
			if q := strings.Trim(rest, `",`); q != "" && strings.HasPrefix(rest, `"`) {
				if e := strings.Index(q, `"`); e >= 0 {
					return q[:e]
				}
			}
		}
	}
	if strings.HasPrefix(trimmed, "- id:") {
		return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- id:")), `"'`)
	}
	if strings.HasPrefix(trimmed, "id:") {
		return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "id:")), `"'`)
	}
	return ""
}

// catalogModels best-effort: a harness that keeps a plain model list file.
func catalogModels(dir, id string) []modelOption {
	var options []modelOption
	seen := map[string]bool{}
	for _, name := range []string{"models.txt", "models.json"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if strings.HasSuffix(name, ".json") {
			var list []string
			if json.Unmarshal(data, &list) == nil {
				for _, m := range list {
					if m != "" && !seen[m] {
						seen[m] = true
						options = append(options, modelOption{Name: m})
					}
				}
			}
		} else {
			scanner := bufio.NewScanner(strings.NewReader(string(data)))
			for scanner.Scan() {
				if m := strings.TrimSpace(scanner.Text()); m != "" && !seen[m] {
					seen[m] = true
					options = append(options, modelOption{Name: m})
				}
			}
		}
	}
	return options
}
