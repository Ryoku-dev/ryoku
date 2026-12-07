package routines

import (
	"sort"
	"time"

	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// whether the routine runs by itself now: on, and its team is not paused
func live(snapshot state.Snapshot, routine protocol.Routine) bool {
	if !routine.Enabled {
		return false
	}
	if kindOf(routine) != protocol.RoutineTask {
		if !snapshot.Settings.Features["schedules"] || (routine.Preset == "research" && !snapshot.Settings.Features["research"]) {
			return false
		}
		if routine.Team == protocol.RoutinePersonal {
			return true
		}
	}
	team, ok := teamsui.TeamByID(snapshot.Teams, routine.Team)
	return ok && !team.Paused
}

// when the next run across every routine that runs by itself now is due
func nextRun(now time.Time, snapshot state.Snapshot, schedules *teamsui.Schedules) (time.Time, bool) {
	var next time.Time
	for _, routine := range snapshot.Routines {
		if !live(snapshot, routine) {
			continue
		}
		if schedule := schedules.Parse(routine.Schedule); schedule != nil {
			if at := schedule.Next(now); !at.IsZero() && (next.IsZero() || at.Before(next)) {
				next = at
			}
		}
	}
	return next, !next.IsZero()
}

// the tasks a routine made, newest first
func routineTasks(snapshot state.Snapshot, id string) []protocol.TeamTask {
	var tasks []protocol.TeamTask
	for _, task := range snapshot.TeamTasks {
		if task.Routine == id && task.Parent == "" {
			tasks = append(tasks, task)
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Created.After(tasks[j].Created) })
	return tasks
}

func routineByID(snapshot state.Snapshot, id string) (protocol.Routine, bool) {
	for _, routine := range snapshot.Routines {
		if routine.ID == id {
			return routine, true
		}
	}
	return protocol.Routine{}, false
}

func kindOf(routine protocol.Routine) string {
	if routine.Kind == "" {
		return protocol.RoutineTask
	}
	return routine.Kind
}

func visible(snapshot state.Snapshot, routine protocol.Routine) bool {
	return kindOf(routine) == protocol.RoutineTask || snapshot.Settings.Features["schedules"]
}
