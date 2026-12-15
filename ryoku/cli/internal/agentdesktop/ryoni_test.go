package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// Ryoni 0.1.12 has no voice-ask: the answer must still come, through a Voice
// requests conversation made with a revision-checked update and send
func TestRyoniWithoutVoiceAskStillAnswers(t *testing.T) {
	var mu sync.Mutex
	revision := 1
	workspace := map[string]any{"selectedBot": "doctor", "bots": []any{
		map[string]any{"id": "doctor"}, map[string]any{"id": "controller"}}, "threads": []any{
		map[string]any{"id": "controller-home", "botId": "controller", "title": "Home Chat", "messages": []any{}}}}
	var sent map[string]string
	conflicts := 1
	call, poll := ryoniCall, ryoniPoll
	t.Cleanup(func() { ryoniCall, ryoniPoll = call, poll })
	ryoniPoll = time.Millisecond
	ryoniCall = func(_ context.Context, body any) (map[string]any, error) {
		mu.Lock()
		defer mu.Unlock()
		raw, _ := json.Marshal(body)
		request := map[string]any{}
		_ = json.Unmarshal(raw, &request)
		snapshot := func() map[string]any {
			raw, _ := json.Marshal(workspace)
			copied := map[string]any{}
			_ = json.Unmarshal(raw, &copied)
			return map[string]any{"revision": float64(revision), "workspace": copied, "active": []any{}}
		}
		switch request["op"] {
		case "voice-ask", "voice-reply":
			return nil, errors.New("Unknown Ryoni operation.")
		case "get":
			return snapshot(), nil
		case "update":
			// the owner's window saved in between, once
			if conflicts > 0 || request["revision"] != float64(revision) {
				conflicts--
				revision++
				return map[string]any{"conflict": true}, nil
			}
			workspace, revision = request["workspace"].(map[string]any), revision+1
			return map[string]any{"conflict": false}, nil
		case "send":
			sent = map[string]string{"bot": request["botId"].(string), "thread": request["threadId"].(string), "text": request["text"].(string)}
			for _, raw := range workspace["threads"].([]any) {
				if thread := raw.(map[string]any); thread["id"] == request["threadId"] {
					thread["messages"] = append(thread["messages"].([]any), map[string]any{"id": "m1",
						"text": "Paris is the capital.\n\nIt has been since **987**, and here is a long history."})
				}
			}
			return map[string]any{"threadId": request["threadId"], "messageId": "m1"}, nil
		}
		return nil, errors.New("unexpected " + string(raw))
	}

	got := ryoniAnswer(context.Background(), voiceResult{Heard: "what is the capital of France"}, "what is the capital of France")
	if !got.OK || got.Reply != "Paris is the capital. The rest is in Ryoni." {
		t.Fatalf("answer = %+v", got)
	}
	if sent["bot"] != "controller" || sent["text"] != "what is the capital of France" || !strings.HasPrefix(sent["thread"], "voice-") {
		t.Fatalf("sent %+v", sent)
	}
	titles := 0
	for _, raw := range workspace["threads"].([]any) {
		if raw.(map[string]any)["title"] == "Voice requests" {
			titles++
		}
	}
	if titles != 1 || len(workspace["threads"].([]any)) != 2 {
		t.Fatalf("threads after = %+v", workspace["threads"])
	}
	// the next question reuses the conversation
	again := ryoniAnswer(context.Background(), voiceResult{}, "and of Spain")
	if again.Thread != sent["thread"] || len(workspace["threads"].([]any)) != 2 {
		t.Fatalf("second question made a new conversation: %+v", again)
	}
}

func TestShortAnswerFitsTheCard(t *testing.T) {
	long := strings.Repeat("Ryoni explains this at length. ", 20)
	if got := shortAnswer(long); len(got) > 320 || !strings.HasSuffix(got, ". The rest is in Ryoni.") {
		t.Errorf("shortAnswer(long) = %q", got)
	}
	if got := shortAnswer("Done."); got != "Done." {
		t.Errorf("shortAnswer(short) = %q", got)
	}
}

// A task the grammar cannot do goes to the agent in Ryoni's engine, which
// works the desktop itself; an older Ryoni without it gets the question.
func TestTasksGoToRyonisComputerAgent(t *testing.T) {
	call, poll := ryoniCall, ryoniPoll
	t.Cleanup(func() { ryoniCall, ryoniPoll = call, poll })
	ryoniPoll = time.Millisecond
	var ops []string
	ryoniCall = func(_ context.Context, body any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		request := map[string]any{}
		_ = json.Unmarshal(raw, &request)
		ops = append(ops, request["op"].(string))
		if request["op"] == "computer-task" {
			if request["text"] != "open firefox and make a post about ryoku rices on x" {
				t.Errorf("task text %q", request["text"])
			}
			return map[string]any{"computerTask": map[string]any{"reply": "The post is written; press Post when you are ready.", "steps": 9.0}}, nil
		}
		return nil, errors.New("Unknown Ryoni operation.")
	}
	result := handleVoice(context.Background(), "open firefox and make a post about ryoku rices on x", true)
	if !result.OK || result.Reply != "The post is written; press Post when you are ready." || result.Operation != "ryoni.computer" {
		t.Fatalf("result %+v", result)
	}
	ops = nil
	ryoniCall = func(_ context.Context, body any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		request := map[string]any{}
		_ = json.Unmarshal(raw, &request)
		ops = append(ops, request["op"].(string))
		return nil, errors.New("Unknown Ryoni operation.")
	}
	_ = handleVoice(context.Background(), "open firefox and make a post about ryoku rices on x", true)
	if len(ops) < 2 || ops[0] != "computer-task" || ops[1] != "voice-ask" {
		t.Errorf("an older Ryoni must get the question instead: %v", ops)
	}
}
