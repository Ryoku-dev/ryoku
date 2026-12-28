package mobile

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// A slash word belongs to the sentence; what points into the PC never reaches a phone.
func TestRyoniTitlesHideOnlyPathsOfThisComputer(t *testing.T) {
	t.Setenv("HOME", "/data/someone")
	var view ryoniSnapshot
	if err := json.Unmarshal([]byte(`{"workspace":{}}`), &view); err != nil {
		t.Fatal(err)
	}
	const hidden = "Conversation"
	for title, want := range map[string]string{
		"Add cursor pagination to /events":    "Add cursor pagination to /events",
		"/login fails on the second try":      "/login fails on the second try",
		"Rename /api/v1/users, then /login":   "Rename /api/v1/users, then /login",
		"Fix the and/or case in src/home/app": "Fix the and/or case in src/home/app",
		"Read ./run/notes.md":                 "Read ./run/notes.md",
		"Rate it ~5/10":                       "Rate it ~5/10",
		"Why is /home slow":                   "Why is /home slow",

		"Read /home/neuro/notes.txt":       hidden,
		"/home/neuro":                      hidden,
		"Sock at /run/user/1000/bus":       hidden,
		"Look at (/tmp/build/log)":         hidden,
		"Set path=/etc/passwd":             hidden,
		"Compare /events,/home/neuro/x":    hidden,
		"Open \"//home//neuro/x\"":         hidden,
		"Edit ~/.config/hypr":              hidden,
		"Edit ~neuro/.bashrc":              hidden,
		"Clean $HOME/projects/client":      hidden,
		"Clean ${HOME}/projects/client":    hidden,
		"Open file:///home/neuro/x":        hidden,
		"Open file:/tmp/x":                 hidden,
		"Move ../data/someone/plans.md up": hidden,
		"Index LOCAL:abc":                  hidden,
		// A phone from before 0.35 shows a title as it comes, so the placeholder is sent as it is.
		"New conversation": "New conversation",
		"":                 hidden,
	} {
		if got := view.row("phone", nativeThread{ID: "a", Cwd: "/w", Title: title}).Title; got != want {
			t.Errorf("%q became %q, want %q", title, got, want)
		}
	}
}

const statesWorkspace = `"workspace":{"bots":[{"id":"bot-a","name":"Orbit"}],"tasks":[
  {"id":"broken","botId":"bot-a","title":"Cache /events","status":"review","flow":{"stage":"ask","question":"Choose an available model in Bot settings.","log":[{"at":2,"kind":"failed"}]}},
  {"id":"asking","botId":"bot-a","title":"Ship /login","status":"review","flow":{"stage":"ask","question":"Which build?","log":[{"at":1,"kind":"asked"}]}}]}`

func statesEngine(t *testing.T, calls chan map[string]string) (*fixture, string) {
	t.Helper()
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	f.command("allow", "reviews", "on", id)
	ryoniEngineWith(t, calls, func(raw map[string]any) (int, string) {
		body := ""
		switch raw["op"] {
		case "omp-chats":
			body = `"ompChats":[{"id":"chat","cwd":"/w","title":"New conversation"},{"id":"bad","cwd":"/w","title":"Fix /events","failed":true,"stopped":true},{"id":"busy","cwd":"/w","title":"Retrying","failed":true},{"id":"halted","cwd":"/w","title":"Stopped turn","stopped":true},{"id":"living","cwd":"/w","title":"Stopping now","stopped":true}]`
		case "omp-chat-activity":
			body = `"ompChatActivity":{"busy":{"working":true},"living":{"working":true}}`
		case "omp-chat":
			body = `"ompChat":{"messages":[{"id":"1","role":"user","text":"run it"},{"id":"2","role":"bot","text":"No.","activity":[{"kind":"tool","name":"bash","state":"complete","denied":true},{"kind":"tool","name":"write","state":"denied","denied":true},{"kind":"tool","name":"read","state":"complete"}]},{"id":"3","role":"bot","text":"Half","stopped":true}]}`
		case "omp-chat-trash":
			body = `"ompTrash":[{"id":"old","cwd":"/w","title":"Drop /events"}]`
		case "harnesses":
			body = `"defaultHarness":"ryoni","harnesses":[
        {"id":"claude","installed":true,"enabled":true,"signedIn":true,"models":[{"id":"other","provider":"a","name":"Other","default":true}]},
        {"id":"ryoni","installed":true,"enabled":true,"models":[{"id":"mini","provider":"atlas","name":"Atlas Mini"},{"id":"large","provider":"atlas","name":"Atlas Large","efforts":["low","high"],"effort":"high","default":true}]}]`
		case "get", "task-resume", "task-answer", "task-done":
			body = `"active":[]`
		default:
			return 0, ""
		}
		return 0, "{" + statesWorkspace + "," + body + "}"
	})
	return f, token
}

