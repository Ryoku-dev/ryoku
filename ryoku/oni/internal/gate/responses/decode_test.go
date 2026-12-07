package responses

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var codexFixtures = []string{"codex-plain.json", "codex-tool-output.json", "codex-reasoning-custom-image.json"}

func TestDecodeCodexGolden(t *testing.T) {
	for _, name := range codexFixtures {
		t.Run(name, func(t *testing.T) {
			in := decodeFixture(t, name)
			if in.Request.Origin == nil || in.Request.Origin.Protocol != "responses" || !bytes.Equal(in.Request.Origin.Raw, fixture(t, name)) {
				t.Fatal("the origin must carry the body as received")
			}
			if in.Request.Origin.Header["Authorization"] == nil {
				t.Fatal("the origin must carry the request headers")
			}
			req := in.Request
			req.Origin = nil
			golden(t, "decode-"+strings.TrimSuffix(name, ".json")+".json", indentJSON(t, map[string]any{
				"model": in.Model, "stream": in.Stream, "conversation": in.Conversation,
				"native": in.Native, "lossy": in.Lossy, "request": req,
			}))
		})
	}
}

func TestDecodeCodexTurns(t *testing.T) {
	in := decodeFixture(t, "codex-tool-output.json")
	msgs := in.Request.Messages
	if msgs[0].Role != llm.RoleSystem || msgs[0].Content != "System text." {
		t.Fatalf("instructions did not become the first system message: %+v", msgs[0])
	}
	call, out := msgs[len(msgs)-2], msgs[len(msgs)-1]
	if len(call.ToolCalls) != 1 || call.ToolCalls[0].ID != "call_1" || call.ToolCalls[0].Name != "exec_command" {
		t.Fatalf("function call: %+v", call)
	}
	if out.Role != llm.RoleTool || out.ToolCallID != "call_1" || out.Name != "exec_command" || !strings.Contains(out.Content, "hi-from-tool") {
		t.Fatalf("function call output: %+v", out)
	}
	if in.Conversation == "" || in.Request.User != in.Conversation {
		t.Fatal("prompt_cache_key must be the conversation key")
	}
	if len(in.Native) != 0 {
		t.Fatalf("a plain Codex turn needs nothing native: %v", in.Native)
	}

	in = decodeFixture(t, "codex-reasoning-custom-image.json")
	var thinking, custom, image bool
	for _, m := range in.Request.Messages {
		for _, b := range m.Thinking {
			thinking = thinking || (b.Text == "Thinking it over." && b.Signature == "rs_1@gAAAAsealed-blob")
		}
		for _, c := range m.ToolCalls {
			custom = custom || (c.Name == "apply_patch" && strings.HasPrefix(c.Arguments, "*** Begin Patch"))
		}
		for _, img := range m.Images {
			image = image || (img.Mime == "image/png" && bytes.HasPrefix(img.Data, []byte("\x89PNG")))
		}
	}
	if !thinking || !custom || !image {
		t.Fatalf("reasoning %v, custom call %v, image %v", thinking, custom, image)
	}
	var customTool bool
	for _, tool := range in.Request.Tools {
		customTool = customTool || (tool.Kind == llm.ToolCustom && tool.Name == "apply_patch" && len(tool.Format) > 0)
	}
	if !customTool || in.Request.Reasoning != llm.EffortHigh {
		t.Fatalf("custom tool %v, effort %q", customTool, in.Request.Reasoning)
	}
}

func TestDecodeNativeAndLossy(t *testing.T) {
	cases := []struct {
		name, body string
		native     string
		lossy      string
		text       string
	}{
		{"previous response", `{"model":"m","previous_response_id":"resp_1","input":"go on"}`, "previous_response_id", "", ""},
		{"item reference", `{"model":"m","input":[{"type":"item_reference","id":"msg_1"},{"role":"user","content":"hi"}]}`, "item_reference", "", ""},
		{"stored image", `{"model":"m","input":[{"role":"user","content":[{"type":"input_image","file_id":"file-1"}]}]}`, "file_id", "", "stored image file-1"},
		{"image url", `{"model":"m","input":[{"role":"user","content":[{"type":"input_image","image_url":"https://x.test/a.png"}]}]}`, "", "images given by URL", "https://x.test/a.png"},
		{"file data", `{"model":"m","input":[{"role":"user","content":[{"type":"input_file","filename":"a.pdf","file_data":"data:application/pdf;base64,AAAA"}]}]}`, "", "attached files", "a.pdf"},
		{"web search", `{"model":"m","input":"hi","tools":[{"type":"web_search"}]}`, "", "the web search tool", ""},
		{"web search history", `{"model":"m","input":[{"role":"user","content":"hi"},{"type":"web_search_call","id":"ws_1","status":"completed","action":{"type":"search","query":"q"}}]}`, "", "web_search_call items", "web search call left out"},
		{"compaction", `{"model":"m","input":[{"type":"compaction","encrypted_content":"x"},{"role":"user","content":"hi"}]}`, "compaction", "", "earlier conversation left out"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in, p := New().Decode(http.Header{}, []byte(c.body))
			if p != nil {
				t.Fatalf("refused: %s", p.Message)
			}
			if c.native != "" && (len(in.Native) == 0 || !strings.Contains(strings.Join(in.Native, ";"), c.native)) {
				t.Errorf("native %v lacks %q", in.Native, c.native)
			}
			if c.native == "" && len(in.Native) != 0 {
				t.Errorf("unexpected native %v", in.Native)
			}
			if c.lossy != "" && !strings.Contains(strings.Join(in.Lossy, ";"), c.lossy) {
				t.Errorf("lossy %v lacks %q", in.Lossy, c.lossy)
			}
			var all strings.Builder
			for _, m := range in.Request.Messages {
				all.WriteString(m.Content)
			}
			if c.text != "" && !strings.Contains(all.String(), c.text) {
				t.Errorf("no placeholder %q in %q", c.text, all.String())
			}
		})
	}
}

