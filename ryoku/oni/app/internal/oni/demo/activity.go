package demo

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// The demo's timeline is built the way onid's logbook builds the real one:
// every recorded op is a request-log line under the logText policy, and the
// timeline merges those lines with the Gate's request rows and, while Kura
// is open, Kura's own events. Kinds, titles, outcomes and fields below are
// the logbook's, so the page that reads them is drawn against what onid
// will send it.

// Kinds of timeline entry.
const (
	kindAsk     = "ask"
	kindContext = "context"
	kindAction  = "action"
	kindTool    = "tool"
	kindUse     = "use"
	kindControl = "control"
	kindModel   = "model"
	kindKura    = "kura"
)

// snippet is how many bytes of a text a log line keeps.
const snippet = 400

// activityState is what the timeline keeps beside the daemon's own fields.
type activityState struct {
	// failing holds the sentence an op answers with instead of running.
	failing map[string]string
	// next is the place in the script of live events.
	next int
	// told is the newest Gate request already announced on the timeline.
	told string
}

// logged is one op the daemon answered, before the logging policy.
type logged struct {
	op string
	// args is the text form of the arguments; facts are the fields a line
	// keeps whatever the policy.
	args  string
	facts map[string]string
	who   wire.Requester
	// harness and model are what answered an ask.
	harness, model string
	// request and response are the texts of a tool call, an ask or a lookup.
	request, response string
	ms                int
	// problem is the sentence a failed op returned and code its wire code.
	problem, code string
}

// toolTitles name a tool call as done and, for one that was refused, what
// it would have done: the logbook's own words.
var toolTitles = map[string][2]string{
	"exec":               {"Ran a command", "run a command"},
	"apps open":          {"Opened an app", "open an app"},
	"apps close":         {"Closed an app", "close an app"},
	"apps list":          {"Looked through the apps", "look through the apps"},
	"apps find":          {"Looked through the apps", "look through the apps"},
	"apps inspect":       {"Looked through the apps", "look through the apps"},
	"browser open":       {"Opened a web page", "open a web page"},
	"browser show":       {"Opened a web page", "open a web page"},
	"desktop screenshot": {"Took a screenshot", "take a screenshot"},
	"desktop type":       {"Typed text", "type text"},
	"desktop key":        {"Pressed a key", "press a key"},
	"desktop move":       {"Used the pointer", "use the pointer"},
	"desktop click":      {"Used the pointer", "use the pointer"},
	"desktop scroll":     {"Used the pointer", "use the pointer"},
	"desktop action":     {"Acted on a window", "act on a window"},
	"desktop set-value":  {"Acted on a window", "act on a window"},
	"desktop paste":      {"Pasted text", "paste text"},
	"desktop status":     {"Read the desktop", "read the desktop"},
	"desktop list":       {"Read the desktop", "read the desktop"},
	"desktop windows":    {"Read the desktop", "read the desktop"},
	"desktop state":      {"Read the desktop", "read the desktop"},
	"desktop wait":       {"Read the desktop", "read the desktop"},
	"plan":               {"Ran a desktop plan", "run a desktop plan"},
}

var opTitles = map[string]string{
	wire.OpSettingsPatch:        "Changed a setting",
	wire.OpHistoryClear:         "Cleared the ask history",
	wire.OpHarnessRegister:      "Registered a harness",
	wire.OpHarnessUnregister:    "Removed a harness",
	wire.OpHarnessSelect:        "Chose a harness",
	wire.OpHarnessConnect:       "Connected a harness",
	wire.OpHarnessDisconnect:    "Disconnected a harness",
	wire.OpHarnessUpdate:        "Changed a harness",
	wire.OpHarnessRefresh:       "Checked the harnesses again",
	wire.OpHarnessModelSet:      "Chose a model",
	wire.OpSessionOpen:          "Started a harness session",
	wire.OpSessionClose:         "Ended a harness session",
	wire.OpGateSet:              "Changed the Gate",
	wire.OpGateProviderPut:      "Saved a model provider",
	wire.OpGateProviderRemove:   "Removed a model provider",
	wire.OpGateModelFavourite:   "Changed a favourite model",
	wire.OpGateRoutePut:         "Saved a Gate route",
	wire.OpGateRouteRemove:      "Removed a Gate route",
	wire.OpGateClientCreate:     "Added a Gate client",
	wire.OpGateClientPut:        "Changed a Gate client",
	wire.OpGateClientRevoke:     "Removed a Gate client",
	wire.OpApprovalsAnswer:      "Answered an approval",
	wire.OpApprovalsGrantRevoke: "Took back a permission",
	wire.OpRulesSet:             "Changed an approval rule",
	wire.OpKuraLock:             "Locked Kura",
	wire.OpKuraUnlockPrompt:     "Asked to unlock Kura",
	wire.OpProwlIndex:           "Indexed a project",
}

