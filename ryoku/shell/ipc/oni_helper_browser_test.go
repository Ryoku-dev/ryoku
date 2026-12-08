package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func oniHelperBrowser(t *testing.T, d *daemon, peer int, args string) (any, error) {
	t.Helper()
	return d.peerCallHandler("oni.helper.browser")(peer, json.RawMessage(args))
}

// oniHelperOutbound collects what the daemon sends to browser tabs.
func oniHelperOutbound(t *testing.T, h *oniHelper) func() map[string]any {
	t.Helper()
	sub := h.outbound.subscribe()
	t.Cleanup(func() { h.outbound.unsubscribe(sub) })
	return func() map[string]any {
		t.Helper()
		select {
		case frame := <-sub.frames:
			var event map[string]any
			if err := json.Unmarshal(frame, &event); err != nil {
				t.Fatal(err)
			}
			return event
		case <-time.After(2 * time.Second):
			t.Fatal("no event for the browser")
			return nil
		}
	}
}

func TestOniHelperBrowserCallerChecks(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	msg := `"msg":{"type":"hello"}`
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-78",`+msg+`}`); err == nil {
		t.Fatal("host named another pid")
	}
	if _, err := oniHelperBrowser(t, d, 0, `{"host":"firefox-0",`+msg+`}`); err == nil {
		t.Fatal("unknown caller accepted")
	}
	h.mu.Lock()
	h.peerAllowed = func(int) bool { return false }
	h.mu.Unlock()
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77",`+msg+`}`); err == nil {
		t.Fatal("caller that is not the shell's browser host accepted")
	}
	h.mu.Lock()
	h.peerAllowed = func(int) bool { return true }
	h.mu.Unlock()
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77",`+msg+`}`); err != nil {
		t.Fatal(err)
	}
	if !oniHelperPeerIsShell(os.Getpid()) || oniHelperPeerIsShell(1) {
		t.Fatal("executable identity check")
	}
	if _, err := d.callHandler("oni.helper.browser")(json.RawMessage(`{"host":"firefox-77",` + msg + `}`)); err == nil {
		t.Fatal("browser call served without a kernel-checked caller")
	}
}

func TestOniHelperBrowserSelectionPlacesPill(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.locate = func() (oniHelperAnchor, float64, bool) {
		return oniHelperAnchor{Output: "DP-1", X: 500, Y: 300, Kind: "pointer"}, 1.25, true
	}
	// dpr 2.5 on a 1.25 output: 2 logical px per CSS px.
	sel := `{"host":"firefox-77","browser":"firefox","msg":{"type":"selection","tab":3,"frame":0,"text":"Bonjour","rect":{"x":100,"y":200,"w":80,"h":20},"point":{"x":180,"y":220},"dpr":2.5,"zoom":2,"mode":"read","editable":false,"url":"https://example.org/page","title":"Page"}}`
	if _, err := oniHelperBrowser(t, d, 77, sel); err != nil {
		t.Fatal(err)
	}
	f := oniHelperTopicFrame(t, h)
	want := oniHelperAnchor{Output: "DP-1", X: 500, Y: 300, Rect: &oniHelperRect{X: 340, Y: 260, W: 160, H: 40}, Kind: "selection"}
	if f.Surface != "pill" || f.Keyboard || f.Selection.Source != "browser" || f.Selection.Host != "example.org" || f.Selection.Text != "Bonjour" ||
		f.Anchor.Rect == nil || *f.Anchor.Rect != *want.Rect || f.Anchor.Kind != "selection" || f.Anchor.Up {
		t.Fatalf("pill frame: %+v rect %+v", f, f.Anchor.Rect)
	}

	// The tab clears its selection: the pill goes.
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77","msg":{"type":"clear","tab":4}}`); err != nil {
		t.Fatal(err)
	}
	if oniHelperTopicFrame(t, h).Surface != "pill" {
		t.Fatal("another tab's clear hid the pill")
	}
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77","msg":{"type":"clear","tab":3}}`); err != nil {
		t.Fatal(err)
	}
	if oniHelperTopicFrame(t, h).Surface != "none" {
		t.Fatal("pill stayed after its selection cleared")
	}

	// A site turned off from the extension's popup is written to settings,
	// and its selections are dropped from then on.
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77","msg":{"type":"site","origin":"https://Example.org","off":true}}`); err != nil {
		t.Fatal(err)
	}
	if got := d.settings.stringsAt("oni.helper.disabledSites"); strings.Join(got, ",") != "example.org" {
		t.Fatalf("disabled sites %v", got)
	}
	seq := oniHelperTopicFrame(t, h).Seq
	if _, err := oniHelperBrowser(t, d, 77, sel); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); f.Seq != seq || f.Surface != "none" {
		t.Fatalf("selection on an off site showed: %+v", f)
	}
}

