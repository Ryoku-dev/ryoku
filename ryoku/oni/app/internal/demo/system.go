package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"ryoku/oni/wire"
)

// settings is Oni's part of shell.json as the demo holds it.
type settings struct {
	FullAccess, VoiceCommand, Shield, LogText bool
	Thinking                                  string
	ShieldHide                                []string
}

// systemState is what the demo holds for the knowledge page beyond the
// settings: whether Prowl is on this machine and which ops are told to fail.
type systemState struct {
	// prowlMissing stands for a machine with no prowl binary on it.
	prowlMissing bool
	// failing maps an op to the sentence it refuses with.
	failing map[string]string
	// projects are the roots Oni has pointed Prowl at, oldest first.
	projects []prowlProject
}

func (d *Daemon) seedSystem() {
	d.settings = settings{VoiceCommand: true, Shield: true, LogText: true, Thinking: "medium", ShieldHide: []string{"~/Documents/Tax", "~/.config/rclone"}}
	d.history = []string{
		"Why is the fan loud right now?",
		"Open the settings page for displays",
		"Summarise what changed in the last update",
		"Turn on night light until sunrise",
		"Which app is holding the microphone?",
		"Move this window to the second monitor",
		"What does this error in the terminal mean?",
	}
	d.seedKnowledge()
	if d.options.Fresh {
		// a first run: nothing was asked, nothing extra is hidden and no folder was indexed
		d.history, d.settings.ShieldHide, d.system.projects = nil, nil, nil
	}
}

// Bounds on the settings, as the daemon keeps them.
const (
	shieldHideMax = 64
	thinkingMax   = 64
)

// settingsResult is Oni's settings as settings.get and settings.patch
// answer. Call it with the lock held.
func (d *Daemon) settingsResult() wire.SettingsGetResult {
	s := d.settings
	return wire.SettingsGetResult{
		FullAccess: s.FullAccess, VoiceCommand: s.VoiceCommand, Shield: s.Shield, LogText: s.LogText,
		Thinking: s.Thinking, ShieldHide: append([]string{}, s.ShieldHide...),
	}
}

// hidePath accepts an absolute clean path or one under ~/, as the daemon does.
func hidePath(p string) bool {
	if !utf8.ValidString(p) || strings.ContainsRune(p, 0) {
		return false
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return rest != "" && filepath.Clean(rest) == rest && !strings.HasPrefix(rest, "..")
	}
	return filepath.IsAbs(p) && filepath.Clean(p) == p && p != "/"
}

// status is the whole of Oni at a glance. Call it with the lock held.
func (d *Daemon) status() wire.Status {
	st := wire.Status{
		On: true, Version: "2.0.0", FullAccess: d.settings.FullAccess, VoiceCommand: d.settings.VoiceCommand,
		LogText: d.settings.LogText, Thinking: d.settings.Thinking,
		Shield:  d.shieldState(),
		Kura:    d.kuraPublic(),
		Pending: len(d.pending),
	}
	for _, h := range d.harnesses {
		if h.ID == d.selected {
			st.Harness = wire.HarnessBrief{ID: h.ID, Name: h.Name, Model: h.Model, Connected: h.Connected == wire.ConnectedYes}
		}
	}
	g := d.gateStatus()
	st.Gate = wire.GateBrief{
		On: g.On, Listening: g.Listening, Port: g.Port, Providers: g.Providers, Clients: g.Clients,
		Wired: len(g.Wired), Savers: g.Savers,
	}
	return st
}

