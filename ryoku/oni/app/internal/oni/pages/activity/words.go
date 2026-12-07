package activity

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// names turns a harness id into the name people know it by.
type names = map[string]string

// who says who asked for an entry in the fewest words, and whether those
// words are a name to set in the value face.
func who(e wire.Entry, n names) (string, bool) {
	if e.Kind == kindKura {
		label := e.Fields["requester"]
		if name, ok := n[label]; ok {
			return name, false
		}
		// the keeper names a process as "file (pid)"
		if file, _, cut := strings.Cut(label, " ("); cut {
			return pages.Program(file)
		}
		return pages.Program(label)
	}
	if e.Kind == kindModel && e.Requester.Harness == "" {
		return e.Fields["client"], true
	}
	return pages.Asker(e.Requester, n)
}

// verdict is how an entry ended, in a word, and the tone of that end. Idle
// means it went as asked. An end that went as asked only after a retry takes
// the warning tone and a mark, so it is found among the plain ones.
type verdict struct {
	text string
	tone palette.Tone
	icon *widget.Icon
}

func number(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	return n, err == nil
}

func outcome(e wire.Entry) verdict {
	switch {
	case e.Outcome == "ok":
		if attempts, ok := number(e.Fields["attempts"]); ok && attempts > 1 && e.Kind == kindModel {
			return verdict{text: i18n.T("Failed over"), tone: palette.Attention, icon: iconWarn}
		}
		return verdict{text: i18n.T("Done")}
	case e.Outcome == "denied":
		return verdict{text: i18n.T("Denied"), tone: palette.Attention}
	case e.Outcome == "cancelled":
		return verdict{text: i18n.T("Cancelled"), tone: palette.Paused}
	case e.Outcome == "failed":
		// a line with its text off still says why through the error's code
		switch e.Fields["code"] {
		case wire.CodeDenied:
			return verdict{text: i18n.T("Denied"), tone: palette.Attention}
		case wire.CodeCancelled:
			return verdict{text: i18n.T("Cancelled"), tone: palette.Paused}
		case wire.CodeTimeout:
			return verdict{text: i18n.T("Timed out"), tone: palette.Failed}
		case wire.CodeLocked:
			return verdict{text: i18n.T("Kura was locked"), tone: palette.Attention}
		}
		return verdict{text: i18n.T("Failed"), tone: palette.Failed}
	case strings.HasPrefix(e.Outcome, "status "):
		if status, ok := number(strings.TrimPrefix(e.Outcome, "status ")); ok {
			tone := palette.Idle
			if status >= 400 {
				tone = palette.Attention
			}
			return verdict{text: i18n.Tf("Answered %d", status), tone: tone}
		}
	case strings.HasPrefix(e.Outcome, "exit "):
		if status, ok := number(strings.TrimPrefix(e.Outcome, "exit ")); ok {
			tone := palette.Idle
			if status != 0 {
				tone = palette.Attention
			}
			return verdict{text: i18n.Tf("Exited %d", status), tone: tone}
		}
	}
	if e.Outcome == "" {
		return verdict{}
	}
	return verdict{text: strings.ToUpper(e.Outcome[:1]) + e.Outcome[1:]}
}

// took writes a duration the way a stopwatch reads: 64 ms, 2.1 s, 1 min 12 s.
func took(ms int) string {
	switch {
	case ms <= 0:
		return ""
	case ms < 1000:
		return i18n.Tf("%d ms", ms)
	case ms < 60000:
		return i18n.Tf("%s s", strconv.FormatFloat(float64(ms)/1000, 'f', 1, 64))
	}
	return i18n.Tf("%d min %d s", ms/60000, ms%60000/1000)
}

func sameDay(a, b time.Time) bool {
	ya, ma, da := a.Date()
	yb, mb, db := b.Date()
	return ya == yb && ma == mb && da == db
}

// dayName names a day against today: Today, Yesterday, then the day itself.
func dayName(day, now time.Time) string {
	switch {
	case sameDay(day, now):
		return i18n.T("Today")
	case sameDay(day, now.AddDate(0, 0, -1)):
		return i18n.T("Yesterday")
	case day.Year() != now.Year():
		return day.Format("Monday 2 January 2006")
	}
	return day.Format("Monday 2 January")
}

// throughput is a model request's size as its row says it.
func throughput(e wire.Entry) string {
	in, okIn := number(e.Fields["input"])
	out, okOut := number(e.Fields["output"])
	if !okIn || !okOut || in+out == 0 {
		return ""
	}
	return i18n.Tf("%s in, %s out", widgets.Compact(float64(in)), widgets.Compact(float64(out)))
}

