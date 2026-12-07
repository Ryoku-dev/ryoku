package work

import (
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// the board's one sentence: what waits on the reader, else what works; the pieces a lead hands out are its work
func boardState(snapshot state.Snapshot) string {
	working, needs := 0, 0
	for _, task := range snapshot.TeamTasks {
		if task.Parent != "" {
			continue
		}
		switch task.Status {
		case protocol.TaskWorking:
			working++
		case protocol.TaskNeedsYou, protocol.TaskBlocked:
			needs++
		}
	}
	switch {
	case needs == 1:
		return i18n.T("One task needs you.")
	case needs > 1:
		return i18n.Tf("%s tasks need you.", look.CountStart(needs))
	case working == 1:
		return i18n.T("One task is working.")
	case working > 1:
		return i18n.Tf("%s tasks are working.", look.CountStart(working))
	}
	return i18n.T("Nothing is working right now.")
}
