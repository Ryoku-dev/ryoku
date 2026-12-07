package chat

import (
	"bufio"
	"bytes"
	"net/http"
	"net/textproto"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

func capturedHeader(t *testing.T, name string) http.Header {
	t.Helper()
	reader := textproto.NewReader(bufio.NewReader(bytes.NewReader(append(fixture(t, name), '\n'))))
	header, err := reader.ReadMIMEHeader()
	if err != nil {
		t.Fatal(err)
	}
	return http.Header(header)
}

func roles(messages []llm.Message) string {
	var names []string
	for _, message := range messages {
		names = append(names, string(message.Role))
	}
	return strings.Join(names, ",")
}

func TestDecodeWhatPiSends(t *testing.T) {
	body := fixture(t, "pi-tool-turn.json")
	in := decodeOK(t, nil, string(body))
	req := in.Request
	if in.Model != "rec-model" || req.Model != "rec-model" || !in.Stream || !in.State.(*inboundState).includeUsage {
		t.Fatalf("inbound = %#v", in)
	}
	if req.MaxTokens != 8192 || req.Reasoning != llm.EffortHigh || len(req.Tools) != 3 || req.Tools[0].Name != "read" || len(req.Tools[0].Parameters) == 0 {
		t.Fatalf("settings = %#v", req)
	}
	if roles(req.Messages) != "system,user,assistant,tool" {
		t.Fatalf("roles = %s", roles(req.Messages))
	}
	call := req.Messages[2].ToolCalls
	result := req.Messages[3]
	if len(call) != 1 || call[0].ID != "call_rec1" || call[0].Arguments != `{"path":"hello.txt"}` || result.ToolCallID != "call_rec1" || result.Name != "read" || result.Content != "hi\n" {
		t.Fatalf("tool turn = %#v %#v", call, result)
	}
	if req.Origin == nil || req.Origin.Protocol != "chat" || !bytes.Equal(req.Origin.Raw, body) || len(in.Lossy) != 0 || len(in.Native) != 0 {
		t.Fatalf("origin %#v, lossy %v, native %v", req.Origin, in.Lossy, in.Native)
	}
}

func TestDecodeWhatOmpSends(t *testing.T) {
	header := capturedHeader(t, "omp-tool-turn.headers")
	in := decodeOK(t, header, string(fixture(t, "omp-tool-turn.json")))
	req := in.Request
	if in.Conversation != "00000000-0000-4000-8000-000000000001" || req.User != in.Conversation {
		t.Fatalf("conversation = %q, user %q", in.Conversation, req.User)
	}
	if roles(req.Messages) != "system,user,assistant,tool" || len(req.Tools) != 3 {
		t.Fatalf("roles %s, %d tools", roles(req.Messages), len(req.Tools))
	}
	user := req.Messages[1]
	if len(user.Images) != 1 || user.Images[0].Mime != "image/webp" || !bytes.HasPrefix(user.Images[0].Data, []byte("RIFF")) {
		t.Fatalf("the attached picture = %#v", user.Images)
	}
	if !strings.Contains(user.Content, "<system-reminder>") || !strings.HasSuffix(user.Content, "\nRead hello.txt and tell me what it says.") {
		t.Fatalf("user text = %q", user.Content)
	}
	if req.Origin.Header["Authorization"] == nil {
		t.Fatal("the client's headers were not kept for the same-protocol path")
	}

	probe := decodeOK(t, header, string(fixture(t, "omp-effort-probe.json")))
	if probe.Request.Reasoning != llm.EffortLow || string(probe.Request.Extra["chat.reasoning_effort"]) != `"minimal"` || probe.Request.MaxTokens != 1024 {
		t.Fatalf("effort probe = %#v", probe.Request)
	}
}

func TestDecodeReadsEveryForm(t *testing.T) {
	const body = `{
		"model": "oni/smart", "stream": false, "n": 1, "user": "conversation-7", "seed": 7, "top_k": 20, "store": true,
		"temperature": 0.2, "top_p": 0.9, "stop": "END", "max_tokens": 100, "max_completion_tokens": 300,
		"parallel_tool_calls": false, "reasoning_effort": "none", "metadata": {"ticket": "42"},
		"response_format": {"type": "json_schema", "json_schema": {"name": "x", "schema": {"type": "object"}}},
		"tools": [
			{"type": "function", "function": {"name": "read", "description": "Read a file", "parameters": {"type": "object", "properties": {"path": {"type": "string"}}}, "strict": true}},
			{"type": "custom", "custom": {"name": "apply_patch", "format": {"type": "text"}}}
		],
		"tool_choice": {"type": "function", "function": {"name": "read"}},
		"messages": [
			{"role": "developer", "content": [{"type": "text", "text": "Be brief.", "cache_control": {"type": "ephemeral"}}]},
			{"role": "system", "content": "Second rule."},
			{"role": "user", "name": "nero", "content": [
				{"type": "text", "text": "Look:"},
				{"type": "image_url", "image_url": {"url": "data:image/png;base64,aGVsbG8=", "detail": "high"}},
				{"type": "image_url", "image_url": {"url": "https://example.com/cat.png"}},
				{"type": "input_audio", "input_audio": {"data": "AAAA", "format": "wav"}},
				{"type": "file", "file": {"filename": "notes.pdf", "file_data": "AAAA"}}
			]},
			{"role": "assistant", "content": null, "reasoning_content": "Need the file.", "refusal": null, "tool_calls": [
				{"id": "call_1", "type": "function", "function": {"name": "read", "arguments": "{\"path\":\"a\"}"}},
				{"id": "call_2", "type": "custom", "custom": {"name": "apply_patch", "input": "*** Begin Patch"}}
			]},
			{"role": "tool", "tool_call_id": "call_1", "is_error": true, "content": [{"type": "text", "text": "missing"}, {"type": "image_url", "image_url": "data:image/jpeg;base64,aGk="}]},
			{"role": "tool", "tool_call_id": "call_2", "content": "applied"},
			{"role": "assistant", "content": [{"type": "text", "text": "Done"}, {"type": "refusal", "refusal": "but no more"}], "function_call": {"name": "legacy", "arguments": "{}"}},
			{"role": "function", "name": "legacy", "content": "old style"}
		]
	}`
	in := decodeOK(t, http.Header{"X-Session-Id": {"ignored-because-user-wins"}}, body)
	if in.Conversation != "conversation-7" {
		t.Fatalf("conversation = %q", in.Conversation)
	}
	req := in.Request
	req.Origin = nil
	golden(t, "decode-every-form.json", indent(t, map[string]any{"request": req, "lossy": in.Lossy, "native": in.Native, "stream": in.Stream}))
}

func TestDecodeToolChoiceForms(t *testing.T) {
	const tools = `"tools":[{"type":"function","function":{"name":"read"}},{"type":"function","function":{"name":"list"}},{"type":"custom","custom":{"name":"patch"}}]`
	for choice, want := range map[string]string{
		`"auto"`:     "auto",
		`"none"`:     "none",
		`"required"`: "required",
		`{"type":"function","function":{"name":"list"}}`: "list",
		`{"type":"custom","custom":{"name":"patch"}}`:    "patch",
		`{"type":"allowed_tools","allowed_tools":{"mode":"required","tools":[{"type":"function","function":{"name":"read"}}]}}`: "required",
	} {
		in := decodeOK(t, nil, `{"model":"m","messages":[{"role":"user","content":"x"}],`+tools+`,"tool_choice":`+choice+`}`)
		if in.Request.ToolChoice != want {
			t.Errorf("tool_choice %s decoded as %q", choice, in.Request.ToolChoice)
		}
		if strings.Contains(choice, "allowed_tools") && (len(in.Request.Tools) != 1 || in.Request.Tools[0].Name != "read") {
			t.Errorf("allowed_tools kept %#v", in.Request.Tools)
		}
	}
	legacy := decodeOK(t, nil, `{"model":"m","messages":[{"role":"user","content":"x"}],"functions":[{"name":"read"}],"function_call":{"name":"read"}}`)
	if legacy.Request.ToolChoice != "read" || len(legacy.Request.Tools) != 1 {
		t.Fatalf("function_call decoded as %#v", legacy.Request)
	}
}

func TestDecodeMarksAudioOutputAsNative(t *testing.T) {
	in := decodeOK(t, nil, `{"model":"m","modalities":["text","audio"],"audio":{"voice":"alloy","format":"wav"},"messages":[{"role":"user","content":"sing"}]}`)
	if len(in.Native) != 1 || in.Native[0] != "audio output" {
		t.Fatalf("native = %v", in.Native)
	}
}

func TestDecodeRefusesMalformedRequests(t *testing.T) {
	user := `"messages":[{"role":"user","content":"hi"}]`
	for name, body := range map[string]string{
		"not JSON":                     `hello`,
		"truncated":                    `{"model":"m",` + user[:20],
		"an array":                     `[1,2]`,
		"trailing data":                `{"model":"m",` + user + `} {}`,
		"invalid UTF-8":                "{\"model\":\"m\xff\"," + user + "}",
		"model a number":               `{"model":5,` + user + `}`,
		"temperature a string":         `{"model":"m","temperature":"hot",` + user + `}`,
		"stream a string":              `{"model":"m","stream":"yes",` + user + `}`,
		"messages an object":           `{"model":"m","messages":{"role":"user"}}`,
		"no messages":                  `{"model":"m","messages":[]}`,
		"no messages field":            `{"model":"m"}`,
		"a message not an object":      `{"model":"m","messages":["hi"]}`,
		"a role with the wrong type":   `{"model":"m","messages":[{"role":7,"content":"hi"}]}`,
		"an unknown role":              `{"model":"m","messages":[{"role":"narrator","content":"hi"}]}`,
		"no role":                      `{"model":"m","messages":[{"content":"hi"}]}`,
		"content a number":             `{"model":"m","messages":[{"role":"user","content":5}]}`,
		"a text part without text":     `{"model":"m","messages":[{"role":"user","content":[{"type":"text"}]}]}`,
		"an image in a system message": `{"model":"m","messages":[{"role":"system","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,aGk="}}]}]}`,
		"an image that is not base64":  `{"model":"m","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,***"}}]}]}`,
		"an image by ftp":              `{"model":"m","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"ftp://host/x.png"}}]}]}`,
		"two choices":                  `{"model":"m","n":2,` + user + `}`,
		"negative max tokens":          `{"model":"m","max_tokens":-1,` + user + `}`,
		"a tool without a name":        `{"model":"m",` + user + `,"tools":[{"type":"function","function":{}}]}`,
		"a tool schema not an object":  `{"model":"m",` + user + `,"tools":[{"type":"function","function":{"name":"x","parameters":"any"}}]}`,
		"a tool call without an id":    `{"model":"m","messages":[{"role":"assistant","tool_calls":[{"type":"function","function":{"name":"x","arguments":"{}"}}]}]}`,
		"a tool result without an id":  `{"model":"m","messages":[{"role":"tool","content":"x"}]}`,
		"a choice of an unknown tool":  `{"model":"m",` + user + `,"tools":[{"type":"function","function":{"name":"a"}}],"tool_choice":{"type":"function","function":{"name":"b"}}}`,
		"an unknown choice mode":       `{"model":"m",` + user + `,"tool_choice":"sometimes"}`,
		"a long model name":            `{"model":"` + strings.Repeat("m", 300) + `",` + user + `}`,
		"too many stops":               `{"model":"m","stop":[` + strings.TrimSuffix(strings.Repeat(`"x",`, 17), ",") + `],` + user + `}`,
		"an unknown response format":   `{"model":"m","response_format":{"type":"yaml"},` + user + `}`,
	} {
		in, p := testCodec().Decode(http.Header{}, []byte(body))
		if p == nil || in != nil {
			t.Errorf("%s: decoded %#v", name, in)
			continue
		}
		if p.Status != http.StatusBadRequest || p.Code != proto.CodeInvalid || !strings.HasSuffix(p.Message, ".") {
			t.Errorf("%s: problem %#v", name, p)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`))
	f.Add([]byte(`{"model":"m","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,aGk="}}]}],"tool_choice":"auto"}`))
	f.Add([]byte(`{"model":"m","messages":[{"role":"assistant","tool_calls":[{"id":"a","function":{"name":"x","arguments":{}}}]},{"role":"tool","tool_call_id":"a","content":"r"}]}`))
	f.Add([]byte(`{"messages":[{"role":"function","name":"f"}],"functions":[{"name":"f"}],"function_call":"auto","stop":["a"]}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		in, p := testCodec().Decode(http.Header{}, body)
		if (in == nil) == (p == nil) {
			t.Fatalf("decode gave %v and %v", in, p)
		}
		if in != nil && len(in.Request.Messages) == 0 {
			t.Fatal("a decoded request has no messages")
		}
		if p != nil && p.Message == "" {
			t.Fatal("a problem without a message")
		}
	})
}

