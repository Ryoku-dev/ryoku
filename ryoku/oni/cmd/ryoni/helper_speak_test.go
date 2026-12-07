package main

import (
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// helper speak prints every event as a JSON line and exits 0 when it read
// to the end, 3 when stopped and 1 with the sentence when it failed.
func TestHelperSpeakStreamsEventsAndExits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		stdin  string
		want   wire.HelperSpeakArgs
		last   wire.HelperSpeakEvent
		code   int
		stderr string
	}{
		{"words", []string{"--voice=piper:x", "--speed=1.5", "Hello", "there."}, "",
			wire.HelperSpeakArgs{Text: "Hello there.", Voice: "piper:x", Speed: 1.5, Wait: true},
			wire.HelperSpeakEvent{Kind: wire.HelperSpeakDone}, 0, ""},
		{"json on stdin", []string{"--json"}, `{"text":"Hi.","voice":"openai:nova"}`,
			wire.HelperSpeakArgs{Text: "Hi.", Voice: "openai:nova", Wait: true},
			wire.HelperSpeakEvent{Kind: wire.HelperSpeakDone, Stopped: true}, 3, ""},
		{"plain stdin", nil, "Read this.\n",
			wire.HelperSpeakArgs{Text: "Read this.\n", Wait: true},
			wire.HelperSpeakEvent{Kind: wire.HelperSpeakError, Error: "Piper is not installed."}, 1, "ryoni: Piper is not installed.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			events := []wire.HelperSpeakEvent{{Kind: wire.HelperSpeakStart}, {Kind: wire.HelperSpeakSentence, End: 3}, tc.last}
			f := newFakeOni(t, func(_ wire.Side, req *wire.Request, c *wire.Conn) (any, error) {
				for _, ev := range events {
					ev.Run = "s1"
					m, _ := wire.NewEvent(req.ID, wire.TopicHelperSpeak, ev)
					if err := c.WriteMessage(m); err != nil {
						return nil, err
					}
				}
				return wire.HelperSpeakResult{Run: "s1"}, nil
			})
			code, stdout, stderr := ryoni(t, tc.stdin, append([]string{"helper", "speak"}, tc.args...)...)
			if code != tc.code || stderr != tc.stderr {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
			if len(lines) != 3 || !strings.Contains(lines[0], `"run":"s1"`) || !strings.Contains(lines[1], `"kind":"sentence"`) {
				t.Fatalf("printed %q", stdout)
			}
			if got := f.seen()[0]; got.req.Op != wire.OpHelperSpeak || got.side != wire.SideAdmin || !sameJSON(t, got.req.Args, tc.want) {
				t.Fatalf("sent %s %s", got.req.Op, got.req.Args)
			}
		})
	}
}

func TestHelperSpeakStopVoicesAndVoiceFiles(t *testing.T) {
	isolate(t)
	f := newFakeOni(t, answer(map[string]any{
		wire.OpHelperVoices:   wire.HelperVoicesResult{Voices: []wire.HelperVoice{{ID: "piper:a", Installed: true}}},
		wire.OpHelperVoiceAdd: wire.HelperVoice{ID: "local:/v/a.onnx", Local: true},
	}))
	for _, args := range [][]string{
		{"helper", "speak", "stop", "s1"},
		{"helper", "speak", "stop"},
		{"helper", "voices"},
		{"helper", "voice", "add", "/v/a.onnx"},
		{"helper", "voice", "remove", "local:/v/a.onnx"},
		{"helper", "speak", "--no-wait", "Hi."},
	} {
		if code, _, stderr := ryoni(t, "", args...); code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}
	seen := f.seen()
	want := []struct {
		op   string
		args any
	}{
		{wire.OpHelperSpeakStop, wire.HelperSpeakStopArgs{Run: "s1"}},
		{wire.OpHelperSpeakStop, wire.HelperSpeakStopArgs{}},
		{wire.OpHelperVoices, wire.Empty{}},
		{wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: "/v/a.onnx"}},
		{wire.OpHelperVoiceRemove, wire.HelperVoiceRemoveArgs{ID: "local:/v/a.onnx"}},
		{wire.OpHelperSpeak, wire.HelperSpeakArgs{Text: "Hi."}},
	}
	if len(seen) != len(want) {
		t.Fatalf("sent %d requests, want %d", len(seen), len(want))
	}
	for i, w := range want {
		if seen[i].req.Op != w.op || !sameJSON(t, seen[i].req.Args, w.args) {
			t.Errorf("request %d: %s %s, want %s %+v", i, seen[i].req.Op, seen[i].req.Args, w.op, w.args)
		}
	}
	for _, args := range [][]string{
		{"helper", "speak"}, {"helper", "speak", "--speed=fast", "x"}, {"helper", "speak", "--json", "words"},
		{"helper", "speak", "stop", "a", "b"}, {"helper", "voices", "x"}, {"helper", "voice", "add"},
	} {
		if code, _, stderr := ryoni(t, "", args...); code == 0 || !strings.Contains(stderr, "Usage: ryoni helper speak") {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}
}
