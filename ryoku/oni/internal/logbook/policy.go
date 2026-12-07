package logbook

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ryoku/oni/internal/redact"
	"ryoku/oni/wire"
)

// Snippet is how many bytes of a text a line keeps.
const Snippet = 400

// whole is the longest text redacted in full before its snippet is cut. A
// longer text is redacted only up to the last token boundary inside its
// first whole bytes.
const whole = 64 << 10

// keepsText reports whether op may keep snippets of its request and answer.
func keepsText(op string) bool {
	return op == wire.OpTool || op == wire.OpAsk || op == wire.OpContext
}

// lineOf applies the policy. Every line keeps the facts: the op, who asked,
// the outcome and its error code, the duration, the harness and model, and
// the fact fields the op allows. While text is on it also keeps the
// arguments and the error, and tool calls, asks and contexts keep snippets
// of their request and answer. Every kept text is redacted and scrubbed.
func (l *Log) lineOf(e Record, text bool) line {
	ln := line{
		Time:    e.Time.UTC().Format(time.RFC3339Nano),
		Command: e.Op,
		Invoker: invoker(e.Requester),
		Harness: e.Harness,
		Via:     e.Requester.Via,
		Model:   e.Model,
		Ms:      e.Ms,
		OK:      e.OK,
		Code:    token(e.Code),
	}
	if e.Requester != (wire.Requester{}) {
		who := e.Requester
		ln.Requester = &who
	}
	args, facts := argsOf(e.Op, e.Args)
	if len(facts) > 0 {
		ln.Facts = make(map[string]string, len(facts))
		for k, v := range facts {
			if v = l.clean(v); v != "" {
				ln.Facts[k] = v
			}
		}
	}
	if !text {
		return ln
	}
	ln.Args = l.clean(args)
	ln.Error = l.clean(e.Error)
	if keepsText(e.Op) {
		ln.Request = l.clean(e.Request)
		ln.Response = l.clean(e.Response)
	}
	return ln
}

func invoker(who wire.Requester) string {
	switch {
	case who.Harness != "":
		return who.Harness
	case who.Via != "":
		return who.Via
	case who.Exe != "":
		return filepath.Base(who.Exe)
	}
	return ""
}

// clean redacts and scrubs s and cuts it to one line of at most Snippet
// bytes of valid UTF-8. A text up to whole bytes is redacted in full, so a
// secret of any length is seen entire. A longer text is redacted up to the
// last token boundary in its first whole bytes, and a token the snippet cuts
// is dropped, since a token that long may be the head of a secret.
func (l *Log) clean(s string) string {
	if s == "" {
		return ""
	}
	long := len(s) > whole
	if long {
		s = cut(s, whole)
		s = s[:strings.LastIndexFunc(s, unicode.IsSpace)+1]
	}
	s = redact.Text(s)
	if l.scrub != nil {
		s = l.scrub(s)
	}
	s = strings.ToValidUTF8(s, "\uFFFD")
	snippet := cut(s, Snippet)
	if long && len(snippet) < len(s) {
		next, _ := utf8.DecodeRuneInString(s[len(snippet):])
		if !unicode.IsSpace(next) {
			snippet = snippet[:strings.LastIndexFunc(snippet, unicode.IsSpace)+1]
		}
	}
	return strings.TrimRightFunc(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(snippet), unicode.IsSpace)
}

// cut returns at most n bytes of s without splitting a character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// argsOf turns an op's arguments into the text a line keeps while text is
// on and the facts it always keeps.
func argsOf(op string, args any) (string, map[string]string) {
	switch {
	case op == wire.OpAsk || op == wire.OpContext:
		// the prompt is the request text, kept or not by the same rule
		return "", nil
	case op == wire.OpAction:
		return actionFacts(args)
	case op == wire.OpTool:
		return toolArgs(args)
	case strings.HasPrefix(op, "use."):
		return useFacts(op, args)
	}
	return allowedFacts(op, args)
}

// decode reads args, whatever Go or JSON shape the caller passed, into v.
func decode(args any, v any) bool {
	var raw []byte
	switch a := args.(type) {
	case nil:
		return false
	case json.RawMessage:
		raw = a
	case []byte:
		raw = a
	default:
		b, err := json.Marshal(a)
		if err != nil {
			return false
		}
		raw = b
	}
	return json.Unmarshal(raw, v) == nil
}

