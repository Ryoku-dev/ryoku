package approvals

import (
	"slices"
	"strings"
	"time"

	"ryoku-i18n"

	"ryoku/oni/wire"
)

// problem is the sentence shown beside a control whose op failed. The store
// hands every failure over as a whole sentence, the daemon's own or its
// own for an op that never arrived.
func problem(err error) string { return err.Error() }

// verdictLabel is what a plaque that gives the answer says.
func verdictLabel(verdict string) string {
	switch verdict {
	case wire.VerdictOnce:
		return i18n.T("Allow once")
	case wire.VerdictSession:
		return i18n.T("For this session")
	case wire.VerdictAlways:
		return i18n.T("Always allow")
	case wire.VerdictDeny:
		return i18n.T("Deny")
	}
	return verdict
}

// requesterFacts are the kernel's facts about who asked, in one mono line.
func requesterFacts(r wire.Requester) string {
	var facts []string
	if r.Exe != "" {
		facts = append(facts, r.Exe)
	}
	if r.Pid > 0 {
		facts = append(facts, i18n.Tf("pid %d", r.Pid))
	}
	if r.Shielded {
		facts = append(facts, i18n.T("shielded"))
	} else {
		facts = append(facts, i18n.T("not shielded"))
	}
	return strings.Join(facts, "  ·  ")
}

// riskyPrefix opens the detail line the tools add to a command whose name
// looks risky; the line is shown as the approval's risk instead of twice.
const riskyPrefix = "Looks risky: "

// riskWords splits an approval's detail into what to say about its risk and
// the notes that remain.
func riskWords(a wire.Approval) (risk string, notes []string) {
	high := a.Risk == "high"
	for _, detail := range a.Detail {
		if rest, ok := strings.CutPrefix(detail, riskyPrefix); ok && high && risk == "" {
			risk = i18n.Tf("Looks risky: %s", rest)
			continue
		}
		notes = append(notes, detail)
	}
	switch {
	case risk != "":
	case high:
		risk = i18n.T("Looks risky.")
	default:
		risk = i18n.T("Nothing flagged.")
	}
	return risk, notes
}

// The kinds of approval the page names beyond a plain tool or Kura use.
const (
	kindPlain    = ""
	kindAgent    = "agent"
	kindPlan     = "plan"
	kindSite     = "site"
	kindExplicit = "explicit"
)

// planPrefix opens the subject of a plan's approval.
const planPrefix = "ryoni tool plan ("

// kindOf says which of the new kinds an approval is, from what the broker
// sends: a harness's permission has the kind agent; a plan's subject names
// it; a site of Oni's own browser is a browser approval whose subject is the
// bare site; an approval only the person may give offers once and deny.
func kindOf(a wire.Approval) string {
	switch {
	case a.Kind == "agent":
		return kindAgent
	case a.Kind != "tool":
		return kindPlain
	case strings.HasPrefix(a.Subject, planPrefix):
		return kindPlan
	case a.Class == wire.ClassBrowser && !strings.HasPrefix(a.Subject, "ryoni tool "):
		return kindSite
	case len(a.Options) == 2 && slices.Contains(a.Options, wire.VerdictOnce) && slices.Contains(a.Options, wire.VerdictDeny):
		return kindExplicit
	}
	return kindPlain
}

// kindWords names a kind for the row that says what sort of question this is.
func kindWords(kind string) string {
	switch kind {
	case kindAgent:
		return i18n.T("A harness's permission")
	case kindPlan:
		return i18n.T("A plan, one answer for every step")
	case kindSite:
		return i18n.T("A site in Oni's own browser")
	case kindExplicit:
		return i18n.T("Asked every time")
	}
	return ""
}

// kindNote is the sentence that says what is different about answering it.
func kindNote(kind, asker string) string {
	switch kind {
	case kindAgent:
		return i18n.Tf("Asked inside a chat. Oni keeps no permission for it: %s remembers an answer of Always itself.", asker)
	case kindPlan:
		return i18n.T("Allow once runs every step below, in order, and nothing else. A step Oni cannot check stops the plan.")
	case kindSite:
		return i18n.T("An answer covers every page and action on this site, for as long as the answer lasts.")
	case kindExplicit:
		return i18n.T("No rule, full access or earlier answer lets this through, and the answer leaves nothing behind.")
	}
	return ""
}

