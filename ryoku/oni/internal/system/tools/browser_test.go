package tools

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/browser"
	"ryoku/oni/wire"
)

// browserAsks answers every question with err and remembers it.
type browserAsks struct {
	mu   sync.Mutex
	asks []Ask
	err  error
}

func (b *browserAsks) Authorize(_ context.Context, ask Ask) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asks = append(b.asks, ask)
	return b.err
}

func (b *browserAsks) taken() []Ask {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Ask(nil), b.asks...)
}

func TestParseBrowserCommand(t *testing.T) {
	good := []struct {
		argv []string
		want browser.Command
	}{
		{[]string{"open", "https://example.org/"}, browser.Command{Verb: browser.VerbOpen, URL: "https://example.org/"}},
		{[]string{"snapshot", "-i", "--compact", "--depth", "4", "--selector", "main", "--delta", "--urls"}, browser.Command{Verb: browser.VerbSnapshot, Interactive: true, Compact: true, Depth: 4, Selector: "main", Delta: true, URLs: true}},
		{[]string{"click", "@e3"}, browser.Command{Verb: browser.VerbClick, Ref: "@e3"}},
		{[]string{"fill", "@e2", "hello", "world"}, browser.Command{Verb: browser.VerbFill, Ref: "@e2", Text: "hello world"}},
		{[]string{"type", "@e2", "--", "--headed"}, browser.Command{Verb: browser.VerbType, Ref: "@e2", Text: "--headed"}},
		{[]string{"press", "Control+a"}, browser.Command{Verb: browser.VerbPress, Key: "Control+a"}},
		{[]string{"select", "@e5", "Beta", "Gamma"}, browser.Command{Verb: browser.VerbSelect, Ref: "@e5", Values: []string{"Beta", "Gamma"}}},
		{[]string{"scroll", "down"}, browser.Command{Verb: browser.VerbScroll, Direction: "down", Amount: 300}},
		{[]string{"scroll", "up", "40"}, browser.Command{Verb: browser.VerbScroll, Direction: "up", Amount: 40}},
		{[]string{"wait", "--load", "networkidle"}, browser.Command{Verb: browser.VerbWait, Load: "networkidle"}},
		{[]string{"wait", "--text", "Signed in"}, browser.Command{Verb: browser.VerbWait, Text: "Signed in"}},
		{[]string{"tab", "list"}, browser.Command{Verb: browser.VerbTabList}},
		{[]string{"tab", "new", "https://example.org/"}, browser.Command{Verb: browser.VerbTabNew, URL: "https://example.org/"}},
		{[]string{"tab", "switch", "t2"}, browser.Command{Verb: browser.VerbTabSwitch, Tab: "t2"}},
		{[]string{"tab", "close", "t2"}, browser.Command{Verb: browser.VerbTabClose, Tab: "t2"}},
		{[]string{"screenshot", "--annotate"}, browser.Command{Verb: browser.VerbScreenshot, Annotate: true}},
		{[]string{"get", "text", "@e1"}, browser.Command{Verb: browser.VerbGetText, Ref: "@e1"}},
		{[]string{"get", "title"}, browser.Command{Verb: browser.VerbGetTitle}},
		{[]string{"--engine", "full", "open", "https://example.org/"}, browser.Command{Verb: browser.VerbOpen, URL: "https://example.org/", Engine: wire.BrowserEngineFull}},
		{[]string{"--engine", "light", "click", "@e2-3"}, browser.Command{Verb: browser.VerbClick, Ref: "@e2-3", Engine: wire.BrowserEngineLight}},
	}
	for _, tc := range good {
		got, err := parseBrowserCommand(tc.argv)
		if err != nil {
			t.Fatalf("%q: %v", tc.argv, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %+v, want %+v", tc.argv, got, tc.want)
		}
	}
	bad := [][]string{
		{"eval", "document.cookie"},
		{"connect", "9222"},
		{"open"},
		{"open", "https://a.test/", "--headed"},
		{"open", "--cdp=ws://x"},
		{"snapshot", "--session", "other"},
		{"snapshot", "--depth", "x"},
		{"click", "@e1", "--headed"},
		{"click", "#css"},
		{"fill", "@e1"},
		{"press", "--json"},
		{"wait", "--fn", "1"},
		{"wait", "--text", "--allow-file-access"},
		{"tab", "switch", "1"},
		{"tab", "new", "file:///etc/passwd"},
		{"screenshot", "/tmp/out.png"},
		{"get", "html", "body"},
		{"get", "text", "body"},
		{"--engine", "chrome", "open", "https://a.test/"},
		{"--engine", "full"},
		{"--engine", "full", "show", "https://a.test/"},
		{"open", "https://a.test/", "--engine", "full"},
	}
	for _, argv := range bad {
		if _, err := parseBrowserCommand(argv); wire.CodeOf(err) == "" {
			t.Errorf("%q was accepted (%v)", argv, err)
		}
	}
}

const toolFakeAgent = `#!/bin/sh
for a in "$@"; do printf '%s\0' "$a" >> "$HOME/argv.log"; done
printf '\n' >> "$HOME/argv.log"
while [ $# -gt 0 ]; do
	case "$1" in
	--config|--session|--download-path|--max-output|--idle-timeout|--cdp) shift 2 ;;
	--json|--annotate) shift ;;
	*) break ;;
	esac
done
cur=$(cat "$HOME/url" 2>/dev/null || echo about:blank)
case "$1" in
open) echo "$2" > "$HOME/url"; printf '{"success":true,"data":{"url":"%s","title":"T"}}\n' "$2" ;;
get) printf '{"success":true,"data":{"url":"%s","text":"page words"}}\n' "$cur" ;;
*) printf '{"success":true,"data":{}}\n' ;;
esac
`

// init lets the test binary stand in for onid's browser bridge and for a
// browser that answers on its DevTools pipe; it runs before TestMain.
func init() {
	switch {
	case os.Getenv("ONID_ROLE") == browser.BridgeRole:
		os.Exit(browser.BridgeMain(os.Args[1:]))
	case os.Getenv("ONI_TEST_ROLE") == "fake-browser":
		in := bufio.NewReader(os.NewFile(3, "in"))
		out := os.NewFile(4, "out")
		for {
			msg, err := in.ReadBytes(0)
			if err != nil {
				time.Sleep(time.Hour)
				os.Exit(0)
			}
			var cmd struct {
				ID int64 `json:"id"`
			}
			json.Unmarshal(msg[:len(msg)-1], &cmd)
			reply, _ := json.Marshal(map[string]any{"id": cmd.ID, "result": map[string]string{"product": "Fake/1.0"}})
			out.Write(append(reply, 0))
		}
	}
}

func newToolBrowser(t *testing.T) *browser.Manager {
	t.Helper()
	dir := t.TempDir()
	chrome := filepath.Join(dir, "chromium")
	if err := os.WriteFile(chrome, []byte("#!/bin/sh\nONI_TEST_ROLE=fake-browser exec '"+os.Args[0]+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	agent := filepath.Join(dir, "agent-browser")
	if err := os.WriteFile(agent, []byte(toolFakeAgent), 0o755); err != nil {
		t.Fatal(err)
	}
	// no obscura: every verb runs on the full engine
	m := browser.New(browser.Options{
		Dir: filepath.Join(dir, "data"), Run: filepath.Join(dir, "run"), Enabled: true, Idle: time.Hour,
		LookPath: func(name string) (string, error) {
			switch name {
			case "chromium":
				return chrome, nil
			case "agent-browser":
				return agent, nil
			case "nsenter":
				return exec.LookPath("nsenter")
			}
			return "", os.ErrNotExist
		},
		Bridge: []string{os.Args[0]},
	})
	t.Cleanup(m.Close)
	return m
}

// Oni's browser asks once per site and caller with the browser class and a
// key that names only the site, so a grant covers every verb there.
func TestBrowserAsksPerSite(t *testing.T) {
	m := newToolBrowser(t)
	asks := &browserAsks{}
	who := wire.Requester{Session: "s1", Harness: "omp", Pid: 7}
	env := Env{Authorizer: asks, Requester: who, Browser: m}
	ctx := context.Background()
	for _, argv := range [][]string{
		{"browser", "open", "https://Example.org/a"},
		{"browser", "get", "text"},
		{"browser", "open", "https://example.org:443/b"},
	} {
		if _, err := Execute(ctx, argv, env); err != nil {
			t.Fatalf("%q: %v", argv, err)
		}
	}
	got := asks.taken()
	if len(got) != 1 {
		t.Fatalf("asked %d times: %+v", len(got), got)
	}
	ask := got[0]
	if ask.Class != wire.ClassBrowser || ask.Subject != "example.org" || ask.Requester != who || !strings.Contains(ask.Title, "example.org") || ask.Key != browserSiteAsk("example.org").Key {
		t.Fatalf("ask %+v", ask)
	}
	other := Env{Authorizer: asks, Requester: wire.Requester{Session: "s2", Pid: 8}, Browser: m}
	if _, err := Execute(ctx, []string{"browser", "snapshot", "-i"}, other); err != nil {
		t.Fatal(err)
	}
	if n := len(asks.taken()); n != 2 {
		t.Fatalf("another session was not asked: %d", n)
	}
	refused := Env{Authorizer: &browserAsks{err: wire.NewError(wire.CodeDenied, "no")}, Requester: wire.Requester{Session: "s3"}, Browser: m}
	if _, err := Execute(ctx, []string{"browser", "open", "https://refused.test/"}, refused); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("refused site: %v", err)
	}
	if _, err := Execute(ctx, []string{"browser", "open", "https://refused.test/"}, Env{Requester: who, Browser: m}); wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("without an authorizer: %v", err)
	}
}

func TestBrowserVerbsNeedOnisBrowser(t *testing.T) {
	if _, err := Execute(context.Background(), []string{"browser", "open", "https://example.org/"}, Env{Authorizer: &browserAsks{}}); wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("no manager: %v", err)
	}
	m := browser.New(browser.Options{Dir: t.TempDir(), Run: t.TempDir()})
	defer m.Close()
	if _, err := Execute(context.Background(), []string{"browser", "snapshot"}, Env{Authorizer: &browserAsks{}, Browser: m}); err == nil || !strings.HasPrefix(err.Error(), "Browser use is off.") {
		t.Fatalf("browser use off: %v", err)
	}
}

