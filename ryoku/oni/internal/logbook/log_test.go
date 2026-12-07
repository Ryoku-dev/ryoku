package logbook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"ryoku/oni/wire"
)

var epoch = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func openLog(t *testing.T, o Options) *Log {
	t.Helper()
	if o.Path == "" {
		o.Path = filepath.Join(t.TempDir(), "state", "requests.jsonl")
	}
	if o.HistoryPath == "" {
		o.HistoryPath = filepath.Join(filepath.Dir(o.Path), "history.json")
	}
	if o.LogText == nil {
		o.LogText = func() bool { return true }
	}
	if o.Now == nil {
		o.Now = func() time.Time { return epoch }
	}
	l, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func fileText(t *testing.T, l *Log) string {
	t.Helper()
	b, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func onlyLine(t *testing.T, l *Log) line {
	t.Helper()
	lines := l.lines()
	if len(lines) != 1 {
		t.Fatalf("%d lines", len(lines))
	}
	return lines[0]
}

func TestOpenFixesModes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "requests.jsonl")
	if err := os.WriteFile(path, []byte(`{"time":"2026-12-01T00:00:00Z","command":"ask","ms":1,"ok":true}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".lock", nil, 0o666); err != nil {
		t.Fatal(err)
	}
	openLog(t, Options{Path: path})
	for p, want := range map[string]os.FileMode{dir: 0o700, path: 0o600, path + ".lock": 0o600} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Fatalf("%s mode %o, want %o", p, info.Mode().Perm(), want)
		}
	}
}

func TestNewLogIsPrivate(t *testing.T) {
	l := openLog(t, Options{})
	l.Record(Record{Time: epoch, Op: wire.OpContext, OK: true})
	info, err := os.Stat(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
}

func TestActionTextIsNeverStored(t *testing.T) {
	l := openLog(t, Options{})
	action := json.RawMessage(`{"action":"translate","language":"fr","text":"dear diary, the vault code is 4471","image":{"mime":"image/png","data":"iVBORw0KGgoAAAANSUhEUg"}}`)
	l.Record(Record{
		Time:     epoch,
		Op:       wire.OpAction,
		Args:     wire.ActionArgs{Action: action},
		Request:  "dear diary, the vault code is 4471",
		Response: "cher journal, le code est 4471",
		OK:       true,
	})
	text := fileText(t, l)
	for _, leak := range []string{"diary", "4471", "journal", "iVBORw0KGgo"} {
		if strings.Contains(text, leak) {
			t.Fatalf("action text %q was stored: %s", leak, text)
		}
	}
	ln := onlyLine(t, l)
	if ln.Facts["action"] != "translate" || ln.Facts["language"] != "fr" || ln.Facts["picture"] != "yes" {
		t.Fatalf("facts %v", ln.Facts)
	}
	entries, _ := l.Activity(wire.ActivityListArgs{})
	if entries[0].Title != "Acted on a picture" || entries[0].Kind != KindAction {
		t.Fatalf("entry %+v", entries[0])
	}
}

// secrets holds one example of every shape redact knows, each with a
// marker that must not survive.
var secrets = []string{
	"-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAAMARKERPK\n-----END OPENSSH PRIVATE KEY-----", // rashin-reviewer:allow private-key
	"Authorization: Basic dXNlcjpwYXNzMARKERHDR",
	"curl -H 'X-Api-Key: MARKERXAPI1234'",
	"Bearer abc.def-MARKERBEARER9",
	"https://admin:MARKERURLPW@example.com/repo",
	"export REFRESH_TOKEN=MARKERASSIGN77",
	"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJNQVJLRVJKV1QifQ.c2lnbmF0dXJlMARKER",
	"sk-ant-api03-MARKERANTHROPIC0123456789",
	"AKIAMARKERAWS0123456",
	"github_pat_MARKERGITHUBPAT0123456789ab",
	"xoxb-MARKERSLACK-0123456789",
	"sk-proj-MARKERopenai0123456789abcd",
	"ghp_MARKERgithub0123456789abcdef",
	"glpat-MARKERgitlab0123456789",
	"AIzaMARKERgoogle0123456789abcd",
	"hf_MARKERhugging0123456789",
	"gsk_MARKERgroq0123456789abcd",
	"sk_live_MARKERstripe0123456789",
	"npm_MARKERnpmtoken0123456789",
	"oni-ABCDEFGHIJKLMNOPQRSTUVWXYZ234567",
}

func TestToolSnippetsAreRedactedAndScrubbed(t *testing.T) {
	scrub := func(s string) string { return strings.ReplaceAll(s, "kura-held-value-91", "[GITHUB_TOKEN]") }
	for _, secret := range secrets {
		l := openLog(t, Options{Scrub: scrub})
		l.Record(Record{
			Time:     epoch,
			Op:       wire.OpTool,
			Args:     wire.ToolArgs{Argv: []string{"exec", "sh", "-c", secret + " kura-held-value-91"}},
			Request:  "please run " + secret + " kura-held-value-91",
			Response: secret + "\nkura-held-value-91",
			Error:    "failed near " + secret + " kura-held-value-91",
			OK:       false,
		})
		text := fileText(t, l)
		if strings.Contains(text, "MARKER") || strings.Contains(text, "ABCDEFGHIJKLMNOP") {
			t.Fatalf("secret %q survived: %s", secret, text)
		}
		if strings.Contains(text, "kura-held-value-91") || !strings.Contains(text, "[GITHUB_TOKEN]") {
			t.Fatalf("scrubber not applied: %s", text)
		}
		ln := onlyLine(t, l)
		for _, s := range []string{ln.Args, ln.Request, ln.Response, ln.Error} {
			if len(s) > Snippet || strings.Contains(s, "\n") {
				t.Fatalf("snippet not cut to one line of %d bytes: %q", Snippet, s)
			}
		}
	}
}

func TestSecretAtTheSnippetEdgeLeavesNoHead(t *testing.T) {
	l := openLog(t, Options{})
	req := strings.Repeat("a", Snippet-12) + " sk-ant-api03-" + strings.Repeat("Q", 80)
	l.Record(Record{Time: epoch, Op: wire.OpAsk, Request: req, OK: true})
	ln := onlyLine(t, l)
	if strings.Contains(ln.Request, "sk-ant") || strings.Contains(ln.Request, "QQQQ") {
		t.Fatalf("head of a secret kept: %q", ln.Request)
	}
}

func TestSnippetStaysValidUTF8(t *testing.T) {
	l := openLog(t, Options{})
	l.Record(Record{Time: epoch, Op: wire.OpAsk, Request: strings.Repeat("鬼", 300), OK: true})
	ln := onlyLine(t, l)
	if !utf8.ValidString(ln.Request) || strings.ContainsRune(ln.Request, '\uFFFD') {
		t.Fatalf("snippet broke a character: %q", ln.Request)
	}
	if len(ln.Request) > Snippet || len(ln.Request) < Snippet-3 {
		t.Fatalf("snippet length %d", len(ln.Request))
	}
}

func TestLogTextOffKeepsNoText(t *testing.T) {
	l := openLog(t, Options{LogText: func() bool { return false }})
	l.Record(Record{Time: epoch, Op: wire.OpAsk, Args: wire.Text{Text: "what is my salary"}, Request: "what is my salary", Response: "a lot", Harness: "claude", OK: true})
	l.Record(Record{Time: epoch, Op: wire.OpTool, Args: wire.ToolArgs{Argv: []string{"browser", "open", "https://bank.example/private"}}, Request: "x", Response: "opened", OK: true})
	l.Record(Record{Time: epoch, Op: wire.OpTool, Args: []string{"exec", "/usr/bin/grep", "salary", "notes.txt"}, OK: true})
	text := fileText(t, l)
	for _, leak := range []string{"salary", "a lot", "bank.example", "opened", "notes.txt"} {
		if strings.Contains(text, leak) {
			t.Fatalf("%q kept with text off: %s", leak, text)
		}
	}
	lines := l.lines()
	if lines[1].Facts["tool"] != "browser open" || lines[2].Facts["tool"] != "exec" || lines[2].Facts["program"] != "grep" {
		t.Fatalf("facts lost: %v %v", lines[1].Facts, lines[2].Facts)
	}
	for _, ln := range lines {
		if ln.Args != "" {
			t.Fatalf("arguments kept with text off: %q", ln.Args)
		}
	}
	entries, _ := l.Activity(wire.ActivityListArgs{})
	if entries[0].Title != "Ran a command" || entries[1].Title != "Opened a web page" || entries[2].Title != "Asked claude" {
		t.Fatalf("titles %q %q %q", entries[0].Title, entries[1].Title, entries[2].Title)
	}
}

func TestTypedTextIsReplacedByItsLength(t *testing.T) {
	l := openLog(t, Options{})
	l.Record(Record{Time: epoch, Op: wire.OpTool, Args: wire.ToolArgs{Argv: []string{"desktop", "type", "hunter", "two"}}, OK: true})
	ln := onlyLine(t, l)
	if ln.Args != "desktop type [9 bytes]" {
		t.Fatalf("args %q", ln.Args)
	}
}

func TestDesktopTextAndPlansAreReplacedByTheirLength(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"desktop", "type", "--app", "Editor", "--element", "3", "--", "hunter2"}, "desktop type --app Editor --element 3 [7 bytes]"},
		{[]string{"desktop", "paste", "--chord", "ctrl+shift+v", "--focus", "--app", "kitty", "secret"}, "desktop paste --chord ctrl+shift+v --focus --app kitty [6 bytes]"},
		{[]string{"desktop", "set-value", "--app", "Editor", "--element", "2", "a", "--", "b"}, "desktop set-value --app Editor --element 2 [2 bytes]"},
		{[]string{"plan", `[{"op":"type","text":"hunter2"}]`}, "plan [32 bytes]"},
		{[]string{"desktop", "click", "--app", "Editor", "--element", "3"}, "desktop click --app Editor --element 3"},
	} {
		l := openLog(t, Options{})
		l.Record(Record{Time: epoch, Op: wire.OpTool, Args: wire.ToolArgs{Argv: tc.argv}, OK: true})
		ln := onlyLine(t, l)
		if ln.Args != tc.want {
			t.Fatalf("%q: args %q", tc.argv, ln.Args)
		}
	}
}

func TestDesktopVerbsHaveTitles(t *testing.T) {
	for _, tool := range []string{"desktop windows", "desktop state", "desktop wait", "desktop click", "desktop set-value", "desktop paste", "desktop key", "desktop screenshot", "plan"} {
		if _, ok := toolTitles[tool]; !ok {
			t.Errorf("%s has no title", tool)
		}
	}
}

func TestUseKeepsOnlyItemAndTarget(t *testing.T) {
	l := openLog(t, Options{})
	l.Record(Record{Time: epoch, Op: wire.OpUseHTTP, Args: wire.UseHTTPArgs{
		Item: "GITHUB_TOKEN", Method: "POST", URL: "https://api.github.com/repos/x/issues?access=leakyquery",
		Header: map[string][]string{"X-Note": {"leakyheader"}},
	}, OK: true})
	l.Record(Record{Time: epoch.Add(time.Millisecond), Op: wire.OpUseRun, Args: wire.UseRunArgs{
		Env: []wire.EnvRef{{Name: "TOKEN", Item: "NPM_TOKEN"}}, Argv: []string{"/usr/bin/npm", "publish", "--otp=leakyarg"},
	}, OK: true})
	l.Record(Record{Time: epoch.Add(2 * time.Millisecond), Op: wire.OpUseFill, Args: wire.UseFillArgs{Login: "bank", Field: "password"}, OK: true})
	text := fileText(t, l)
	if strings.Contains(text, "leaky") || strings.Contains(text, "repos/x") || strings.Contains(text, "publish") {
		t.Fatalf("use arguments beyond item and target kept: %s", text)
	}
	entries, _ := l.Activity(wire.ActivityListArgs{})
	want := []string{"Asked to fill in bank", "Asked to run /usr/bin/npm with NPM_TOKEN", "Asked to use GITHUB_TOKEN for api.github.com"}
	for i, w := range want {
		if entries[i].Title != w || entries[i].Kind != KindUse {
			t.Fatalf("entry %d: %q (%s), want %q", i, entries[i].Title, entries[i].Kind, w)
		}
	}
}

func TestTextOffKeepsTheErrorCodeNotItsText(t *testing.T) {
	l := openLog(t, Options{LogText: func() bool { return false }})
	l.Record(Record{
		Time: epoch, Op: wire.OpHarnessConnect, Args: wire.IDArgs{ID: "omp"},
		Requester: wire.Requester{Harness: "claude", Pid: 7}, Ms: 31,
		Error: "could not write /home/ada/projects/payroll-2027/notes.md", Code: wire.CodeDenied,
	})
	text := fileText(t, l)
	if strings.Contains(text, "payroll") || strings.Contains(text, "could not write") {
		t.Fatalf("error text kept with text off: %s", text)
	}
	ln := onlyLine(t, l)
	if ln.Code != wire.CodeDenied || ln.Args != "" || ln.Facts["id"] != "omp" || ln.Ms != 31 || ln.Requester == nil || ln.Requester.Pid != 7 {
		t.Fatalf("facts not kept: %+v", ln)
	}
	if tail := l.Tail(1); tail[0].Error != wire.CodeDenied || tail[0].OK {
		t.Fatalf("tail %+v", tail[0])
	}
	entries, _ := l.Activity(wire.ActivityListArgs{})
	if entries[0].Fields["code"] != wire.CodeDenied || entries[0].Outcome != "failed" {
		t.Fatalf("entry %+v", entries[0])
	}
}

func TestOtherOpsKeepOnlyAllowedFields(t *testing.T) {
	l := openLog(t, Options{})
	l.Record(Record{Time: epoch, Op: wire.OpSettingsPatch, Args: wire.SettingsPatchArgs{Key: "thinking", Value: json.RawMessage(`"my diary text"`)}, OK: true})
	l.Record(Record{Time: epoch, Op: wire.OpHarnessRegister, Args: wire.HarnessRegisterArgs{Record: wire.HarnessRecord{
		ID: "mine", Name: "Mine", Driver: "generic", Command: "mine --token leakcmd",
		ModelArgs: []string{"--key", "leakarg"}, Env: []string{"LEAKENV"},
	}}, OK: true})
	l.Record(Record{Time: epoch, Op: wire.OpGateProviderPut, Args: wire.GateProviderPutArgs{Provider: wire.Provider{
		ID: "custom", Protocol: "chat", Key: "LEAKKEYNAME", BaseURL: "https://leakhost.example", ExtraHeaders: map[string]string{"X": "leakheader"},
	}}, OK: true})
	l.Record(Record{Time: epoch, Op: wire.OpKuraUnlock, Args: wire.KuraUnlockArgs{Passphrase: "correct horse", Recovery: "ABCD-EFGH"}, OK: true})
	l.Record(Record{Time: epoch, Op: wire.OpKuraItemPut, Args: json.RawMessage(`{"item":{"name":"X","value":"leakvalue","codeSeed":"leakseed","text":"leaktext","key":"leakk","env":["leakenv"]}}`), OK: true})
	text := fileText(t, l)
	for _, leak := range []string{"diary", "leak", "LEAK", "correct horse", "ABCD-EFGH"} {
		if strings.Contains(text, leak) {
			t.Fatalf("%q kept: %s", leak, text)
		}
	}
	lines := l.lines()
	want := []map[string]string{
		{"key": "thinking"},
		{"id": "mine", "name": "Mine", "driver": "generic"},
		{"id": "custom", "protocol": "chat", "enabled": "false"},
		nil,
		nil,
	}
	for i, w := range want {
		if len(lines[i].Facts) != len(w) {
			t.Fatalf("line %d facts %v, want %v", i, lines[i].Facts, w)
		}
		for k, v := range w {
			if lines[i].Facts[k] != v {
				t.Fatalf("line %d facts %v, want %v", i, lines[i].Facts, w)
			}
		}
	}
	if lines[3].Args != "" || lines[3].Command != wire.OpKuraUnlock {
		t.Fatalf("an op without an allow list kept more than its name: %+v", lines[3])
	}
}

func TestReadersOfTheLogAreNotRecorded(t *testing.T) {
	l := openLog(t, Options{})
	l.Record(Record{Time: epoch, Op: wire.OpLogTail, OK: true})
	l.Record(Record{Time: epoch, Op: wire.OpActivityList, OK: true})
	if len(l.lines()) != 0 {
		t.Fatal("reading the log wrote to it")
	}
}

func TestConcurrentWritersAndExpiryLoseNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "requests.jsonl")
	old := openLog(t, Options{Path: path, Now: func() time.Time { return epoch.Add(-8 * 24 * time.Hour) }})
	for i := range 100 {
		old.Record(Record{Time: epoch.Add(-8 * 24 * time.Hour), Op: wire.OpContext, Model: fmt.Sprintf("old-%d", i), OK: true})
	}
	writers := []*Log{openLog(t, Options{Path: path}), openLog(t, Options{Path: path})}
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				writers[w%2].Record(Record{Time: epoch, Op: wire.OpContext, Model: fmt.Sprintf("new-%d-%d", w, i), OK: true})
			}
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, ln := range writers[0].lines() {
		if strings.HasPrefix(ln.Model, "old-") {
			t.Fatalf("expired line kept: %s", ln.Model)
		}
		seen[ln.Model] = true
	}
	if len(seen) != 200 {
		t.Fatalf("%d of 200 new lines kept", len(seen))
	}
}

func TestConcurrentWritersRespectTheCaps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "requests.jsonl")
	a, b := openLog(t, Options{Path: path}), openLog(t, Options{Path: path})
	for _, l := range []*Log{a, b} {
		l.maxBytes, l.maxLines = 6000, 25
	}
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := a
			if w%2 == 1 {
				l = b
			}
			for i := range 60 {
				l.Record(Record{Time: epoch, Op: wire.OpContext, Model: fmt.Sprintf("m-%d-%d", w, i), OK: true})
			}
		}()
	}
	wg.Wait()
	a.Record(Record{Time: epoch, Op: wire.OpContext, Model: "last", OK: true})
	data := fileText(t, a)
	raw := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	if len(data) > 6000+200 || len(raw) > 80 {
		t.Fatalf("caps not kept: %d bytes, %d lines", len(data), len(raw))
	}
	for _, ln := range raw {
		if !json.Valid([]byte(ln)) {
			t.Fatalf("torn line %q", ln)
		}
	}
	if !strings.Contains(raw[len(raw)-1], `"last"`) {
		t.Fatal("the newest line was pruned")
	}
}

func TestTail(t *testing.T) {
	l := openLog(t, Options{})
	for i := range 30 {
		l.Record(Record{Time: epoch.Add(time.Duration(i) * time.Second), Op: wire.OpAsk, Harness: "omp", Ms: i, OK: true})
	}
	lines := l.Tail(5)
	if len(lines) != 5 || lines[0].Ms != 25 || lines[4].Ms != 29 {
		t.Fatalf("tail %+v", lines)
	}
	if lines[4].Time != epoch.Add(29*time.Second).UnixMilli() || lines[4].Invoker != "" || lines[4].Harness != "omp" {
		t.Fatalf("line %+v", lines[4])
	}
	if len(l.Tail(0)) != DefaultTail {
		t.Fatal("default tail size")
	}
}

func TestOldLinesStillRead(t *testing.T) {
	l := openLog(t, Options{})
	old := `{"time":"2026-12-05T10:00:00Z","command":"tool","args":"apps open firefox.desktop","invoker":"omp","ms":12,"ok":true}` + "\n"
	if err := os.WriteFile(l.Path(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := l.Tail(10)
	if len(lines) != 1 || lines[0].Invoker != "omp" || lines[0].Time != time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC).UnixMilli() {
		t.Fatalf("old line %+v", lines)
	}
	entries, _ := l.Activity(wire.ActivityListArgs{})
	if len(entries) != 1 || entries[0].Title != "Opened an app" {
		t.Fatalf("old entry %+v", entries)
	}
}

func TestHistory(t *testing.T) {
	l := openLog(t, Options{})
	for i := range HistoryLen + 5 {
		if err := l.Remember(fmt.Sprintf("prompt %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Remember("  prompt 10  "); err != nil {
		t.Fatal(err)
	}
	h := l.History()
	if len(h) != HistoryLen || h[0] != "prompt 10" || h[1] != "prompt 24" || h[HistoryLen-1] != "prompt 5" {
		t.Fatalf("history %v", h)
	}
	for i, s := range h {
		for _, other := range h[i+1:] {
			if s == other {
				t.Fatalf("duplicate %q", s)
			}
		}
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(l.Path()), "history.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("history file: %v %v", info, err)
	}
	if err := l.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if len(l.History()) != 0 {
		t.Fatal("history survived clearing")
	}
	if err := l.ClearHistory(); err != nil {
		t.Fatal("clearing an empty history failed")
	}
}