// A long error is still a failed task with its own name, not "Continue on your computer".
func TestRyoniLongFailureKeepsItsTask(t *testing.T) {
	var view ryoniSnapshot
	question := strings.Repeat("The model refused. ", 80)[:1200] + "… (truncated)"
	raw, _ := json.Marshal(question)
	if err := json.Unmarshal([]byte(`{"workspace":{"bots":[{"id":"b","name":"Orbit"}],"tasks":[
  {"id":"broken","botId":"b","title":"Cache /events","flow":{"stage":"ask","question":`+string(raw)+`,"log":[{"kind":"failed"}]}},
  {"id":"asking","botId":"b","title":"Ship /login","flow":{"stage":"ask","question":`+string(raw)+`,"log":[{"kind":"asked"}]}}]}}`), &view); err != nil {
		t.Fatal(err)
	}
	got := view.reviews("phone")
	if len(got) != 2 || got[0].Kind != "desktop" || !got[0].failed || got[0].Title != "Cache /events" ||
		got[0].Origin != "Orbit" || got[0].Detail != question {
		t.Fatalf("a long failure: %+v", got)
	}
	if got[1].Title != "Continue on your computer" || got[1].failed {
		t.Fatalf("a long question: %+v", got[1])
	}
}

// The engine keeps a run it could not start in the stage of a question. A phone must
// not put a box under it that any typed answer seems to answer.
func TestRyoniFailedRunIsNotAQuestion(t *testing.T) {
	calls := make(chan map[string]string, 4)
	f, token := statesEngine(t, calls)
	var home struct {
		Tasks []struct {
			ID, Title, State, Detail string
			Failed                   bool
		}
		Reviews []mobileReview
	}
	if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "ryoni", "")), &home); err != nil {
		t.Fatal(err)
	}
	broken, asking := home.Tasks[0], home.Tasks[1]
	if broken.State != "held" || !broken.Failed || broken.Title != "Cache /events" || broken.Detail != "Choose an available model in Bot settings." {
		t.Fatalf("a failed run: %+v", broken)
	}
	if asking.State != "ask" || asking.Failed || asking.Title != "Ship /login" {
		t.Fatalf("a real question: %+v", asking)
	}
	if len(home.Reviews) != 2 || home.Reviews[0].Kind != "desktop" || home.Reviews[0].Title != "Cache /events" ||
		home.Reviews[0].Detail != broken.Detail || home.Reviews[1].Kind != "input" {
		t.Fatalf("reviews: %+v", home.Reviews)
	}
	f.expect(403, token, "POST", "ryoni/review/"+home.Reviews[0].ID, `{"value":"hello"}`)
	// Resume is the retry once the computer is set up.
	for len(calls) > 0 {
		<-calls
	}
	f.expect(200, token, "POST", "ryoni/tasks/"+broken.ID, `{"action":"resume","request":"0123456789abcdef0123456789abcdef"}`)
	if op := <-calls; op["op"] != "task-resume" || op["taskId"] != "broken" {
		t.Fatalf("resume sent %v", op)
	}
	// Both still tell the phone that something waits.
	ids, _ := ryoniPoll(context.Background(), "phone")
	var view ryoniSnapshot
	if err := json.Unmarshal([]byte("{"+statesWorkspace+"}"), &view); err != nil {
		t.Fatal(err)
	}
	for _, review := range view.reviews("phone") {
		if !slices.Contains(ids, review.ID) {
			t.Errorf("no notice for %q", review.Title)
		}
	}
	recent, _ := view.dashboardWork()
	for _, row := range recent {
		if row.Title == "Cache /events" && row.State != "held" {
			t.Errorf("the dashboard calls it %q", row.State)
		}
		// "held" is also a paused task: only the flag lets the phone word a failed one.
		if wire, _ := json.Marshal(row); strings.Contains(string(wire), `"failed":true`) != (row.Title == "Cache /events") {
			t.Errorf("the dashboard does not tell a failed run apart: %s", wire)
		}
		if !strings.Contains(row.Title, "/") {
			t.Errorf("the dashboard lost the title: %q", row.Title)
		}
	}
}

