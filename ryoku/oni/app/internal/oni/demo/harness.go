package demo

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ryoku/oni/wire"
)

// The sentences onid's harness package says; the demo says the same ones so
// a page reads here what it will read against the daemon.
const (
	noteOlder       = "An older Oni integration is installed; refresh %s to update it."
	noteNotOnPath   = "%s is not installed or not on PATH."
	noteHandEdited  = "Oni's Gate entry in %s's config was changed by hand; Oni leaves it alone."
	noteHermesSteps = "Oni's plugin is installed for this Hermes profile; review it, run `hermes plugins enable ryoku-oni`, then restart Hermes."
	wireHandEdited  = "Oni's entry in %s was edited by hand, so Oni leaves it alone."
)

// demoHome is the home folder the demo's config paths stand in.
func demoHome() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return "/home/demo"
}

// gateFileFor is the config file onid would wire for a driver; generic
// harnesses have none.
func gateFileFor(driver string) string {
	rel := map[string]string{
		"claude": ".claude/settings.json",
		"codex":  ".codex/oni.config.toml",
		"omp":    ".omp/agent/models.yml",
		"pi":     ".pi/agent/models.json",
		"hermes": ".hermes/config.yaml",
	}[driver]
	if rel == "" {
		return ""
	}
	return filepath.Join(demoHome(), rel)
}

func (d *Daemon) seedHarnesses() {
	yes, no := true, false
	d.harnesses = []wire.Harness{
		{
			HarnessRecord: wire.HarnessRecord{
				ID: "omp", Name: "Oh My Pi", Command: "omp", Driver: "omp", AcpArgs: []string{"acp"},
				RunArgs:   []string{"--print", "--mode", "json", "--no-context-files", "--no-session"},
				ModelArgs: []string{"--model={model}", "--thinking={thinking}"},
				SkillDir:  ".omp/agent/skills", HookFile: ".omp/agent/extensions/ryoku-oni.ts", Recommended: true,
				StateDirs: []string{"~/.cache/omp"}, Env: []string{"PI_CODING_AGENT_DIR"}, Wired: true,
			},
			Installed: true, Version: "0.31.2", Connected: wire.ConnectedYes, WireState: wire.WireOn,
			Model: "oni/smart", GateFile: gateFileFor("omp"),
		},
		{
			HarnessRecord: wire.HarnessRecord{
				ID: "claude", Name: "Claude Code", Command: "claude", Driver: "claude", AcpCommand: "claude-agent-acp",
				RunArgs:   []string{"--print", "--output-format", "json", "--no-session-persistence"},
				ModelArgs: []string{"--model", "{model}"}, SkillDir: ".claude/skills",
				StateDirs: []string{}, Env: []string{}, Wired: true,
			},
			Installed: true, Version: "2.4.11", Connected: wire.ConnectedYes, WireState: wire.WireOn,
			GateFile: gateFileFor("claude"),
		},
		{
			HarnessRecord: wire.HarnessRecord{
				ID: "codex", Name: "Codex", Command: "codex", Driver: "codex", AcpCommand: "codex-acp",
				RunArgs:   []string{"exec", "--skip-git-repo-check", "--json", "--ephemeral", "-"},
				ModelArgs: []string{"-c", "model={model}"}, SkillDir: ".agents/skills",
				Shield: &no, StateDirs: []string{}, Env: []string{},
			},
			Installed: true, Version: "0.58.0", Connected: wire.ConnectedYes, WireState: wire.WireConflict,
			Note: fmt.Sprintf(noteHandEdited, "Codex"), GateFile: gateFileFor("codex"),
		},
		{
			HarnessRecord: wire.HarnessRecord{
				ID: "pi", Name: "Pi", Command: "pi", Driver: "pi", AcpCommand: "pi-acp",
				RunArgs:   []string{"--print", "--mode", "json", "--no-context-files", "--no-session"},
				ModelArgs: []string{"--model", "{model}"}, ModelCommand: "pi --list-models",
				SkillDir: ".pi/agent/skills", HookFile: ".pi/agent/extensions/ryoku-oni.ts",
				Shield: &yes, StateDirs: []string{}, Env: []string{},
			},
			Installed: true, Version: "0.19.4", Connected: wire.ConnectedPartial, WireState: wire.WireOff,
			Note: fmt.Sprintf(noteOlder, "Pi"), GateFile: gateFileFor("pi"),
		},
		{
			HarnessRecord: wire.HarnessRecord{
				ID: "hermes", Name: "Hermes", Command: "hermes", Driver: "hermes", AcpArgs: []string{"acp"}, RunACP: true,
				SkillDir: ".hermes/skills", Recommended: true, StateDirs: []string{}, Env: []string{},
			},
			Installed: false, Connected: wire.ConnectedNo, WireState: wire.WireOff,
			Note: fmt.Sprintf(noteNotOnPath, "Hermes"), GateFile: gateFileFor("hermes"),
		},
	}
	d.selected = "omp"
	if d.options.Fresh {
		// a first run: the agents on this machine are found, and Oni has touched none of them
		d.selected = ""
		for i := range d.harnesses {
			h := &d.harnesses[i]
			h.Connected, h.Wired, h.WireState, h.Model = wire.ConnectedNo, false, wire.WireOff, ""
			if h.Installed {
				h.Note = ""
			}
		}
	}
}

