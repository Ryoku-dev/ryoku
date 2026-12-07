package kura

import (
	"strconv"
	"strings"
	"time"

	"ryoku-i18n"

	"ryoku/oni/wire"
)

// Item kinds and binding kinds as the keeper names them.
const (
	kindVariable = "variable"
	kindKey      = "key"
	kindLogin    = "login"

	bindHost    = "host"
	bindProgram = "program"
	bindWindow  = "window"
)

// kinds is the order of the tabs.
var kinds = [...]string{kindVariable, kindKey, kindLogin}

// ago says how long before now a moment was, in the fewest words.
func ago(now time.Time, at int64) string {
	if at <= 0 {
		return i18n.T("never")
	}
	since := now.Sub(time.UnixMilli(at))
	switch {
	case since < time.Minute:
		return i18n.T("just now")
	case since < time.Hour:
		return i18n.Tf("%d min ago", int(since/time.Minute))
	case since < 24*time.Hour:
		return i18n.Tf("%d h ago", int(since/time.Hour))
	case since < 48*time.Hour:
		return i18n.T("yesterday")
	case since < 30*24*time.Hour:
		return i18n.Tf("%d days ago", int(since/(24*time.Hour)))
	}
	return day(at)
}

// day writes a date the short way a datasheet does.
func day(at int64) string {
	if at <= 0 {
		return "-"
	}
	return time.UnixMilli(at).Local().Format("2 Jan 2006")
}

// clock writes a moment for a record of uses: the time today, else the date.
func clock(now time.Time, at int64) string {
	moment := time.UnixMilli(at).Local()
	if now.Sub(moment) < 20*time.Hour {
		return moment.Format("15:04")
	}
	return moment.Format("2 Jan")
}

// count writes a count with thin thousands, as a meter prints it.
func count(n int) string {
	text := strconv.Itoa(n)
	for at := len(text) - 3; at > 0; at -= 3 {
		text = text[:at] + "," + text[at:]
	}
	return text
}

func uses(n int) string {
	switch n {
	case 0:
		return i18n.T("never used")
	case 1:
		return i18n.T("used once")
	}
	return i18n.Tf("%s uses", count(n))
}

func bytesOf(n int) string {
	if n == 1 {
		return i18n.T("1 byte")
	}
	return i18n.Tf("%s bytes", count(n))
}

// kindName names one item of a kind; kindPlural names its tab.
func kindName(kind string) string {
	switch kind {
	case kindKey:
		return i18n.T("key")
	case kindLogin:
		return i18n.T("login")
	}
	return i18n.T("variable")
}

func kindPlural(kind string) string {
	switch kind {
	case kindKey:
		return i18n.T("Keys")
	case kindLogin:
		return i18n.T("Logins")
	}
	return i18n.T("Variables")
}

// attachWords says how a value goes on a request to a bound host.
func attachWords(a wire.Attach) string {
	switch a.Type {
	case "header":
		if a.Prefix != "" {
			return i18n.Tf("in the header %s, after %q", a.Name, a.Prefix)
		}
		return i18n.Tf("in the header %s", a.Name)
	case "basic":
		return i18n.T("as a basic sign-in")
	case "query":
		return i18n.Tf("in the query parameter %s", a.Name)
	case "cloudflare":
		return i18n.T("the way Cloudflare's API takes it")
	}
	return i18n.T("as a bearer token")
}

// bindingTitle is the place a binding stands for, in the value face.
func bindingTitle(b wire.Binding) string {
	switch b.Kind {
	case bindProgram:
		return b.Program
	case bindWindow:
		if b.Title != "" {
			return i18n.Tf("%s, title has %q", b.AppID, b.Title)
		}
		return b.AppID
	}
	return b.Host + b.PathPrefix
}

// bindingFacts is what else a binding says, as one quiet line.
func bindingFacts(b wire.Binding) string {
	switch b.Kind {
	case bindProgram:
		if b.Pinned {
			return i18n.T("Program. Pinned: Kura runs only this exact file.")
		}
		return i18n.T("Program. Not pinned: only the system can change it.")
	case bindWindow:
		return i18n.T("Window. Typing into it always asks first.")
	}
	parts := []string{i18n.T("Host")}
	if len(b.Methods) > 0 {
		parts = append(parts, strings.Join(b.Methods, " "))
	} else {
		parts = append(parts, i18n.T("any method"))
	}
	parts = append(parts, attachWords(b.Attach))
	if b.AllowHTTP {
		parts = append(parts, i18n.T("plain HTTP allowed"))
	}
	if b.AllowPrivate {
		parts = append(parts, i18n.T("private addresses allowed"))
	}
	return strings.Join(parts, ", ") + "."
}