// stepLine reports whether a detail line is one numbered step of a plan.
func stepLine(line string) bool {
	digits := 0
	for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
		digits++
	}
	return digits > 0 && strings.HasPrefix(line[digits:], ". ")
}

// splitSteps parts a plan's numbered steps from the notes around them.
func splitSteps(notes []string) (steps, rest []string) {
	for _, note := range notes {
		if stepLine(note) {
			steps = append(steps, note)
		} else {
			rest = append(rest, note)
		}
	}
	return steps, rest
}

// className is a tool class as a title.
func className(class string) string {
	switch class {
	case wire.ClassApps:
		return i18n.T("Apps")
	case wire.ClassBrowser:
		return i18n.T("Browser")
	case wire.ClassExec:
		return i18n.T("Commands")
	case wire.ClassInput:
		return i18n.T("Typing and clicking")
	case wire.ClassScreenshot:
		return i18n.T("Screenshots")
	case wire.ClassChat:
		return i18n.T("Child chats an agent opens")
	}
	return class
}

// classCovers says what a tool class covers, in one sentence.
func classCovers(class string) string {
	switch class {
	case wire.ClassApps:
		return i18n.T("Open and close apps.")
	case wire.ClassBrowser:
		return i18n.T("Use pages in Oni's own browser, one site at a time, and open web pages in your browser.")
	case wire.ClassExec:
		return i18n.T("Run programs on this machine. A risk label on a command is a hint from its name, not an analysis.")
	case wire.ClassInput:
		return i18n.T("Desktop use: type, press keys, move the pointer, click, scroll and use controls in apps, alone or as a plan. System shortcuts always ask.")
	case wire.ClassScreenshot:
		return i18n.T("Desktop use: look at the screen, as pictures and as the text of windows. Window contents ask once for each app in a session.")
	case wire.ClassChat:
		return i18n.T("Start a new chat of its own on a harness, to hand it part of the work. The child chat asks for its own tools as any chat does.")
	}
	return ""
}

// useName is a kind of Kura use as a title.
func useName(kind string) string {
	switch kind {
	case "http":
		return i18n.T("Kura, sent to a host")
	case "run":
		return i18n.T("Kura, given to a program")
	case "fill":
		return i18n.T("Kura, typed into a window")
	}
	return i18n.T("Kura")
}

// scopeName is how long a grant lasts.
func scopeName(scope string) string {
	if scope == wire.VerdictAlways {
		return i18n.T("Always")
	}
	return i18n.T("This session")
}

// since writes when a grant was given: the time when it was today, the day
// otherwise.
func since(at, now time.Time) string {
	at = at.In(now.Location())
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		return i18n.Tf("since %s", at.Format("15:04"))
	}
	return i18n.Tf("since %s", at.Format("2 Jan"))
}

// ruleWords says how the rule for a tool class stands, on an approval that
// fell under it. A class set to allow since the approval was asked says so,
// because the approval still waits.
func ruleWords(class, mode string) string {
	switch mode {
	case wire.ModeAsk:
		return i18n.Tf("%s, ask first", className(class))
	case wire.ModeAllow:
		return i18n.Tf("%s, set to allow since this was asked", className(class))
	}
	return className(class)
}

// setWords says how a class is set where its choice is not shown.
func setWords(mode string) string {
	if mode == wire.ModeAllow {
		return i18n.T("Set to allow")
	}
	return i18n.T("Set to ask first")
}

// allowCost says what setting a class to allow gives up, where that is
// more than not being asked: a program Oni runs for a harness is not held
// by that harness's Shield.
func allowCost(class string) string {
	if class == wire.ClassExec {
		return i18n.T("Programs a harness asks Oni to run are run outside the Shield, as you, without asking.")
	}
	return ""
}
