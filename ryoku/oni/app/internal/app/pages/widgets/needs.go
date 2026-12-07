package widgets

import (
	"time"

	"ryoku/oni/app/internal/protocol"
)

// Need is memory suggestions waiting for the user: the Inbox stays the one
// place that asks.
type Need struct {
	Memories []protocol.Memory
	At       time.Time
}

// a task page folds in only the answers about its own task
func (need Need) taskID() string {
	if len(need.Memories) > 0 {
		return need.Memories[0].Source.Task
	}
	return ""
}
