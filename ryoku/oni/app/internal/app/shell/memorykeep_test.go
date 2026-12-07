package shell

import (
	"context"
	"image"
	"slices"
	"testing"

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

func hasText(memories []protocol.Memory, text string) bool {
	return slices.ContainsFunc(memories, func(memory protocol.Memory) bool { return memory.Text == text })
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
	want := 3 + len(stage.runtime.oni.Snapshot().Pending)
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
