package mobile

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposerActions(t *testing.T) {
	f, other := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan map[string]any, 20)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q map[string]any
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		io.WriteString(w, `{"workspace":{},`)
		switch q["op"] {
		case "omp-chats":
			io.WriteString(w, `"ompChats":[{"id":"chat","title":"Design","cwd":"/tmp/project"}]}`)
		case "omp-chat":
			io.WriteString(w, `"ompChat":{"thinking":"high","levels":["low","high"],"usage":{"contextTokens":800,"contextLimit":9000},"commands":[{"name":"test"}],"streamActivity":[{"kind":"tool","name":"Read","summary":"sensitive"},{"kind":"reasoning","name":"sensitive"}],"todoPhases":[{"tasks":[{"content":"Check the layout","status":"in_progress"}]}]}}`)
		case "omp-model-picker":
			io.WriteString(w, `"ompModelPicker":{"rows":[{"id":"model-abc","provider":"example","name":"Small"},{"id":"large","provider":"example","overContext":true}]}}`)
		default:
			calls <- q
			io.WriteString(w, `"active":[]}`)
		}
	})}
	go srv.Serve(sock)
	defer srv.Close()
	path := "ryoni/threads/" + kitID(hash(token), "thread", "chat")
	data := f.expect(200, token, "GET", path, "")
	if strings.Contains(data, "sensitive") || !strings.Contains(data, "Check the layout") || !strings.Contains(data, "Read") || !strings.Contains(data, "9000") {
		t.Fatal(data)
	}
	f.expect(403, other, "GET", path+"/models", "")
	var list struct{ Models []chatModel }
	data = f.expect(200, token, "GET", path+"/models", "")
	if json.Unmarshal([]byte(data), &list) != nil || len(list.Models) != 1 || strings.Contains(data, "model-abc") {
		t.Fatal(data)
	}
	for _, body := range []string{`{"action":"model","model":"model-abc"}`, `{"action":"effort","text":"anything"}`, `{"action":"send","text":"ok","images":[{"mimeType":"image/png","name":"photo.png","data":"bm90YW5pbWFnZQ=="}]}`, `{"action":"remove","queue":"wrong","text":"try"}`, `{"action":"clear"}`} {
		f.expect(400, token, "POST", path, body)
	}
	for _, tc := range []struct{ body, op, action string }{
		{`{"action":"model","model":"` + list.Models[0].ID + `"}`, "omp-chat-model", ""},
		{`{"action":"effort","text":"low"}`, "omp-chat-thinking", ""},
		{`{"action":"steer","text":"take care"}`, "omp-chat-queue", "steer"},
		{`{"action":"remove","queue":"followUp","text":"try"}`, "omp-chat-queue", "remove"},
		{`{"action":"rename","text":"Preview"}`, "omp-chat-action", "rename"},
		{`{"action":"snooze"}`, "omp-chat-organize", "snooze"},
		{`{"action":"send","images":[{"mimeType":"image/png","name":"pixel.png","data":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}]}`, "omp-send", ""},
	} {
		f.expect(200, token, "POST", path, tc.body)
		select {
		case got := <-calls:
			if got["op"] != tc.op || got["chatId"] != "chat" || tc.action != "" && got["action"] != tc.action {
				t.Fatal(got)
			}
		default:
			t.Fatal("missing engine call")
		}
	}
}