func kindOf(op string) string {
	switch {
	case op == wire.OpAsk:
		return kindAsk
	case op == wire.OpContext:
		return kindContext
	case op == wire.OpAction:
		return kindAction
	case op == wire.OpTool:
		return kindTool
	case strings.HasPrefix(op, "use."):
		return kindUse
	}
	return kindControl
}

// harnessName is the name people know a harness by, or its id.
func (d *Daemon) harnessName(id string) string {
	for _, h := range d.harnesses {
		if h.ID == id && h.Name != "" {
			return h.Name
		}
	}
	return id
}

func orSomething(s string) string {
	if s == "" {
		return "a stored item"
	}
	return s
}

func withTarget(head, join, target string) string {
	if target == "" {
		return head
	}
	return head + join + target
}

func (d *Daemon) logTitle(l logged) string {
	switch l.op {
	case wire.OpAsk:
		if l.harness == "" {
			return "Asked a harness"
		}
		return "Asked " + d.harnessName(l.harness)
	case wire.OpContext:
		return "Looked up local context"
	case wire.OpAction:
		if l.facts["picture"] != "" {
			return "Acted on a picture"
		}
		return "Ran a text action"
	case wire.OpTool:
		tool := l.facts["tool"]
		refused := l.code == wire.CodeDenied
		if title, ok := toolTitles[tool]; ok {
			if refused {
				return "Was not allowed to " + title[1]
			}
			return title[0]
		}
		switch {
		case refused:
			return "Was not allowed to use a tool"
		case strings.HasPrefix(tool, "system"):
			return "Read system facts"
		}
		return "Used a tool"
	case wire.OpUseHTTP:
		return withTarget("Asked to use "+orSomething(l.facts["item"]), " for ", l.facts["target"])
	case wire.OpUseRun:
		return withTarget("Asked to run "+orSomething(l.facts["target"]), " with ", l.facts["item"])
	case wire.OpUseFill:
		return "Asked to fill in " + orSomething(l.facts["item"])
	}
	if title, ok := opTitles[l.op]; ok {
		return title
	}
	return "Handled " + l.op
}

// cut returns at most snippet bytes of s on one line, without splitting a
// character.
func cut(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	if len(s) <= snippet {
		return s
	}
	n := snippet
	for n > 0 && s[n]&0xc0 == 0x80 {
		n--
	}
	return strings.TrimSpace(s[:n])
}

// lineOf applies the logging policy to one op at one moment: every line
// keeps the facts, and only while text is on does it keep the arguments,
// the error's sentence and, for tool calls, asks and lookups, snippets of
// the request and the answer.
func (d *Daemon) lineOf(at time.Time, l logged, text bool) (wire.Entry, wire.LogLine) {
	invoker := l.who.Harness
	if invoker == "" {
		invoker = l.who.Exe
	}
	line := wire.LogLine{
		Time: ms(at), Command: l.op, Invoker: invoker, Harness: l.harness, Model: l.model,
		Ms: l.ms, OK: l.problem == "" && l.code == "", Error: l.code,
	}
	if text {
		line.Args = cut(l.args)
		if l.problem != "" {
			line.Error = cut(l.problem)
		}
		if l.op == wire.OpTool || l.op == wire.OpAsk || l.op == wire.OpContext {
			line.Request, line.Response = cut(l.request), cut(l.response)
		}
	}
	entry := wire.Entry{
		ID: "log:" + d.id("line"), Time: line.Time, Kind: kindOf(l.op), Title: d.logTitle(l),
		Detail: line.Args, Outcome: "failed", Requester: l.who, DurationMs: l.ms, Fields: map[string]string{},
	}
	if line.OK {
		entry.Outcome = "ok"
	}
	if entry.Detail == "" {
		entry.Detail = line.Request
	}
	if entry.Requester == (wire.Requester{}) {
		entry.Requester.Harness = l.harness
	}
	for k, v := range l.facts {
		entry.Fields[k] = v
	}
	problem := ""
	if text {
		problem = cut(l.problem)
	}
	for k, v := range map[string]string{"harness": l.harness, "model": l.model, "error": problem, "code": l.code, "op": l.op} {
		if v != "" {
			entry.Fields[k] = v
		}
	}
	return entry, line
}

