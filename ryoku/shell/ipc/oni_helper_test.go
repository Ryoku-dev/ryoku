package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	wm "ryoku-wm"
)

// oniHelperFake puts a fake ryoni on PATH. `helper run` saves its input and
// answers as the file "mode" says: ok streams an answer, fail exits with a
// sentence, error sends an error event, sleep waits to be killed.
type oniHelperFake struct {
	dir string
}

const oniHelperFakeScript = `#!/bin/sh
dir=$(dirname "$0")
printf '%s\n' "$*" >> "$dir/calls"
mode=$(cat "$dir/mode" 2>/dev/null)
case "$1 $2" in
"helper run")
	n=$(ls "$dir" | grep -c '^input-')
	cat > "$dir/input-$n"
	case "$mode" in
	fail) echo 'ryoni: The Gate is off. Turn it on in Ryoni.' >&2; exit 1 ;;
	cancel) printf '{"run":"r%s","thread":"t1","kind":"start"}\n' "$n"; exit 3 ;;
	error) printf '{"run":"r%s","thread":"t1","kind":"start"}\n{"run":"r%s","thread":"t1","kind":"error","error":"No model can answer now","code":"no_model"}\n' "$n" "$n"; exit 1 ;;
	sleep) printf '{"run":"r%s","thread":"t1","kind":"start"}\n' "$n"; echo $$ > "$dir/started"; exec /bin/sleep 30 ;;
	approval) printf '{"run":"r%s","thread":"t1","kind":"start"}\n{"run":"r%s","thread":"t1","kind":"approval","text":"0123456789abcdef0123456789abcdef"}\n' "$n" "$n"; : > "$dir/started"; exec /bin/sleep 30 ;;
	esac
	printf '{"run":"r%s","thread":"t1","kind":"start","model":"m1"}\n' "$n"
	printf '{"run":"r%s","thread":"t1","kind":"delta","text":"Hello "}\n' "$n"
	printf '{"run":"r%s","thread":"t1","kind":"delta","text":"there"}\n' "$n"
	printf '{"run":"r%s","thread":"t1","kind":"done","text":"Hello there","model":"m1","provider":"p1","modelName":"Model One","providerName":"Provider One","tokens":7}\n' "$n"
	exit 0 ;;
"helper status") printf '{"on":true,"ready":false,"why":"The Gate is off","fix":"Turn on the Gate","fixAction":"gate.on","model":"Auto"}\n' ;;
"helper actions") printf '{"actions":[{"id":"explain","title":"Explain","mode":"read","kind":"builtin"}]}\n' ;;
"helper models") printf '[{"id":"","name":"Auto","group":"auto"}]\n' ;;
"helper continue") printf '{"chat":"c9"}\n' ;;
"helper keep") cat > "$dir/keep"; printf '{"id":"x1"}\n' ;;
"helper speak")
	cat > "$dir/speak"
	if [ "$mode" = sleep ]; then printf '{"run":"s1","kind":"start","voice":"piper:en"}\n'; : > "$dir/started"; exec /bin/sleep 30; fi
	printf '{"run":"s1","kind":"start","voice":"piper:en"}\n{"run":"s1","kind":"sentence","index":1,"start":6,"end":11}\n{"run":"s1","kind":"done"}\n' ;;
*) echo "ryoni: unknown $*" >&2; exit 1 ;;
esac
`

func newOniHelperFake(t *testing.T) *oniHelperFake {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ryoni"), []byte(oniHelperFakeScript), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return &oniHelperFake{dir: dir}
}

