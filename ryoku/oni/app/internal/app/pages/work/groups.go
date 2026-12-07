package work

import "ryoku/oni/app/internal/protocol"

// the session that works the task now, else the last one that did
func taskSession(task protocol.TeamTask) string {
	if task.Session != "" {
		return task.Session
	}
	if len(task.Sessions) > 0 {
		return task.Sessions[len(task.Sessions)-1]
	}
	return ""
}