func (d *Daemon) harnessCopy() []wire.Harness {
	out := make([]wire.Harness, len(d.harnesses))
	for i := range d.harnesses {
		out[i] = d.harnessView(&d.harnesses[i])
	}
	return out
}

func (d *Daemon) harness(id string) (*wire.Harness, error) {
	for i := range d.harnesses {
		if d.harnesses[i].ID == id {
			return &d.harnesses[i], nil
		}
	}
	return nil, notFound("There is no harness named %q.", id)
}

// driverStateDirs are the folders each driver keeps a harness's own state
// in, as onid reports them for a default install.
var driverStateDirs = map[string][]string{
	"omp":    {"~/.omp"},
	"claude": {"~/.claude", "~/.claude.json"},
	"codex":  {"~/.codex"},
	"pi":     {"~/.pi/agent"},
	"hermes": {"~/.hermes"},
}

// installedFiles is what connecting wrote into a harness: the skill's
// folder, the skill in it and the prompt hook where the harness takes one.
// The demo's disk never changes under Oni, so each is as Oni wrote it.
func installedFiles(h *wire.Harness) []wire.HarnessFile {
	out := []wire.HarnessFile{}
	if h.Connected == wire.ConnectedNo {
		return out
	}
	if h.SkillDir != "" {
		folder := "~/" + filepath.Join(h.SkillDir, "ryoku-oni")
		out = append(out,
			wire.HarnessFile{Path: folder, State: wire.FileIntact},
			wire.HarnessFile{Path: folder + "/SKILL.md", State: wire.FileIntact},
		)
	}
	if h.HookFile != "" {
		out = append(out, wire.HarnessFile{Path: "~/" + h.HookFile, State: wire.FileIntact})
	}
	return out
}

// acpAdapters are the ACP programs a seeded record names that this machine
// has: pi-acp is installed, the other two adapters are not. Any other
// program a record names is not found.
var acpAdapters = map[string]bool{"pi-acp": true}

// adapterHints say what to install for each adapter, in onid's words.
var adapterHints = map[string]string{
	"claude-agent-acp": "claude-agent-acp comes with Ryoku but is missing. Update or reinstall Ryoku (ryoku update) to run Claude Code over ACP.",
	"codex-acp":        "codex-acp comes with Ryoku but is missing. Update or reinstall Ryoku (ryoku update) to run Codex over ACP.",
	"pi-acp":           "Install pi-acp (npm install -g pi-acp) to run pi over ACP.",
}