func (f *oniHelperFake) mode(t *testing.T, mode string) {
	t.Helper()
	_ = os.Remove(filepath.Join(f.dir, "started"))
	if err := os.WriteFile(filepath.Join(f.dir, "mode"), []byte(mode), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *oniHelperFake) calls() string {
	b, _ := os.ReadFile(filepath.Join(f.dir, "calls"))
	return string(b)
}

func (f *oniHelperFake) input(t *testing.T, n int) oniHelperRunArgs {
	t.Helper()
	var args oniHelperRunArgs
	path := filepath.Join(f.dir, "input-"+string(rune('0'+n)))
	busWaitFor(t, "run input "+path, func() bool {
		b, err := os.ReadFile(path)
		return err == nil && json.Unmarshal(b, &args) == nil
	})
	return args
}

// newOniHelperTest is a daemon with Oni and the helper on, the selection
// readers and the pointer replaced.
func newOniHelperTest(t *testing.T, helperOn bool) (*daemon, *oniHelper) {
	t.Helper()
	h := &oniHelper{
		now:         time.Now,
		locate:      func() (oniHelperAnchor, float64, bool) { return oniHelperAnchor{}, 0, false },
		scaleOf:     func(string) float64 { return 1 },
		focused:     func() oniHelperWindow { return oniHelperWindow{App: "org.example.Editor", Pid: 4242, Output: "DP-1"} },
		readContext: func() (oniContext, error) { return oniContext{}, errOniContextUnavailable },
		readText:    func(bool) (string, error) { return "", errors.New("Copy some text, then open Oni") },
		replace:     func(*oniReplaceTarget, string) error { return errOniReplaceUnavailable },
		copyText:    func(string) error { return nil },
		peerAllowed: func(int) bool { return true },
		hostOwns:    func(int, int) bool { return true },
		openRyoni:   func(...string) error { return nil },
	}
	d := &daemon{oni: &oniService{run: oniRunBackend}, oniHelper: h}
	d.settings = newSettingsStore(filepath.Join(t.TempDir(), "shell.json"))
	d.settings.onChange = d.syncOni
	d.startOni()
	if err := d.settings.patch("oni", json.RawMessage(`{"on":true,"helper":{"on":`+map[bool]string{true: "true", false: "false"}[helperOn]+`}}`)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		h.configure(false, nil)
		h.bg.Wait()
	})
	return d, h
}

func oniHelperTopicFrame(t *testing.T, h *oniHelper) oniHelperFrame {
	t.Helper()
	h.topic.mu.Lock()
	body := append([]byte(nil), h.topic.last...)
	h.topic.mu.Unlock()
	var f oniHelperFrame
	if err := json.Unmarshal(body, &f); err != nil {
		t.Fatalf("frame %s: %v", body, err)
	}
	return f
}

func oniHelperWaitFrame(t *testing.T, h *oniHelper, what string, cond func(oniHelperFrame) bool) oniHelperFrame {
	t.Helper()
	var f oniHelperFrame
	busWaitFor(t, what, func() bool { f = oniHelperTopicFrame(t, h); return cond(f) })
	return f
}

func oniHelperCall(t *testing.T, d *daemon, method, args string) (any, error) {
	t.Helper()
	handler := d.callHandler("oni.helper." + method)
	if handler == nil {
		t.Fatalf("oni.helper.%s is not registered", method)
	}
	return handler(json.RawMessage(args))
}

func TestOniHelperOffDoesNothing(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, false)
	for _, method := range []string{"tap", "open", "summon", "pointer", "dismiss", "run", "followup", "regenerate", "cancel", "page",
		"continue", "keep", "saveAction", "removeAction", "pin", "setLanguage", "speak", "speakStop", "voices", "replace", "insert",
		"undo", "copy", "disable", "fix", "settings", "refresh"} {
		if _, err := oniHelperCall(t, d, method, `{"action":"explain","prompt":"x","text":"x"}`); !errors.Is(err, errOniHelperOff) {
			t.Fatalf("%s ran while Oni Helper is off: %v", method, err)
		}
	}
	reply, err := d.peerCallHandler("oni.helper.browser")(77, json.RawMessage(`{"host":"firefox-77","msg":{"type":"selection","text":"x"}}`))
	if body, _ := json.Marshal(reply); err != nil || string(body) != `{"off":true}` {
		t.Fatalf("browser while off: %s %v", body, err)
	}
	h.topic.mu.Lock()
	last := string(h.topic.last)
	h.topic.mu.Unlock()
	if last != `{"on":false}` {
		t.Fatalf("off frame: %s", last)
	}
	if calls := fake.calls(); calls != "" {
		t.Fatalf("ryoni ran while off: %q", calls)
	}
}

func TestOniHelperSwitchOffStopsRun(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.readContext = func() (oniContext, error) { return oniContext{Text: "some text", Source: "selection"}, nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	fake.mode(t, "sleep")
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain"}`); err != nil {
		t.Fatal(err)
	}
	busWaitFor(t, "run started", func() bool { _, err := os.Stat(filepath.Join(fake.dir, "started")); return err == nil })
	if err := d.settings.patch("oni.helper.on", json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(fake.dir, "started"))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	if pid <= 0 {
		t.Fatalf("run pid %q", raw)
	}
	busWaitFor(t, "run process stopped", func() bool { return !pidAlive(pid) })
	if f := oniHelperTopicFrame(t, h); f.On || len(f.Pages) != 0 {
		t.Fatalf("frame after off: %+v", f)
	}
	if _, err := oniHelperCall(t, d, "tap", `{}`); !errors.Is(err, errOniHelperOff) {
		t.Fatalf("tap after off: %v", err)
	}
}