// actionFacts keeps what an action was, never its text or picture.
func actionFacts(args any) (string, map[string]string) {
	var outer map[string]json.RawMessage
	if !decode(args, &outer) {
		return "", nil
	}
	if inner, ok := outer["action"]; ok && len(inner) > 0 && inner[0] == '{' {
		outer = nil
		if json.Unmarshal(inner, &outer) != nil {
			return "", nil
		}
	}
	var a struct {
		Action   string          `json:"action"`
		Language string          `json:"language"`
		Mode     string          `json:"mode"`
		Text     string          `json:"text"`
		Image    json.RawMessage `json:"image"`
	}
	b, _ := json.Marshal(outer)
	if json.Unmarshal(b, &a) != nil {
		return "", nil
	}
	facts := map[string]string{}
	parts := []string{}
	for _, f := range []struct{ key, value string }{{"action", a.Action}, {"language", a.Language}, {"mode", a.Mode}} {
		if word := token(f.value); word != "" {
			facts[f.key] = word
			parts = append(parts, f.key+"="+word)
		}
	}
	if a.Text != "" {
		n := strconv.Itoa(len(a.Text))
		facts["textBytes"] = n
		parts = append(parts, "text="+n+" bytes")
	}
	if len(a.Image) > 0 && string(a.Image) != "null" {
		facts["picture"] = "yes"
		parts = append(parts, "picture")
	}
	return strings.Join(parts, " "), facts
}

// token keeps a short identifier and drops anything that could be prose.
func token(s string) string {
	if s == "" || len(s) > 40 {
		return ""
	}
	for _, r := range s {
		if !(r == '-' || r == '_' || r == '.' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return ""
		}
	}
	return s
}

// toolArgs returns the tool's command line and which tool it was. Text
// typed, pasted or set on the desktop, always the last word of its command
// line, and a plan's steps are never kept: each is replaced by its length.
func toolArgs(args any) (string, map[string]string) {
	var argv []string
	if !decode(args, &argv) {
		var t wire.ToolArgs
		if !decode(args, &t) {
			return "", nil
		}
		argv = t.Argv
	}
	if len(argv) == 0 || token(argv[0]) == "" {
		return "", nil
	}
	facts := map[string]string{}
	name := argv[0]
	switch argv[0] {
	case "exec":
		if len(argv) > 1 {
			if p := token(filepath.Base(argv[1])); p != "" {
				facts["program"] = p
			}
		}
	case "apps", "browser", "system", "desktop":
		if len(argv) > 1 && token(argv[1]) != "" {
			name += " " + argv[1]
		}
	}
	facts["tool"] = name
	switch {
	case len(argv) > 2 && argv[0] == "desktop" && (argv[1] == "type" || argv[1] == "paste" || argv[1] == "set-value"):
		argv = desktopTextArgs(argv)
	case len(argv) == 2 && argv[0] == "plan":
		argv = []string{"plan", fmt.Sprintf("[%d bytes]", len(argv[1]))}
	}
	return strings.Join(argv, " "), facts
}

// useFacts keeps the item a use named and its target, and nothing else the
// caller sent: no headers, no query, no arguments, no environment.
func useFacts(op string, args any) (string, map[string]string) {
	var a struct {
		Item   string        `json:"item"`
		Method string        `json:"method"`
		URL    string        `json:"url"`
		Env    []wire.EnvRef `json:"env"`
		Set    string        `json:"set"`
		Argv   []string      `json:"argv"`
		Login  string        `json:"login"`
		Field  string        `json:"field"`
	}
	if !decode(args, &a) {
		return "", nil
	}
	facts := map[string]string{}
	var item, target string
	switch op {
	case wire.OpUseHTTP:
		// the host alone: a path or query may carry a token of its own
		item = a.Item
		if u, err := url.Parse(a.URL); err == nil {
			target = u.Hostname()
		}
		if m := token(a.Method); m != "" {
			facts["method"] = m
		}
	case wire.OpUseRun:
		names := []string{}
		if a.Set != "" {
			names = append(names, "set "+a.Set)
		}
		for _, ref := range a.Env {
			names = append(names, ref.Item)
		}
		item = strings.Join(names, ", ")
		if len(a.Argv) > 0 {
			target = a.Argv[0]
		}
	case wire.OpUseFill:
		item = a.Login
		target = token(a.Field)
	}
	if item != "" {
		facts["item"] = item
	}
	if target != "" {
		facts["target"] = target
	}
	return strings.TrimSpace(item + " " + target), facts
}

