package shell

import (
	"context"
	"image"
	"slices"
	"testing"

	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/protocol"
)

func (s *stage) memories(params protocol.MemoryListParams) []protocol.Memory {
	s.t.Helper()
	var result protocol.MemoryListResult
	if err := s.runtime.client.Call(context.Background(), protocol.MMemoryList, params, &result); err != nil {
		s.t.Fatal(err)
	}
	return result.Memories
}

func (s *stage) memoryStatus(id string) string {
	s.t.Helper()
	var memory protocol.Memory
	if err := s.runtime.client.Call(context.Background(), protocol.MMemoryGet, protocol.MemoryRefParams{ID: id}, &memory); err != nil {
		return ""
	}
	return memory.Status
}

func (s *stage) team(id string) protocol.Team {
	for _, team := range s.runtime.store.Snapshot().Teams {
		if team.ID == id {
			return team
		}
	}
	return protocol.Team{}
}

func hasText(memories []protocol.Memory, text string) bool {
	return slices.ContainsFunc(memories, func(memory protocol.Memory) bool { return memory.Text == text })
}

// a team's Overview shows what it remembers and previews its brief; Open memory leads to the Memory page on the
// team's scope, where a memory is added and forgotten
func TestATeamsMemoryIsAddedAndForgottenFromItsOverview(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 3000))
	stage.open("teams/team-repo")
	stage.await("the team's memory section arrives", func() bool {
		_, ok := stage.named("Remembers 3 things, last learned 6 Nov")
		return ok
	})
	stage.click("Preview the brief")
	stage.await("the brief opens beside the Overview", func() bool {
		_, ok := stage.named("What the next run gets")
		return ok
	})
	// the sheet's own Close, not the window's in the title bar
	stage.clickBelow("Close", 100)
	stage.await("the brief closes", func() bool {
		_, ok := stage.named("What the next run gets")
		return !ok
	})
	scope := protocol.MemoryTeamPrefix + "team-repo"
	stage.click("Open memory")
	if current := stage.shell.router.Current(); current.Tab != protocol.TabMemory || current.MemoryScope != scope {
		t.Fatalf("Open memory went to %+v, want the Memory page on %s", current, scope)
	}
	stage.click("Add memory")
	const fact = "Releases are tagged on Thursdays"
	stage.typeText(fact)
	stage.click("Save")
	stage.await("the daemon remembers it in the team's scope", func() bool {
		return hasText(stage.memories(protocol.MemoryListParams{Scope: scope}), fact)
	})
	stage.click(fact)
	// the pointer rests on the row, so its acts stand in place of its claim
	stage.click("Forget")
	stage.await("the daemon forgets it", func() bool {
		return !hasText(stage.memories(protocol.MemoryListParams{Scope: scope}), fact)
	})
}

// the team's Settings tab saves Carry the last report, under More options, through the team update
func TestCarryTheLastReportTurnsOffInATeamsSettings(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 1000))
	stage.open("teams/team-repo/settings")
	if !stage.team("team-repo").TeamMemory().CarryReport {
		t.Fatal("the demo team starts without carrying its report")
	}
	stage.reveal("More options")
	stage.click("More options")
	stage.reveal("Carry the last report")
	stage.click("Carry the last report")
	stage.await("the daemon stores the team's memory settings", func() bool {
		memory := stage.team("team-repo").TeamMemory()
		return !memory.CarryReport && memory.Remember && memory.ReadsYou
	})
}

// a memory a team suggested waits in the Inbox's feed; its card opened, Keep keeps it, and a card of several keeps them all
func TestASuggestedMemoryIsKeptFromTheInbox(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 3000))
	stage.open("inbox")
	const several = "3 suggestions from Find this week's coverage of Ryoku"
	const single = "Most duplicate install issues trace back to the mirror list on fresh ISOs"
	stage.await("the suggestions arrive in the feed", func() bool {
		_, ok := stage.named(several)
		return ok
	})
	// the feed is on its folded rows: a suggestion offers only Review until its card is opened
	if _, ok := stage.named("Edit and keep"); ok {
		t.Fatalf("a folded suggestion offers Edit and keep; on screen: %v", stage.names())
	}
	stage.click(single)
	if _, ok := stage.named("Edit and keep"); !ok {
		t.Fatalf("the opened suggestion offers no Edit and keep; on screen: %v", stage.names())
	}
	stage.click(several)
	for _, name := range []string{"Keep all", "Dismiss all", "Reads Phoronix most mornings"} {
		if _, ok := stage.named(name); !ok {
			t.Fatalf("the opened suggestions show no %q; on screen: %v", name, stage.names())
		}
	}
	// the card names what asked once, in its head: no second title stands in its body
	titles := 0
	for _, name := range stage.names() {
		if name == several {
			titles++
		}
	}
	if titles != 2 {
		t.Fatalf("the suggestions' title is on screen %d times, want its head's button and label only; on screen: %v", titles, stage.names())
	}
	// three cards wait for the five suggestions: one task gave three, another one, and an import one
	snapshot := stage.runtime.store.Snapshot()
	want := len(teamsui.Needs(snapshot)) + 3 + len(stage.runtime.oni.Snapshot().Pending)
	for _, info := range snapshot.Sessions {
		if info.Pending > 0 || info.State == protocol.StateWaiting {
			want += max(info.Pending, 1)
		}
	}
	if count := stage.shell.router.Inbox; count != want {
		t.Fatalf("the Inbox count is %d, want %d with the three suggestion cards", count, want)
	}
	stage.click("Keep all")
	stage.await("the daemon keeps every suggestion of the card", func() bool {
		return stage.memoryStatus("m1e4a7b5") == protocol.MemoryActive &&
			stage.memoryStatus("m2f8c1d6") == protocol.MemoryActive &&
			stage.memoryStatus("m3a5e9f7") == protocol.MemoryActive
	})
	stage.await("the card folds to what was kept", func() bool {
		_, ok := stage.named("Kept three memories.")
		return ok
	})
	if stage.memoryStatus("m4b2d6a8") != protocol.MemorySuggested {
		t.Fatal("keeping one card's suggestions kept another card's too")
	}
	stage.click("Keep")
	stage.await("the daemon keeps the oldest single suggestion", func() bool {
		return stage.memoryStatus("m4b2d6a8") == protocol.MemoryActive
	})
}

// a project set to Kept here on its Settings tab is saved at once
func TestAProjectIsSetToKeepItsMemory(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 1200))
	stage.open("projects/hyperion/settings")
	stage.click("Kept here")
	stage.await("the daemon stores the project's memory", func() bool {
		for _, project := range stage.runtime.store.Snapshot().Projects {
			if project.Name == "hyperion" {
				return project.Settings.Memory == protocol.ProjectMemoryKept
			}
		}
		return false
	})
}