func TestOniHelperTripleTapTiming(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	var clockMu sync.Mutex
	clock := time.Unix(1000, 0)
	h.mu.Lock()
	h.now = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return clock }
	h.mu.Unlock()
	tap := func(after time.Duration) int {
		clockMu.Lock()
		clock = clock.Add(after)
		clockMu.Unlock()
		value, err := oniHelperCall(t, d, "tap", `{}`)
		if err != nil {
			t.Fatal(err)
		}
		return value.(map[string]int)["count"]
	}
	// A pause longer than 300 ms starts the count again.
	if got := []int{tap(0), tap(400 * time.Millisecond), tap(250 * time.Millisecond)}; got[0] != 1 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("counts %v", got)
	}
	if f := oniHelperTopicFrame(t, h); f.Surface != "none" {
		t.Fatalf("opened on two taps: %s", f.Surface)
	}
	if got := tap(300 * time.Millisecond); got != 3 {
		t.Fatalf("third tap counted %d", got)
	}
	f := oniHelperTopicFrame(t, h)
	if f.Surface != "composer" || !f.Keyboard || f.Seq != 1 || f.Anchor.Kind != "probe" || f.Anchor.Output != "DP-1" {
		t.Fatalf("summon frame: %+v", f)
	}
	if got := tap(100 * time.Millisecond); got != 1 {
		t.Fatalf("count after summon: %d", got)
	}
}

func TestOniHelperOpenReadsSelectionInOrder(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	target := &oniReplaceTarget{original: "hello world", start: 6, end: 11, selected: true}
	h.readContext = func() (oniContext, error) {
		return oniContext{Text: "world", Source: "selection", target: target}, nil
	}
	h.locate = func() (oniHelperAnchor, float64, bool) {
		return oniHelperAnchor{Output: "DP-2", X: 30, Y: 40, Kind: "pointer"}, 1, true
	}
	if _, err := oniHelperCall(t, d, "open", `{}`); err != nil {
		t.Fatal(err)
	}
	f := oniHelperTopicFrame(t, h)
	if f.Surface != "pill" || f.Selection.Source != "atspi" || f.Selection.Mode != "write" || !f.Selection.Replace || f.Selection.Text != "world" ||
		f.Selection.App != "org.example.Editor" || f.Anchor != (oniHelperAnchor{Output: "DP-2", X: 30, Y: 40, Kind: "pointer"}) {
		t.Fatalf("AT-SPI open: %+v", f)
	}

	// Nothing through AT-SPI: the PRIMARY selection, read only.
	h.readContext = func() (oniContext, error) { return oniContext{}, errOniContextUnavailable }
	h.readText = func(primary bool) (string, error) {
		if primary {
			return "highlighted", nil
		}
		return "copied", nil
	}
	if _, err := oniHelperCall(t, d, "open", `{}`); err != nil {
		t.Fatal(err)
	}
	f = oniHelperTopicFrame(t, h)
	if f.Surface != "pill" || f.Selection.Source != "primary" || f.Selection.Replace || f.Selection.Text != "highlighted" || f.Seq != 2 {
		t.Fatalf("PRIMARY open: %+v", f)
	}

	// Nothing selected anywhere: the composer, with the copied text as a chip.
	h.readText = func(primary bool) (string, error) {
		if primary {
			return "", errors.New("Copy some text, then open Oni")
		}
		return strings.Repeat("é", 3000), nil
	}
	if _, err := oniHelperCall(t, d, "open", `{}`); err != nil {
		t.Fatal(err)
	}
	f = oniHelperTopicFrame(t, h)
	if f.Surface != "composer" || f.Selection.Text != "" || len(f.Copied) > oniHelperCopiedMax || !strings.HasPrefix(f.Copied, "éé") {
		t.Fatalf("composer open: surface %s, copied %d bytes", f.Surface, len(f.Copied))
	}

	// A protected field is refused, never read through PRIMARY instead.
	h.readContext = func() (oniContext, error) { return oniContext{}, errOniProtectedField }
	if _, err := oniHelperCall(t, d, "open", `{}`); !errors.Is(err, errOniProtectedField) {
		t.Fatalf("protected field: %v", err)
	}
}

func TestOniHelperDisabledAppRefuses(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	if err := d.settings.patch("oni.helper.disabledApps", json.RawMessage(`["org.example.Editor"]`)); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "open", `{}`); !errors.Is(err, errOniHelperAppOff) {
		t.Fatalf("disabled app: %v", err)
	}
	if f := oniHelperTopicFrame(t, h); f.Surface != "none" {
		t.Fatalf("surface %s", f.Surface)
	}
}