// useTitle says what one event was, from the item's point of view.
func useTitle(e wire.KuraEvent) string {
	switch e.Kind {
	case "http":
		return i18n.Tf("Sent to %s", e.Target)
	case "run":
		return i18n.Tf("Given to %s", e.Target)
	case "fill":
		return i18n.Tf("Typed into %s", e.Target)
	case "reveal":
		switch e.Target {
		case wire.FieldPassword:
			return i18n.T("Password shown in this app")
		case wire.FieldCode:
			return i18n.T("One-time code shown in this app")
		case wire.FieldSeed:
			return i18n.T("One-time code seed shown in this app")
		}
		return i18n.T("Value shown in this app")
	case "change":
		switch e.Target {
		case "item saved":
			return i18n.T("Saved in this app")
		case "item removed":
			return i18n.T("Removed in this app")
		}
		return i18n.T("Changed in this app")
	}
	return e.Kind
}

// useOutcome says who asked, what was decided and how it ended, in words.
func useOutcome(e wire.KuraEvent) string {
	var parts []string
	if e.Verdict != "admin" && e.Requester != "" {
		parts = append(parts, i18n.Tf("asked by %s", e.Requester))
	}
	switch e.Verdict {
	case "allow":
		parts = append(parts, i18n.T("allowed quietly"))
	case "grant":
		parts = append(parts, i18n.T("covered by a permission for the session"))
	case "once":
		parts = append(parts, i18n.T("you allowed it once"))
	case "session":
		parts = append(parts, i18n.T("you allowed it for the session"))
	case "always":
		parts = append(parts, i18n.T("you allowed it from now on"))
	case "bind":
		parts = append(parts, i18n.T("you allowed it and bound it"))
	case "deny":
		parts = append(parts, i18n.T("you denied it"))
	}
	if words := outcomeWords(e.Outcome); words != "" {
		parts = append(parts, words)
	}
	return strings.Join(parts, ", ")
}

// outcomeWords says how a use ended; a plain success says nothing.
func outcomeWords(outcome string) string {
	if code, ok := strings.CutPrefix(outcome, "status "); ok {
		return i18n.Tf("the host answered %s", code)
	}
	if code, ok := strings.CutPrefix(outcome, "exit "); ok {
		if code == "0" {
			return i18n.T("the program finished")
		}
		return i18n.Tf("the program ended with status %s", code)
	}
	switch outcome {
	case "", "ok":
		return ""
	case "denied":
		return i18n.T("nothing was sent")
	case "locked":
		return i18n.T("Kura locked first")
	case "cancelled":
		return i18n.T("it was cancelled")
	case "timeout":
		return i18n.T("nobody answered in time")
	}
	return i18n.T("it failed")
}

// failed reports whether an event is one the reader should notice.
func failed(e wire.KuraEvent) bool {
	if e.Verdict == "deny" {
		return true
	}
	switch e.Outcome {
	case "", "ok", "exit 0":
		return false
	}
	if code, ok := strings.CutPrefix(e.Outcome, "status "); ok {
		return !strings.HasPrefix(code, "2") && !strings.HasPrefix(code, "3")
	}
	return true
}

// grantWords says what a standing permission lets through.
func grantWords(g wire.KuraGrant) string {
	switch g.Kind {
	case "run":
		return i18n.Tf("May be given to %s", g.Target)
	case "fill":
		return i18n.Tf("May be typed into %s", g.Target)
	}
	return i18n.Tf("May be sent to %s", g.Target)
}

func scopeWords(scope string) string {
	if scope == "always" {
		return i18n.T("always")
	}
	return i18n.T("this session")
}

// involves reports whether an event names an item. A run with several
// variables lists them all in one event.
func involves(e wire.KuraEvent, name string) bool {
	for _, part := range strings.Split(e.Item, ", ") {
		if part == name {
			return true
		}
	}
	return false
}

// sentence is the text of a failure for people: the keeper's own sentence
// when it sent one.
func sentence(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