// allowed names, for each op recorded through the general path, the
// argument fields a line may keep; a dot reaches into a nested object. Every
// other field is dropped, and an op with no entry keeps its name and
// outcome only.
var allowed = map[string][]string{
	wire.OpSettingsPatch:        {"key"},
	wire.OpHarnessRegister:      {"record.id", "record.name", "record.driver"},
	wire.OpHarnessUpdate:        {"id", "shield"},
	wire.OpHarnessUnregister:    {"id"},
	wire.OpHarnessSelect:        {"id"},
	wire.OpHarnessConnect:       {"id"},
	wire.OpHarnessDisconnect:    {"id"},
	wire.OpHarnessRefresh:       {"id"},
	wire.OpHarnessModels:        {"id"},
	wire.OpHarnessModelSet:      {"id", "model", "provider", "thinking"},
	wire.OpHarnessTest:          {"id"},
	wire.OpHarnessSetupPrompt:   {"id"},
	wire.OpSessionOpen:          {"harness", "unshielded"},
	wire.OpGateSet:              {"on", "port", "savers", "stickyMinutes"},
	wire.OpGateProviderPut:      {"provider.id", "provider.kind", "provider.protocol", "provider.enabled"},
	wire.OpGateProviderRemove:   {"id"},
	wire.OpGateModelFavourite:   {"id", "on"},
	wire.OpGateRoutePut:         {"route.id", "route.name", "route.localOnly"},
	wire.OpGateRouteRemove:      {"id"},
	wire.OpGateClientCreate:     {"name", "harness", "passthrough"},
	wire.OpGateClientPut:        {"client.id", "client.name", "client.harness", "client.passthrough"},
	wire.OpGateClientRevoke:     {"id"},
	wire.OpGateTest:             {"model"},
	wire.OpApprovalsAnswer:      {"id", "verdict"},
	wire.OpApprovalsGrantRevoke: {"id"},
	wire.OpRulesSet:             {"class", "mode"},
	wire.OpProwlIndex:           {"dir"},
	wire.OpKuraGrantRevoke:      {"id"},
}

// allowedFacts keeps the fields allowed names for op, each a string, a
// number or a true or false; any other value is dropped. The text form
// lists them as name=value in the table's order.
func allowedFacts(op string, args any) (string, map[string]string) {
	fields := allowed[op]
	if len(fields) == 0 {
		return "", nil
	}
	var root map[string]json.RawMessage
	if !decode(args, &root) {
		return "", nil
	}
	facts := map[string]string{}
	parts := []string{}
	for _, path := range fields {
		value, ok := scalar(root, strings.Split(path, "."))
		if !ok {
			continue
		}
		name := path[strings.LastIndexByte(path, '.')+1:]
		facts[name] = value
		parts = append(parts, name+"="+value)
	}
	return strings.Join(parts, " "), facts
}

// scalar follows path through nested objects and returns the value there
// when it is a string, a number or a bool.
func scalar(obj map[string]json.RawMessage, path []string) (string, bool) {
	raw, ok := obj[path[0]]
	if !ok {
		return "", false
	}
	if len(path) > 1 {
		var inner map[string]json.RawMessage
		if json.Unmarshal(raw, &inner) != nil {
			return "", false
		}
		return scalar(inner, path[1:])
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "", false
	}
	switch t := v.(type) {
	case string:
		return t, t != ""
	case bool:
		return strconv.FormatBool(t), true
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), true
	}
	return "", false
}

// desktopTextFlags are the flags of the desktop verbs that carry text whose
// values name a target, not the text.
var desktopTextFlags = map[string]bool{"--app": true, "--window": true, "--element": true, "--chord": true}

// desktopTextArgs keeps a text verb's target flags and replaces every other
// word, the text, by the bytes it held, however the caller split it.
func desktopTextArgs(argv []string) []string {
	out := []string{argv[0], argv[1]}
	n, words := 0, 0
	for i := 2; i < len(argv); i++ {
		switch {
		case desktopTextFlags[argv[i]] && i+1 < len(argv):
			out = append(out, argv[i], argv[i+1])
			i++
		case argv[i] == "--focus":
			out = append(out, argv[i])
		case argv[i] == "--":
			for _, rest := range argv[i+1:] {
				n += len(rest)
				words++
			}
			i = len(argv)
		default:
			n += len(argv[i])
			words++
		}
	}
	if words > 0 {
		out = append(out, fmt.Sprintf("[%d bytes]", n))
	}
	return out
}