func TestOniHelperBrowserProbeAnchor(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.scaleOf = func(output string) float64 {
		if output == "HDMI-A-1" {
			return 2
		}
		return 1
	}
	// The compositor cannot say where the pointer is: QML probes.
	sel := `{"host":"chromium-90","msg":{"type":"selection","tab":1,"text":"word","rect":{"x":10,"y":10,"w":40,"h":16},"point":{"x":50,"y":26},"dpr":2,"zoom":1,"mode":"write","editable":true,"url":"https://mail.example.com/x"}}`
	if _, err := oniHelperBrowser(t, d, 90, sel); err != nil {
		t.Fatal(err)
	}
	f := oniHelperTopicFrame(t, h)
	if f.Anchor.Kind != "probe" || f.Anchor.Rect != nil || f.Selection.Mode != "write" || !f.Selection.Replace {
		t.Fatalf("probe frame: %+v", f)
	}
	if _, err := oniHelperCall(t, d, "pointer", `{"output":"HDMI-A-1","x":800,"y":600}`); err != nil {
		t.Fatal(err)
	}
	f = oniHelperTopicFrame(t, h)
	if f.Anchor.Kind != "selection" || f.Anchor.Output != "HDMI-A-1" || f.Anchor.Rect == nil ||
		*f.Anchor.Rect != (oniHelperRect{X: 760, Y: 584, W: 40, H: 16}) {
		t.Fatalf("placed: %+v %+v", f.Anchor, f.Anchor.Rect)
	}
}

