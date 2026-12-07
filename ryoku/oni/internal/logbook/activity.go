package logbook

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

// Kinds of timeline entry.
const (
	KindAsk     = "ask"
	KindContext = "context"
	KindAction  = "action"
	KindTool    = "tool"
	KindUse     = "use"
	KindControl = "control"
	KindModel   = "model"
	KindKura    = "kura"
)

// Page sizes for Activity.
const (
	DefaultPage = 50
	MaxPage     = 500
)

// batch is how many rows a paged source is asked for at a time.
const batch = 200

// Activity returns one page of the timeline, newest first: the request log,
// the Gate's request rows and Kura's events, merged by time and filtered by
// kind and search. more reports whether older entries match. A page never
// ends inside a millisecond unless the whole page shares it, so passing the
// last entry's Time as the next Before misses nothing.
func (l *Log) Activity(f wire.ActivityListArgs) ([]wire.Entry, bool) {
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultPage
	}
	limit = min(limit, MaxPage)
	sources := []source{l.logSource(f.Before)}
	if l.gate != nil {
		sources = append(sources, &paged{before: f.Before, fetch: func(n int, before int64) []wire.Entry {
			rows := l.gate(n, before)
			out := make([]wire.Entry, len(rows))
			for i, r := range rows {
				out[i] = gateEntry(r)
			}
			return out
		}})
	}
	if l.kura != nil {
		sources = append(sources, &paged{before: f.Before, fetch: func(n int, before int64) []wire.Entry {
			events := l.kura(n, before)
			out := make([]wire.Entry, len(events))
			for i, e := range events {
				out[i] = kuraEntry(e)
			}
			return out
		}})
	}
	query := strings.ToLower(strings.TrimSpace(f.Query))
	found := make([]wire.Entry, 0, limit+1)
	for len(found) <= limit {
		best := -1
		var head wire.Entry
		for i, s := range sources {
			e, ok := s.peek()
			if ok && (best < 0 || e.Time > head.Time) {
				best, head = i, e
			}
		}
		if best < 0 {
			break
		}
		sources[best].pop()
		if (len(f.Kinds) == 0 || slices.Contains(f.Kinds, head.Kind)) && matches(head, query) {
			found = append(found, head)
		}
	}
	if len(found) <= limit {
		return found, false
	}
	page := found[:limit]
	if boundary := found[limit].Time; page[limit-1].Time == boundary {
		cut := limit
		for cut > 0 && page[cut-1].Time == boundary {
			cut--
		}
		if cut > 0 {
			page = page[:cut]
		}
	}
	return page, true
}

func matches(e wire.Entry, query string) bool {
	if query == "" {
		return true
	}
	if strings.Contains(strings.ToLower(e.Title), query) ||
		strings.Contains(strings.ToLower(e.Detail), query) ||
		strings.Contains(strings.ToLower(e.Requester.Harness), query) ||
		strings.Contains(strings.ToLower(e.Requester.Via), query) {
		return true
	}
	for _, v := range e.Fields {
		if strings.Contains(strings.ToLower(v), query) {
			return true
		}
	}
	return false
}

// source yields entries newest first.
type source interface {
	peek() (wire.Entry, bool)
	pop()
}

type slice struct{ entries []wire.Entry }

func (s *slice) peek() (wire.Entry, bool) {
	if len(s.entries) == 0 {
		return wire.Entry{}, false
	}
	return s.entries[0], true
}

func (s *slice) pop() { s.entries = s.entries[1:] }

func (l *Log) logSource(before int64) source {
	lines := l.lines()
	out := make([]wire.Entry, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		e, ok := l.logEntry(lines[i])
		if ok && (before <= 0 || e.Time < before) {
			out = append(out, e)
		}
	}
	// a clock stepped back or two writers racing can leave lines a little
	// out of order; the merge needs them newest first
	slices.SortStableFunc(out, func(a, b wire.Entry) int { return cmp.Compare(b.Time, a.Time) })
	return &slice{entries: out}
}

// paged reads a source the control role pages by time. Rows that share the
// millisecond the last batch ended on are fetched again and skipped by
// count, so a batch boundary inside a millisecond loses nothing.
type paged struct {
	fetch  func(limit int, before int64) []wire.Entry
	before int64
	buf    []wire.Entry
	done   bool
	last   int64
	same   int
	any    bool
}