// gateEntry is the timeline entry one Gate request row becomes.
func gateEntry(r wire.RequestRow) wire.Entry {
	title := "Model request that no provider answered"
	if r.Provider != "" {
		title = "Model request to " + r.Provider
	}
	detail := r.Requested
	if r.Model != "" && r.Model != r.Requested {
		detail = strings.TrimSpace(r.Requested + " answered by " + r.Model)
	}
	fields := map[string]string{
		"attempts": strconv.Itoa(r.Attempts),
		"status":   strconv.Itoa(r.Status),
		"input":    strconv.Itoa(r.Input),
		"output":   strconv.Itoa(r.Output),
	}
	for k, v := range map[string]string{"client": r.Client, "protocol": r.Protocol, "requested": r.Requested, "provider": r.Provider, "model": r.Model, "reason": r.Reason, "error": r.Error} {
		if v != "" {
			fields[k] = v
		}
	}
	outcome := "failed"
	if r.Error == "" && r.Status >= 200 && r.Status < 300 {
		outcome = "ok"
	}
	return wire.Entry{
		ID: "gate:" + r.ID, Time: r.Time, Kind: kindModel, Title: title, Detail: detail, Outcome: outcome,
		Ref: r.ID, Requester: wire.Requester{Harness: r.Harness}, DurationMs: r.DurationMs, Fields: fields,
	}
}

// kuraEntry is the timeline entry one Kura event becomes.
func kuraEntry(e wire.KuraEvent) wire.Entry {
	var title string
	switch e.Kind {
	case "unlock":
		title = "Unlocked Kura"
	case "http", "run", "fill", "use":
		title = "Used " + orSomething(e.Item)
		if e.Target != "" {
			title += " for " + e.Target
		}
	case "reveal":
		title = "Showed " + orSomething(e.Item) + " in Oni"
	case "passphrase":
		title = "Changed the Kura passphrase"
	case "recovery":
		title = "Replaced the Kura recovery code"
	case "autoUnlock":
		title = "Turned unlocking Kura at login " + e.Target
	case "options":
		title = "Changed when Kura locks itself"
	default:
		title = "Changed Kura"
		if e.Item != "" {
			title = "Changed " + e.Item + " in Kura"
		}
	}
	if e.Note == "" && e.Kind == "change" {
		e.Note = e.Target
	}
	result := e.Outcome
	if result == "" {
		result = e.Verdict
	}
	fields := map[string]string{}
	for k, v := range map[string]string{"item": e.Item, "kind": e.Kind, "target": e.Target, "requester": e.Requester, "verdict": e.Verdict} {
		if v != "" {
			fields[k] = v
		}
	}
	return wire.Entry{
		ID:   "kura:" + strconv.FormatInt(e.Time, 36) + ":" + e.Kind + ":" + e.Item,
		Time: e.Time, Kind: kindKura, Title: title, Detail: e.Note, Outcome: result, Ref: e.Item, Fields: fields,
	}
}

// keep puts one recorded op at the head of the log and the timeline and
// returns its entry. Call it with the lock held.
func (d *Daemon) keep(at time.Time, l logged) wire.Entry {
	entry, line := d.lineOf(at, l, d.settings.LogText)
	d.timeline = append([]wire.Entry{entry}, d.timeline...)
	d.logLines = append(d.logLines, line)
	return entry
}

// refusal is the code and the sentence onid logs for a call that ended as
// outcome: the broker's words for a tool, the keeper's for a use of item.
func refusal(kind, outcome, item string) (code, sentence string) {
	use := kind == kindUse
	switch outcome {
	case "denied":
		if use {
			return wire.CodeDenied, "The use of " + orSomething(item) + " was denied."
		}
		return wire.CodeDenied, "Oni was not allowed to do this."
	case "cancelled":
		if use {
			return wire.CodeCancelled, "The request was cancelled."
		}
		return wire.CodeCancelled, "The request was cancelled before anyone answered its approval."
	case "timeout":
		if use {
			return wire.CodeTimeout, "Nobody answered the approval in time."
		}
		return wire.CodeTimeout, "The tool operation took too long and was stopped."
	case "locked":
		return wire.CodeLocked, "Kura locked again before it could be used."
	}
	return wire.CodeInternal, "Oni could not finish this."
}

