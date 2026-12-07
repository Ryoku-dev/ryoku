package routines

import (
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/protocol"
)

func openBoard(e *env.Env) {
	e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabRoutines})
}

func deleteRoutine(e *env.Env, id string, done func(error)) {
	e.Call(protocol.MTeamsRoutineDelete, protocol.RoutineRef{ID: id}, new(protocol.Empty), done)
}