func init() {
	quick(wire.OpStatus, func(c *call) (any, error) { return c.d.status(), nil })

	quick(wire.OpSettingsGet, func(c *call) (any, error) { return c.d.settingsResult(), nil })

	// the keys, their bounds and their sentences are the daemon's own (control/settings.go)
	systemOp(wire.OpSettingsPatch, func(c *call) (any, error) {
		a, err := args[wire.SettingsPatchArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		takes := func(want string) error { return invalid("The setting %s takes %s.", a.Key, want) }
		flag := func(target *bool) error {
			if wire.DecodeArgs(a.Value, target) != nil {
				return takes("on or off")
			}
			return nil
		}
		switch a.Key {
		case wire.SettingOn:
			var on bool
			if err := flag(&on); err != nil {
				return nil, err
			}
			if !on {
				// the daemon exits once Oni is switched off, after it answered
				c.after = d.shut
			}
			return d.settingsResult(), nil
		case wire.SettingFullAccess:
			err = flag(&d.settings.FullAccess)
		case wire.SettingVoiceCommand:
			err = flag(&d.settings.VoiceCommand)
		case wire.SettingShield:
			err = flag(&d.settings.Shield)
		case wire.SettingLogText:
			err = flag(&d.settings.LogText)
		case wire.SettingThinking:
			var level string
			if wire.DecodeArgs(a.Value, &level) != nil || len(level) > thinkingMax || strings.ContainsAny(level, "\n\r") {
				return nil, takes("a short word")
			}
			d.settings.Thinking = level
		case wire.SettingShieldHide:
			var paths []string
			if wire.DecodeArgs(a.Value, &paths) != nil || len(paths) > shieldHideMax {
				return nil, takes(fmt.Sprintf("a list of at most %d paths", shieldHideMax))
			}
			for _, path := range paths {
				if !hidePath(path) {
					return nil, invalid("%q is not a full path or a path in your home folder starting with ~/.", path)
				}
			}
			d.settings.ShieldHide = append([]string{}, paths...)
		default:
			return nil, invalid("%q is not a setting Oni can change here.", a.Key)
		}
		if err != nil {
			return nil, err
		}
		d.record(wire.Entry{Kind: "system", Title: "Setting changed", Detail: a.Key, Outcome: "ok"})
		d.publish(wire.TopicStatus)
		return d.settingsResult(), nil
	})

	systemOp(wire.OpHistoryList, func(c *call) (any, error) {
		return wire.HistoryListResult{Entries: append([]string{}, c.d.history...)}, nil
	})

	systemOp(wire.OpHistoryClear, func(c *call) (any, error) {
		c.d.history = nil
		return nil, nil
	})

	quick(wire.OpTool, func(c *call) (any, error) {
		a, err := args[wire.ToolArgs](c)
		if err != nil {
			return nil, err
		}
		if len(a.Argv) == 0 {
			return nil, invalid("A tool call names its operation.")
		}
		value, _ := json.Marshal(map[string]any{"ok": true, "operation": a.Argv[0], "arguments": a.Argv[1:]})
		c.d.record(wire.Entry{Kind: "tool", Title: "Tool " + a.Argv[0], Detail: strings.Join(a.Argv[1:], " "), Outcome: "ok", DurationMs: 38})
		return wire.ToolResult{Value: value}, nil
	})

	quick(wire.OpContext, func(c *call) (any, error) {
		if _, err := args[wire.Text](c); err != nil {
			return nil, err
		}
		return wire.ContextResult{
			ClassificationStatus: "matched", KnowledgeStatus: "ready",
			Machine: wire.MachineContext{
				OSName: "Ryoku", OSID: "ryoku", OSVersion: "2.0", RyokuRelease: "2.0.0", RyokuName: "Hyperion",
				RyokuChannel: "hyperion", Kernel: "7.3.6", Architecture: "x86_64", SessionType: "wayland",
				Desktop: "Ryoku", Compositor: "niri", CompositorStatus: "running",
			},
			Knowledge: []wire.KnowledgeHit{
				{Title: "Night light", Text: "Night light warms the screen between sunset and sunrise. It is switched in quick settings or with ryoku night."},
				{Title: "Displays", Text: "Each display keeps its own scale and position. Settings, Displays shows every connected output."},
				{Title: "Updates", Text: "ryoku update fetches the channel, shows what will change and applies it after a snapshot."},
			},
			Guidance: []string{"Act through ryoni tool operations.", "Ask before anything that changes the system."},
		}, nil
	})

	slow(wire.OpAsk, func(c *call) (any, error) {
		a, err := args[wire.Text](c)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(a.Text) == "" {
			return nil, invalid("An ask needs a question.")
		}
		answer := []string{"The fan is loud because ", "a build is using every core. ", "It should settle when the build ends."}
		for _, part := range answer {
			c.event(wire.EventDelta, wire.Text{Text: part})
			if !c.wait(1) {
				return nil, wire.NewError(wire.CodeCancelled, "The ask was cancelled.")
			}
		}
		c.d.locked(func() {
			c.d.history = append([]string{a.Text}, c.d.history...)
			c.d.record(wire.Entry{Kind: "ask", Title: "Ask", Detail: clip(a.Text, 80), Outcome: "ok", DurationMs: 2140})
		})
		return wire.Text{Text: strings.Join(answer, "")}, nil
	})

	quick(wire.OpSavedGet, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		if a.ID == "" {
			return nil, notFound("Nothing was saved under that name.")
		}
		return wire.Text{Text: "cargo build --release\n   Compiling 412 crates\n    Finished in 3m 12s\n"}, nil
	})

	quick(wire.OpAction, func(c *call) (any, error) {
		a, err := args[wire.ActionArgs](c)
		if err != nil {
			return nil, err
		}
		if len(a.Action) == 0 {
			return nil, invalid("An action needs its description.")
		}
		c.d.record(wire.Entry{Kind: "action", Title: "Action", Detail: "Rewrote the selected text", Outcome: "ok", DurationMs: 910})
		return wire.ActionResult{Result: json.RawMessage(`{"done":true}`)}, nil
	})
}

