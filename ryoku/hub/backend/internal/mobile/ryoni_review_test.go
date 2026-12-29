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

const reviewFixture = `{
	"workspace":{"bots":[{"id":"bot-a","name":"Worker","permission":"full"}],
		"threads":[{"id":"work-a","botId":"bot-a"}],
		"tasks":[{"id":"task-a","botId":"bot-a","title":"Prepare release","flow":{"stage":"ask","question":"Which build?","log":[{"at":1577}]}},
			{"id":"task-b","title":"Done","flow":{"stage":"done","question":"Previous question"}}],
		"hiddenOmpProjects":["/hidden"]},
	"conversationApprovals":[
		{"id":"native-a","action":"ryoku-desktop","target":"Monitor","detail":"Change resolution","origin":{"id":"work-a","kind":"bot","title":"Worker","fullAccess":true}},
		{"id":"native-b","action":"secret","target":"private","secret":{"fields":[{"label":"private"}]},"origin":{"id":"work-a","kind":"bot","title":"Worker"}},
		{"id":"native-c","action":"connector-access","target":"private","vault":true,"origin":{"id":"work-a","kind":"bot","title":"Worker"}},
		{"id":"native-d","action":"read","target":"private","origin":{"id":"hidden-a","kind":"project","title":"Hidden"}},
		{"id":"native-e","action":"future","target":"private","origin":{"id":"work-a","kind":"bot","title":"Worker"}}],
	"ompChats":[{"id":"chat-a","cwd":"/workspace","title":"Release"},{"id":"hidden-a","cwd":"/hidden","title":"Hidden"}],
	"ompChatActivity":{"chat-a":{"working":true},"hidden-a":{"working":true}},
	"ompChat":{"dialogs":[
		{"id":"dialog-a","kind":"select","approval":true,"title":"Run command?","text":"go test","options":["Approve Once","Deny"],"descriptions":["This time only",null]},
		{"id":"dialog-b","kind":"ask","title":"Pick builds","questions":[{"id":"native-q","question":"Platforms?","multi":true,"options":[{"label":"Android","description":"APK"},{"label":"iOS"}]}]},
		{"id":"dialog-c","kind":"input","secret":true,"title":"private","prefill":"private"},
		{"id":"dialog-d","kind":"confirm","title":"Continue?","text":"Save this change"}
	]}
}`

func TestRyoniReviewProjection(t *testing.T) {
	var view ryoniSnapshot
	if err := json.Unmarshal([]byte(reviewFixture), &view); err != nil {
		t.Fatal(err)
	}
	home := view.reviews("phone")
	dialogs := view.OmpChat.reviews("phone", view.OmpChats[0])
	if len(home) != 5 || home[0].Kind != "confirm" || home[0].Detail != "Monitor\n\nChange resolution" || home[4].Kind != "input" || home[4].Detail != "Which build?" {
		t.Fatal("Missing full-access prompt or task question", home)
	}
	if len(dialogs) != 4 || dialogs[0].Thread != kitID("phone", "thread", "chat-a") || !strings.Contains(dialogs[0].Detail, "This time only") || !strings.Contains(dialogs[1].Questions[0].Question, "APK") {
		t.Fatal("Incomplete choices", dialogs)
	}
	raw, _ := json.Marshal(append(home, dialogs...))
	for _, forbidden := range []string{"private", "native-", "dialog-", "task-", "chat-a", "work-a", "Previous question"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("Exposed %q", forbidden)
		}
	}
	view.Workspace.Tasks[0].Flow.Log[0].At++
	if home[4].ID == view.reviews("phone")[4].ID {
		t.Fatal("Repeated question reused the earlier decision")
	}
	view.ConversationApprovals[0].Detail = "A different action"
	view.Workspace.Tasks[0].Flow.Question = "Changed?"
	view.OmpChat.Dialogs[0].Options[0] = "Always"
	updated := view.reviews("phone")
	if home[0].ID == updated[0].ID || home[4].ID == updated[4].ID || dialogs[0].ID == view.OmpChat.reviews("phone", view.OmpChats[0])[0].ID {
		t.Fatal("Old decision could be applied to a changed request")
	}
	view.ConversationApprovals[0].Action = "tool"
	view.ConversationApprovals[0].Detail = strings.Repeat("x", 8000)
	view.OmpChat.Dialogs[0].Text = strings.Repeat("z", 20000)
	if view.reviews("phone")[0].Kind != "desktop" || view.OmpChat.reviews("phone", view.OmpChats[0])[0].Kind != "desktop" {
		t.Fatal("Truncated action offered for approval")
	}
}