func (p *paged) peek() (wire.Entry, bool) {
	if len(p.buf) == 0 && !p.done {
		p.refill()
	}
	if len(p.buf) == 0 {
		return wire.Entry{}, false
	}
	return p.buf[0], true
}

func (p *paged) pop() {
	e := p.buf[0]
	p.buf = p.buf[1:]
	if p.any && e.Time == p.last {
		p.same++
	} else {
		p.last, p.same, p.any = e.Time, 1, true
	}
}

func (p *paged) refill() {
	before := p.before
	skip := 0
	if p.any {
		before, skip = p.last+1, p.same
	}
	rows := p.fetch(batch, before)
	if len(rows) < batch {
		p.done = true
	}
	for len(rows) > 0 && skip > 0 && rows[0].Time == p.last {
		rows, skip = rows[1:], skip-1
	}
	if len(rows) == 0 {
		// a whole batch inside one millisecond: nothing older can be reached
		p.done = true
	}
	p.buf = rows
}

func (l *Log) name(harness string) string {
	if l.names != nil {
		if n := l.names(harness); n != "" {
			return n
		}
	}
	return harness
}

func (l *Log) logEntry(ln line) (wire.Entry, bool) {
	t := millis(ln.Time)
	if t == 0 || ln.Command == "" {
		return wire.Entry{}, false
	}
	sum := sha256.New()
	_ = json.NewEncoder(sum).Encode(ln)
	facts := ln.Facts
	if ln.Command == wire.OpTool && facts["tool"] == "" {
		_, facts = toolArgs(strings.Fields(ln.Args))
	}
	e := wire.Entry{
		ID:         "log:" + hex.EncodeToString(sum.Sum(nil)[:8]),
		Time:       t,
		Kind:       kindOf(ln.Command),
		Title:      l.logTitle(ln, facts),
		Detail:     ln.Args,
		Outcome:    outcome(ln.OK),
		DurationMs: ln.Ms,
		Fields:     map[string]string{},
	}
	if e.Detail == "" {
		e.Detail = ln.Request
	}
	if ln.Requester != nil {
		e.Requester = *ln.Requester
	} else {
		e.Requester.Harness, e.Requester.Via = ln.Harness, ln.Via
	}
	for k, v := range facts {
		e.Fields[k] = v
	}
	for k, v := range map[string]string{"harness": ln.Harness, "model": ln.Model, "error": ln.Error, "code": ln.Code, "op": ln.Command} {
		if v != "" {
			e.Fields[k] = v
		}
	}
	return e, true
}

func outcome(ok bool) string {
	if ok {
		return "ok"
	}
	return "failed"
}

func kindOf(op string) string {
	switch {
	case op == wire.OpAsk:
		return KindAsk
	case op == wire.OpContext:
		return KindContext
	case op == wire.OpAction:
		return KindAction
	case op == wire.OpTool:
		return KindTool
	case strings.HasPrefix(op, "use."):
		return KindUse
	}
	return KindControl
}