// acpState is whether a record can run over ACP and, when it cannot, what
// to do about it, as onid says it. A record that does not speak ACP is not
// ready and has no note.
func acpState(h *wire.Harness) (ready bool, note string) {
	if strings.TrimSpace(h.AcpCommand) == "" && len(h.AcpArgs) == 0 {
		return false, ""
	}
	program := strings.TrimSpace(h.AcpCommand)
	found := h.Installed
	if program == "" {
		program = h.Command
	} else {
		found = acpAdapters[program]
	}
	if found {
		return true, ""
	}
	if hint, ok := adapterHints[program]; ok {
		return false, hint
	}
	return false, fmt.Sprintf("Install %s, or put it on PATH, to run %s over ACP.", program, h.Name)
}

// harnessView is one harness as a reply shows it. The model belongs to the
// harness asks run on, so only that one carries it. Files a test set by
// hand through SetHarness stand until the next connect or check.
func (d *Daemon) harnessView(h *wire.Harness) wire.Harness {
	view := *h
	view.Selected = h.ID == d.selected
	if !view.Selected {
		view.Model = ""
	}
	view.DefaultStateDirs = append([]string{}, driverStateDirs[h.Driver]...)
	view.AcpReady, view.AcpNote = acpState(h)
	if view.Files == nil {
		view.Files = installedFiles(h)
	}
	return view
}

// offered is what a harness lists: its own models and, while it is wired
// and the Gate is on, the Gate's routes.
func (d *Daemon) offered(h *wire.Harness) []wire.ModelOption {
	out := append([]wire.ModelOption{}, harnessModels[h.Driver].models...)
	if d.gate.on && h.Wired {
		out = append(out, gateModelOptions...)
	}
	return out
}

// SetHarness changes what the demo finds on the machine for one harness, as
// installing it or mending its config by hand would. Like the machine, it
// tells nobody: a page sees it when it checks again.
func (d *Daemon) SetHarness(id string, change func(h *wire.Harness)) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	h, err := d.harness(id)
	if err != nil {
		return false
	}
	change(h)
	return true
}

// rewire sets the Gate wiring of every connected harness to match the Gate's
// switch. A hand-edited entry is left alone, as onid leaves it.
func (d *Daemon) rewire() {
	for i := range d.harnesses {
		h := &d.harnesses[i]
		if h.WireState == wire.WireUnsupported || h.WireState == wire.WireConflict {
			continue
		}
		on := d.gate.on && h.Connected == wire.ConnectedYes
		h.Wired = on
		if on {
			h.WireState = wire.WireOn
		} else {
			h.WireState = wire.WireOff
		}
	}
}

// gateModelOptions are the Gate's routes as onid adds them to a wired
// harness's own list.
var gateModelOptions = []wire.ModelOption{
	{ID: "oni/auto", Name: "Auto", Provider: "oni", Note: "Gate"},
	{ID: "oni/fast", Name: "Fast", Provider: "oni", Note: "Gate"},
	{ID: "oni/smart", Name: "Smart", Provider: "oni", Note: "Gate"},
	{ID: "oni/local", Name: "Local", Provider: "oni", Note: "Gate"},
}

type harnessModelList struct {
	models   []wire.ModelOption
	source   string
	thinking []string
}

