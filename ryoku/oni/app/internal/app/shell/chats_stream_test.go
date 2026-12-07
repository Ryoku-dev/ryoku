package shell

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	onidemo "ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/protocol"
)

func newThreadsStage(t *testing.T) *stage {
	t.Helper()
	s := newStage(t, image.Pt(1440, 1500), Options{liveChats: true})
	s.awaitOni("Oni's chats are read", func() bool { return s.runtime.store.ChatsLive() })
	return s
}

// the names on screen that read as one of these
func (s *stage) namesWith(part string) []string {
	var found []string
	for _, name := range s.names() {
		if strings.Contains(name, part) {
			found = append(found, name)
		}
	}
	return found
}

// What onid's chats tell the stream, read through the real adapter: the
// children a harness started stand in the stream as cards with their state and
// a way to open or stop them, and a child says who started it in its header.
func TestAThreadsStreamShowsItsChildrenAndWhoStartedIt(t *testing.T) {
	s := newThreadsStage(t)
	s.open("chat/" + onidemo.ThreadParent)
	if _, ok := s.named("Stop «Audit billing config»"); !ok {
		t.Fatalf("the child that works has no Stop on its card; on screen: %v", s.names())
	}
	if _, ok := s.named("Stop «Fix the footer links»"); ok {
		t.Fatal("a child that finished offers Stop")
	}
	if opens := s.count("Open"); opens != 2 {
		t.Fatalf("the parent's stream has %d Open buttons for its two children", opens)
	}
	// the card opens the child, whose header says where it came from
	s.click("Open")
	s.await("the child opens", func() bool {
		return s.shell.router.Current().Session == onidemo.ThreadAudit || s.shell.router.Current().Session == onidemo.ThreadFooter
	})
	if line := s.namesWith("Started by «Set up the pnpm workspace»"); len(line) == 0 {
		t.Fatalf("an opened child does not say who started it; on screen: %v", s.names())
	}
}

// A chat's links, and the chats it was forked from, show on the panel's Chats
// tab from what onid told: the chats linked into its messages stand under
// "Linked into this chat".
func TestAChatsLinkedChatsStandOnThePanel(t *testing.T) {
	s := newThreadsStage(t)
	s.open("chat/" + onidemo.ThreadAudit)
	s.press("\\", key.ModShortcut)
	s.settle()
	s.click("Chats")
	if linked := s.namesWith("Linked"); len(linked) == 0 {
		t.Fatalf("the chat linked into a message is not listed; on screen: %v", s.names())
	}
}

// Fork copies a chat up to a finished answer into a chat of its own, which
// opens at once and says what it came from.
func TestForkOpensACopyThatSaysWhatItCameFrom(t *testing.T) {
	s := newThreadsStage(t)
	s.open("chat/" + onidemo.ThreadFooter)
	known := make(map[string]bool)
	for id := range s.runtime.store.Snapshot().Sessions {
		known[id] = true
	}
	s.click("Fork")
	var forked protocol.SessionInfo
	s.await("the fork exists", func() bool {
		for id, info := range s.runtime.store.Snapshot().Sessions {
			if !known[id] && info.Rel == protocol.RelFork {
				forked = info
				return true
			}
		}
		return false
	})
	if forked.Parent != onidemo.ThreadFooter || forked.ForkTurn != 1 {
		t.Fatalf("the fork is %+v, want a fork of the footer chat at turn 1", forked)
	}
	s.await("the fork opens", func() bool { return s.shell.router.Current().Session == forked.ID })
	if line := s.namesWith("Fork of «Fix the footer links»  ·  turn 1"); len(line) == 0 {
		t.Fatalf("the fork does not say what it came from; on screen: %v", s.names())
	}
}

// A chat that works in a checkout shows what it changed in the panel and
// offers the branch menu from its header, both read from the demo's work ops.
func TestAChatInACheckoutShowsItsChangesAndBranchMenu(t *testing.T) {
	s := newThreadsStage(t)
	s.open("chat/" + onidemo.ThreadAudit)
	s.press("\\", key.ModShortcut)
	s.await("the changes are listed", func() bool { return len(s.namesWith("pnpm-workspace.yaml")) > 0 })
	var chip image.Point
	for _, node := range s.nodes() {
		if strings.HasPrefix(node.Desc.Label, "ryoni/pnpm-ws") && node.Desc.Bounds.Min.Y < 200 {
			chip = centre(node.Desc.Bounds)
		}
	}
	if chip == (image.Point{}) {
		t.Fatalf("the header has no branch chip; on screen: %v", s.names())
	}
	s.clickAt(chip)
	s.await("the branch menu opens", func() bool { return len(s.namesWith("Find a branch")) > 0 })
	// a chat that works in this checkout is why switching waits, said in words
	if len(s.namesWith("is working here")) == 0 {
		t.Fatalf("the menu does not say why switching waits; on screen: %v", s.names())
	}
}

// A chat has one row in the list: a child stands once, under the chat that
// started it, and not again under Running beside it.
func TestAChatHasOneRowInTheList(t *testing.T) {
	s := newThreadsStage(t)
	s.open("chat")
	for _, title := range []string{"Audit billing config", "Fix the footer links", "Set up the pnpm workspace"} {
		var rows int
		for _, name := range s.names() {
			if strings.HasPrefix(name, title+", ") {
				rows++
			}
		}
		if rows != 1 {
			t.Errorf("%q has %d rows in the list, want one; on screen: %v", title, rows, s.names())
		}
	}
}