func TestRyoniReviewDecision(t *testing.T) {
	f, other := kitFixture(t)
	token, id := f.pair()
	var view ryoniSnapshot
	if err := json.Unmarshal([]byte(reviewFixture), &view); err != nil {
		t.Fatal(err)
	}
	home := view.reviews(hash(token))
	dialogs := view.OmpChat.reviews(hash(token), view.OmpChats[0])
	const path = "ryoni/review/"
	post := func(status int, item mobileReview, body string) {
		t.Helper()
		f.expect(status, token, "POST", path+item.ID, body)
	}
	f.command("allow", "ryoni", "off", id)
	post(403, home[0], `{"allow":true}`)
	f.command("allow", "ryoni", "on", id)
	post(403, home[0], `{"allow":true}`)
	f.command("allow", "reviews", "on", id)
	f.expect(403, other, "POST", path+home[0].ID, `{"allow":true}`)
	t.Setenv("LOCK", "locked")
	post(403, home[0], `{"allow":true}`)
	t.Setenv("LOCK", "unlocked")

	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	socket, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	sent := make(chan string, 20)
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var op map[string]any
		if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		switch op["op"] {
		case "omp-chats", "omp-chat-activity":
		case "omp-chat":
			if op["chatId"] != "chat-a" {
				t.Error("Wrong chat", op)
			}
		default:
			wire, _ := json.Marshal(op)
			sent <- string(wire)
		}
		io.WriteString(w, reviewFixture)
	})}
	go server.Serve(socket)
	defer server.Close()
	pollReviews := func(key string) int {
		t.Helper()
		code, wire := f.request(key, "GET", "events", nil, map[string]string{"X-Ryoku-Reviews": "1"})
		var event activity
		if code != 200 || json.Unmarshal([]byte(wire), &event) != nil || strings.Contains(wire, "Monitor") || strings.Contains(wire, "Which build") ||
			strings.Contains(wire, home[1].ID) || strings.Contains(wire, "private") {
			t.Fatal("private details in notification")
		}
		return len(event.ReviewIDs)
	}
	if strings.Contains(f.expect(200, token, "GET", "events", ""), "reviewIds") || pollReviews(token) != 2 || pollReviews(other) != 0 {
		t.Fatal("wrong review audience")
	}
	t.Setenv("LOCK", "locked")
	if pollReviews(token) != 0 {
		t.Fatal("sent review while locked")
	}
	t.Setenv("LOCK", "unlocked")

	check := func(expected string) {
		t.Helper()
		select {
		case got := <-sent:
			if got != expected {
				t.Fatalf("Got %s, want %s", got, expected)
			}
		default:
			t.Fatal("Reply was not delivered")
		}
	}
	post(409, view.reviews(hash(other))[0], `{"allow":true}`)
	post(403, home[1], `{"allow":true}`)
	post(403, home[2], `{"allow":true}`)
	post(403, home[3], `{"allow":true}`)
	post(400, home[0], `{"value":"yes"}`)
	post(400, home[0], `{"allow":true,"op":"vault"}`)
	post(400, home[0], `{"allow":true,"cancelled":true}`)
	post(400, home[4], `{"cancelled":true}`)
	post(400, home[4], `{"value":" "}`)
	thread := `{"thread":"` + dialogs[0].Thread + `",`
	post(409, dialogs[0], `{"value":"Approve Once"}`)
	post(400, dialogs[0], thread+`"value":"Always"}`)
	post(400, dialogs[1], thread+`"answers":[{"id":"native-q","selectedOptions":["Android"]}]}`)
	post(403, dialogs[2], thread+`"value":"anything"}`)
	prefix := thread + `"answers":[{"id":"` + dialogs[1].Questions[0].ID + `","selectedOptions":`
	post(400, dialogs[1], prefix+`["unknown"]}]}`)
	post(400, dialogs[1], prefix+`["iOS","iOS"]}]}`)
	post(400, dialogs[1], prefix+`[]}]}`)
	if len(sent) != 0 {
		t.Fatal("Invalid action reached engine")
	}
	post(200, home[0], `{"allow":false}`)
	check(`{"allow":false,"approvalId":"native-a","op":"conversation-approval"}`)
	post(200, home[0], `{"allow":true}`)
	check(`{"allow":true,"approvalId":"native-a","op":"conversation-approval"}`)
	post(200, home[4], `{"value":"Release"}`)
	check(`{"op":"task-answer","taskId":"task-a","text":"Release"}`)
	post(200, dialogs[0], thread+`"value":"Approve Once"}`)
	check(`{"answer":{"value":"Approve Once"},"chatId":"chat-a","dialogId":"dialog-a","op":"omp-dialog-answer"}`)
	post(200, dialogs[1], prefix+`["iOS","Android"]}]}`)
	check(`{"answer":{"answers":[{"id":"native-q","selectedOptions":["iOS","Android"]}]},"chatId":"chat-a","dialogId":"dialog-b","op":"omp-dialog-answer"}`)
	post(200, dialogs[1], prefix+`[],"customInput":"Desktop"}]}`)
	check(`{"answer":{"answers":[{"customInput":"Desktop","id":"native-q","selectedOptions":[]}]},"chatId":"chat-a","dialogId":"dialog-b","op":"omp-dialog-answer"}`)
	post(200, dialogs[3], thread+`"allow":false}`)
	check(`{"answer":{"value":false},"chatId":"chat-a","dialogId":"dialog-d","op":"omp-dialog-answer"}`)
	post(200, dialogs[3], thread+`"cancelled":true}`)
	check(`{"answer":{"cancelled":true},"chatId":"chat-a","dialogId":"dialog-d","op":"omp-dialog-answer"}`)
	f.command("allow", "ryoni", "off", id)
	f.command("allow", "ryoni", "on", id)
	post(403, home[0], `{"allow":true}`)
}