// harnessModels is what each driver's own listing returns, before the Gate's.
var harnessModels = map[string]harnessModelList{
	"omp": {
		source:   "acp",
		thinking: []string{"off", "low", "medium", "high"},
		models: []wire.ModelOption{
			{ID: "anthropic/claude-sonnet-4-5", Name: "Claude Sonnet 4.5", Provider: "anthropic", Note: "Balanced for everyday coding."},
			{ID: "anthropic/claude-opus-4-5", Name: "Claude Opus 4.5", Provider: "anthropic", Note: "The strongest, and the slowest."},
			{ID: "anthropic/claude-haiku-4-5", Name: "Claude Haiku 4.5", Provider: "anthropic", Note: "Quick answers."},
			{ID: "openai/gpt-5.1", Name: "GPT-5.1", Provider: "openai"},
			{ID: "openai/gpt-5.1-codex", Name: "GPT-5.1 Codex", Provider: "openai"},
			{ID: "google/gemini-2.5-pro", Name: "Gemini 2.5 Pro", Provider: "google"},
			{ID: "google/gemini-2.5-flash", Name: "Gemini 2.5 Flash", Provider: "google"},
			{ID: "cerebras/qwen-3-coder-480b", Name: "Qwen3 Coder 480B", Provider: "cerebras"},
			{ID: "cerebras/gpt-oss-120b", Name: "GPT OSS 120B", Provider: "cerebras"},
			{ID: "groq/llama-3.3-70b-versatile", Name: "Llama 3.3 70B", Provider: "groq"},
			{ID: "openrouter/qwen/qwen3-coder", Name: "Qwen3 Coder", Provider: "openrouter"},
			{ID: "ollama-local/qwen2.5-coder:14b", Name: "Qwen2.5 Coder 14B", Provider: "ollama-local", Note: "On this machine."},
		},
	},
	"claude": {
		source: "config",
		models: []wire.ModelOption{
			{ID: "sonnet", Name: "Sonnet", Provider: "anthropic", Note: "Through the Claude subscription."},
			{ID: "opus", Name: "Opus", Provider: "anthropic", Note: "Through the Claude subscription."},
			{ID: "haiku", Name: "Haiku", Provider: "anthropic", Note: "Through the Claude subscription."},
		},
	},
	"codex": {source: "none"},
	"pi": {
		source: "command",
		models: []wire.ModelOption{
			{ID: "anthropic/claude-sonnet-4-5", Name: "claude-sonnet-4-5", Provider: "anthropic"},
			{ID: "openai/gpt-5.1", Name: "gpt-5.1", Provider: "openai"},
			{ID: "groq/llama-3.3-70b-versatile", Name: "llama-3.3-70b-versatile", Provider: "groq"},
		},
	},
	"hermes": {source: "config"},
}

// testMillis is how long each harness takes to answer the demo's test.
var testMillis = map[string]int{"omp": 1840, "claude": 2310, "codex": 1620, "pi": 980}