// record takes an entry another part of the demo made in its own words,
// keeps it in the logbook's, and tells the subscribers. Call it with the
// lock held.
func (d *Daemon) record(entry wire.Entry) {
	at := d.now()
	if entry.Time != 0 {
		at = time.UnixMilli(entry.Time)
	}
	harness := wire.Requester{Session: "session-omp-7f3a", Harness: "omp", Exe: "omp", Pid: 48211, Shielded: true}
	if entry.Requester != (wire.Requester{}) {
		harness = entry.Requester
	}
	// an answered approval comes as the question it was: its title and its subject
	approval := entry.Fields["answer"] != ""
	ok := entry.Outcome == "" || entry.Outcome == "ok"
	l := logged{who: wire.Requester{Exe: "ryoni-app", Pid: 4411}, ms: entry.DurationMs}
	switch entry.Kind {
	case "gate":
		if entry.Ref != "" {
			// a failed request is told by its own row, as every request is
			return
		}
		l.op, l.args, l.facts = wire.OpGateSet, "on="+strconv.FormatBool(strings.HasSuffix(entry.Title, " on")), map[string]string{}
	case kindTool:
		argv := append([]string{strings.TrimPrefix(entry.Title, "Tool ")}, strings.Fields(entry.Detail)...)
		if approval {
			// the subject is the tool's own command line, or the program an exec was to run
			if rest, tool := strings.CutPrefix(entry.Detail, "ryoni tool "); tool {
				argv = strings.Fields(rest)
			} else {
				argv = append([]string{"exec"}, strings.Fields(entry.Detail)...)
			}
		}
		l.op, l.who = wire.OpTool, harness
		l.args, l.facts = toolLine(argv)
		if ok {
			l.response = `{"ok":true}`
		}
	case kindAsk:
		l.op, l.who, l.harness, l.request = wire.OpAsk, wire.Requester{Exe: "ryoku-shell", Pid: 2104}, d.selected, entry.Detail
		l.response = "The fan is loud because a build is using every core. It should settle when the build ends."
	case kindAction:
		l.op, l.who, l.harness = wire.OpAction, wire.Requester{Exe: "ryoku-shell", Pid: 2104}, d.selected
		l.args, l.facts = "action=rewrite text=212 bytes", map[string]string{"action": "rewrite", "textBytes": "212"}
	case kindUse:
		// the keeper wrote its own event for the use; this is the log's line for the request
		l.op, l.who, l.facts = wire.OpUseHTTP, harness, map[string]string{}
		method, target, _ := strings.Cut(entry.Detail, " ")
		switch {
		case approval:
			// "omp wants to use NAME" over "METHOD host/path"
			_, item, _ := strings.Cut(entry.Title, " wants to use ")
			host, _, _ := strings.Cut(target, "/")
			l.facts["item"], l.facts["method"], l.facts["target"] = item, method, host
		case strings.HasPrefix(entry.Title, "Ran "):
			l.op = wire.OpUseRun
			l.facts["target"] = strings.TrimPrefix(entry.Title, "Ran ")
		case strings.HasPrefix(entry.Title, "Typed "):
			l.op = wire.OpUseFill
			l.facts["item"] = strings.TrimPrefix(entry.Title, "Typed ")
		default:
			l.facts["item"], l.facts["method"], l.facts["target"] = strings.TrimPrefix(entry.Title, "Used "), method, target
		}
		l.args = strings.TrimSpace(l.facts["item"] + " " + l.facts["target"])
	case "harness":
		ops := map[string]string{
			"Harness registered": wire.OpHarnessRegister, "Harness removed": wire.OpHarnessUnregister,
			"Harness selected": wire.OpHarnessSelect, "Harness connected": wire.OpHarnessConnect,
			"Harness disconnected": wire.OpHarnessDisconnect,
		}
		l.op = ops[entry.Title]
		if l.op == "" {
			// onid keeps no log line for a harness test
			return
		}
		id := entry.Detail
		for _, h := range d.harnesses {
			if h.Name == entry.Detail {
				id = h.ID
			}
		}
		l.args, l.facts = "id="+id, map[string]string{"id": id}
	default:
		l.op, l.args, l.facts = wire.OpSettingsPatch, "key="+entry.Detail, map[string]string{"key": entry.Detail}
	}
	for key, value := range l.facts {
		if value == "" {
			delete(l.facts, key)
		}
	}
	if !ok {
		l.code, l.problem = refusal(entry.Kind, entry.Outcome, l.facts["item"])
	}
	d.send(wire.TopicActivity, d.keep(at, l))
}

