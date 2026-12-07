package conn

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// onid's chat payloads and Ryoni's session payloads are two copies of one
// shape in two modules. Every field onid sends must have a home in Ryoni's
// type, and what Ryoni reads back must encode to the same JSON.
func TestChatPayloadsDecodeAsSessionPayloads(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		wire any
		app  any
	}{
		{"info", wire.ChatInfo{ID: "ask-1", Kind: "ask", Title: "T", Harness: "omp", Model: "m", Mode: "ask", Cwd: "/w", Origin: "app", State: "idle",
			Created: now, Updated: now, Turns: 2, LastSeq: 9, LastMessageAt: now, Preview: "p", Pending: 1, Alive: true, Error: "e",
			Activity: "a", TurnStarted: &now, Steps: 3, Unread: true, Temporary: true}, &protocol.SessionInfo{}},
		{"event", wire.ChatEvent{Session: "ask-1", Seq: 4, TS: now, Kind: "text", Data: json.RawMessage(`{"message":"m","delta":"d"}`)}, &protocol.SessionEventData{}},
		{"user", wire.ChatUserData{Text: "hi", Images: []wire.ChatAttachment{{Path: "/p.png", Mime: "image/png"}}}, &protocol.UserData{}},
		{"text", wire.ChatTextData{Message: "m", Delta: "d"}, &protocol.TextData{}},
		{"tool", wire.ChatToolData{Call: "c", Title: "t", Kind: "execute", Status: "done", Input: "i", Output: "o",
			Diff: &wire.ChatDiff{Path: "/f", Old: "a", New: "b", Truncated: true}, Terminal: "x", Locations: []wire.ChatLocation{{Path: "/f", Line: 2}}}, &protocol.ToolData{}},
		{"permission", wire.ChatPermissionData{Request: "r", Call: "c", Title: "t", Kind: "execute", Input: "i",
			Options: []wire.ChatPermissionOption{{ID: "allow", Label: "Allow", Kind: "allow_once"}}}, &protocol.PermissionData{}},
		{"permission_resolved", wire.ChatPermissionResolvedData{Request: "r", Option: "allow", Outcome: "selected", By: "user"}, &protocol.PermissionResolvedData{}},
		{"plan", wire.ChatPlanData{Entries: []wire.ChatPlanEntry{{Content: "c", Status: "pending", Priority: "high"}}}, &protocol.PlanData{}},
		{"turn_start", wire.ChatTurnStartData{Turn: 1}, &protocol.TurnStartData{}},
		{"turn_end", wire.ChatTurnEndData{Turn: 1, Stop: "end_turn", Usage: &wire.ChatTokenUsage{Input: 3, Output: 4}}, &protocol.TurnEndData{}},
		{"error", wire.ChatErrorData{Message: "m", Code: "c"}, &protocol.ErrorData{}},
		{"model", wire.ChatChoiceData{Current: "a", Options: []wire.ChatChoice{{ID: "a", Name: "A", Description: "d"}}, Local: true, Engine: "e"}, &protocol.ChoiceData{}},
		{"options", wire.ChatOptionsData{Options: []wire.ChatSessionOption{{ID: "o", Name: "O", Category: "thought_level", Current: "x",
			Choices: []wire.ChatChoice{{ID: "x", Name: "X"}}}}}, &protocol.OptionsData{}},
		{"commands", wire.ChatCommandsData{Commands: []wire.ChatCommand{{Name: "n", Description: "d", Hint: "h"}}}, &protocol.CommandsData{}},
		{"title", wire.ChatTitleData{Title: "t"}, &protocol.TitleData{}},
		{"notice", wire.ChatNoticeData{Kind: "fresh", Text: "t"}, &protocol.NoticeData{}},
	}
	for _, c := range cases {
		sent, err := json.Marshal(c.wire)
		if err != nil {
			t.Fatal(err)
		}
		decoder := json.NewDecoder(bytes.NewReader(sent))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(c.app); err != nil {
			t.Errorf("%s: Ryoni cannot read onid's %s: %v", c.name, sent, err)
			continue
		}
		back, err := json.Marshal(c.app)
		if err != nil {
			t.Fatal(err)
		}
		var want, got any
		_ = json.Unmarshal(sent, &want)
		_ = json.Unmarshal(back, &got)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("%s: onid sent %s, Ryoni reads it as %s", c.name, sent, back)
		}
		// and onid reads what Ryoni would send
		into := reflect.New(reflect.TypeOf(c.wire)).Interface()
		if err := wire.DecodeArgs(back, into); err != nil {
			t.Errorf("%s: onid cannot read Ryoni's %s: %v", c.name, back, err)
		}
	}
}