var (
	harnessIDPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	harnessEnvPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

// validHarness refuses what onid's registry refuses, in its words.
func validHarness(r wire.HarnessRecord) error {
	if !harnessIDPattern.MatchString(r.ID) {
		return invalid("A harness id uses lower-case letters, digits, dots, dashes and underscores, and starts with a letter or digit.")
	}
	if r.Command == "" || strings.ContainsAny(r.Command, "\x00\n") {
		return invalid("A harness needs the command that starts it.")
	}
	for _, rel := range []string{r.SkillDir, r.HookFile} {
		if rel != "" && !filepath.IsLocal(rel) {
			return invalid("The skill folder and hook file of a harness must be paths inside the home folder.")
		}
	}
	for _, dir := range r.StateDirs {
		if !strings.HasPrefix(dir, "~/") && !filepath.IsAbs(dir) {
			return invalid("A state folder of a harness must be an absolute path or start with ~/.")
		}
	}
	for _, name := range r.Env {
		if !harnessEnvPattern.MatchString(name) {
			return invalid("%q is not an environment variable name.", name)
		}
	}
	if strings.ContainsAny(r.AcpCommand, "\x00\n") {
		return invalid("The ACP command of a harness must be one line.")
	}
	for _, arg := range r.AcpArgs {
		if strings.ContainsRune(arg, 0) {
			return invalid("An ACP argument of a harness holds a character Oni cannot pass on.")
		}
	}
	if r.RunACP && strings.TrimSpace(r.AcpCommand) == "" && len(r.AcpArgs) == 0 {
		return invalid("A harness that runs asks over ACP needs its ACP command or arguments.")
	}
	for _, entry := range r.AcpEnv {
		name, _, _ := strings.Cut(entry, "=")
		if !harnessEnvPattern.MatchString(name) || strings.ContainsAny(entry, "\x00\n") {
			return invalid("%q is not an environment variable or NAME=value.", entry)
		}
	}
	return nil
}

// harnessDriver is the driver a record runs with: its own when it names a
// known one, the built-in one of the five seeded ids, and generic otherwise.
func harnessDriver(r wire.HarnessRecord) string {
	known := map[string]bool{"claude": true, "codex": true, "omp": true, "pi": true, "hermes": true, "generic": true}
	if known[r.Driver] {
		return r.Driver
	}
	if r.Driver == "" && known[r.ID] && r.ID != "generic" {
		return r.ID
	}
	return "generic"
}

// publishHarness tells subscribers after every harness op, as onid's
// control role does: what a harness looks like on disk is part of what a
// page shows, and it changes with a connect that touches no stored record.
func (d *Daemon) publishHarness() {
	d.publish(wire.TopicHarness, wire.TopicGate, wire.TopicStatus)
}

func init() {
	quick(wire.OpHarnessList, func(c *call) (any, error) {
		if _, err := args[wire.Empty](c); err != nil {
			return nil, err
		}
		return wire.HarnessListResult{Harnesses: c.d.harnessCopy(), Selected: c.d.selected}, nil
	})

	quick(wire.OpHarnessRegister, func(c *call) (any, error) {
		a, err := args[wire.HarnessRegisterArgs](c)
		if err != nil {
			return nil, err
		}
		d, r := c.d, a.Record
		r.ID, r.Command = strings.TrimSpace(r.ID), strings.TrimSpace(r.Command)
		if r.Name == "" {
			r.Name = r.ID
		}
		r.Driver = harnessDriver(r)
		if err := validHarness(r); err != nil {
			return nil, err
		}
		// whether a harness is wired is Oni's to know, so a replacement keeps it
		r.Wired = false
		if old, err := d.harness(r.ID); err == nil {
			r.Wired = old.Wired
			old.HarnessRecord = r
			d.record(wire.Entry{Kind: "harness", Title: "Harness registered", Detail: r.Name, Outcome: "ok"})
			d.publishHarness()
			return d.harnessView(old), nil
		}
		h := wire.Harness{
			HarnessRecord: r, Installed: true, Version: "1.0.0", Connected: wire.ConnectedNo, WireState: wire.WireOff,
			GateFile: gateFileFor(r.Driver),
		}
		if r.Driver == "generic" {
			h.WireState = wire.WireUnsupported
		}
		d.harnesses = append(d.harnesses, h)
		d.record(wire.Entry{Kind: "harness", Title: "Harness registered", Detail: r.Name, Outcome: "ok"})
		d.publishHarness()
		return d.harnessView(&d.harnesses[len(d.harnesses)-1]), nil
	})

	quick(wire.OpHarnessUpdate, func(c *call) (any, error) {
		a, err := args[wire.HarnessUpdateArgs](c)
		if err != nil {
			return nil, err
		}
		h, err := c.d.harness(a.ID)
		if err != nil {
			return nil, err
		}
		next := h.HarnessRecord
		if a.Shield != nil {
			shield := *a.Shield
			next.Shield = &shield
		}
		if a.StateDirs != nil {
			next.StateDirs = append([]string{}, *a.StateDirs...)
		}
		if a.Env != nil {
			next.Env = append([]string{}, *a.Env...)
		}
		if err := validHarness(next); err != nil {
			return nil, err
		}
		h.HarnessRecord = next
		c.d.publishHarness()
		return c.d.harnessView(h), nil
	})

	quick(wire.OpHarnessUnregister, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		h, err := d.harness(strings.TrimSpace(a.ID))
		if err != nil {
			return nil, err
		}
		if err := d.disconnect(h); err != nil {
			return nil, err
		}
		id, name := h.ID, h.Name
		kept := d.harnesses[:0:0]
		for _, other := range d.harnesses {
			if other.ID != id {
				kept = append(kept, other)
			}
		}
		d.harnesses = kept
		if d.selected == id {
			d.selected = ""
		}
		d.record(wire.Entry{Kind: "harness", Title: "Harness removed", Detail: name, Outcome: "ok"})
		d.publishHarness()
		return wire.Empty{}, nil
	})

	quick(wire.OpHarnessSelect, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		h, err := d.harness(strings.TrimSpace(a.ID))
		if err != nil {
			return nil, err
		}
		changed := d.selected != h.ID
		d.choose(h)
		if changed {
			d.record(wire.Entry{Kind: "harness", Title: "Harness selected", Detail: h.Name, Outcome: "ok"})
		}
		d.publishHarness()
		return d.harnessView(h), nil
	})

	slow(wire.OpHarnessConnect, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d, id := c.d, strings.TrimSpace(a.ID)
		d.locked(func() {
			var h *wire.Harness
			if h, err = d.harness(id); err == nil && !h.Installed {
				err = wire.NewError(wire.CodeUnavailable, fmt.Sprintf(noteNotOnPath, h.Name))
			}
		})
		if err != nil {
			return nil, err
		}
		// writing the skill, the hook and the wiring takes a moment on a real disk too
		if !c.wait(2) {
			return nil, wire.NewError(wire.CodeCancelled, "Connecting was cancelled.")
		}
		var view wire.Harness
		d.locked(func() {
			h, herr := d.harness(id)
			if herr != nil {
				err = herr
				return
			}
			if h.Connected != wire.ConnectedYes {
				h.Connected, h.Note, h.Files = wire.ConnectedYes, "", nil
				if h.Driver == "hermes" {
					// files on disk do not prove the plugin loads; the user enables it
					h.Connected, h.Note = wire.ConnectedPartial, noteHermesSteps
				}
			}
			d.record(wire.Entry{Kind: "harness", Title: "Harness connected", Detail: h.Name, Outcome: "ok", DurationMs: 420})
			if d.gate.on && h.WireState == wire.WireConflict {
				err = wire.NewError(wire.CodeUnavailable, fmt.Sprintf(wireHandEdited, h.GateFile))
				d.publishHarness()
				return
			}
			if d.gate.on && h.WireState != wire.WireUnsupported && h.Connected != wire.ConnectedNo {
				h.Wired, h.WireState = true, wire.WireOn
			}
			d.publishHarness()
			view = d.harnessView(h)
		})
		if err != nil {
			return nil, err
		}
		return view, nil
	})

	quick(wire.OpHarnessDisconnect, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		h, err := d.harness(strings.TrimSpace(a.ID))
		if err != nil {
			return nil, err
		}
		if err := d.disconnect(h); err != nil {
			return nil, err
		}
		d.record(wire.Entry{Kind: "harness", Title: "Harness disconnected", Detail: h.Name, Outcome: "ok"})
		d.publishHarness()
		return d.harnessView(h), nil
	})

	quick(wire.OpHarnessRefresh, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d, id := c.d, strings.TrimSpace(a.ID)
		out := []wire.Harness{}
		for i := range d.harnesses {
			h := &d.harnesses[i]
			if id != "" && h.ID != id {
				continue
			}
			// an older integration nobody edited is brought up to date
			if h.Connected == wire.ConnectedPartial && h.Note == fmt.Sprintf(noteOlder, h.Name) {
				h.Connected, h.Note = wire.ConnectedYes, ""
			}
			// a check reads the disk again, so what a test laid there by hand is gone
			if id != "" {
				h.Files = nil
			}
			out = append(out, d.harnessView(h))
		}
		if id != "" && len(out) == 0 {
			return nil, notFound("There is no harness named %q.", id)
		}
		return wire.HarnessRefreshResult{Harnesses: out}, nil
	})

	quick(wire.OpHarnessModels, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d, id := c.d, strings.TrimSpace(a.ID)
		if id == "" {
			if id = d.selected; id == "" {
				return nil, wire.NewError(wire.CodeUnavailable, "Choose a connected harness in Oni settings.")
			}
		}
		h, err := d.harness(id)
		if err != nil {
			return nil, err
		}
		list, known := harnessModels[h.Driver]
		if !known {
			list = harnessModelList{source: "none"}
		}
		out := wire.HarnessModelsResult{Models: d.offered(h), Source: list.source, Thinking: list.thinking}
		if h.ID == d.selected {
			out.Selected = h.Model
			for _, option := range out.Models {
				if option.ID == h.Model {
					out.Provider = option.Provider
				}
			}
		}
		return out, nil
	})

	quick(wire.OpHarnessModelSet, func(c *call) (any, error) {
		a, err := args[wire.HarnessModelSetArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		h, err := d.harness(a.ID)
		if err != nil {
			return nil, err
		}
		// model names belong to one harness, so the harness, its model and the thinking level move together
		d.choose(h)
		h.Model = strings.TrimSpace(a.Model)
		d.settings.Thinking = strings.TrimSpace(a.Thinking)
		d.publishHarness()
		return d.harnessView(h), nil
	})

	slow(wire.OpHarnessTest, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d, id := c.d, strings.TrimSpace(a.ID)
		var h wire.Harness
		d.locked(func() {
			if id == "" {
				id = d.selected
			}
			var found *wire.Harness
			if found, err = d.harness(id); err == nil {
				h = *found
			}
		})
		if err != nil {
			return nil, err
		}
		if !c.step("Asking " + h.Name + " for a one-word answer.") {
			return nil, wire.NewError(wire.CodeCancelled, "The test was cancelled.")
		}
		switch {
		case !h.Installed:
			return wire.HarnessTestResult{Text: fmt.Sprintf(noteNotOnPath, h.Name), Ms: 4}, nil
		case h.Connected == wire.ConnectedPartial && h.Note != "":
			return wire.HarnessTestResult{Text: h.Note, Ms: 6}, nil
		case h.Connected != wire.ConnectedYes:
			return wire.HarnessTestResult{Text: h.Name + " is disconnected or its integration changed; connect it again in Oni settings.", Ms: 6}, nil
		}
		if !c.step("Waiting for " + h.Name + " to answer.") {
			return nil, wire.NewError(wire.CodeCancelled, "The test was cancelled.")
		}
		took := testMillis[h.ID]
		if took == 0 {
			took = 1500
		}
		d.locked(func() {
			d.record(wire.Entry{Kind: "harness", Title: "Harness tested", Detail: h.Name, Outcome: "ok", DurationMs: took})
		})
		return wire.HarnessTestResult{OK: true, Text: "OK", Ms: took}, nil
	})

	quick(wire.OpHarnessSetupPrompt, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		return wire.Text{Text: setupPrompt(strings.TrimSpace(a.ID))}, nil
	})

	quick(wire.OpSessionOpen, func(c *call) (any, error) {
		a, err := args[wire.SessionOpenArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		h, err := d.harness(a.Harness)
		if err != nil {
			return nil, err
		}
		if !h.Installed {
			return nil, wire.NewError(wire.CodeUnavailable, fmt.Sprintf(noteNotOnPath, h.Name))
		}
		shielded := d.settings.Shield
		if h.Shield != nil {
			shielded = *h.Shield
		}
		if a.Unshielded {
			shielded = false
		}
		session := d.id("session")
		d.sessions[session] = h.ID
		argv := append([]string{h.Command}, a.Argv...)
		if shielded {
			argv = append([]string{"bwrap", "--die-with-parent", "--new-session", "--", "onid", "shield-exec", "--"}, argv...)
		}
		env := []string{"ONI_SESSION=" + session}
		if h.Wired {
			env = append(env, fmt.Sprintf("ONI_GATE=http://127.0.0.1:%d", d.gate.port))
		}
		return wire.SessionOpenResult{Session: session, Argv: argv, Env: env, Shielded: shielded}, nil
	})

	quick(wire.OpSessionClose, func(c *call) (any, error) {
		a, err := args[wire.SessionCloseArgs](c)
		if err != nil {
			return nil, err
		}
		if _, ok := c.d.sessions[a.Session]; !ok {
			return nil, notFound("That session is not open.")
		}
		delete(c.d.sessions, a.Session)
		return nil, nil
	})
}