func TestOniHelperRunStreamsAnswer(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.readContext = func() (oniContext, error) { return oniContext{Text: "Bonjour", Source: "selection"}, nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "run", `{"action":"translate","title":"Translate","language":"English"}`); err != nil {
		t.Fatal(err)
	}
	f := oniHelperWaitFrame(t, h, "answer done", func(f oniHelperFrame) bool { return len(f.Pages) == 1 && f.Pages[0].State == "done" })
	page := f.Pages[0]
	if page.Text != "Hello there" || page.Model != "m1" || page.Provider != "p1" || page.Tokens != 7 || page.Run != "r0" ||
		page.Title != "Translate" || f.Thread != "t1" || f.Surface != "window" {
		t.Fatalf("page: %+v (thread %q, surface %s)", page, f.Thread, f.Surface)
	}
	args := fake.input(t, 0)
	if args.Action != "translate" || args.Text != "Bonjour" || args.Language != "English" || args.Context.Source != "atspi" ||
		args.Context.Mode != "read" || args.Context.App != "org.example.Editor" || args.Thread != "" {
		t.Fatalf("run input: %+v", args)
	}

	// A follow-up and a regenerate are new pages in the same thread.
	if _, err := oniHelperCall(t, d, "followup", `{"prompt":"And in German?"}`); err != nil {
		t.Fatal(err)
	}
	oniHelperWaitFrame(t, h, "follow-up done", func(f oniHelperFrame) bool { return len(f.Pages) == 2 && f.Pages[1].State == "done" })
	if args := fake.input(t, 1); args.Thread != "t1" || args.Prompt != "And in German?" || args.Regenerate || args.Text != "" {
		t.Fatalf("follow-up input: %+v", args)
	}
	if _, err := oniHelperCall(t, d, "regenerate", `{"model":"p1/big"}`); err != nil {
		t.Fatal(err)
	}
	f = oniHelperWaitFrame(t, h, "regenerate done", func(f oniHelperFrame) bool { return len(f.Pages) == 3 && f.Pages[2].State == "done" })
	if args := fake.input(t, 2); args.Thread != "t1" || !args.Regenerate || args.Prompt != "And in German?" || args.Model != "p1/big" {
		t.Fatalf("regenerate input: %+v", args)
	}
	if f.Page != 2 {
		t.Fatalf("shown page %d", f.Page)
	}
	if _, err := oniHelperCall(t, d, "page", `{"index":0}`); err != nil || oniHelperTopicFrame(t, h).Page != 0 {
		t.Fatalf("pager: %v", err)
	}
	value, err := oniHelperCall(t, d, "continue", `{}`)
	if body, _ := json.Marshal(value); err != nil || string(body) != `{"chat":"c9"}` || !strings.Contains(fake.calls(), "helper continue r2") {
		t.Fatalf("continue: %s %v %q", body, err, fake.calls())
	}
}

