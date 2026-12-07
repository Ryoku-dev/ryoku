package responses

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"ryoku/oni/internal/llm"
)

func FuzzDecode(f *testing.F) {
	for _, name := range codexFixtures {
		f.Add(fixture(f, name))
	}
	f.Add([]byte(`{"model":"m","input":[{"type":"reasoning","summary":[{"text":"x"}],"encrypted_content":"e"},{"type":"function_call","call_id":"c","name":"f","namespace":"n"}]}`))
	f.Add([]byte(`{"model":"m","input":"hi","tools":[{"type":"namespace","name":"n","tools":[{"type":"custom","name":"p"}]}],"tool_choice":{"type":"allowed_tools","mode":"required"}}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		in, p := New().Decode(http.Header{}, body)
		if (in == nil) == (p == nil) {
			t.Fatal("Decode must return exactly one of a request and a problem")
		}
		if p != nil {
			if p.Message == "" {
				t.Fatal("a problem needs a message")
			}
			return
		}
		// Whatever decodes must render and answer without failing.
		if _, err := New().Upstream(in.Request, fullTarget); err != nil {
			t.Fatal(err)
		}
		in.Request.Origin = nil
		if _, err := New().Upstream(in.Request, fullTarget); err != nil {
			t.Fatal(err)
		}
		r := New().Responder(httptest.NewRecorder(), in)
		r.Delta(llm.Delta{Text: "x", ToolCalls: []llm.ToolCall{{Name: "p"}}})
		r.Finish(llm.Final{})
	})
}

func FuzzStream(f *testing.F) {
	for _, name := range providerStreams {
		f.Add(fixture(f, name))
	}
	f.Add([]byte("data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"function_call\"}}\n\n"))
	f.Fuzz(func(t *testing.T, body []byte) {
		s := New().Stream(sseResponse(body), llm.Request{}, fullTarget)
		for range 1 << 16 {
			if _, err := s.Next(); err != nil {
				if err == io.EOF {
					break
				}
				return
			}
		}
		s.Close()
		// Relayed, every byte must reach the client exactly once, in order.
		relayed := New().Stream(sseResponse(body), llm.Request{Origin: &llm.Origin{Protocol: "responses"}}, fullTarget)
		var joined []byte
		for range 1 << 16 {
			d, err := relayed.Next()
			if err == io.EOF {
				if !bytes.Equal(joined, body) {
					t.Fatalf("relayed bytes differ:\n got %q\nwant %q", joined, body)
				}
				break
			}
			if err != nil {
				break
			}
			joined = append(joined, d.Raw...)
		}
		relayed.Close()
		o := New().Observe(true)
		o.Write(body)
		o.Final()
	})
}
