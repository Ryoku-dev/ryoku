package acp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files")

// frame is one line of a capture: the direction and the JSON-RPC message.
type frame struct {
	Dir string `json:"dir"`
	Msg struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
	} `json:"msg"`
}

func readFrames(t *testing.T, name string) []frame {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []frame
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024), MaxLine)
	for sc.Scan() {
		var fr frame
		if err := json.Unmarshal(sc.Bytes(), &fr); err != nil {
			t.Fatal(err)
		}
		out = append(out, fr)
	}
	return out
}

// translateCapture plays a real capture of omp through a Translator: each
// prompt starts a turn, session/load replays are dropped, and the config
// options of responses are reported as the client reports them.
func translateCapture(t *testing.T, name string) []byte {
	t.Helper()
	var tr Translator
	var buf bytes.Buffer
	turn := 0
	loading := map[string]bool{}
	emit := func(evs []Event) {
		for _, ev := range evs {
			line, err := json.Marshal(map[string]any{"kind": ev.Kind, "data": ev.Data})
			if err != nil {
				t.Fatal(err)
			}
			buf.Write(append(line, '\n'))
		}
	}
	for _, fr := range readFrames(t, name) {
		switch {
		case fr.Dir == "out" && fr.Msg.Method == MethodSessionPrompt:
			turn++
			tr.StartTurn(turn)
		case fr.Dir == "out" && fr.Msg.Method == MethodSessionLoad:
			tr.Replaying = true
			loading[string(fr.Msg.ID)] = true
		case fr.Dir == "in" && fr.Msg.Method == MethodSessionUpdate:
			var n SessionNotification
			if err := json.Unmarshal(fr.Msg.Params, &n); err != nil {
				t.Fatal(err)
			}
			emit(tr.Update(n.Update))
		case fr.Dir == "in" && fr.Msg.Method == "" && len(fr.Msg.Result) > 0:
			if loading[string(fr.Msg.ID)] {
				tr.Replaying = false
			}
			var res SessionResult
			if json.Unmarshal(fr.Msg.Result, &res) == nil && res.ConfigOptions != nil {
				emit(tr.SetOptions(res.ConfigOptions))
			}
		}
	}
	return buf.Bytes()
}

func TestTranslateGolden(t *testing.T) {
	for _, name := range []string{"omp-turns", "omp-resume", "omp-load"} {
		t.Run(name, func(t *testing.T) {
			got := translateCapture(t, name+".jsonl")
			golden := filepath.Join("testdata", name+".golden.jsonl")
			if *updateGolden {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("translation of %s changed; run go test -run TestTranslateGolden -update and review the diff\ngot:\n%s", name, got)
			}
		})
	}
}