// The window is a thread: a follow-up is the next turn, a regenerate and an
// edited question are other answers to the last turn, and an edit of the
// first question asks it again on the same selection.
func TestOniHelperThreadTurnsAndEdit(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.readContext = func() (oniContext, error) { return oniContext{Text: "Bonjour", Source: "selection"}, nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	done := func(n int) oniHelperFrame {
		t.Helper()
		return oniHelperWaitFrame(t, h, "page done", func(f oniHelperFrame) bool { return len(f.Pages) == n && f.Pages[n-1].State == "done" })
	}
	step := func(method, args string) {
		t.Helper()
		if _, err := oniHelperCall(t, d, method, args); err != nil {
			t.Fatalf("%s %s: %v", method, args, err)
		}
	}
	step("run", `{"action":"ask","prompt":"Why?"}`)
	f := done(1)
	if p := f.Pages[0]; p.Turn != 0 || p.ModelName != "Model One" || p.ProviderName != "Provider One" || p.Model != "m1" {
		t.Fatalf("first page: %+v", p)
	}
	step("followup", `{"prompt":"And then?"}`)
	done(2)
	step("regenerate", `{"model":"p1/big"}`)
	done(3)
	step("followup", `{"prompt":"And after that?","edit":true}`)
	f = done(4)
	if turns := [4]int{f.Pages[0].Turn, f.Pages[1].Turn, f.Pages[2].Turn, f.Pages[3].Turn}; turns != [4]int{0, 1, 1, 1} {
		t.Fatalf("turns %v", turns)
	}
	if a := fake.input(t, 2); !a.Regenerate || a.Prompt != "And then?" || a.Edit {
		t.Fatalf("regenerate input: %+v", a)
	}
	if a := fake.input(t, 3); !a.Edit || a.Regenerate || a.Prompt != "And after that?" || a.Thread != "t1" || f.Pages[3].Prompt != "And after that?" {
		t.Fatalf("edit input: %+v", a)
	}

	// The first question edited: asked again on the selection, a new thread,
	// the first answer kept beside it.
	step("run", `{"action":"ask","prompt":"First?"}`)
	done(1)
	step("followup", `{"prompt":"First, in other words?","edit":true}`)
	f = done(2)
	if a := fake.input(t, 5); a.Edit || a.Thread != "" || a.Text != "Bonjour" || a.Action != "ask" || a.Prompt != "First, in other words?" {
		t.Fatalf("first edit input: %+v", a)
	}
	if f.Pages[1].Turn != 0 || f.Thread != "t1" {
		t.Fatalf("first edit page: %+v", f.Pages[1])
	}

	// An action has no typed question to edit.
	step("run", `{"action":"explain"}`)
	done(1)
	if _, err := oniHelperCall(t, d, "followup", `{"prompt":"x","edit":true}`); err == nil {
		t.Fatal("an action's turn was edited")
	}

	// A quiet copy leaves the notice alone; a plain one says Copied.
	step("copy", `{"text":"sudo pacman -Syu","quiet":true}`)
	if n := oniHelperTopicFrame(t, h).Notice; n != "" {
		t.Fatalf("quiet copy noticed %q", n)
	}
	step("copy", `{}`)
	if n := oniHelperTopicFrame(t, h).Notice; n != "Copied" {
		t.Fatalf("copy notice %q", n)
	}
}

func TestOniHelperRunFailures(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.readContext = func() (oniContext, error) { return oniContext{Text: "text", Source: "selection"}, nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}

	fake.mode(t, "fail")
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain"}`); err != nil {
		t.Fatal(err)
	}
	f := oniHelperWaitFrame(t, h, "failed page with its fix", func(f oniHelperFrame) bool {
		return len(f.Pages) == 1 && f.Pages[0].State == "error" && f.Pages[0].FixAction != ""
	})
	if f.Pages[0].Error != "The Gate is off. Turn it on in Ryoni." || f.Pages[0].FixAction != "gate.on" || f.Status.Why != "The Gate is off" {
		t.Fatalf("failed page: %+v status %+v", f.Pages[0], f.Status)
	}

	fake.mode(t, "error")
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain"}`); err != nil {
		t.Fatal(err)
	}
	f = oniHelperWaitFrame(t, h, "error event", func(f oniHelperFrame) bool { return len(f.Pages) == 1 && f.Pages[0].State == "error" })
	if f.Pages[0].Error != "No model can answer now" || f.Pages[0].Code != "no_model" {
		t.Fatalf("error page: %+v", f.Pages[0])
	}

	fake.mode(t, "cancel")
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain"}`); err != nil {
		t.Fatal(err)
	}
	oniHelperWaitFrame(t, h, "exit 3 reads as cancelled", func(f oniHelperFrame) bool { return len(f.Pages) == 1 && f.Pages[0].State == "cancelled" })

	fake.mode(t, "sleep")
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain"}`); err != nil {
		t.Fatal(err)
	}
	busWaitFor(t, "run started", func() bool { _, err := os.Stat(filepath.Join(fake.dir, "started")); return err == nil })
	if _, err := oniHelperCall(t, d, "cancel", `{}`); err != nil {
		t.Fatal(err)
	}
	f = oniHelperTopicFrame(t, h)
	if f.Pages[0].State != "cancelled" {
		t.Fatalf("cancelled page: %+v", f.Pages[0])
	}
	if _, err := oniHelperCall(t, d, "copy", `{}`); !errors.Is(err, errOniHelperNoAnswer) {
		t.Fatalf("copy of a cancelled page: %v", err)
	}
}

func TestOniHelperRunNeedsText(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	if err := h.summon(true); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain"}`); !errors.Is(err, errOniHelperNoText) {
		t.Fatalf("empty run: %v", err)
	}
	if _, err := oniHelperCall(t, d, "run", `{"action":"explain","context":["camera"]}`); err == nil {
		t.Fatal("unknown context accepted")
	}
	h.mu.Lock()
	h.captureScreen = func(output string) (string, error) {
		if output != "DP-1" {
			return "", errors.New("wrong output " + output)
		}
		return "cGljdHVyZQ==", nil
	}
	h.mu.Unlock()
	if _, err := oniHelperCall(t, d, "run", `{"prompt":"What is on screen?","context":["screen"]}`); err != nil {
		t.Fatalf("screen chip: %v", err)
	}
}

func TestOniHelperScreenChipSendsPicture(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.captureScreen = func(string) (string, error) { return "cGljdHVyZQ==", nil }
	h.readText = func(primary bool) (string, error) {
		if primary {
			return "", errors.New("none")
		}
		return "copied words", nil
	}
	if err := h.summon(true); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "run", `{"prompt":"Explain","context":["screen"],"copied":true}`); err != nil {
		t.Fatal(err)
	}
	args := fake.input(t, 0)
	if args.Action != "ask" || args.Text != "copied words" || len(args.Images) != 1 || args.Images[0].Data != "cGljdHVyZQ==" || args.Images[0].Mime != "image/png" {
		t.Fatalf("screen run: %+v", args)
	}
}

