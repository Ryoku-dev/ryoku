package shell

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	onidemo "ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/protocol"
)

// Ask runs on Oni's chats over the real transport: the window shows no
// sample mark, a question starts a chat on the selected harness, its
// permission card is answered from the page, and the answer arrives.
func TestAskRunsOnOnisChats(t *testing.T) {
	s := oniStage(t, "ask", Options{liveChats: true})
	s.awaitOni("Oni's chats are read", func() bool { return s.runtime.store.ChatsLive() })
	if s.shows("Example data") {
		t.Fatal("Ask on Oni's chats still says it shows sample data")
	}
	if _, ok := s.named("Harness: Oh My Pi"); !ok {
		t.Fatalf("no harness picker on a new ask; there is: %v", s.names())
	}
	s.typeText("What is using my disk?")
	s.press(key.NameReturn, 0)
	var chat string
	s.awaitOni("a chat started on the harness", func() bool {
		for id, info := range s.runtime.store.Snapshot().Sessions {
			if info.Harness == "omp" && id != onidemo.SeededChat {
				chat = id
				return true
			}
		}
		return false
	})
	s.awaitOni("the chat asked", func() bool {
		return s.shows("Allow once") && s.runtime.store.Snapshot().Sessions[chat].State == protocol.StateWaiting
	})
	s.click("Allow once")
	s.awaitOni("the answer arrived", func() bool {
		info := s.runtime.store.Snapshot().Sessions[chat]
		return info.State == protocol.StateIdle && strings.Contains(info.Preview, "delete your own files")
	})
}