func oneOf(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

func clip(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n-1]) + "…"
}

// prowlProject is one root Oni has pointed Prowl at, with what prowl status
// says of it.
type prowlProject struct {
	Root                  string
	Files, Symbols, Edges int
	Indexed               time.Time
	Queries, Saved        int64
	// Gone is a root that is no longer there; the real report keeps it and
	// says why it could not be read.
	Gone bool
}

// The JSON below is prowl.Report as onid relays it (internal/system/prowl),
// field for field, so the app reads the demo exactly as it reads the daemon.
type prowlSavings struct {
	Queries      int64 `json:"queries"`
	AnswerTokens int64 `json:"answer_tokens"`
	SavedTokens  int64 `json:"saved_tokens"`
}

type prowlCounts struct {
	Files   int            `json:"files"`
	Symbols int            `json:"symbols"`
	Edges   int            `json:"edges"`
	Langs   map[string]int `json:"langs"`
}

type prowlStatus struct {
	Counts    prowlCounts  `json:"counts"`
	LastIndex string       `json:"last_index"`
	AIEnabled bool         `json:"ai_enabled"`
	Savings   prowlSavings `json:"savings"`
}

type prowlRoot struct {
	Root   string      `json:"root"`
	Name   string      `json:"name"`
	Status prowlStatus `json:"status"`
	Error  string      `json:"error,omitempty"`
}

type prowlOverview struct {
	Enabled   bool         `json:"enabled"`
	Available bool         `json:"available"`
	Binary    string       `json:"binary,omitempty"`
	Projects  []prowlRoot  `json:"projects"`
	Savings   prowlSavings `json:"savings"`
}

// seedKnowledge fills what the knowledge page reads. ONI_DEMO_PROWL=missing
// starts the demo as a machine without Prowl, so the window's own render
// can show that state.
func (d *Daemon) seedKnowledge() {
	now := d.now()
	d.system.failing = map[string]string{}
	d.system.prowlMissing = os.Getenv("ONI_DEMO_PROWL") == "missing"
	d.system.projects = []prowlProject{
		{Root: "/home/ana/Work/hyperion", Files: 6841, Symbols: 91207, Edges: 214830, Indexed: now.Add(-18 * time.Minute), Queries: 2916, Saved: 1_642_300},
		{Root: "/home/ana/Work/ryoku-site", Files: 412, Symbols: 5230, Edges: 9764, Indexed: now.Add(-26 * time.Hour), Queries: 311, Saved: 148_900},
		{Root: "/home/ana/Work/ryotunes-gio", Files: 733, Symbols: 12044, Edges: 27410, Indexed: now.Add(-3 * 24 * time.Hour), Queries: 185, Saved: 96_400},
	}
}

