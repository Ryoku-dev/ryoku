package agent

import (
	"strings"
	"unicode"

	"gioui.org/layout"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

const (
	worktreeRoot = iota
	worktreeNew
	worktreeFirst
)

// the board's composer and the full dialog share one, so a choice made in either is the choice in both
type placement struct {
	project, worktree           look.Select
	projectIndex, worktreeIndex int
	model                       env.ModelForm
	// harness is the plain list an agent chat on Oni picks its harness from
	harness env.HarnessPick
	primed  bool
}

func (place *placement) prime(e *env.Env) {
	if place.primed {
		return
	}
	place.primed = true
	for _, project := range e.Snapshot().Projects {
		e.LoadWorktrees(project.ID, nil)
	}
}

func (place *placement) clamp(snapshot state.Snapshot) {
	place.projectIndex = min(place.projectIndex, len(snapshot.Projects))
	if place.projectIndex > 0 {
		place.worktreeIndex = min(place.worktreeIndex, len(place.worktreeLabels(snapshot))-1)
	}
}

func (place *placement) projectLabels(snapshot state.Snapshot) []string {
	labels := []string{i18n.T("No project")}
	for _, project := range snapshot.Projects {
		labels = append(labels, project.Name)
	}
	return labels
}

func (place *placement) worktreeLabels(snapshot state.Snapshot) []string {
	labels := []string{i18n.T("Project folder"), i18n.T("New worktree")}
	if place.projectIndex == 0 {
		return labels[:1]
	}
	for _, worktree := range snapshot.Worktrees[snapshot.Projects[place.projectIndex-1].ID] {
		if !worktree.Main {
			labels = append(labels, worktree.Name)
		}
	}
	return labels
}

// home is the composer's text: a choice made in its row gives the keyboard back to it
func (place *placement) controls(e *env.Env, home any) []layout.Widget {
	place.model.Parts, place.model.Agents = env.ModelOptions|env.ModelPlan|env.ModelAsking, true
	place.model.FollowAgent(e)
	controls := place.model.Controls(e, home)
	// a session in no project is a chat on Oni while Oni answers, so it picks its harness first
	if place.chatting(e) {
		controls = append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return place.harness.Layout(gtx, e, home)
		}}, controls...)
	}
	return controls
}

func (place *placement) update() {
	if index, changed := place.project.Changed(); changed {
		place.projectIndex, place.worktreeIndex = index, worktreeRoot
	}
	if index, changed := place.worktree.Changed(); changed {
		place.worktreeIndex = index
	}
}

type details struct {
	folder, name, base, branch string
}

func (place *placement) params(e *env.Env, more details) (protocol.SessionNewParams, bool) {
	snapshot := e.Snapshot()
	if place.chatting(e) {
		// the harness brings its own model: a chat on Oni takes the harness and the asking level
		params := protocol.SessionNewParams{Kind: protocol.KindAgent, Harness: place.harness.Value(e), Mode: place.model.Approvals(), Origin: protocol.OriginApp, Cwd: strings.TrimSpace(more.folder)}
		if params.Cwd == "" {
			params.Cwd = paths.Home()
		}
		return params, true
	}
	if !place.model.Ready(e) {
		return protocol.SessionNewParams{}, false
	}
	place.clamp(snapshot)
	model, _ := place.model.Effective()
	params := protocol.SessionNewParams{Kind: protocol.KindAgent, Model: model, Options: place.model.SessionOptions(), Origin: protocol.OriginApp}
	if place.projectIndex == 0 {
		params.Cwd = strings.TrimSpace(more.folder)
		if params.Cwd == "" {
			params.Cwd = paths.Home()
		}
		return params, true
	}
	project := snapshot.Projects[place.projectIndex-1]
	params.Project = project.ID
	switch {
	case place.worktreeIndex == worktreeNew:
		params.Worktree, params.Name = "new", strings.TrimSpace(more.name)
		params.Base, params.Branch = strings.TrimSpace(more.base), strings.TrimSpace(more.branch)
	case place.worktreeIndex >= worktreeFirst:
		linked := make([]protocol.WorktreeInfo, 0)
		for _, worktree := range snapshot.Worktrees[project.ID] {
			if !worktree.Main {
				linked = append(linked, worktree)
			}
		}
		if at := place.worktreeIndex - worktreeFirst; at < len(linked) {
			params.Worktree = linked[at].Path
		}
	}
	return params, true
}

// chatting reports whether a new session here is a chat on Oni: Oni
// answers and no project binds it.
func (place *placement) chatting(e *env.Env) bool {
	return place.projectIndex == 0 && e.Snapshot().ChatsLive
}

// named from what the agent is asked to do so starting from the board needs no second step
func worktreeName(prompt string) string {
	var name strings.Builder
	words := 0
	for _, word := range strings.Fields(strings.ToLower(prompt)) {
		cleaned := strings.Map(func(character rune) rune {
			if unicode.IsLetter(character) || unicode.IsDigit(character) {
				return character
			}
			return -1
		}, word)
		if cleaned == "" {
			continue
		}
		if words > 0 {
			name.WriteByte('-')
		}
		name.WriteString(cleaned)
		if words++; words == 4 {
			break
		}
	}
	return name.String()
}