func TestDecodeSettings(t *testing.T) {
	body := `{"model":"m","input":"hi","max_output_tokens":500,"temperature":0.2,"top_p":0.9,
		"parallel_tool_calls":false,"reasoning":{"effort":"minimal","summary":"concise"},
		"text":{"format":{"type":"json_schema","name":"out","schema":{"type":"object"},"strict":true},"verbosity":"high"},
		"tool_choice":{"type":"function","name":"spawn","namespace":"agents"},"metadata":{"a":"b"},"service_tier":"flex","user":"u1"}`
	in, p := New().Decode(http.Header{}, []byte(body))
	if p != nil {
		t.Fatal(p.Message)
	}
	r := in.Request
	if r.MaxTokens != 500 || *r.Temperature != 0.2 || *r.TopP != 0.9 || *r.ParallelToolCalls || r.Reasoning != llm.EffortLow {
		t.Fatalf("settings %+v", r)
	}
	if r.ToolChoice != "agents__spawn" || r.User != "u1" || r.Metadata["a"] != "b" {
		t.Fatalf("choice %q user %q metadata %v", r.ToolChoice, r.User, r.Metadata)
	}
	if string(r.ResponseFormat) != `{"json_schema":{"name":"out","schema":{"type":"object"},"strict":true},"type":"json_schema"}` {
		t.Fatalf("response format %s", r.ResponseFormat)
	}
	for k, want := range map[string]string{"responses.reasoning_summary": `"concise"`, "responses.text_verbosity": `"high"`, "responses.service_tier": `"flex"`} {
		if string(r.Extra[k]) != want {
			t.Errorf("extra %s = %s, want %s", k, r.Extra[k], want)
		}
	}
}

func TestDecodeMalformed(t *testing.T) {
	cases := map[string]string{
		"truncated":          `{"model":"m","input":[{"role":"user"`,
		"not an object":      `[1,2]`,
		"no model":           `{"input":"hi"}`,
		"model wrong type":   `{"model":7,"input":"hi"}`,
		"model too long":     `{"model":"` + strings.Repeat("m", 257) + `","input":"hi"}`,
		"input wrong type":   `{"model":"m","input":5}`,
		"unknown role":       `{"model":"m","input":[{"role":"wizard","content":"hi"}]}`,
		"call without id":    `{"model":"m","input":[{"type":"function_call","name":"f","arguments":"{}"}]}`,
		"bad image":          `{"model":"m","input":[{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,@@@"}]}]}`,
		"image not an image": `{"model":"m","input":[{"role":"user","content":[{"type":"input_image","image_url":"data:text/plain;base64,AAAA"}]}]}`,
		"no input":           `{"model":"m"}`,
		"bad tool choice":    `{"model":"m","input":"hi","tool_choice":"sometimes"}`,
		"tool without name":  `{"model":"m","input":"hi","tools":[{"type":"function"}]}`,
		"invalid utf-8":      "{\"model\":\"m\",\"input\":\"\xff\xfe\"}",
		"bad format":         `{"model":"m","input":"hi","text":{"format":{"type":"yaml"}}}`,
		"negative max":       `{"model":"m","input":"hi","max_output_tokens":-1}`,
		"oversized image":    `{"model":"m","input":[{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,` + strings.Repeat("A", 44<<20) + `"}]}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			in, p := New().Decode(http.Header{}, []byte(body))
			if p == nil {
				t.Fatalf("accepted: %+v", in.Request.Messages)
			}
			if p.Message == "" || !strings.HasSuffix(p.Message, ".") || (p.Code != proto.CodeInvalid && p.Code != proto.CodeTooLarge) {
				t.Fatalf("problem %+v", p)
			}
		})
	}
}