// choose makes h the harness asks run on. The model is one setting for
// all of Oni: it follows the selection when the new harness offers it too,
// and is cleared with the thinking level when it does not, so the harness
// starts on its own default.
func (d *Daemon) choose(h *wire.Harness) {
	if d.selected == h.ID {
		return
	}
	model := ""
	if old, err := d.harness(d.selected); err == nil {
		model, old.Model = old.Model, ""
	}
	keep := model == ""
	for _, option := range d.offered(h) {
		keep = keep || option.ID == model
	}
	h.Model = model
	if !keep {
		h.Model, d.settings.Thinking = "", ""
	}
	d.selected = h.ID
}

// disconnect takes Oni's wiring and files out of a harness. A hand-edited
// Gate entry stops it before anything is removed.
func (d *Daemon) disconnect(h *wire.Harness) error {
	if h.WireState == wire.WireConflict {
		return wire.NewError(wire.CodeUnavailable, fmt.Sprintf(wireHandEdited, h.GateFile))
	}
	h.Wired = false
	if h.WireState != wire.WireUnsupported {
		h.WireState = wire.WireOff
	}
	h.Connected, h.Files = wire.ConnectedNo, nil
	h.Note = ""
	if !h.Installed {
		h.Note = fmt.Sprintf(noteNotOnPath, h.Name)
	}
	return nil
}

