package mobile

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRyoniProjectText(t *testing.T) {
	dir := t.TempDir()
	for path, body := range map[string]string{"main.go": "package main", "hidden.bin": "a\x00b", "large.txt": strings.Repeat("x", maxPreview+1), "bad.txt": "\xff", ".env": "x"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(".env", filepath.Join(dir, "readme.md")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"hidden.bin", "large.txt", "bad.txt", "readme.md", ".env", "../main.go", "/main.go", "./main.go", "abc/../main.go"} {
		if _, ok := projectText(dir, path); ok {
			t.Errorf("read %q", path)
		}
	}
	for _, path := range []string{"secrets/config", "a/.git/config", "src/id_rsa", "test.PEM", "x.env", "a/credentials.json", "local.properties", "secrets.json", "a\\b", "a\nb"} {
		if visibleProjectFile(path) {
			t.Errorf("listed %q", path)
		}
	}
	if text, ok := projectText(dir, "main.go"); !ok || text != "package main" {
		t.Error("hidden source")
	}
}

func TestRyoniWorkspace(t *testing.T) {
	f, other := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	f.command("allow", "files", "on")
	f.command("allow", "reviews", "off", id)
	owner := hash(token)
	dir := t.TempDir()
	project := kitID(owner, "project", dir)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Note"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan map[string]any, 8)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var op map[string]any
		if json.NewDecoder(r.Body).Decode(&op) != nil {
			t.Error("bad request")
			w.WriteHeader(400)
			return
		}
		fmt.Fprintf(w, `{"workspace":{"ompProjects":[%q],"bots":[{"id":"bot","name":"x","permission":"ask"}],"threads":[{"id":"chat","botId":"bot"}],"routines":[{"taskId":"one","nextAt":1001,"cadence":"Daily"},{"taskId":"one","paused":true,"nextAt":99}],"tasks":[{"id":"one","title":"Compile","flow":{"stage":"ask","question":"Which?"}}]}`, dir)
		switch op["op"] {
		case "get", "omp-chats", "omp-chat-activity":
		case "workspace-files":
			if op["cwd"] != dir {
				t.Error("wrong cwd")
			}
			fmt.Fprint(w, `,"workspaceFiles":{"files":["README.md",".env","../private",".git/config"]}`)
		case "prowl-overview":
			fmt.Fprint(w, `,"prowlOverview":{"projects":[{"path":"private","indexed":true,"savedTokens":39},{"name":"private","savedTokens":3}]}`)
		case "usage-overview":
			fmt.Fprint(w, `,"usageOverview":{"days":5,"totals":{"tokens":12},"account":"private"}`)
		case "usage-allowance":
			fmt.Fprint(w, `,"usageAllowances":[{"label":"Week","usedPercent":78,"account":"private"},{"remaining":5,"unit":"credits","account":"private"}]`)
		case "harnesses":
			fmt.Fprint(w, `,"harnesses":[{"id":"pi","enabled":true,"installed":true,"models":[{"provider":"example","id":"private","name":"Ready"}]},{"id":"codex","enabled":true,"installed":true,"signedIn":false}]`)
		case "omp-chat-new":
			if op["harness"] != "pi" || op["cwd"] != dir || op["model"].(map[string]any)["id"] != "private" {
				t.Error("wrong engine", op)
			}
			fmt.Fprintf(w, `,"ompNewChat":{"id":"new","cwd":%q,"title":"Thread"}`, dir)
		case "bot-chat-access", "bot-work", "task-answer", "task-create":
			calls <- op
		default:
			t.Error("unexpected operation", op)
		}
		fmt.Fprint(w, "}")
	})}
	go server.Serve(sock)
	defer server.Close()
	path := "ryoni/projects/" + project
	file := kitID(owner, "file", project+"\x00README.md")
	f.expect(403, other, "GET", path+"/files", "")
	body := f.expect(200, token, "GET", path+"/files", "")
	if strings.Contains(body, "private") || strings.Contains(body, ".env") || strings.Contains(body, dir) || !strings.Contains(body, file) {
		t.Error(body)
	}
	if !strings.Contains(f.expect(200, token, "GET", path+"/files/"+file, ""), "# Note") {
		t.Error("missing text")
	}
	f.expect(404, token, "GET", path+"/files/"+kitID(owner, "file", project+"\x00.env"), "")
	f.command("allow", "files", "off")
	f.expect(403, token, "GET", path+"/files/"+file, "")
	body = f.expect(200, token, "GET", "ryoni/usage", "")
	if strings.Contains(body, "private") || strings.Contains(body, `"at":99`) || !strings.Contains(body, `"at":1001`) || !strings.Contains(body, `"saved":42`) || !strings.Contains(body, `"remaining":5`) || !strings.Contains(body, `"usedPercent":78`) || !strings.Contains(body, `"tokens":12`) {
		t.Error(body)
	}
	model := kitID(owner, "new-thread", "pi\x00example\x00private")
	body = f.expect(200, token, "GET", "ryoni/engines", "")
	if !strings.Contains(body, model) || strings.Contains(body, "private") || strings.Contains(body, "Codex") {
		t.Error(body)
	}
	f.expect(409, token, "POST", path, `{"model":"`+file+`"}`)
	f.expect(200, token, "POST", path, `{"model":"`+model+`"}`)
	bot := "ryoni/bots/" + kitID(owner, "bot", "bot")
	chat := kitID(owner, "bot-thread", "bot\x00chat\x00ask")
	change := `{"action":"access","permission":"full","thread":"` + chat + `"}`
	f.expect(403, token, "POST", bot, change)
	f.expect(409, token, "POST", bot, `{"action":"pause","thread":"wrong"}`)
	f.expect(200, token, "POST", bot, `{"action":"pause","thread":"`+chat+`"}`)
	if op := <-calls; op["op"] != "bot-work" || op["paused"] != true || op["botId"] != "bot" {
		t.Error(op)
	}
	task := "ryoni/tasks/" + kitID(owner, "task", "one\x00ask\x00Which?")
	f.expect(403, token, "POST", task, `{"action":"answer","text":"Yes"}`)
	f.command("allow", "reviews", "on", id)
	f.expect(200, token, "POST", bot, change)
	if op := <-calls; op["op"] != "bot-chat-access" || op["permission"] != "full" || op["threadId"] != "chat" {
		t.Error(op)
	}
	f.expect(200, token, "POST", task, `{"action":"answer","text":"Yes"}`)
	if op := <-calls; op["op"] != "task-answer" || op["taskId"] != "one" || op["text"] != "Yes" {
		t.Error(op)
	}
	f.expect(409, token, "POST", task, `{"action":"delete"}`)
	f.expect(200, token, "POST", "ryoni/tasks/new", `{"action":"create","text":"Check"}`)
	if op := <-calls; op["op"] != "task-create" || op["text"] != "Check" {
		t.Error(op)
	}
}

func TestRyoniGithubOrigin(t *testing.T) {
	for _, prefix := range []string{"git@github.com:", "ssh://git@github.com/", "https://github.com/"} {
		if githubOrigin(prefix+"Org/Repo.git") != "Org/Repo" {
			t.Errorf("missing %q", prefix)
		}
	}
	for _, v := range []string{"https://example.com/Org/Repo", "https://github.com/Org/Repo/../other", "https://user@github.com/Org/Repo", "https://github.com/Org/Repo?secret=true"} {
		if githubOrigin(v) != "" {
			t.Errorf("accepted %q", v)
		}
	}
}