// toolLine is a tool call's command line and which tool it was. Text typed
// or set on the desktop is replaced by its length.
func toolLine(argv []string) (string, map[string]string) {
	facts := map[string]string{}
	if len(argv) == 0 {
		return "", facts
	}
	name := argv[0]
	switch argv[0] {
	case "exec":
		if len(argv) > 1 {
			program := argv[1]
			if at := strings.LastIndexByte(program, '/'); at >= 0 {
				program = program[at+1:]
			}
			facts["program"] = program
		}
	case "apps", "browser", "system", "desktop":
		if len(argv) > 1 {
			name += " " + argv[1]
		}
	}
	facts["tool"] = name
	switch {
	case len(argv) > 2 && argv[0] == "desktop" && (argv[1] == "type" || argv[1] == "paste" || argv[1] == "set-value"):
		n := 0
		for _, a := range argv[2:] {
			n += len(a)
		}
		argv = []string{argv[0], argv[1], "[" + strconv.Itoa(n) + " bytes]"}
	case len(argv) == 2 && argv[0] == "plan":
		// a plan's steps are never kept, only how long it was
		argv = []string{"plan", "[" + strconv.Itoa(len(argv[1])) + " bytes]"}
	}
	return strings.Join(argv, " "), facts
}

// tool is a tool call as a logged op.
func tool(who wire.Requester, took int, response string, argv ...string) logged {
	args, facts := toolLine(argv)
	return logged{op: wire.OpTool, args: args, facts: facts, who: who, ms: took, response: response}
}

// ask is a question put to a harness as a logged op.
func ask(who wire.Requester, harness, model, question, answer string, took int) logged {
	return logged{op: wire.OpAsk, who: who, harness: harness, model: model, request: question, response: answer, ms: took}
}

// refused marks an op as one the daemon answered with an error.
func (l logged) refused(code, sentence string) logged {
	l.code, l.problem = code, sentence
	return l
}