// setupPrompt is the wizard a person pastes into a harness, as onid words it.
func setupPrompt(id string) string {
	who := "yourself (this harness)"
	if id != "" {
		who = fmt.Sprintf("yourself (the %s harness)", id)
	}
	var b strings.Builder
	b.WriteString("You are setting up Ryoku Oni integration for " + who + " on this Ryoku Linux machine.\n")
	b.WriteString("Oni is the Alt+Space desktop-assistant layer: it lets a harness answer questions about and act on this machine through the `ryoni` CLI. Work through these steps in order and report each result.\n\n")
	b.WriteString("1. Learn the Oni tool surface. Run `ryoni --help` and `ryoni context`. The tools are: apps list/find/inspect/open/close, browser open, system memory/disk/disk-usage, desktop status/list/tree/action/text/screenshot/type/key/move/click/scroll, exec <program> [args...], and wm caps/state/act for workspaces and windows.\n\n")
	b.WriteString("2. Install the Oni skill so you always know it. Print it with `ryoni skill`, then write it to your own skills directory as ryoku-oni/SKILL.md (Claude Code: ~/.claude/skills/, Codex: ~/.agents/skills/, omp: ~/.omp/agent/skills/, pi: ~/.pi/agent/skills/, Hermes: ~/.hermes/skills/, otherwise your harness's skills directory).\n\n")
	b.WriteString("3. Register yourself with Oni so the Alt+Space bar can use you:\n")
	b.WriteString("   ryoni harness register <your-id> <your-command> \"<Your Name>\" [--driver=<claude|codex|omp|pi|hermes>] [--acp] [--run-acp] [--run-args=\"<one-shot flags>\"] [--model-args=\"<flags with {model}>\"] [--model-command=\"<command printing your models>\"]\n")
	b.WriteString("   If you are Claude Code, Codex, omp, pi or Hermes under another name, pass --driver with that harness so Oni treats you exactly like it. Pass --acp if you implement the Agent Client Protocol (`<your-command> acp` works); Oni then reads your models and reasoning over ACP, and --run-acp also runs asks over ACP. Otherwise give --run-args as the flags of a one-shot run that reads the prompt on standard input, --model-args as the flag template that pins a model (for example \"--model {model}\" or \"--model={model}\"), and --model-command as a command that prints your models either as JSON {\"options\":[{\"id\",\"name\"}]} or a table whose first two columns are provider and model.\n\n")
	b.WriteString("4. Ask the user which model should be the default for quick Alt+Space asks (offer your own model list if you can produce one), then set it and make yourself the default harness:\n")
	b.WriteString("   ryoni model set <model-id>\n   ryoni harness select <your-id>\n\n")
	b.WriteString("5. Verify. Run `ryoni harness list` and confirm your row shows installed true and connected yes, then run `ryoni ask` with a trivial question and confirm a real answer comes back.\n\n")
	b.WriteString("Report what you installed, the registry row you created, and the default model you set. Do not send credentials or private provider details anywhere.\n")
	return b.String()
}