// Oh My Pi puts the whole request in the title and sends no message. A phone can answer that;
// only a request that names nothing, or one Oh My Pi shortened, stays on the computer.
func TestRyoniReviewTitleOnlyApproval(t *testing.T) {
	card := func(title string) mobileReview {
		var detail nativeDetail
		raw, _ := json.Marshal(map[string]any{"dialogs": []map[string]any{{"id": "ask", "kind": "select", "approval": true,
			"title": title, "options": []string{"Approve", "Deny"}}}})
		if err := json.Unmarshal(raw, &detail); err != nil {
			t.Fatal(err)
		}
		return detail.reviews("phone", nativeThread{ID: "chat-a", Title: "Release"})[0]
	}
	whole := "Allow tool: bash\nCommand: rm -r build"
	if got := card(whole); got.Kind != "select" || got.Title != whole || len(got.Options) != 2 {
		t.Fatalf("a whole request in the title: %+v", got)
	}
	for _, title := range []string{
		"Allow tool: bash",
		"Allow tool: bash\n \n",
		"Allow tool: bash\nCommand: " + strings.Repeat("x", 2000),
		"Allow tool: write\nContent: start[…40ch elided…]",
	} {
		if got := card(title); got.Kind != "desktop" {
			t.Errorf("offered to the phone: %.40q %+v", title, got.Kind)
		}
	}
}
