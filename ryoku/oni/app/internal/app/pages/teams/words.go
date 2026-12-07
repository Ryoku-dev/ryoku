package teams

import (
	"slices"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/pages/teamsui"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

func tasksWord(count int) string {
	if count == 1 {
		return i18n.T("1 task")
	}
	return i18n.Tf("%d tasks", count)
}

// the models a team's members run on, each once, in the members' order
func teamEngines(snapshot appstate.Snapshot, members []protocol.Member) []teamsui.Engine {
	var engines []teamsui.Engine
	for _, member := range members {
		engine := teamsui.MemberEngine(snapshot, member)
		if !slices.ContainsFunc(engines, func(seen teamsui.Engine) bool { return seen.Line() == engine.Line() }) {
			engines = append(engines, engine)
		}
	}
	return engines
}

// the detail names what a team runs on only when that cannot run: a model at rest is not news
func stalledLine(engines []teamsui.Engine) string {
	var stalled []teamsui.Engine
	for _, engine := range engines {
		if engine.Missing {
			stalled = append(stalled, engine)
		}
	}
	switch len(stalled) {
	case 0:
		return ""
	case 1:
		return i18n.Tf("%s cannot run now", stalled[0].Short())
	}
	return i18n.Tf("%d of its models cannot run now", len(stalled))
}

func approvalsSentence(value string) string {
	switch value {
	case protocol.ApprovalsAuto:
		return i18n.T("Changes files without asking.")
	case protocol.ApprovalsAsk:
		return i18n.T("Asks before it changes files.")
	}
	return i18n.T("Only reads and reports. It changes no file.")
}