// The real omp capture asks once to read (answered by omp itself), runs
// one command after a permission, and has a cancelled third turn.
func TestTranslateOmpTurns(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(string(translateCapture(t, "omp-turns.jsonl"))), "\n")
	var tools []wire.ChatToolData
	messages := map[string]string{}
	var order []string
	for _, line := range lines {
		var ev struct {
			Kind string          `json:"kind"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatal(err)
		}
		switch ev.Kind {
		case wire.ChatEvTool:
			var d wire.ChatToolData
			_ = json.Unmarshal(ev.Data, &d)
			tools = append(tools, d)
		case wire.ChatEvText:
			var d wire.ChatTextData
			_ = json.Unmarshal(ev.Data, &d)
			if _, ok := messages[d.Message]; !ok {
				order = append(order, d.Message)
			}
			messages[d.Message] += d.Delta
		}
	}
	if len(order) < 2 || !strings.Contains(messages[order[0]], "hello from the capture file") || !strings.Contains(messages[order[1]], "capture-run") {
		t.Fatalf("messages %q", messages)
	}
	var read, run bool
	for _, d := range tools {
		if d.Kind == "read" && d.Input == "note.txt" && d.Status == wire.ChatToolPending && len(d.Locations) == 1 {
			read = true
		}
		if d.Status == wire.ChatToolDone && strings.TrimSpace(d.Output) == "capture-run" {
			run = true
		}
		if strings.Contains(d.Output, "$ echo capture-run") {
			t.Fatalf("the command echo stayed in the output: %q", d.Output)
		}
	}
	if !read || !run {
		t.Fatalf("tools %+v", tools)
	}
}

func TestTranslateMintsMessageIDsPerTurnAndAfterTools(t *testing.T) {
	var tr Translator
	tr.StartTurn(1)
	chunk := `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"a"}}`
	first := tr.Update(json.RawMessage(chunk))[0].Data.(wire.ChatTextData).Message
	if again := tr.Update(json.RawMessage(chunk))[0].Data.(wire.ChatTextData).Message; again != first {
		t.Fatalf("one message split: %q %q", first, again)
	}
	tr.Update(json.RawMessage(`{"sessionUpdate":"tool_call","toolCallId":"t","title":"x","kind":"switch_mode","status":"in_progress","rawInput":{"a":[1,2]}}`))
	after := tr.Update(json.RawMessage(chunk))[0].Data.(wire.ChatTextData).Message
	if after == first {
		t.Fatal("text after a tool joined the message before it")
	}
	tr.StartTurn(2)
	if next := tr.Update(json.RawMessage(chunk))[0].Data.(wire.ChatTextData).Message; next == after {
		t.Fatal("a new turn joined the last message")
	}
	thought := tr.Update(json.RawMessage(`{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"t"},"messageId":"m9"}`))
	if thought[0].Kind != wire.ChatEvThought || thought[0].Data.(wire.ChatTextData).Message != "m9" {
		t.Fatalf("thought %+v", thought)
	}
}

func TestTranslateToolFields(t *testing.T) {
	var tr Translator
	evs := tr.Update(json.RawMessage(`{"sessionUpdate":"tool_call","toolCallId":"t","title":"edit","kind":"switch_mode","status":"in_progress","rawInput":{"a":[1,2]},
		"content":[{"type":"diff","path":"/w/f","oldText":null,"newText":"x"},{"type":"terminal","terminalId":"term-1"}]}`))
	d := evs[0].Data.(wire.ChatToolData)
	if d.Kind != "other" || d.Status != wire.ChatToolRunning || d.Input != `{"a":[1,2]}` || d.Diff == nil || d.Diff.Path != "/w/f" || d.Diff.Old != "" || d.Terminal != "term-1" {
		t.Fatalf("tool %+v", d)
	}
	upd := tr.Update(json.RawMessage(`{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"failed"}`))[0].Data.(wire.ChatToolData)
	if upd.Title != "" || upd.Kind != "" || upd.Status != wire.ChatToolFailed {
		t.Fatalf("an update carried fields it did not have: %+v", upd)
	}
	plan := tr.Update(json.RawMessage(`{"sessionUpdate":"plan","entries":[{"content":"a","status":"pending","priority":"high"}]}`))
	if p := plan[0].Data.(wire.ChatPlanData); len(p.Entries) != 1 || p.Entries[0].Priority != "high" {
		t.Fatalf("plan %+v", plan)
	}
	tr.Replaying = true
	if evs := tr.Update(json.RawMessage(`{"sessionUpdate":"tool_call","toolCallId":"t2"}`)); evs != nil {
		t.Fatalf("a replayed tool call came through: %+v", evs)
	}
	if evs := tr.Update(json.RawMessage(`{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"model","description":"d","input":{"hint":"[m]"}}]}`)); evs[0].Data.(wire.ChatCommandsData).Commands[0].Hint != "[m]" {
		t.Fatalf("commands %+v", evs)
	}
}

func TestConfigEventsSplitModelFromOptions(t *testing.T) {
	var tr Translator
	evs := tr.SetOptions([]ConfigOption{
		{ID: "mode", Name: "Mode", Category: CategoryMode, Type: "select", CurrentValue: "default", Options: []ConfigValue{{Value: "default", Name: "Default"}}},
		{ID: "model", Name: "Model", Category: CategoryModel, Type: "select", CurrentValue: "a/b", Options: []ConfigValue{{Value: "a/b", Name: "B"}}},
		{ID: "fast", Name: "Fast", Type: "boolean", CurrentValue: true},
	})
	if len(evs) != 2 || evs[0].Kind != wire.ChatEvModel || evs[0].Data.(wire.ChatChoiceData).Current != "a/b" {
		t.Fatalf("events %+v", evs)
	}
	opts := evs[1].Data.(wire.ChatOptionsData).Options
	if len(opts) != 2 || opts[0].Category != CategoryMode || opts[1].Current != "true" || len(opts[1].Choices) != 2 {
		t.Fatalf("options %+v", opts)
	}
	mode := tr.Update(json.RawMessage(`{"sessionUpdate":"current_mode_update","currentModeId":"plan"}`))
	if mode[1].Data.(wire.ChatOptionsData).Options[0].Current != "plan" {
		t.Fatalf("mode update %+v", mode)
	}
}