// toolTitles name a tool call as done and, for one that was refused, what
// it would have done.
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
	wire.OpSettingsPatch:            "Changed a setting",
	wire.OpHistoryClear:             "Cleared the ask history",
	wire.OpHarnessRegister:          "Registered a harness",
	wire.OpHarnessUnregister:        "Removed a harness",
	wire.OpHarnessSelect:            "Chose a harness",
	wire.OpHarnessConnect:           "Connected a harness",
	wire.OpHarnessDisconnect:        "Disconnected a harness",
	wire.OpHarnessUpdate:            "Changed a harness",
	wire.OpHarnessRefresh:           "Checked the harnesses again",
	wire.OpHarnessModelSet:          "Chose a model",
	wire.OpSessionOpen:              "Started a harness session",
	wire.OpSessionClose:             "Ended a harness session",
	wire.OpGateSet:                  "Changed the Gate",
	wire.OpGateProviderPut:          "Saved a model provider",
	wire.OpGateProviderRemove:       "Removed a model provider",
	wire.OpGateModelFavourite:       "Changed a favourite model",
	wire.OpGateRoutePut:             "Saved a Gate route",
	wire.OpGateRouteRemove:          "Removed a Gate route",
	wire.OpGateClientCreate:         "Added a Gate client",
	wire.OpGateClientPut:            "Changed a Gate client",
	wire.OpGateClientRevoke:         "Removed a Gate client",
	wire.OpApprovalsAnswer:          "Answered an approval",
	wire.OpApprovalsGrantRevoke:     "Took back a permission",
	wire.OpRulesSet:                 "Changed an approval rule",
	wire.OpKuraLock:                 "Locked Kura",
	wire.OpKuraUnlockPrompt:         "Asked to unlock Kura",
	wire.OpProwlIndex:               "Indexed a project",
	wire.OpChatNew:                  "Started a chat",
	wire.OpChatPrompt:               "Sent a chat message",
	wire.OpChatCancel:               "Stopped a chat turn",
	wire.OpChatStop:                 "Stopped a chat",
	wire.OpChatDelete:               "Deleted a chat",
	wire.OpChatRename:               "Renamed a chat",
	wire.OpChatSetModel:             "Chose a chat model",
	wire.OpChatSetMode:              "Changed a chat's mode",
	wire.OpChatSetOption:            "Changed a chat option",
	wire.OpChatPermission:           "Answered a harness's question",
	wire.OpBrowserInstall:           "Installed browser use",
	wire.OpBrowserRemove:            "Removed browser use",
	wire.OpGateModelSet:             "Changed a model's settings",
	wire.OpGateModelTestTools:       "Tested a model's tools",
	wire.OpGateDeciderSet:           "Changed the decision model",
	wire.OpGateDeciderTest:          "Tested the decision model",
	wire.OpGateLocalPut:             "Saved a llama.cpp server",
	wire.OpGateLocalRemove:          "Removed a llama.cpp server",
	wire.OpGateLocalDeciderStart:    "Started the local decision model",
	wire.OpGateLocalDeciderStop:     "Stopped the local decision model",
	wire.OpGateLocalDeciderDownload: "Downloaded a decision model",
}

func (l *Log) logTitle(ln line, facts map[string]string) string {
	switch ln.Command {
	case wire.OpAsk:
		if ln.Harness == "" {
			return "Asked a harness"
		}
		return "Asked " + l.name(ln.Harness)
	case wire.OpContext:
		return "Looked up local context"
	case wire.OpAction:
		if facts["picture"] != "" {
			return "Acted on a picture"
		}
		return "Ran a text action"
	case wire.OpTool:
		tool := facts["tool"]
		refused := ln.Code == wire.CodeDenied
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
		case strings.HasPrefix(tool, "browser "):
			return "Used the browser"
		}
		return "Used a tool"
	case wire.OpUseHTTP:
		return withTarget("Asked to use "+orSomething(facts["item"]), " for ", facts["target"])
	case wire.OpUseRun:
		return withTarget("Asked to run "+orSomething(facts["target"]), " with ", facts["item"])
	case wire.OpUseFill:
		return "Asked to fill in " + orSomething(facts["item"])
	}
	if title, ok := opTitles[ln.Command]; ok {
		return title
	}
	return "Handled " + ln.Command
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
	ok := r.Error == "" && r.Status >= 200 && r.Status < 300
	return wire.Entry{
		ID:         "gate:" + r.ID,
		Time:       r.Time,
		Kind:       KindModel,
		Title:      title,
		Detail:     detail,
		Outcome:    outcome(ok),
		Ref:        r.ID,
		Requester:  wire.Requester{Harness: r.Harness},
		DurationMs: r.DurationMs,
		Fields:     fields,
	}
}

// kuraEntry titles one Kura event by the kinds the keeper records: an
// unlock, a use (http, run, fill) of an item for a target, and the admin
// changes, which name a setting or an item and say what changed in Target.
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
	sum := sha256.Sum256([]byte(strconv.FormatInt(e.Time, 10) + "\x00" + e.Kind + "\x00" + e.Item + "\x00" + e.Target + "\x00" + e.Requester))
	fields := map[string]string{}
	for k, v := range map[string]string{"item": e.Item, "kind": e.Kind, "target": e.Target, "requester": e.Requester, "verdict": e.Verdict} {
		if v != "" {
			fields[k] = v
		}
	}
	return wire.Entry{
		ID:      "kura:" + hex.EncodeToString(sum[:8]),
		Time:    e.Time,
		Kind:    KindKura,
		Title:   title,
		Detail:  e.Note,
		Outcome: result,
		Ref:     e.Item,
		Fields:  fields,
	}
}
