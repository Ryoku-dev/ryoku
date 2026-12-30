package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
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

// The voice answer comes back while the task keeps working, and a word said
// while a task is live controls it instead of the music.
func TestVoiceControlsTheLiveTask(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	call := ryoniCall
	t.Cleanup(func() { ryoniCall = call })
	var requests []map[string]any
	state, steered := "working", false
	ryoniCall = func(_ context.Context, body any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		request := map[string]any{}
		_ = json.Unmarshal(raw, &request)
		requests = append(requests, request)
		return map[string]any{"computerTask": map[string]any{"id": "t1", "state": state, "steered": steered}}, nil
	}
	result := handleVoice(context.Background(), "open firefox and make a post about ryoku rices on x", true)
	if !result.OK || result.Reply != "On it." || requests[0]["wait"] != 10000.0 {
		t.Fatalf("result %+v, request %v", result, requests[0])
	}
	dir, _ := agentRuntime()
	if err := os.WriteFile(filepath.Join(dir, "task.json"), []byte(`{"id":"t1","state":"working","goal":"post"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for said, want := range map[string]string{"Stop.": "pause", "hold on": "pause", "never mind": "cancel",
		"stop the task": "cancel", "keep going": "resume", "carry on": "resume"} {
		requests = nil
		result := handleVoice(context.Background(), said, true)
		if len(requests) != 1 || requests[0]["op"] != "computer-control" || requests[0]["action"] != want || !result.OK {
			t.Errorf("%q -> %v, %+v", said, requests, result)
		}
	}
	steered = true
	requests = nil
	if result := handleVoice(context.Background(), "ryoni make it pretty", true); result.Reply != "Got it." || requests[0]["op"] != "computer-task" {
		t.Errorf("steering -> %+v, %v", result, requests)
	}
	state = "done"
	if err := os.WriteFile(filepath.Join(dir, "task.json"), []byte(`{"id":"t1","state":"done"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	requests = nil
	if rule, _, _ := findVoiceRule("pause"); rule.run == nil {
		t.Fatal("pause matched no rule")
	}
	_ = handleVoice(context.Background(), "never mind", true)
	if len(requests) != 0 {
		t.Errorf("with no live task the words reached the task: %v", requests)
	}
	// with nothing running, "hold on" and "keep going" once started jobs of their own
	for _, said := range []string{"hold on", "keep going"} {
		if result := handleVoice(context.Background(), said, true); len(requests) != 0 || result.Reply != "I'm not working on anything right now." {
			t.Errorf("%q with no task -> %+v, %v", said, result, requests)
		}
	}
}

func TestTaskCommand(t *testing.T) {
	call := ryoniCall
	t.Cleanup(func() { ryoniCall = call })
	var ops []string
	ryoniCall = func(_ context.Context, body any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		ops = append(ops, string(raw))
		return map[string]any{"computerTask": map[string]any{"id": "t1", "state": "paused"}}, nil
	}
	var out strings.Builder
	for _, action := range []string{"pause", "status"} {
		if err := Run([]string{"task", action}, &out); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(ops, []string{`{"action":"pause","op":"computer-control"}`, `{"op":"computer-status"}`}) {
		t.Errorf("ops %q", ops)
	}
	if !strings.Contains(out.String(), `"state":"paused"`) {
		t.Errorf("printed %q", out.String())
	}
	if err := Run([]string{"task", "explode"}, &out); err == nil {
		t.Error("an unknown action ran")
	}
	ryoniCall = func(context.Context, any) (map[string]any, error) { return nil, errNoRyoni }
	if err := Run([]string{"resume"}, &out); err != nil {
		t.Errorf("resume without Ryoni: %v", err)
	}
}

// An older Ryoni answers task commands with an unknown operation; say what to do.
func TestTaskOnOldRyoni(t *testing.T) {
	saved := ryoniCall
	t.Cleanup(func() { ryoniCall = saved })
	ryoniCall = func(context.Context, any) (map[string]any, error) {
		return nil, errors.New("Unknown Ryoni operation.")
	}
	err := runTask([]string{"status"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "update Ryoni") {
		t.Fatalf("err %v", err)
	}
}

// With no Ryoni, only a system Ryoku apps offers it on is sent there.
func TestVoiceWithoutRyoni(t *testing.T) {
	saved := ryoniCall
	t.Cleanup(func() { ryoniCall = saved })
	ryoniCall = func(context.Context, any) (map[string]any, error) { return nil, errNoRyoni }
	for manager, want := range map[string]string{
		"pacman": "Install Ryoni from Ryoku Settings › Ryoku apps to ask anything.",
		"dnf":    "Ryoni is not available for Fedora yet.",
		"xbps":   "Ryoni is not available for Void Linux yet.",
	} {
		t.Setenv("RYOKU_HOST_PKGMGR", manager)
		if got := ryoniAnswer(context.Background(), voiceResult{}, "hello").Reply; got != "I didn't catch a command. "+want {
			t.Errorf("%s: %q", manager, got)
		}
	}
}
