package approvals

import (
	"path/filepath"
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

// requesterName is who asked, as the daemon's own approvals name them.
func requesterName(r wire.Requester) string {
	switch {
	case r.Harness != "":
		return r.Harness
	case r.Exe != "":
		return filepath.Base(r.Exe)
	case r.Pid > 0:
		return i18n.Tf("process %d", r.Pid)
	}
	return i18n.T("an unnamed program")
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
	}
	return class
}

// classCovers says what a tool class covers, in one sentence.
func classCovers(class string) string {
	switch class {
	case wire.ClassApps:
		return i18n.T("Open and close apps.")
	case wire.ClassBrowser:
		return i18n.T("Open web pages in your browser.")
	case wire.ClassExec:
		return i18n.T("Run programs on this machine. A risk label on a command is a hint from its name, not an analysis.")
	case wire.ClassInput:
		return i18n.T("Type, press keys, move the pointer, click, scroll and use controls in apps.")
	case wire.ClassScreenshot:
		return i18n.T("Look at the screen: pictures and window contents. Window contents ask once for each app in a session.")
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
