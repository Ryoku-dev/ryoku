package shell

import (
	"context"
	"strings"
	"testing"

	"gioui.org/io/key"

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
	// the demo's own chats on the harness were there before the question
	known := make(map[string]bool)
	for id := range s.runtime.store.Snapshot().Sessions {
		known[id] = true
	}
	s.typeText("What is using my disk?")
	s.press(key.NameReturn, 0)
	var chat string
	s.awaitOni("a chat started on the harness", func() bool {
		for id, info := range s.runtime.store.Snapshot().Sessions {
			if info.Harness == "omp" && !known[id] {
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

// A quick question on a harness keeps what an Ask answer always offered:
// Compare across models when that feature is on, and Quote into the reply.
func TestAQuickQuestionOnAHarnessCanBeComparedAndQuoted(t *testing.T) {
	s := oniStage(t, "ask", Options{liveChats: true, Width: 1180, Height: 1100})
	s.awaitOni("Oni's chats are read", func() bool { return s.runtime.store.ChatsLive() })
	patch := []byte(`{"features":{"compare":true}}`)
	if err := s.runtime.client.Call(context.Background(), protocol.MSettingsSet, protocol.SettingsSetParams{Patch: patch}, new(protocol.Settings)); err != nil {
		t.Fatal(err)
	}
	s.choose("Harness: Oh My Pi", "Ask")
	known := make(map[string]bool)
	for id := range s.runtime.store.Snapshot().Sessions {
		known[id] = true
	}
	s.typeText("What is using my disk?")
	s.press(key.NameReturn, 0)
	var chat string
	s.awaitOni("a quick question started", func() bool {
		for id, info := range s.runtime.store.Snapshot().Sessions {
			if !known[id] && info.Kind == protocol.KindAsk {
				chat = id
				return true
			}
		}
		return false
	})
	s.awaitOni("the question asked", func() bool { return s.shows("Allow once") })
	s.click("Allow once")
	s.awaitOni("the answer arrived", func() bool {
		info := s.runtime.store.Snapshot().Sessions[chat]
		return info.State == protocol.StateIdle && strings.Contains(info.Preview, "delete your own files")
	})
	if _, ok := s.named("Compare"); !ok {
		t.Fatalf("a quick question's answer offers no Compare; on screen: %v", s.names())
	}
	s.click("Quote in the reply")
	if !s.sendReady() {
		t.Fatalf("after quoting, the composer holds nothing to send; on screen: %v", s.names())
	}
}
