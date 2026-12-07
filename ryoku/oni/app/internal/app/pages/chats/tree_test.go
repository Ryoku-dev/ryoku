package chats

import (
	"testing"
	"time"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

func threadSnapshot() state.Snapshot {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	parent := protocol.SessionInfo{ID: "agent-p", Kind: protocol.KindAgent, Title: "Set up the pnpm workspace", State: protocol.StateWaiting, Pending: 1, Created: at, Children: []string{"agent-c1", "agent-c2"}}
	child1 := protocol.SessionInfo{ID: "agent-c1", Kind: protocol.KindAgent, Title: "Audit billing config", State: protocol.StateWorking, Parent: "agent-p", Rel: protocol.RelChild, ForkTurn: 4, Mode: protocol.ApprovalsReadOnly, Created: at.Add(time.Minute)}
	child2 := protocol.SessionInfo{ID: "agent-c2", Kind: protocol.KindAgent, Title: "Fix the footer links", State: protocol.StateIdle, Parent: "agent-p", Rel: protocol.RelChild, Created: at.Add(2 * time.Minute)}
	fork := protocol.SessionInfo{ID: "agent-f", Kind: protocol.KindAgent, Title: "Build the commit graph", State: protocol.StateWorking, Parent: "agent-g", Rel: protocol.RelFork, ForkTurn: 4, Created: at}
	source := protocol.SessionInfo{ID: "agent-g", Kind: protocol.KindAgent, Title: "Build the commit graph", State: protocol.StateIdle, Created: at}
	sessions := map[string]protocol.SessionInfo{}
	for _, info := range []protocol.SessionInfo{parent, child1, child2, fork, source} {
		sessions[info.ID] = info
	}
	return state.Snapshot{Sessions: sessions, Order: []string{"agent-c2", "agent-c1", "agent-f", "agent-p", "agent-g"}}
}

// children stand under their parent, oldest first, and a waiting parent
// leads Needs you; a fork stands on its own row, in its own group.
func TestTreeNestsChildrenAndListsForks(t *testing.T) {
	snapshot := threadSnapshot()
	tree := buildTree(snapshot, nil)
	needs := tree.groups[groupNeeds]
	if len(needs) != 3 || needs[0].info.ID != "agent-p" || needs[0].kids != 2 || needs[1].info.ID != "agent-c1" || needs[1].depth != 1 || needs[2].info.ID != "agent-c2" {
		t.Fatalf("needs you = %+v", needs)
	}
	if tree.counts[groupNeeds] != 1 {
		t.Fatalf("needs count = %d, want the one family", tree.counts[groupNeeds])
	}
	running := tree.groups[groupRunning]
	if len(running) != 1 || running[0].info.ID != "agent-f" || running[0].depth != 0 {
		t.Fatalf("running = %+v", running)
	}
	if got := rowFacts(nil, snapshot, snapshot.Sessions["agent-f"]); got != "Fork at turn 4  ·  Home folder" {
		t.Fatalf("fork facts = %q", got)
	}
	folded := buildTree(snapshot, map[string]bool{"agent-p": true})
	if rows := folded.groups[groupNeeds]; len(rows) != 1 || rows[0].open {
		t.Fatalf("folded = %+v", rows)
	}
	if line, _ := lineage(snapshot, snapshot.Sessions["agent-c1"]); line != "Started by «Set up the pnpm workspace»  ·  turn 4" {
		t.Fatalf("lineage = %q", line)
	}
}

// the family of a child is its parent, its sibling and nothing it forked
func TestFamilyOfChild(t *testing.T) {
	f, ok := familyOf(threadSnapshot(), "agent-c1")
	if !ok || f.parent == nil || f.parent.ID != "agent-p" || len(f.siblings) != 1 || f.siblings[0].ID != "agent-c2" || len(f.forks) != 0 {
		t.Fatalf("family = %+v", f)
	}
	g, _ := familyOf(threadSnapshot(), "agent-g")
	if len(g.forks) != 1 || g.forks[0].ID != "agent-f" {
		t.Fatalf("forks of the source = %+v", g.forks)
	}
}

// a message takes at most three links, never its own chat and never twice
func TestLinksRefuseInWords(t *testing.T) {
	snapshot := threadSnapshot()
	var said []string
	var l links
	add := func(chatID, other string) {
		l.addIn(snapshot, chatID, other, func(text string) { said = append(said, text) })
	}
	add("agent-p", "agent-p")
	add("agent-p", "agent-c1")
	add("agent-p", "agent-c1")
	add("agent-p", "agent-c2")
	add("agent-p", "agent-f")
	add("agent-p", "agent-g")
	if got := l.of("agent-p"); len(got) != 3 {
		t.Fatalf("links = %v", got)
	}
	if len(said) != 2 || said[0] != "This is the chat you are in." {
		t.Fatalf("said = %v", said)
	}
	if taken := l.take("agent-p"); len(taken) != 3 || len(l.of("agent-p")) != 0 {
		t.Fatalf("take = %v, left %v", taken, l.of("agent-p"))
	}
}

// every chat stands in exactly one row of the tree, wherever its family is
func TestEveryChatHasOneRow(t *testing.T) {
	snapshot := threadSnapshot()
	seen := map[string]int{}
	tree := buildTree(snapshot, nil)
	for _, rows := range tree.groups {
		for _, row := range rows {
			seen[row.info.ID]++
		}
	}
	for id := range snapshot.Sessions {
		if seen[id] != 1 {
			t.Errorf("%s has %d rows, want one", id, seen[id])
		}
	}
}
