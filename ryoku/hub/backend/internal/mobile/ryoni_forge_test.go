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

func TestRyoniForge(t *testing.T) {
	f, other := kitFixture(t)
	token, id := f.pair()
	const cwd = "/private/desktop"
	path := "ryoni/projects/" + kitID(hash(token), "project", cwd)
	f.expect(401, "", "GET", path+"/issues", "")
	f.command("allow", "ryoni", "off", id)
	f.expect(403, token, "GET", path+"/issues", "")
	f.command("allow", "ryoni", "on", id)
	f.expect(403, other, "GET", path+"/issues", "")
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "GET", path+"/issues", "")
	t.Setenv("LOCK", "unlocked")

	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	const item = `{"number":17,"title":"Window sharing","author":"Aki","state":"open","comments":1,"labels":[{"name":"mobile","color":"private"}],"url":"https://private","project":"/private/desktop","repository":{"owner":"test","name":"sample"},"body":"Description"}`
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var op map[string]any
		if r.Method != "POST" || r.URL.Path != "/rpc" || json.NewDecoder(r.Body).Decode(&op) != nil {
			t.Error("bad engine request")
			w.WriteHeader(400)
			return
		}
		if op["op"] != "omp-chats" && op["cwd"] != cwd {
			t.Error("invalid project", op)
		}
		io.WriteString(w, `{"workspace":{"ompProjects":["/private/desktop"]},`)
		if (op["op"] == "forge-detail" || op["op"] == "forge-content") && op["expectedRepository"] != "https://github.com/test/sample" {
			t.Error("missing repository check", op)
		}
		switch op["op"] {
		case "omp-chats":
			io.WriteString(w, `"ompChats":[{"id":"abcdef","cwd":"/private/desktop","title":"private"}]}`)
		case "forge-list":
			if op["kind"] == "pulls" {
				io.WriteString(w, `"forgeError":"private"}`)
				return
			}
			if op["kind"] != "issues" || op["query"] != "two words" || op["page"] != float64(2) || op["state"] != "closed" {
				t.Error("lost filters", op)
			}
			io.WriteString(w, `"forgePage":{"repository":{"owner":"test","name":"sample"},"items":[`+item+`],"total":78,"more":true}}`)
		case "forge-detail":
			if op["kind"] != "pulls" || op["number"] != float64(17) {
				t.Error("wrong pull request", op)
			}
			io.WriteString(w, `"forgeDetail":`+item+`}`)
		case "forge-content":
			if op["tab"] == "files" {
				io.WriteString(w, `"forgeContent":{"files":[{"name":"a.go","status":"modified","patch":"+hi","additions":1}]}}`)
				return
			}
			if op["page"] == float64(2) {
				io.WriteString(w, `"forgeError":"private"}`)
				return
			}
			if op["tab"] != "conversation" || op["number"] != float64(17) || op["kind"] != "pulls" || op["page"] != float64(1) {
				t.Error("wrong comments", op)
			}
			io.WriteString(w, `"forgeContent":{"comments":[{"id":"comment:92","author":"Rei","body":"Nice","at":"today","path":"/private"}]}}`)
		default:
			t.Error("unexpected operation", op)
		}
	})}
	go server.Serve(sock)
	defer server.Close()
	for _, suffix := range []string{"/changes", "/issues/-1", "/issues/01", "/issues?cwd=/private", "/issues?state=merged", "/issues?page=0", "/pulls?state=bad", "/pulls/17?page=101", "/issues/17?tab=files", "/pulls/17?repo=owner%2F..", "/pulls/17?tab=bogus"} {
		f.expect(400, token, "GET", path+suffix, "")
	}
	f.expect(404, token, "GET", "ryoni/projects/"+kitID(hash(other), "project", cwd)+"/issues", "")
	body := f.expect(200, token, "GET", path+"/issues?state=closed&page=2&q=two+words", "")
	for _, want := range []string{`"repository":"test/sample"`, `"total":78`, `"more":true`, `"labels":["mobile"]`, `"url":"https://github.com/test/sample/issues/17"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	if strings.Contains(body, "private") || strings.Contains(body, "Description") {
		t.Error("leaked issue metadata", body)
	}
	body = f.expect(200, token, "GET", path+"/pulls/17?repo=test%2Fsample", "")
	if !strings.Contains(body, `"url":"https://github.com/test/sample/pull/17"`) || !strings.Contains(body, "Description") || !strings.Contains(body, "comment:92") || !strings.Contains(body, "Nice") || strings.Contains(body, "private") {
		t.Error("bad pull request", body)
	}
	if !strings.Contains(f.expect(200, token, "GET", path+"/pulls/17?repo=test%2Fsample&tab=files", ""), "+hi") {
		t.Error("missing patch")
	}
	body = f.expect(200, token, "GET", path+"/pulls/17?page=2&repo=test%2Fsample", "")
	if !strings.Contains(body, "commentsError") || !strings.Contains(body, "Description") || strings.Contains(body, "private") {
		t.Error("issue body lost on comment failure", body)
	}
	if strings.Contains(f.expect(503, token, "GET", path+"/pulls", ""), "private") {
		t.Error("leaked engine error")
	}
}