// show opens the person's browser and asks for that exact request.
func TestBrowserShowAsksForTheExactRequest(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "args")
	t.Setenv("PATH", bin)
	t.Setenv("TOOL_TEST_LOG", log)
	if err := os.WriteFile(filepath.Join(bin, "xdg-open"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TOOL_TEST_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	asks := &browserAsks{}
	url := "https://example.org/a?q=one;touch-pwned"
	if _, err := Execute(context.Background(), []string{"browser", "show", url}, Env{Authorizer: asks}); err != nil {
		t.Fatal(err)
	}
	got := asks.taken()
	if len(got) != 1 || got[0].Class != wire.ClassBrowser || got[0].Subject != "ryoni tool browser show 'https://example.org/a?q=one;touch-pwned'" {
		t.Fatalf("asks %+v", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(log)
		if string(b) == url+"\n" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("xdg-open got %q", b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	denied := &browserAsks{err: wire.NewError(wire.CodeDenied, "no")}
	os.Remove(log)
	if _, err := Execute(context.Background(), []string{"browser", "show", "https://example.org/"}, Env{Authorizer: denied}); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("denied: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(log); err == nil {
		t.Fatal("a refused show opened the browser")
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "https://user@example.org/"} {
		if _, err := Execute(context.Background(), []string{"browser", "show", bad}, Env{Authorizer: asks}); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