func (d *Daemon) seedActivity() {
	d.activity = activityState{failing: map[string]string{}}
	// what the other seeds noted goes: the script below is the whole past, and a first run has none
	d.timeline, d.logLines = nil, nil
	if d.options.Fresh {
		// no harness is connected on a first run, so nothing happens by itself either
		return
	}
	now := d.now()
	omp := wire.Requester{Session: "session-omp-7f3a", Harness: "omp", Exe: "omp", Pid: 48211, Shielded: true}
	claude := wire.Requester{Session: "session-claude-21c9", Harness: "claude", Exe: "claude", Pid: 51877, Shielded: true}
	bar := wire.Requester{Exe: "ryoku-shell", Pid: 2104}
	app := wire.Requester{Exe: "ryoni-app", Pid: 4411}
	cli := wire.Requester{Exe: "ryoni", Pid: 61420}
	control := func(op, args string, took int, facts map[string]string) logged {
		return logged{op: op, args: args, facts: facts, who: app, ms: took}
	}
	use := func(op string, who wire.Requester, took int, item, target, method string) logged {
		facts := map[string]string{"item": item, "target": target}
		if method != "" {
			facts["method"] = method
		}
		return logged{op: op, args: strings.TrimSpace(item + " " + target), facts: facts, who: who, ms: took}
	}
	type past struct {
		ago time.Duration
		l   logged
	}
	// a working day told backwards: asks from the bar, tool calls from harnesses, uses of stored keys
	script := []past{
		{50 * time.Second, tool(claude, 64, `{"focused":"zen","title":"ryoku-dev/ryoku: Pull requests"}`, "desktop", "state", "--app", "zen", "--window", "1")},
		{75 * time.Second, tool(claude, 2210, `{"ok":true,"steps":3,"completed":3}`, "plan", `{"steps":[{"op":"state"},{"op":"click"},{"op":"type"}]}`)},
		{90 * time.Second, tool(claude, 184, `{"ok":true,"action":{"path":"accessibility","verified":true}}`, "desktop", "click", "--app", "zen", "--element", "14")},
		{105 * time.Second, tool(omp, 420, `{"ok":true,"snapshot":"- heading \"Pull requests\" [ref=e1]"}`, "browser", "snapshot", "--interactive")},
		{110 * time.Second, tool(omp, 96, `{"ok":true}`, "browser", "click", "@e4")},
		{2 * time.Minute, ask(bar, "omp", "oni/smart", "Why is the fan loud right now?", "The fan is loud because a build is using every core. It should settle when the build ends.", 2140)},
		{3 * time.Minute, tool(omp, 120, `{"ok":true,"stdout":"k10temp-pci-00c3\nTctl: +84.6 C\nfan1: 4980 RPM"}`, "exec", "sensors")},
		{12 * time.Minute, logged{op: wire.OpContext, who: omp, ms: 18, request: "night light schedule", response: `{"knowledge":[{"title":"Night light"}]}`}},
		{25 * time.Minute, use(wire.OpUseHTTP, omp, 212, "GITHUB_TOKEN", "api.github.com", "GET")},
		{26 * time.Minute, use(wire.OpUseRun, omp, 880, "GITHUB_TOKEN", "gh", "")},
		{31 * time.Minute, tool(omp, 96, `{"ok":true}`, "apps", "open", "ryoku-hub")},
		{44 * time.Minute, logged{op: wire.OpAction, args: "action=rewrite text=212 bytes", facts: map[string]string{"action": "rewrite", "textBytes": "212"}, who: bar, harness: "omp", ms: 910}},
		{52 * time.Minute, tool(omp, 12, `{"compositor":"niri","windows":7}`, "desktop", "status")},
		{57 * time.Minute, control(wire.OpApprovalsAnswer, "id=5d1f0c2a9b7e4a36 verdict=deny", 2, map[string]string{"id": "5d1f0c2a9b7e4a36", "verdict": "deny"})},
		{58 * time.Minute, tool(claude, 8400, "", "exec", "rm", "-rf", "~/.cache/ryoku").refused(wire.CodeDenied, "The command was not approved.")},
		{71 * time.Minute, ask(bar, "omp", "oni/fast", "Open the settings page for displays", "Settings is open on Displays.", 1320)},
		{2 * time.Hour, tool(omp, 240, `{"ok":true,"picture":"captures/7f3a-0004.png"}`, "desktop", "screenshot", "--window", "focused")},
		{3 * time.Hour, use(wire.OpUseRun, omp, 380, "set site", "psql", "")},
		{3*time.Hour + 5*time.Minute, ask(bar, "omp", "oni/smart", "Summarise what changed in the last update", "Forty packages moved; the kernel went to 7.3.6 and the shell gained the Oni page.", 3410)},
		{5 * time.Hour, control(wire.OpGateSet, "on=true", 140, map[string]string{"on": "true"})},
		{14 * time.Hour, logged{op: wire.OpKuraLock, who: cli, ms: 6}},
		{15 * time.Hour, tool(omp, 54, `{"ok":true}`, "exec", "ryoku", "night", "on")},
		{15*time.Hour + time.Minute, ask(bar, "omp", "oni/fast", "Turn on night light until sunrise", "Night light is on until 07:41.", 1180)},
		{17 * time.Hour, logged{op: wire.OpAction, args: "action=explain picture", facts: map[string]string{"action": "explain", "picture": "yes"}, who: bar, harness: "omp", ms: 2760}},
		{19 * time.Hour, tool(omp, 4200, `{"ok":true,"stdout":"40 packages can be updated."}`, "exec", "ryoku", "update", "--check")},
		{21 * time.Hour, ask(bar, "omp", "oni/smart", "Which app is holding the microphone?", "Zen Browser holds it, from a tab on meet.google.com.", 1640)},
		{26 * time.Hour, use(wire.OpUseHTTP, claude, 9100, "STRIPE_SECRET_KEY", "api.stripe.com", "POST").refused(wire.CodeDenied, "The use of STRIPE_SECRET_KEY was denied.")},
		{27 * time.Hour, control(wire.OpHarnessConnect, "id=claude", 420, map[string]string{"id": "claude"})},
		{28 * time.Hour, control(wire.OpSettingsPatch, "key=shield", 3, map[string]string{"key": "shield"})},
		{30 * time.Hour, ask(bar, "omp", "", "Move this window to the second monitor", "", 610).refused(wire.CodeCancelled, "The ask was cancelled.")},
		{2 * 24 * time.Hour, use(wire.OpUseFill, omp, 640, "GitHub", "both", "")},
		{2*24*time.Hour + time.Minute, tool(omp, 310, `{"ok":true}`, "browser", "open", "github.com/login")},
		{2*24*time.Hour + time.Hour, ask(bar, "pi", "", "What does this error in the terminal mean?", "", 30000).refused(wire.CodeTimeout, "Pi did not answer within 30 seconds.")},
		{3 * 24 * time.Hour, control(wire.OpRulesSet, "class=exec mode=ask", 2, map[string]string{"class": "exec", "mode": "ask"})},
	}
	for i := len(script) - 1; i >= 0; i-- {
		entry, line := d.lineOf(now.Add(-script[i].ago), script[i].l, true)
		d.timeline = append([]wire.Entry{entry}, d.timeline...)
		d.logLines = append(d.logLines, line)
	}
	if len(d.gate.rows) > 0 {
		d.activity.told = d.gate.rows[0].ID
	}
	if d.options.Tick {
		d.wg.Add(1)
		go d.live()
	}
}