// factsLine is what a row says under its title when the line kept no text:
// the facts every line keeps, in the order that reads best for its kind.
func factsLine(e wire.Entry, n names) string {
	f := e.Fields
	var parts []string
	add := func(values ...string) {
		for _, v := range values {
			if v != "" {
				parts = append(parts, v)
			}
		}
	}
	switch e.Kind {
	case kindTool:
		add(f["tool"])
		if f["program"] != "" && f["program"] != f["tool"] {
			add(f["program"])
		}
	case kindAction:
		add(f["action"], f["language"], f["mode"])
		if f["textBytes"] != "" {
			add(i18n.Tf("%s bytes of text", f["textBytes"]))
		}
		if f["picture"] != "" {
			add(i18n.T("a picture"))
		}
	case kindUse, kindKura:
		add(f["item"], f["method"], f["target"])
	case kindAsk, kindContext:
		add(f["model"])
	case kindModel:
		add(f["requested"])
	default:
		keys := make([]string, 0, len(f))
		for key := range f {
			switch key {
			case "op", "code", "error", "harness", "model":
			default:
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			add(key + "=" + f[key])
		}
	}
	return strings.Join(parts, "  ·  ")
}

// summary is the line under a row's title and whether it is set in the
// value face: the redacted text the line kept, or its facts when it kept
// none. A question reads as prose; a command line, a target and a model do
// not.
func summary(e wire.Entry, n names) (string, bool) {
	if e.Kind == kindModel {
		text := e.Detail
		if text == "" {
			text = factsLine(e, n)
		}
		if size := throughput(e); size != "" {
			text += "  ·  " + size
		}
		return text, true
	}
	switch {
	case e.Kind == kindUse:
		// the title already names the item and where it was to go; the line says how it was asked
		how := e.Fields["op"]
		if method := e.Fields["method"]; method != "" {
			how += "  ·  " + method
		}
		return how, true
	case e.Kind == kindKura:
		return e.Detail, false
	case e.Detail != "":
		return e.Detail, e.Kind != kindAsk && e.Kind != kindContext
	}
	return factsLine(e, n), true
}

// toolWords names what a tool call did in plain words, for the verbs of
// desktop use, plans and Oni's own browser as well as the older tools. A
// verb with no words of its own is listed as it is.
func toolWords(tool string) string {
	switch tool {
	case "plan":
		return i18n.T("A desktop plan, run under one approval")
	case "desktop windows", "desktop state", "desktop wait", "desktop list", "desktop status":
		return i18n.T("Read the desktop")
	case "desktop screenshot":
		return i18n.T("Took a picture of a window or the screen")
	case "desktop click", "desktop move", "desktop scroll":
		return i18n.T("Used the pointer in an app")
	case "desktop action", "desktop set-value":
		return i18n.T("Used a control in an app")
	case "desktop type", "desktop paste", "desktop key":
		return i18n.T("Typed or pressed keys")
	case "browser show":
		return i18n.T("Opened a page in your browser")
	case "browser open", "browser tab":
		return i18n.T("Opened a page in Oni's own browser")
	case "browser snapshot", "browser get", "browser screenshot", "browser wait":
		return i18n.T("Read a page in Oni's own browser")
	case "browser click", "browser check", "browser uncheck", "browser fill", "browser type", "browser press", "browser select", "browser scroll":
		return i18n.T("Used a page in Oni's own browser")
	}
	return ""
}

// fact is one labelled value of an open entry.
type fact struct {
	label, value string
	// mono sets the value in the value face; wide gives it the whole width
	// and lets it wrap; tone inks it.
	mono, wide bool
	tone       palette.Tone
	// about marks a fact every entry has (when, who, how long), set apart
	// from what this entry in particular did.
	about bool
}

func grouped(text string) string {
	n, ok := number(text)
	if !ok {
		return text
	}
	digits := strconv.Itoa(n)
	var out strings.Builder
	lead := len(digits) % 3
	out.WriteString(digits[:lead])
	for at := lead; at < len(digits); at += 3 {
		if at > 0 {
			out.WriteByte(',')
		}
		out.WriteString(digits[at : at+3])
	}
	return out.String()
}

func kuraAnswer(verdict string) string {
	switch verdict {
	case wire.VerdictOnce:
		return i18n.T("Allowed once")
	case wire.VerdictSession:
		return i18n.T("Allowed for the session")
	case wire.VerdictAlways:
		return i18n.T("Allowed from now on")
	case wire.VerdictDeny:
		return i18n.T("Denied")
	case "allow":
		return i18n.T("Allowed by its binding")
	case "grant":
		return i18n.T("Allowed by a standing grant")
	case "bind":
		return i18n.T("Allowed and bound")
	case "admin":
		return i18n.T("Changed in the Oni app")
	case "passphrase":
		return i18n.T("With the passphrase")
	case "recovery code":
		return i18n.T("With the recovery code")
	case "keyring":
		return i18n.T("With the login keyring")
	}
	return verdict
}

func kuraUse(kind string) string {
	switch kind {
	case "http":
		return i18n.T("Sent to a host")
	case "run":
		return i18n.T("Given to a program")
	case "fill":
		return i18n.T("Typed into a window")
	case "unlock":
		return i18n.T("Unlock")
	case "reveal":
		return i18n.T("Shown in the Oni app")
	}
	return kind
}

// factsOf lists everything an entry carries besides its text, most telling
// first. No field is left out: one this page has no word for is listed
// under its own name.
func factsOf(e wire.Entry, n names, zone *time.Location) []fact {
	f := e.Fields
	used := map[string]bool{}
	take := func(key string) string {
		used[key] = true
		return f[key]
	}
	var out []fact
	add := func(label, value string, mono bool) {
		if value != "" {
			out = append(out, fact{label: label, value: value, mono: mono})
		}
	}
	about := func(label, value string, mono bool) {
		if value != "" {
			out = append(out, fact{label: label, value: value, mono: mono, about: true})
		}
	}
	about(i18n.T("When"), time.UnixMilli(e.Time).In(zone).Format("Mon 2 Jan 2006, 15:04:05"), true)
	about(i18n.T("Took"), took(e.DurationMs), true)

	asked, _ := who(e, n)
	r := e.Requester
	if r.Exe != "" && r.Pid > 0 {
		asked = strings.TrimSpace(asked + "  ·  " + fmt.Sprintf("%s, process %d", r.Exe, r.Pid))
	}
	about(i18n.T("Asked by"), asked, false)
	if r.Session != "" {
		about(i18n.T("Session"), r.Session, true)
		shield := i18n.T("Off: it ran unconfined")
		if r.Shielded {
			shield = i18n.T("On")
		}
		about(i18n.T("Shield"), shield, false)
	}
	used["requester"] = true

	switch e.Kind {
	case kindModel:
		add(i18n.T("Asked for"), take("requested"), true)
		provider, model := take("provider"), take("model")
		answered := strings.Trim(provider+"/"+model, "/")
		add(i18n.T("Answered by"), answered, true)
		about(i18n.T("Client"), take("client"), true)
		about(i18n.T("Protocol"), take("protocol"), true)
		add(i18n.T("Tokens in"), grouped(take("input")), true)
		add(i18n.T("Tokens out"), grouped(take("output")), true)
		add(i18n.T("Attempts"), take("attempts"), true)
		add(i18n.T("Status"), take("status"), true)
		about(i18n.T("Request"), e.Ref, true)
	case kindKura:
		add(i18n.T("Item"), take("item"), true)
		add(i18n.T("Use"), kuraUse(take("kind")), false)
		add(i18n.T("Target"), take("target"), true)
		add(i18n.T("Answer"), kuraAnswer(take("verdict")), false)
	case kindUse:
		add(i18n.T("Item"), take("item"), true)
		add(i18n.T("Target"), take("target"), true)
		add(i18n.T("Method"), take("method"), true)
	case kindTool:
		tool := take("tool")
		add(i18n.T("What"), toolWords(tool), false)
		add(i18n.T("Tool"), tool, true)
		add(i18n.T("Program"), take("program"), true)
	case kindAction:
		add(i18n.T("Action"), take("action"), true)
		add(i18n.T("Language"), take("language"), true)
		add(i18n.T("Mode"), take("mode"), true)
		if size := take("textBytes"); size != "" {
			add(i18n.T("Text"), i18n.Tf("%s bytes, not kept", grouped(size)), false)
		}
		if take("picture") != "" {
			add(i18n.T("Picture"), i18n.T("One, not kept"), false)
		}
	}
	if id := take("harness"); id != "" && e.Kind != kindModel {
		name := id
		if known, ok := n[id]; ok {
			name = known
		}
		add(i18n.T("Harness"), name, name == id)
	}
	if e.Kind != kindModel {
		add(i18n.T("Model"), take("model"), true)
	}
	reason, problem, code, op := take("reason"), take("error"), take("code"), take("op")

	rest := make([]string, 0, len(f))
	for key := range f {
		if !used[key] {
			rest = append(rest, key)
		}
	}
	sort.Strings(rest)
	for _, key := range rest {
		add(key, f[key], true)
	}
	about(i18n.T("Operation"), op, true)
	about(i18n.T("Error code"), code, true)
	if reason != "" {
		out = append(out, fact{label: i18n.T("Why this model"), value: reason, wide: true})
	}
	if problem != "" {
		out = append(out, fact{label: i18n.T("Error"), value: problem, wide: true, tone: outcome(e).tone})
	}
	return out
}

// keeps reports whether e belongs to a filter and a search, decided the way
// onid's logbook decides it, so an entry that arrives live is kept or left
// out exactly as a fresh read would.
func keeps(e wire.Entry, kinds []string, query string) bool {
	if len(kinds) > 0 {
		found := false
		for _, kind := range kinds {
			found = found || kind == e.Kind
		}
		if !found {
			return false
		}
	}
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