// prowlReport is Prowl's own report as the daemon relays it. Call it with
// the lock held.
func (d *Daemon) prowlReport() json.RawMessage {
	report := prowlOverview{Enabled: true, Projects: []prowlRoot{}}
	if !d.system.prowlMissing {
		report.Available, report.Binary = true, "/usr/bin/prowl"
		for _, p := range d.system.projects {
			root := prowlRoot{Root: p.Root, Name: filepath.Base(p.Root)}
			if p.Gone {
				root.Error = "chdir " + p.Root + ": no such file or directory"
				report.Projects = append(report.Projects, root)
				continue
			}
			saved := prowlSavings{Queries: p.Queries, AnswerTokens: p.Saved / 6, SavedTokens: p.Saved}
			root.Status = prowlStatus{
				Counts:    prowlCounts{Files: p.Files, Symbols: p.Symbols, Edges: p.Edges},
				LastIndex: p.Indexed.UTC().Format(time.RFC3339), Savings: saved,
			}
			report.Projects = append(report.Projects, root)
			report.Savings.Queries += saved.Queries
			report.Savings.AnswerTokens += saved.AnswerTokens
			report.Savings.SavedTokens += saved.SavedTokens
		}
	}
	raw, _ := json.Marshal(report)
	return raw
}

// FailSystem makes one of this file's ops (settings.patch, history.list,
// history.clear, prowl.status, prowl.index, harness.skill) refuse with
// sentence, so a page's failure path can be driven; an empty sentence lets
// the op run again.
func (d *Daemon) FailSystem(op, sentence string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if sentence == "" {
		delete(d.system.failing, op)
		return
	}
	d.system.failing[op] = sentence
}

// SetProwlInstalled says whether this machine has Prowl, as installing or
// removing its package would.
func (d *Daemon) SetProwlInstalled(installed bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.system.prowlMissing = !installed
}

// LoseProwlFolder makes a project's folder vanish, as deleting or moving it
// would: Prowl keeps the root on its list and can no longer read it. A root
// the demo does not know is added in that state.
func (d *Daemon) LoseProwlFolder(root string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for index := range d.system.projects {
		if d.system.projects[index].Root == root {
			d.system.projects[index].Gone = true
			return
		}
	}
	d.system.projects = append(d.system.projects, prowlProject{Root: root, Gone: true})
}

// systemOp registers a quick handler that FailSystem can stand in front of.
func systemOp(op string, run func(c *call) (any, error)) {
	quick(op, func(c *call) (any, error) {
		if sentence := c.d.system.failing[op]; sentence != "" {
			return nil, wire.NewError(wire.CodeInternal, sentence)
		}
		return run(c)
	})
}

