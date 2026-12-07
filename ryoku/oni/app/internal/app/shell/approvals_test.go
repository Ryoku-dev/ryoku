package shell

import (
	"context"
	"image"
	"testing"

	"gioui.org/io/key"

	"ryoku/oni/app/internal/protocol"
)

func (s *stage) settings() protocol.Settings { return s.runtime.store.Snapshot().Settings }

func (s *stage) sessionInfo(id string) protocol.SessionInfo {
	for _, info := range s.runtime.store.Snapshot().Sessions {
		if info.ID == id {
			return info
		}
	}
	return protocol.SessionInfo{}
}

// choose opens the select called from and picks the row called pick
func (s *stage) choose(from, pick string) {
	s.t.Helper()
	s.click(from)
	s.click(pick)
}

// What a chat may do is chosen in its composer. With no chat open the choice is what the next one starts
// with, and a chat started on Ask carries it as its own.
func TestAskIsToldWhatItMayDoFromItsComposer(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	stage.open("chat")
	stage.choose("Harness: Agent", "Ask")
	if _, ok := stage.named("Asking: Read only"); !ok {
		t.Fatalf("a new ask does not start read-only; on screen: %v", stage.names())
	}

	stage.choose("Asking: Read only", "YOLO")
	if _, ok := stage.named("Asking: YOLO"); !ok {
		t.Fatalf("the composer does not show the choice; on screen: %v", stage.names())
	}
	if !stage.typedArrives("what is using my disk") {
		t.Fatal("picking what a chat may do did not hand the keyboard back to the composer")
	}

	known := make(map[string]bool)
	for _, info := range stage.runtime.store.Snapshot().Sessions {
		known[info.ID] = true
	}
	var started protocol.SessionInfo
	stage.press(key.NameReturn, 0)
	stage.await("the question starts a conversation", func() bool {
		for _, info := range stage.runtime.store.Snapshot().Sessions {
			if !known[info.ID] {
				started = info
			}
		}
		return started.ID != ""
	})
	if started.Kind != protocol.KindAsk || started.Mode != protocol.ApprovalsAuto {
		t.Fatalf("the conversation started as %s with mode %q", started.Kind, started.Mode)
	}
}

// In a conversation the choice is that conversation's own, and one made
// before modes existed reads as read-only until it is changed.
func TestAConversationKeepsItsOwnChoiceOfWhatAskMayDo(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	const id = "ask-20261110-094200-a17c"
	stage.open("ask/" + id)
	stage.choose("Asking: Read only", "Ask first")
	stage.await("the conversation takes the choice", func() bool { return stage.sessionInfo(id).Mode == protocol.ApprovalsAsk })
	if _, ok := stage.named("Asking: Ask first"); !ok {
		t.Fatalf("the composer does not show the choice; on screen: %v", stage.names())
	}

	// another conversation is not moved by it
	var other protocol.SessionInfo
	if err := stage.runtime.client.Call(context.Background(), protocol.MSessionNew, protocol.SessionNewParams{Kind: protocol.KindAsk}, &other); err != nil {
		t.Fatal(err)
	}
	// the list hears of a conversation when it is attached, and a place it has not heard of opens as the home
	if err := stage.runtime.client.Attach(context.Background(), other.ID); err != nil {
		t.Fatal(err)
	}
	stage.open("ask/" + other.ID)
	if stage.shell.router.Current().Session != other.ID {
		t.Fatalf("the other conversation did not open; on screen: %v", stage.names())
	}
	if _, ok := stage.named("Asking: Read only"); !ok {
		t.Fatalf("another conversation took the first one's choice; on screen: %v", stage.names())
	}
}

// For agents too the choice is the chat's own: made on a session it moves that session and no other, and
// the new chat's composer keeps starting from the default Settings names.
func TestTheAgentsAskingChoiceIsTheSessionsOwn(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	stage.open("agent/agent-done")
	before := stage.sessionInfo("agent-done").Mode
	stage.click("Asking: " + modeWords(before))
	stage.click("YOLO")
	stage.await("the session takes the choice", func() bool { return stage.sessionInfo("agent-done").Mode == protocol.ApprovalsAuto })
	if _, ok := stage.named("Asking: YOLO"); !ok {
		t.Fatalf("the session does not show its choice; on screen: %v", stage.names())
	}
	if stage.settings().Agent.Approvals == protocol.ApprovalsAuto {
		t.Fatal("a session's choice became the default of every chat")
	}
	stage.open("chat")
	if _, ok := stage.named("Asking: YOLO"); ok {
		t.Fatalf("the new chat took the session's choice; on screen: %v", stage.names())
	}
}

func modeWords(mode string) string {
	switch mode {
	case protocol.ApprovalsAsk:
		return "Ask first"
	case protocol.ApprovalsAuto:
		return "YOLO"
	}
	return "Read only"
}
