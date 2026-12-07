package chats

import (
	"slices"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// group is where a chat stands in the list. Needs you leads because it is the
// only group with a deadline, and a parent stands where its family stands: a
// parent waits on its children, so a child that needs you lifts it there.
type group int

const (
	groupNeeds group = iota
	groupRunning
	groupEarlier
	groupCount
)

func (g group) label() string {
	switch g {
	case groupNeeds:
		return i18n.T("Needs you")
	case groupRunning:
		return i18n.T("Running")
	default:
		return i18n.T("Earlier")
	}
}

// filter is the list's segmented choice: every group, or one of the first two.
type filter int

const (
	filterAll filter = iota
	filterNeeds
	filterRunning
)

// entry is one row of the list: a chat, how deep it nests, how many children
// it has and whether they show.
type entry struct {
	info  protocol.SessionInfo
	depth int
	kids  int
	open  bool
}

// tree is the list as rows by group, and how many families stand in each.
type tree struct {
	groups [groupCount][]entry
	counts [groupCount]int
}

// listed says whether a session belongs in the Chat list: a team's sessions
// are listed under their tasks in Teams and archived ones are out of sight.
func listed(info protocol.SessionInfo) bool {
	return info.Team == "" && !info.Archived
}

// nested says whether a chat stands under its parent: a child a harness
// started does, a fork the reader made is real work of its own and stands
// alone.
func nested(info protocol.SessionInfo, sessions map[string]protocol.SessionInfo) bool {
	if info.Rel != protocol.RelChild || info.Parent == "" {
		return false
	}
	parent, ok := sessions[info.Parent]
	return ok && listed(parent)
}

// buildTree groups the listed chats, newest family first, each family's
// children under it oldest first; folded names the parents whose children
// are hidden.
func buildTree(snapshot state.Snapshot, folded map[string]bool) tree {
	children := make(map[string][]protocol.SessionInfo)
	for _, id := range snapshot.Order {
		info, ok := snapshot.Sessions[id]
		if ok && listed(info) && nested(info, snapshot.Sessions) {
			children[info.Parent] = append(children[info.Parent], info)
		}
	}
	for parent := range children {
		slices.SortStableFunc(children[parent], func(a, b protocol.SessionInfo) int { return a.Created.Compare(b.Created) })
	}
	var out tree
	for _, id := range snapshot.Order {
		info, ok := snapshot.Sessions[id]
		if !ok || !listed(info) || nested(info, snapshot.Sessions) {
			continue
		}
		at := familyGroup(snapshot, info, children)
		out.counts[at]++
		out.groups[at] = appendFamily(out.groups[at], info, children, folded, 0)
	}
	return out
}

func appendFamily(rows []entry, info protocol.SessionInfo, children map[string][]protocol.SessionInfo, folded map[string]bool, depth int) []entry {
	kids := children[info.ID]
	open := !folded[info.ID]
	rows = append(rows, entry{info: info, depth: depth, kids: len(kids), open: open})
	if !open || depth >= 2 {
		return rows
	}
	for _, kid := range kids {
		rows = appendFamily(rows, kid, children, folded, depth+1)
	}
	return rows
}

func familyGroup(snapshot state.Snapshot, info protocol.SessionInfo, children map[string][]protocol.SessionInfo) group {
	best := chatGroup(snapshot, info)
	for _, kid := range children[info.ID] {
		best = min(best, familyGroup(snapshot, kid, children))
	}
	return best
}

func chatGroup(snapshot state.Snapshot, info protocol.SessionInfo) group {
	switch {
	case needsYou(snapshot, info):
		return groupNeeds
	case running(info):
		return groupRunning
	default:
		return groupEarlier
	}
}

// shown is the rows the filter leaves, with each group's head.
func (t tree) shown(f filter) []group {
	switch f {
	case filterNeeds:
		return []group{groupNeeds}
	case filterRunning:
		return []group{groupRunning}
	}
	return []group{groupNeeds, groupRunning, groupEarlier}
}

// needsYou says the reader holds the chat up: a question or an approval
// waits, or its turn failed.
func needsYou(snapshot state.Snapshot, info protocol.SessionInfo) bool {
	if info.Pending > 0 || info.State == protocol.StateWaiting || info.State == protocol.StateFailed {
		return true
	}
	return info.Goal != nil && info.Goal.Status == protocol.GoalBlocked
}

func running(info protocol.SessionInfo) bool {
	return info.State == protocol.StateWorking
}

// busy says a turn runs or waits in the chat, so where it works may not move.
func busy(info protocol.SessionInfo) bool {
	return info.State == protocol.StateWorking || info.State == protocol.StateWaiting
}

// family is a chat's relatives for the right panel's Chats tab: the chat
// that started it, the chats its parent started beside it, the forks made
// from it and its own children.
type family struct {
	parent   *protocol.SessionInfo
	self     protocol.SessionInfo
	siblings []protocol.SessionInfo
	children []protocol.SessionInfo
	forks    []protocol.SessionInfo
}

func familyOf(snapshot state.Snapshot, id string) (family, bool) {
	self, ok := snapshot.Sessions[id]
	if !ok {
		return family{}, false
	}
	out := family{self: self}
	if parent, ok := snapshot.Sessions[self.Parent]; ok && self.Parent != "" {
		out.parent = &parent
	}
	for _, other := range snapshot.Order {
		info, ok := snapshot.Sessions[other]
		if !ok || info.ID == id || !listed(info) {
			continue
		}
		switch {
		case info.Parent == id && info.Rel == protocol.RelFork:
			out.forks = append(out.forks, info)
		case info.Parent == id:
			out.children = append(out.children, info)
		case self.Parent != "" && info.Parent == self.Parent && info.Rel == self.Rel:
			out.siblings = append(out.siblings, info)
		}
	}
	byCreated := func(a, b protocol.SessionInfo) int { return a.Created.Compare(b.Created) }
	slices.SortStableFunc(out.siblings, byCreated)
	slices.SortStableFunc(out.children, byCreated)
	slices.SortStableFunc(out.forks, byCreated)
	return out, true
}