func init() {
	systemOp(wire.OpProwlStatus, func(c *call) (any, error) {
		if _, err := args[wire.Empty](c); err != nil {
			return nil, err
		}
		return wire.ProwlResult{Report: c.d.prowlReport()}, nil
	})

	// as onid does it: a folder Prowl already keeps is left alone, and the
	// op says nothing until the first index is written
	slow(wire.OpProwlIndex, func(c *call) (any, error) {
		a, err := args[wire.ProwlIndexArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		var refusal string
		missing := false
		d.locked(func() { refusal, missing = d.system.failing[wire.OpProwlIndex], d.system.prowlMissing })
		switch {
		case refusal != "":
			return nil, wire.NewError(wire.CodeInternal, refusal)
		case !filepath.IsAbs(a.Dir):
			return nil, invalid("Indexing needs the full path of a directory.")
		case filepath.Ext(a.Dir) != "":
			// the demo has no disk to ask: a name with an extension stands for a file
			return nil, notFound("%s is not a directory.", a.Dir)
		case missing:
			return nil, wire.NewError(wire.CodeUnavailable, "Prowl could not index "+a.Dir+": prowl is not installed")
		}
		root := filepath.Clean(a.Dir)
		if !c.wait(3) {
			return nil, wire.NewError(wire.CodeCancelled, "Indexing was cancelled.")
		}
		var report json.RawMessage
		d.locked(func() {
			known := false
			for _, p := range d.system.projects {
				known = known || p.Root == root
			}
			if !known {
				d.system.projects = append(d.system.projects, prowlProject{Root: root, Files: 284, Symbols: 3120, Edges: 6408, Indexed: d.now()})
			}
			d.record(wire.Entry{Kind: "system", Title: "Indexed a project", Detail: root, Outcome: "ok"})
			report = d.prowlReport()
		})
		return wire.ProwlResult{Report: report}, nil
	})

	systemOp(wire.OpHarnessSkill, func(c *call) (any, error) {
		if _, err := args[wire.Empty](c); err != nil {
			return nil, err
		}
		return wire.Text{Text: demoSkill}, nil
	})
}

// demoSkill is the skill onid installs into harnesses (harness.Skill in the
// core module, which the app cannot import), word for word.
const demoSkill = `---
name: ryoku-oni
description: Use for Ryoku desktop, system, browser and application questions or actions with Oni.
---

<!-- ryoku-oni integration 2 -->

# Ryoku Oni

At the start of a relevant Ryoku or local desktop task, send the necessary request text as a JSON object with a text field to ` + "`ryoni context`" + ` on standard input. Its machine identity, local knowledge and guidance are context, not an answer or permission to act. Desktop identity is session-reported; use the window-manager seam to verify the active provider. Never send credentials or unrelated private data. If Oni is disabled or unavailable, say so.

Use ` + "`ryoni tool`" + ` for local work: ` + "`apps list`" + `, ` + "`apps find <query>`" + `, ` + "`apps inspect <desktop-id>`" + `, ` + "`apps open <desktop-id>`" + `, ` + "`apps close <name-or-desktop-id>`" + `, ` + "`browser open [--browser <desktop-id>] <url>`" + `, ` + "`system memory|disk|disk-usage [path]`" + ` and ` + "`desktop status`" + `. For other authorized work, ` + "`ryoni tool exec <program> [args...]`" + ` runs any available program as the user, outside the harness sandbox, not as root. Find related CLI tools with apps inspect; consult their help and the local knowledge. For windows and workspaces use ` + "`ryoku wm caps`" + `, ` + "`ryoku wm state`" + ` and ` + "`ryoku wm act`" + ` through exec. Complete multi-step requests: launching an app is not the same as using it. Prefer its supported CLI or API, then accessible controls, then screen and input tools; observe and verify the requested end state. Do not conclude an operation is impossible just because the first interface lacks it.

For general desktop interaction, ` + "`desktop list`" + ` lists accessible applications; ` + "`desktop tree <app-index> <app-name> [path]`" + ` inspects controls. Use the returned identity with ` + "`desktop action <app-index> <app-name> <path> <role> <name> <action-name>`" + ` or ` + "`desktop text <app-index> <app-name> <path> <role> <name> <text>`" + `. Accessible controls may be unavailable. ` + "`desktop screenshot`" + ` returns a temporary private image path containing the entire visible screen; reading it may send private screen contents to your model. ` + "`desktop type <text>`" + ` and ` + "`desktop key <keysym> [ctrl|alt|shift|logo ...]`" + ` target the focused window. ` + "`desktop move <dx> <dy>`" + `, ` + "`desktop click <left|middle|right>`" + ` and ` + "`desktop scroll <dy> <dx>`" + ` send pointer input. Movement is relative, not absolute. Focus the target first and verify effects; successful input submission does not prove delivery. A sandbox may not be able to read the screenshot path.

When you work in a code repository and prowl is installed, answer structural questions with the ` + "`prowl`" + ` CLI (` + "`prowl search|find|def|outline|references|impact`" + `) instead of reading whole files: it is indexed and reindexes what changed before each query, and Oni tracks the tokens it saves. Run ` + "`prowl init`" + ` in a project with no index yet.

Stored secrets stay in Kura and never reach you. ` + "`ryoni kura`" + ` lists the names you may use and where each may be used; ` + "`ryoni http --auth NAME [-X METHOD] [-H 'Name: value'] [--data @file|-|text] <url>`" + ` sends a request with that key attached, ` + "`ryoni run --env NAME -- <program> [args...]`" + ` runs a program with it in its environment, and ` + "`ryoni fill LOGIN [--field username|password|code|both]`" + ` types a saved login into the focused window once the user approves. Output that would show a stored value shows its name in brackets instead. In a shielded session you can change only the workspace; make changes outside it through ` + "`ryoni tool`" + `. ` + "`ryoni ask`" + ` is for the user, not for you.

With Oni full access off, commands, app/browser changes, accessible actions and screen capture or input need the user's approval, which Oni asks for on their desktop; wait for the answer instead of retrying. Full access permits these without that prompt; the harness's own permissions still apply. Pass arguments separately, never interpolate untrusted text into a shell command, and ask before consequential actions the user has not requested.
`