func TestOniHelperAtspiReplaceAndUndo(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	target := &oniReplaceTarget{original: "hello world", start: 6, end: 11, selected: true, window: "w1", pid: 4242}
	h.readContext = func() (oniContext, error) { return oniContext{Text: "world", Source: "selection", target: target}, nil }
	type write struct {
		target oniReplaceTarget
		text   string
	}
	var mu sync.Mutex
	var writes []write
	h.replace = func(t *oniReplaceTarget, text string) error {
		mu.Lock()
		defer mu.Unlock()
		writes = append(writes, write{*t, text})
		return nil
	}
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "replace", `{}`); !errors.Is(err, errOniHelperNoAnswer) {
		t.Fatalf("replace before an answer: %v", err)
	}
	if _, err := oniHelperCall(t, d, "run", `{"action":"improve"}`); err != nil {
		t.Fatal(err)
	}
	oniHelperWaitFrame(t, h, "answer", func(f oniHelperFrame) bool { return len(f.Pages) == 1 && f.Pages[0].State == "done" })
	if _, err := oniHelperCall(t, d, "replace", `{}`); err != nil {
		t.Fatal(err)
	}
	f := oniHelperTopicFrame(t, h)
	if !f.Undo || f.Notice != "Replaced" {
		t.Fatalf("after replace: undo %t notice %q", f.Undo, f.Notice)
	}
	if _, err := oniHelperCall(t, d, "replace", `{}`); !errors.Is(err, errOniReplaceUnavailable) {
		t.Fatalf("second replace on a used target: %v", err)
	}
	if _, err := oniHelperCall(t, d, "undo", `{}`); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(writes) != 2 || writes[0].text != "Hello there" || writes[0].target.original != "hello world" {
		t.Fatalf("writes: %+v", writes)
	}
	undo := writes[1]
	if undo.text != "hello world" || undo.target.original != "hello Hello there" || undo.target.selected ||
		undo.target.start != 0 || undo.target.end != int32(len([]rune("hello Hello there"))) || undo.target.pid != 4242 || undo.target.window != "w1" {
		t.Fatalf("undo write: %+v", undo)
	}
	if f := oniHelperTopicFrame(t, h); f.Undo || f.Notice != "Restored" {
		t.Fatalf("after undo: %+v", f)
	}
}

func TestOniHelperPrimarySelectionCannotReplace(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.readText = func(primary bool) (string, error) { return "highlighted", nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "replace", `{"text":"new"}`); !errors.Is(err, errOniReplaceUnavailable) {
		t.Fatalf("replace into PRIMARY: %v", err)
	}
	var copied string
	h.mu.Lock()
	h.copyText = func(text string) error { copied = text; return nil }
	h.mu.Unlock()
	if _, err := oniHelperCall(t, d, "copy", `{"text":"new"}`); err != nil || copied != "new" {
		t.Fatalf("copy: %v %q", err, copied)
	}
	seq := oniHelperTopicFrame(t, h).NoticeSeq
	if _, err := oniHelperCall(t, d, "copy", `{"text":"new"}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); f.Notice != "Copied" || f.NoticeSeq != seq+1 {
		t.Fatalf("second copy: %q %d (was %d)", f.Notice, f.NoticeSeq, seq)
	}
}

func TestOniHelperSpeakRelaysReading(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	if _, err := oniHelperCall(t, d, "speak", `{}`); !errors.Is(err, errOniHelperNoAnswer) {
		t.Fatalf("speak without text: %v", err)
	}
	if _, err := oniHelperCall(t, d, "speak", `{"text":"Hello world","speed":1.5}`); err != nil {
		t.Fatal(err)
	}
	f := oniHelperWaitFrame(t, h, "reading done", func(f oniHelperFrame) bool { return f.Speak.State == "done" })
	if f.Speak.Run != "s1" || f.Speak.Index != 1 || f.Speak.Start != 6 || f.Speak.End != 11 || f.Speak.Voice != "piper:en" || f.Speak.Speed != 1.5 {
		t.Fatalf("speak: %+v", f.Speak)
	}
	var sent struct {
		Text  string  `json:"text"`
		Speed float64 `json:"speed"`
	}
	b, _ := os.ReadFile(filepath.Join(fake.dir, "speak"))
	if json.Unmarshal(b, &sent) != nil || sent.Text != "Hello world" || sent.Speed != 1.5 {
		t.Fatalf("speak input %s", b)
	}
	fake.mode(t, "sleep")
	if _, err := oniHelperCall(t, d, "speak", `{"text":"Long text"}`); err != nil {
		t.Fatal(err)
	}
	busWaitFor(t, "reading started", func() bool { _, err := os.Stat(filepath.Join(fake.dir, "started")); return err == nil })
	if _, err := oniHelperCall(t, d, "speakStop", `{}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); f.Speak.State != "done" {
		t.Fatalf("after stop: %+v", f.Speak)
	}
}