func TestDecodeRepeatsNoMoreThanABoundOfARequestValue(t *testing.T) {
	long := strings.Repeat("é", 4096)
	user := `"messages":[{"role":"user","content":"hi"}]`
	tools := `"tools":[{"type":"function","function":{"name":"a"}}]`
	for name, body := range map[string]string{
		"format type":   `{"model":"m","response_format":{"type":"` + long + `"},` + user + `}`,
		"tool schema":   `{"model":"m",` + user + `,"tools":[{"type":"function","function":{"name":"` + long[:200] + `","parameters":"x"}}]}`,
		"choice mode":   `{"model":"m",` + user + `,"tool_choice":"` + long + `"}`,
		"choice name":   `{"model":"m",` + user + `,` + tools + `,"tool_choice":{"type":"function","function":{"name":"` + long + `"}}}`,
		"allowed mode":  `{"model":"m",` + user + `,` + tools + `,"tool_choice":{"type":"allowed_tools","allowed_tools":{"mode":"` + long + `","tools":[]}}}`,
		"role":          `{"model":"m","messages":[{"role":"` + long + `","content":"hi"}]}`,
		"call function": `{"model":"m","messages":[{"role":"assistant","tool_calls":[{"id":"` + long + `","type":"function"}]}]}`,
		"call name":     `{"model":"m","messages":[{"role":"assistant","tool_calls":[{"id":"` + long + `","type":"function","function":{"arguments":"{}"}}]}]}`,
		"part type":     `{"model":"m","messages":[{"role":"system","content":[{"type":"` + long + `"}]}]}`,
	} {
		_, p := testCodec().Decode(http.Header{}, []byte(body))
		if p == nil {
			t.Fatalf("%s: decoded", name)
		}
		if len(p.Message) > 200 || !strings.Contains(p.Message, `"`+strings.Repeat("é", shownBytes/2)+`"...`) {
			t.Errorf("%s: %d bytes: %s", name, len(p.Message), p.Message)
		}
	}
	in := decodeOK(t, nil, `{"model":"m","`+long+`":1,"tools":[{"type":"`+long+`"}],"messages":[{"role":"user","content":[{"type":"`+long+`"}]}]}`)
	for _, list := range [][]string{in.Lossy, in.Native} {
		for _, entry := range list {
			if len(entry) > 100 {
				t.Errorf("a lossy or native entry of %d bytes: %.80s", len(entry), entry)
			}
		}
	}
	if len(in.Request.Messages[0].Content) > 200 {
		t.Errorf("the placeholder repeats %d bytes", len(in.Request.Messages[0].Content))
	}
}