func TestOniHelperBrowserReplaceAndUndo(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.focused = func() oniHelperWindow { return oniHelperWindow{App: "firefox", Pid: 500, Output: "DP-1"} }
	next := oniHelperOutbound(t, h)
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77","msg":{"type":"selection","tab":5,"text":"teh cat","point":null,"mode":"write","editable":true,"url":"https://example.org/"}}`); err != nil {
		t.Fatal(err)
	}
	// Super+Shift+O on the browser reaches the tab's selection.
	if _, err := oniHelperCall(t, d, "open", `{}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); f.Selection.Source != "browser" || f.Surface != "pill" || !f.Keyboard {
		t.Fatalf("open on the browser: %+v", f.Selection)
	}
	if _, err := oniHelperCall(t, d, "run", `{"action":"grammar"}`); err != nil {
		t.Fatal(err)
	}
	oniHelperWaitFrame(t, h, "answer", func(f oniHelperFrame) bool { return len(f.Pages) == 1 && f.Pages[0].State == "done" })
	if _, err := oniHelperCall(t, d, "replace", `{}`); err != nil {
		t.Fatal(err)
	}
	event := next()
	msg := event["msg"].(map[string]any)
	if event["host"] != "firefox-77" || event["tab"].(float64) != 5 || msg["type"] != "replace" || msg["text"] != "Hello there" || msg["expect"] != "teh cat" {
		t.Fatalf("replace event: %v", event)
	}
	req := msg["req"].(float64)
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77","msg":{"type":"done","tab":5,"req":`+jsonNumber(req)+`,"op":"replace","ok":true}}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); !f.Undo || f.Notice != "Replaced" {
		t.Fatalf("after done: undo %t notice %q", f.Undo, f.Notice)
	}
	if _, err := oniHelperCall(t, d, "undo", `{}`); err != nil {
		t.Fatal(err)
	}
	event = next()
	msg = event["msg"].(map[string]any)
	if msg["type"] != "undo" || msg["text"] != "teh cat" || msg["expect"] != "Hello there" || event["tab"].(float64) != 5 {
		t.Fatalf("undo event: %v", event)
	}
	// A refused write-back says why.
	if _, err := oniHelperCall(t, d, "insert", `{"text":"more"}`); err != nil {
		t.Fatal(err)
	}
	msg = next()["msg"].(map[string]any)
	if msg["type"] != "insert" || msg["text"] != "more" {
		t.Fatalf("insert event: %v", msg)
	}
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77","msg":{"type":"done","tab":5,"req":`+jsonNumber(msg["req"].(float64))+`,"op":"insert","ok":false,"reason":"changed"}}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); !strings.Contains(f.Notice, "changed") {
		t.Fatalf("refusal notice %q", f.Notice)
	}
	// Dismiss tells the tab.
	if _, err := oniHelperCall(t, d, "dismiss", `{}`); err != nil {
		t.Fatal(err)
	}
	if msg := next()["msg"].(map[string]any); msg["type"] != "dismiss" {
		t.Fatalf("dismiss event: %v", msg)
	}
}

func jsonNumber(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestOniHelperBrowserReadOnlyCannotReplace(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	if _, err := oniHelperBrowser(t, d, 77, `{"host":"firefox-77","msg":{"type":"selection","tab":5,"text":"page text","mode":"read","editable":true,"url":"https://example.org/"}}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); f.Selection.Replace {
		t.Fatal("read selection offered Replace")
	}
	if _, err := oniHelperCall(t, d, "replace", `{"text":"x"}`); !errors.Is(err, errOniReplaceUnavailable) {
		t.Fatalf("replace into page text: %v", err)
	}
}

func TestOniHelperShowsItsApprovalOnly(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	board := d.oni.board
	h.readContext = func() (oniContext, error) { return oniContext{Text: "text", Source: "selection"}, nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	approvalFrame := func() (pending int, helper []string) {
		board.topic.mu.Lock()
		body := append([]byte(nil), board.topic.last...)
		board.topic.mu.Unlock()
		var frame struct {
			Pending []json.RawMessage `json:"pending"`
			Helper  []string          `json:"helper"`
		}
		if err := json.Unmarshal(body, &frame); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		return len(frame.Pending), frame.Helper
	}
	add := func(id string) {
		request := oniApprovalRequest{ID: id, Kind: oniKindTool, Title: "Run a command", Subject: "ls", Options: []string{"once", "deny"},
			Expires: time.Now().Add(time.Minute).Unix()}
		raw, _ := json.Marshal(request)
		board.add(nil, request, raw)
	}
	// Raised before the helper's run: the pop-up shows it.
	add("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if _, helper := approvalFrame(); len(helper) != 0 {
		t.Fatalf("claimed with no run: %v", helper)
	}
	fake.mode(t, "approval")
	time.Sleep(10 * time.Millisecond)
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain"}`); err != nil {
		t.Fatal(err)
	}
	// The run names its approval; it is on the board already.
	add("0123456789abcdef0123456789abcdef")
	f := oniHelperWaitFrame(t, h, "approval in the window", func(f oniHelperFrame) bool { return len(f.Approval) > 0 })
	if !strings.Contains(string(f.Approval), "0123456789abcdef0123456789abcdef") {
		t.Fatalf("helper approval %s", f.Approval)
	}
	if pending, helper := approvalFrame(); pending != 2 || len(helper) != 1 || helper[0] != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("board: %d pending, helper %v", pending, helper)
	}
	if _, err := oniHelperCall(t, d, "cancel", `{}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); len(f.Approval) != 0 && string(f.Approval) != "null" {
		t.Fatalf("approval kept after the run stopped: %s", f.Approval)
	}
	if _, helper := approvalFrame(); len(helper) != 0 {
		t.Fatalf("pop-up still skips after the run stopped: %v", helper)
	}
}