func TestOniHelperPinsLanguagesAndDisable(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	f := oniHelperTopicFrame(t, h)
	if strings.Join(f.Pins.Read, ",") != "translate,explain,summarize" || strings.Join(f.Pins.Write, ",") != "improve,grammar,translate" {
		t.Fatalf("default pins: %+v", f.Pins)
	}
	if _, err := oniHelperCall(t, d, "pin", `{"id":"answer","mode":"read","on":true}`); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "pin", `{"id":"translate","mode":"read","on":false}`); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(oniHelperTopicFrame(t, h).Pins.Read, ","); got != "explain,summarize,answer" {
		t.Fatalf("pins after edit: %s", got)
	}
	if err := d.settings.patch("oni.helper.pins.write", json.RawMessage(`["grammar"]`)); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "pin", `{"id":"grammar","mode":"write","on":false}`); err == nil {
		t.Fatal("removed the last pin")
	}
	for _, language := range []string{"German", "French", "German", "Japanese", "Korean", "Thai", "Hindi"} {
		if _, err := oniHelperCall(t, d, "setLanguage", `{"language":"`+language+`"}`); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(oniHelperTopicFrame(t, h).Languages, ","); got != "Hindi,Thai,Korean,Japanese,German" {
		t.Fatalf("languages: %s", got)
	}

	h.readContext = func() (oniContext, error) { return oniContext{Text: "x", Source: "selection"}, nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	if _, err := oniHelperCall(t, d, "disable", `{"scope":"site"}`); err == nil {
		t.Fatal("site off outside a browser")
	}
	if _, err := oniHelperCall(t, d, "disable", `{"scope":"app"}`); err != nil {
		t.Fatal(err)
	}
	if got := d.settings.stringsAt("oni.helper.disabledApps"); strings.Join(got, ",") != "org.example.Editor" {
		t.Fatalf("disabled apps: %v", got)
	}
	if f := oniHelperTopicFrame(t, h); f.Surface != "none" {
		t.Fatalf("surface after app off: %s", f.Surface)
	}
	if _, err := oniHelperCall(t, d, "disable", `{"scope":"everywhere"}`); err != nil {
		t.Fatal(err)
	}
	if d.settings.boolAt("oni.helper.on") || d.settings.boolAt("oni.on") != true {
		t.Fatal("everywhere did not turn only the helper off")
	}
	if _, err := oniHelperCall(t, d, "open", `{}`); !errors.Is(err, errOniHelperOff) {
		t.Fatalf("open after off everywhere: %v", err)
	}
}

func TestOniHelperFixOpensRyoniPage(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	var opened []string
	h.mu.Lock()
	h.openRyoni = func(args ...string) error { opened = append(opened, strings.Join(args, " ")); return nil }
	h.mu.Unlock()
	for _, action := range []string{"gate.on", "helper.model", "kura.unlock"} {
		if _, err := oniHelperCall(t, d, "fix", `{"action":"`+action+`"}`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := oniHelperCall(t, d, "fix", `{"action":"rm -rf"}`); err == nil {
		t.Fatal("unknown fix accepted")
	}
	if _, err := oniHelperCall(t, d, "settings", `{}`); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(opened, "|"); got != "models|helper|kura|helper" {
		t.Fatalf("opened %s", got)
	}
}

func TestOniHelperKeepAndMenu(t *testing.T) {
	fake := newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	h.readContext = func() (oniContext, error) { return oniContext{Text: "keep me", Source: "selection"}, nil }
	if err := h.open(); err != nil {
		t.Fatal(err)
	}
	f := oniHelperWaitFrame(t, h, "menu loaded", func(f oniHelperFrame) bool {
		return strings.Contains(string(f.Actions), "explain") && strings.Contains(string(f.Models), "Auto")
	})
	if !strings.Contains(string(f.Actions), `"explain"`) || !strings.Contains(string(f.Models), `"Auto"`) || f.Status.Model != "Auto" {
		t.Fatalf("menu: %s %s %+v", f.Actions, f.Models, f.Status)
	}
	if _, err := oniHelperCall(t, d, "keep", `{}`); err != nil {
		t.Fatal(err)
	}
	var kept struct {
		Text   string `json:"text"`
		Source struct {
			App string `json:"app"`
		} `json:"source"`
	}
	b, _ := os.ReadFile(filepath.Join(fake.dir, "keep"))
	if json.Unmarshal(b, &kept) != nil || kept.Text != "keep me" || kept.Source.App != "org.example.Editor" {
		t.Fatalf("kept %s", b)
	}
	if f := oniHelperTopicFrame(t, h); f.Notice != "Kept in Ryoni" {
		t.Fatalf("notice %q", f.Notice)
	}
}

func TestOniHelperExtentsAnchor(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	d.wmMu.Lock()
	d.wmOutputs = []wm.Output{{Name: "DP-1", X: 1920, Y: 0, Width: 2560, Height: 1440, Scale: 1}}
	d.wmMu.Unlock()
	ext := &oniTextExtents{window: oniHelperRect{X: 10, Y: 20, W: 50, H: 15}}
	ext.screen = ext.window
	placed := oniHelperWindow{Output: "DP-1", X: 2000, Y: 100, Placed: true}
	got := h.extentsAnchor(placed, ext)
	if got.Kind != "selection" || got.Rect == nil || *got.Rect != (oniHelperRect{X: 90, Y: 120, W: 50, H: 15}) || got.X != 115 || got.Y != 135 {
		t.Fatalf("placed window: %+v %+v", got, got.Rect)
	}
	// The toolkit knows its place: screen differs from window.
	ext.screen = oniHelperRect{X: 2500, Y: 700, W: 50, H: 15}
	if got := h.extentsAnchor(oniHelperWindow{Output: "DP-1"}, ext); got.Rect == nil || got.Rect.X != 580 || got.Rect.Y != 700 {
		t.Fatalf("screen extents: %+v", got.Rect)
	}
	// Window-relative box in a window with no known place: the pointer, never a guess.
	ext.screen = ext.window
	if got := h.extentsAnchor(oniHelperWindow{Output: "DP-1"}, ext); got.Rect != nil || got.Kind != "probe" {
		t.Fatalf("unplaced window: %+v", got)
	}
}

func TestOniHelperSetModel(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	if _, err := oniHelperCall(t, d, "setModel", `{"model":"p1/fast"}`); err != nil {
		t.Fatal(err)
	}
	if f := oniHelperTopicFrame(t, h); f.Model != "p1/fast" {
		t.Fatalf("model %q", f.Model)
	}
	if _, err := oniHelperCall(t, d, "setModel", `{"model":""}`); err != nil || oniHelperTopicFrame(t, h).Model != "" {
		t.Fatalf("auto: %v", err)
	}
}

func TestOniHelperRegionOpensComposerAtTheCut(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	// A selection elsewhere must not be quoted: the cut is the subject.
	h.readContext = func() (oniContext, error) { return oniContext{Text: "quoted", Source: "selection"}, nil }
	h.readText = func(bool) (string, error) { return "copied", nil }
	if _, err := oniHelperCall(t, d, "region", `{"output":"DP-2","x":100,"y":200,"w":300,"h":120}`); err != nil {
		t.Fatal(err)
	}
	f := oniHelperTopicFrame(t, h)
	want := oniHelperAnchor{Output: "DP-2", X: 250, Y: 320, Rect: &oniHelperRect{X: 100, Y: 200, W: 300, H: 120}, Kind: "selection"}
	if f.Surface != "composer" || !f.Keyboard || f.Seq != 1 || f.Selection.Text != "" || f.Selection.App != "org.example.Editor" ||
		f.Anchor.Output != want.Output || f.Anchor.X != want.X || f.Anchor.Y != want.Y || f.Anchor.Kind != want.Kind ||
		f.Anchor.Rect == nil || *f.Anchor.Rect != *want.Rect || f.Copied != "copied" {
		t.Fatalf("region frame: %+v", f)
	}
}

func TestOniHelperRegionRefusesBadGeometry(t *testing.T) {
	newOniHelperFake(t)
	d, h := newOniHelperTest(t, true)
	for _, args := range []string{
		`{"output":"","x":0,"y":0,"w":10,"h":10}`,
		`{"output":"DP-1","x":-1,"y":0,"w":10,"h":10}`,
		`{"output":"DP-1","x":0,"y":0,"w":0,"h":10}`,
		`{"output":"DP-1","x":0,"y":0,"w":10,"h":99999}`,
		`nope`,
	} {
		if _, err := oniHelperCall(t, d, "region", args); err == nil {
			t.Fatalf("accepted %s", args)
		}
	}
	if f := oniHelperTopicFrame(t, h); f.Surface != "none" || f.Seq != 0 {
		t.Fatalf("a refused region opened something: %+v", f)
	}
}