// happenings is the script of live events, played in a loop.
func happenings() []logged {
	omp := wire.Requester{Session: "session-omp-7f3a", Harness: "omp", Exe: "omp", Pid: 48211, Shielded: true}
	claude := wire.Requester{Session: "session-claude-21c9", Harness: "claude", Exe: "claude", Pid: 51877, Shielded: true}
	bar := wire.Requester{Exe: "ryoku-shell", Pid: 2104}
	return []logged{
		tool(omp, 88, `{"ok":true,"stdout":"On branch oni-revision\nnothing to commit"}`, "exec", "git", "status", "--short"),
		ask(bar, "omp", "oni/fast", "How much disk is left on this machine?", "412 GB of 1.8 TB are free on the main disk.", 1480),
		tool(omp, 31, `{"ok":true,"stdout":"/dev/nvme0n1p2  1.8T  1.4T  412G"}`, "exec", "df", "-h", "/"),
		tool(claude, 140, `{"ok":true,"picture":"captures/21c9-0011.png"}`, "desktop", "screenshot", "--window", "focused"),
		{op: wire.OpUseHTTP, args: "CLOUDFLARE_API_TOKEN api.cloudflare.com", facts: map[string]string{"item": "CLOUDFLARE_API_TOKEN", "target": "api.cloudflare.com", "method": "GET"}, who: omp, ms: 264},
		tool(claude, 6200, "", "exec", "sudo", "pacman", "-Syu").refused(wire.CodeDenied, "The command was not approved."),
		{op: wire.OpContext, who: claude, ms: 22, request: "how updates are applied", response: `{"knowledge":[{"title":"Updates"}]}`},
		tool(omp, 18, `{"ok":true,"typed":14}`, "desktop", "type", "ryoku update"),
		tool(claude, 1840, `{"ok":true,"steps":2,"completed":2}`, "plan", `{"steps":[{"op":"click"},{"op":"type"}]}`),
		tool(omp, 380, `{"ok":true,"snapshot":"- link \"Issues\" [ref=e2]"}`, "browser", "snapshot", "--compact"),
	}
}

// Happen plays the next n events of the live script, as if harnesses had
// just called them: each becomes a log line under the logText setting as it
// stands, and the subscribers hear of it.
func (d *Daemon) Happen(n int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	script := happenings()
	for range n {
		l := script[d.activity.next%len(script)]
		d.activity.next++
		at := d.now()
		// two lines never share a millisecond, so each is a page boundary of its own
		if len(d.timeline) > 0 && ms(at) <= d.timeline[0].Time {
			at = time.UnixMilli(d.timeline[0].Time + 1)
		}
		d.send(wire.TopicActivity, d.keep(at, l))
	}
}

// FailActivity makes activity.list or log.tail answer with a refusal, so a
// reader's failure state can be shown; an empty sentence lets it run again.
func (d *Daemon) FailActivity(op, sentence string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if sentence == "" {
		delete(d.activity.failing, op)
		return
	}
	d.activity.failing[op] = sentence
}