func TestRyoniSaysStoppedDeniedAndFailed(t *testing.T) {
	f, token := statesEngine(t, nil)
	var home struct{ Threads []map[string]any }
	if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "ryoni", "")), &home); err != nil {
		t.Fatal(err)
	}
	rows := map[any]map[string]any{}
	for _, row := range home.Threads {
		rows[row["title"]] = row
	}
	if rows["New conversation"] == nil || rows["New conversation"]["failed"] != nil || rows["New conversation"]["stopped"] != nil || rows["Fix /events"]["failed"] != true || rows["Fix /events"]["stopped"] != nil || rows["Retrying"]["failed"] != nil {
		t.Fatalf("thread rows: %v", home.Threads)
	}
	// A turn the person stopped is told, but not while the thread runs, and not behind an error.
	if rows["Stopped turn"]["stopped"] != true || rows["Stopping now"]["stopped"] != nil {
		t.Fatalf("a stopped thread: %v", home.Threads)
	}
	key := rows["Fix /events"]["id"].(string)
	page := f.expect(200, token, "GET", "ryoni/threads/"+key, "")
	var chat struct {
		Messages []struct {
			Text    string
			Stopped bool
			Tools   []struct{ Name, State string }
		}
	}
	if err := json.Unmarshal([]byte(page), &chat); err != nil {
		t.Fatal(err)
	}
	states := []string{}
	for _, tool := range chat.Messages[1].Tools {
		states = append(states, tool.State)
	}
	if !slices.Equal(states, []string{"denied", "denied", "complete"}) || strings.Contains(page, `"denied":`) {
		t.Fatalf("refused steps: %v", states)
	}
	if chat.Messages[1].Stopped || !chat.Messages[2].Stopped {
		t.Fatalf("stopped answers: %+v", chat.Messages)
	}
	if bin := f.expect(200, token, "GET", "ryoni/trash", ""); !strings.Contains(bin, "Drop /events") {
		t.Fatalf("bin title: %s", bin)
	}
}

func TestRyoniSaysWhatANewThreadGets(t *testing.T) {
	f, token := statesEngine(t, nil)
	var engines struct{ Default map[string]string }
	if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "ryoni/engines", "")), &engines); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"model": "Atlas Large", "effort": "high", "access": "full"}
	if len(engines.Default) != 3 || engines.Default["model"] != want["model"] || engines.Default["effort"] != want["effort"] || engines.Default["access"] != want["access"] {
		t.Fatalf("default: %v", engines.Default)
	}
	// Nothing is made up for a harness whose own settings decide.
	var view ryoniSnapshot
	if err := json.Unmarshal([]byte(`{"workspace":{},"defaultHarness":"omp","harnesses":[{"id":"omp","installed":true,"enabled":true,"models":[{"id":"x","provider":"p"}]}]}`), &view); err != nil {
		t.Fatal(err)
	}
	if got := view.threadDefault(); got != (threadDefault{Access: "full"}) {
		t.Fatalf("omp default: %+v", got)
	}
}

// A running turn's words are only in the engine's live parts. They belong on the page
// once, and must keep their name when the turn is saved, so the phone drops its own copy.
func TestRyoniShowsTheWordsOfARunningTurnOnce(t *testing.T) {
	page := func(detail string) (lines []threadMessage) {
		var d nativeDetail
		if err := json.Unmarshal([]byte(detail), &d); err != nil {
			t.Fatal(err)
		}
		lines, _ = d.transcript("phone", "key", "")
		return lines
	}
	const before = `{"id":"s1","role":"user","text":"first","promptId":"a"},{"id":"s2","role":"bot","text":"Done."}`
	const parts = `"streamParts":[{"id":"prompt:a","kind":"prompt","message":{"id":"live:1:0","role":"user","text":"first","promptId":"a"}},
    {"id":"assistant:x:0","kind":"text","text":"Wor"},{"id":"prompt:b","kind":"prompt","message":{"id":"live:2:0","role":"user","text":"second","promptId":"b","at":7}}]`
	running := page(`{"busy":true,"messages":[` + before + `],` + parts + `}`)
	if len(running) != 3 || !running[2].Mine || running[2].Text != "second" || running[2].At != 7 {
		t.Fatalf("running turn: %+v", running)
	}
	saved := page(`{"messages":[` + before + `,{"id":"s3","role":"user","text":"second","promptId":"b","at":7}],` + parts + `}`)
	if len(saved) != 3 || saved[2].ID != running[2].ID || saved[0].ID != running[0].ID {
		t.Fatalf("saved turn: %+v, running: %+v", saved, running)
	}
}