// live is the timeline's life while the demo ticks: now and then a harness
// does something. A finished Gate request tells of itself.
func (d *Daemon) live() {
	defer d.wg.Done()
	beat := time.NewTicker(5600 * time.Millisecond)
	defer beat.Stop()
	for {
		select {
		case <-d.ctx.Done():
			return
		case <-beat.C:
		}
		d.mu.Lock()
		on := d.on
		d.mu.Unlock()
		if on {
			d.Happen(1)
		}
	}
}

// tellRequests announces the Gate requests that finished since the last
// look, oldest first. Call it with the lock held.
func (d *Daemon) tellRequests() {
	rows := d.gate.rows
	fresh := 0
	for fresh < len(rows) && fresh < 16 && rows[fresh].ID != d.activity.told {
		fresh++
	}
	if len(rows) > 0 {
		d.activity.told = rows[0].ID
	}
	for i := fresh - 1; i >= 0; i-- {
		d.send(wire.TopicActivity, gateEntry(rows[i]))
	}
}

// matches reports whether e belongs to a search, the way the logbook
// decides it.
func matches(e wire.Entry, query string) bool {
	if query == "" {
		return true
	}
	if strings.Contains(strings.ToLower(e.Title), query) ||
		strings.Contains(strings.ToLower(e.Detail), query) ||
		strings.Contains(strings.ToLower(e.Requester.Harness), query) {
		return true
	}
	for _, v := range e.Fields {
		if strings.Contains(strings.ToLower(v), query) {
			return true
		}
	}
	return false
}

// merged is the whole timeline, newest first: the log's entries, the Gate's
// request rows and, while Kura is open, its events. Call it with the lock
// held.
func (d *Daemon) merged() []wire.Entry {
	all := make([]wire.Entry, 0, len(d.timeline)+len(d.gate.rows)+len(d.kura.events))
	all = append(all, d.timeline...)
	for _, row := range d.gate.rows {
		all = append(all, gateEntry(row))
	}
	if d.kura.exists && !d.kura.locked {
		// the record is sealed, so a locked Kura shows none
		for _, event := range d.kura.events {
			all = append(all, kuraEntry(event))
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Time > all[j].Time })
	return all
}

func init() {
	quick(wire.OpActivityList, func(c *call) (any, error) {
		a, err := args[wire.ActivityListArgs](c)
		if err != nil {
			return nil, err
		}
		if sentence := c.d.activity.failing[wire.OpActivityList]; sentence != "" {
			return nil, wire.NewError(wire.CodeUnavailable, sentence)
		}
		limit := a.Limit
		if limit <= 0 {
			limit = 50
		}
		limit = min(limit, 500)
		kinds := map[string]bool{}
		for _, kind := range a.Kinds {
			kinds[kind] = true
		}
		query := strings.ToLower(strings.TrimSpace(a.Query))
		found := make([]wire.Entry, 0, limit+1)
		for _, e := range c.d.merged() {
			if a.Before > 0 && e.Time >= a.Before || len(kinds) > 0 && !kinds[e.Kind] || !matches(e, query) {
				continue
			}
			found = append(found, e)
			if len(found) > limit {
				break
			}
		}
		if len(found) <= limit {
			return wire.ActivityListResult{Entries: found}, nil
		}
		// a page never ends inside a millisecond unless the whole page shares it, so the last entry's time is a safe place to go on from
		page := found[:limit]
		if boundary := found[limit].Time; page[limit-1].Time == boundary {
			end := limit
			for end > 0 && page[end-1].Time == boundary {
				end--
			}
			if end > 0 {
				page = page[:end]
			}
		}
		return wire.ActivityListResult{Entries: page, More: true}, nil
	})

	quick(wire.OpLogTail, func(c *call) (any, error) {
		a, err := args[wire.LogTailArgs](c)
		if err != nil {
			return nil, err
		}
		if sentence := c.d.activity.failing[wire.OpLogTail]; sentence != "" {
			return nil, wire.NewError(wire.CodeUnavailable, sentence)
		}
		if a.N <= 0 {
			a.N = 20
		}
		lines := c.d.logLines
		if len(lines) > a.N {
			lines = lines[len(lines)-a.N:]
		}
		return wire.LogTailResult{Lines: append([]wire.LogLine{}, lines...)}, nil
	})
}
