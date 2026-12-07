package tools

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// fakeDesktop stands in for the accessibility helper, the window-manager
// seam and the input helpers. The helper answers each op from <op>.json,
// or <op>.<n>.json for its n-th call; every request and every input is
// logged.
type fakeDesktop struct {
	t   *testing.T
	dir string
}

const fakeHelper = `#!/bin/sh
req=$(/usr/bin/cat)
printf '%s\n' "$req" >> "$FAKE/requests"
op=$(printf '%s' "$req" | /usr/bin/sed -n 's/^{"op":"\([a-z_]*\)".*/\1/p')
n=$(/usr/bin/cat "$FAKE/count.$op" 2>/dev/null || echo 0)
n=$((n+1))
echo $n > "$FAKE/count.$op"
if [ -f "$FAKE/$op.$n.json" ]; then exec /usr/bin/cat "$FAKE/$op.$n.json"; fi
exec /usr/bin/cat "$FAKE/$op.json"
`

func newFakeDesktop(t *testing.T) *fakeDesktop {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	t.Setenv("FAKE", dir)
	t.Setenv("PATH", bin)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	toolTestFile(t, filepath.Join(bin, "python3"), fakeHelper, 0o755)
	toolTestFile(t, filepath.Join(bin, "ryoku"), "#!/bin/sh\nif [ \"$2\" = act ]; then printf '%s\\n' \"$*\" >> \"$FAKE/wm-act\"; exit 0; fi\nexec /usr/bin/cat \"$FAKE/wm-$2.json\"\n", 0o755)
	for _, name := range []string{"onid-pointer", "onid-keyboard"} {
		toolTestFile(t, filepath.Join(bin, name), "#!/bin/sh\nprintf '"+name+" %s\\n' \"$*\" >> \"$FAKE/input\"\nif [ \"$1\" = type ]; then /usr/bin/cat >> \"$FAKE/typed\"; fi\n", 0o755)
	}
	t.Cleanup(func() {
		desktopSnapshots = newSnapStore()
		if err := CleanupCaptures(); err != nil {
			t.Error(err)
		}
	})
	desktopSnapshots = newSnapStore()
	f := &fakeDesktop{t: t, dir: dir}
	f.wm(true, true, wmWindow{ID: "7", Title: "Editor", Pid: 4242, FocusOrder: 0, X: 100, Y: 50, Width: 400, Height: 300})
	return f
}

func (f *fakeDesktop) reply(name string, v any) {
	f.t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		f.t.Fatal(err)
	}
	var m map[string]any
	if json.Unmarshal(data, &m) == nil {
		m["ok"] = true
		data, _ = json.Marshal(m)
	}
	toolTestFile(f.t, filepath.Join(f.dir, name+".json"), string(data), 0o644)
}

func (f *fakeDesktop) wm(geometry, focusHistory bool, windows ...wmWindow) {
	f.t.Helper()
	st := map[string]any{"outputs": []wmOutput{{Name: "left", X: -1920, Y: 0, Width: 1920, Height: 1080}, {Name: "main", X: 0, Y: 0, Width: 1600, Height: 1000}}, "windows": windows}
	data, _ := json.Marshal(st)
	toolTestFile(f.t, filepath.Join(f.dir, "wm-state.json"), string(data), 0o644)
	var supports []string
	if geometry {
		supports = append(supports, "windowGeometry")
	}
	if focusHistory {
		supports = append(supports, "focusHistory")
	}
	data, _ = json.Marshal(map[string]any{"supports": supports})
	toolTestFile(f.t, filepath.Join(f.dir, "wm-caps.json"), string(data), 0o644)
}

func (f *fakeDesktop) read(name string) string {
	data, _ := os.ReadFile(filepath.Join(f.dir, name))
	return string(data)
}

func (f *fakeDesktop) requests() []map[string]any {
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(f.read("requests")), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

func editorWindow(active bool) helperWindow {
	return helperWindow{Index: 0, Role: "frame", Title: "Editor", Size: &helperSize{Width: 440, Height: 330}, Content: &helperRect{X: 20, Y: 10, Width: 400, Height: 300}, Active: active, Showing: true}
}

var editorApp = helperAppInfo{Name: "gedit", Pid: 4242, Toolkit: "gtk3"}

func editorItems(saveLabel string, extra ...helperItem) []helperItem {
	items := []helperItem{
		{Path: []int{0}, Depth: 0, Role: "frame", Name: "Editor", Text: "frame Editor", Frame: &helperRect{Width: 440, Height: 330}},
		{Path: []int{0, 1, 2}, Depth: 1, Role: "push button", Name: saveLabel, Actions: []string{"click"}, Text: "push button " + saveLabel, Frame: &helperRect{X: 20, Y: 130, Width: 80, Height: 30}},
		{Path: []int{0, 1, 5}, Depth: 1, Role: "drawing area", Name: "Canvas", Text: "drawing area Canvas", Frame: &helperRect{X: 20, Y: 200, Width: 200, Height: 100}},
	}
	return append(items, extra...)
}

func editorState(active bool, saveLabel string, extra ...helperItem) helperState {
	return helperState{App: editorApp, Window: editorWindow(active), Items: editorItems(saveLabel, extra...), Truncation: desktopTruncation{MaxNodes: 1200, MaxDepth: 64}}
}

func runDesktop(t *testing.T, args ...string) map[string]any {
	t.Helper()
	value, err := Execute(context.Background(), append([]string{"desktop"}, args...), allowAll)
	if err != nil {
		t.Fatalf("%q: %v", args, err)
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParseDesktopRefusesBadArguments(t *testing.T) {
	for _, args := range [][]string{
		{}, {"tree", "0", "Editor"}, {"future"},
		{"state"}, {"state", "--app", ""}, {"state", "--app", "A", "--element", "-1"}, {"state", "--app", "A", "--max", "5000"},
		{"click", "--app", "A"}, {"click", "--app", "A", "--element", "1", "--x", "1", "--y", "2"}, {"click", "--app", "A", "--x", "1"},
		{"click", "--app", "A", "--x", "-5", "--y", "2"}, {"click", "--app", "A", "--element", "1", "--count", "4"},
		{"click", "--app", "A", "--element", "1", "--button", "LEFT"}, {"click", "--app", "A", "--element", "1", "--element", "2"},
		{"click", "--element", "1"}, {"action", "--app", "A", "--element", "1"}, {"set-value", "--app", "A", "x"},
		{"type"}, {"type", ""}, {"type", "a", "b"}, {"type", "bad\x00text"}, {"type", strings.Repeat("x", desktopTextLimit+1)},
		{"key", "ctrl+ctrl+a"}, {"key", "ctrl+"}, {"key", "hyper+a"}, {"key", "ctrl"}, {"key", "a+b"},
		{"wait", "--app", "A"}, {"wait", "--app", "A", "--text", "a", "--enabled", "b"}, {"wait", "--app", "A", "--text", "a", "--timeout", "999999"},
		{"scroll", "--app", "A", "--element", "1"}, {"scroll", "--app", "A", "--element", "1", "--direction", "sideways"},
		{"paste", "--chord", "super+l", "x"}, {"screenshot", "--annotate"}, {"list", "extra"}, {"state", "--app", "A", "--bogus", "1"},
	} {
		if _, err := parseDesktop(args); wire.CodeOf(err) != wire.CodeInvalid {
			t.Errorf("%q: %v", args, err)
		}
	}
	a, err := parseDesktop([]string{"type", "--app", "Editor", "--element", "3", "--", "--not a flag"})
	if err != nil || a.text != "--not a flag" || *a.element != 3 {
		t.Fatalf("type: %+v %v", a, err)
	}
	a, err = parseDesktop([]string{"paste", "hello"})
	if err != nil || a.chord.String() != "ctrl+v" {
		t.Fatalf("paste default chord: %+v %v", a, err)
	}
}

func TestChordsAndSystemShortcuts(t *testing.T) {
	for raw, want := range map[string]string{
		"Return": "Return", "ctrl+s": "ctrl+s", "Shift+Ctrl+P": "ctrl+shift+P", "super+Tab": "logo+Tab",
		"+": "plus", "ctrl++": "ctrl+plus", "ctrl+/": "ctrl+slash", "F5": "F5",
	} {
		c, err := parseChord(raw)
		if err != nil || c.String() != want {
			t.Errorf("%q: %q %v", raw, c.String(), err)
		}
	}
	for _, raw := range []string{"super+l", "ctrl+alt+Delete", "ctrl+alt+BackSpace", "ctrl+alt+F2", "alt+F4", "ctrl+q", "XF86PowerOff", "XF86Switch_VT_3", "0xff1b", "super+shift+e", "ctrl+alt+l"} {
		c, err := parseChord(raw)
		if err != nil || systemShortcut(c) == "" {
			t.Errorf("%q is not held back: %v", raw, err)
		}
	}
	for _, raw := range []string{"ctrl+s", "alt+Tab", "ctrl+shift+q", "F4", "l", "1"} {
		c, _ := parseChord(raw)
		if reason := systemShortcut(c); reason != "" {
			t.Errorf("%q held back: %s", raw, reason)
		}
	}
}

func TestBlockedShortcutAsksThePersonEveryTime(t *testing.T) {
	ask, ok := desktopApprovalFor([]string{"key", "super+l"})
	if !ok || !ask.Explicit || ask.Risk != RiskHigh || ask.Class != wire.ClassInput || !strings.Contains(ask.Title, "system shortcut") {
		t.Fatalf("blocked shortcut ask %+v", ask)
	}
	plain, _ := desktopApprovalFor([]string{"key", "ctrl+s"})
	if plain.Explicit || plain.Risk != RiskNormal {
		t.Fatalf("plain chord ask %+v", plain)
	}
	f := newFakeDesktop(t)
	var asked []Ask
	env := Env{Authorizer: authorizerFunc(func(_ context.Context, a Ask) error {
		asked = append(asked, a)
		return nil
	})}
	if _, err := Execute(context.Background(), []string{"desktop", "key", "super+l"}, env); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || !asked[0].Explicit {
		t.Fatalf("asks %+v", asked)
	}
	if got := f.read("input"); got != "onid-keyboard key l logo\n" {
		t.Fatalf("keyboard got %q", got)
	}
}

func TestSnapshotIndexesStayStableAndDiff(t *testing.T) {
	s := newSnapStore()
	now := time.Unix(1000, 0)
	s.now = func() time.Time { return now }
	first := s.record("me", "gedit", editorState(true, "Save"), true)
	if got := strings.Join(first.Lines, "\n"); got != "0 frame Editor\n\t1 push button Save\n\t2 drawing area Canvas" {
		t.Fatalf("lines:\n%s", got)
	}
	// The label changes and the canvas goes: indexes stay, the diff says so.
	st := editorState(true, "Saved")
	st.Items = st.Items[:2]
	second := s.record("me", "gedit", st, true)
	diff, ok := treeDiff(s.previous(second), second)
	if !ok || diff != "Changes since the last state (~ changed, - removed); every other element is as it was and keeps its index.\n~ 1 push button Saved\n- 2" {
		t.Fatalf("diff %v:\n%s", ok, diff)
	}
	// A new element gets a new index and gives no diff.
	third := s.record("me", "gedit", editorState(true, "Saved", helperItem{Path: []int{0, 1, 6}, Depth: 1, Role: "label", Name: "Done", Text: "label Done"}), true)
	if third.Elements[2].Index != 2 || third.Elements[3].Index != 3 {
		t.Fatalf("indexes %+v", third.Elements)
	}
	if _, ok := treeDiff(s.previous(third), third); ok {
		t.Fatal("an added element gave a diff")
	}
	unchanged := s.record("me", "gedit", editorState(true, "Saved", helperItem{Path: []int{0, 1, 6}, Depth: 1, Role: "label", Name: "Done", Text: "label Done"}), true)
	if diff, ok := treeDiff(s.previous(unchanged), unchanged); !ok || diff != "No change in the accessibility tree since the last state." {
		t.Fatalf("diff %v %q", ok, diff)
	}
	// A diff is sent only when it is at most half the size of the tree.
	if v := s.view(unchanged, false, true); v.Changes || !strings.HasPrefix(v.Tree, "0 frame Editor") {
		t.Fatalf("a short tree came as a diff: %+v", v)
	}
	var rows []helperItem
	for i := range 40 {
		rows = append(rows, helperItem{Path: []int{0, 2, i}, Depth: 1, Role: "list item", Name: "Row " + strconv.Itoa(i), Text: "list item Row " + strconv.Itoa(i)})
	}
	s.record("me", "gedit", editorState(true, "Saved", rows...), true)
	long := s.record("me", "gedit", editorState(true, "Saved", rows...), true)
	if v := s.view(long, false, true); !v.Changes || v.Tree != "No change in the accessibility tree since the last state." {
		t.Fatalf("view %+v", v)
	}
	// Another requester's read is never the base of a diff.
	other := s.record("someone else", "gedit", editorState(true, "Saved", helperItem{Path: []int{0, 1, 6}, Depth: 1, Role: "label", Name: "Done", Text: "label Done"}), true)
	if prev := s.previous(other); prev != nil {
		t.Fatalf("diffed against %s", prev.ID)
	}
	if _, e, ok := s.lookup("GEDIT", nil, 1); !ok || e.Name != "Saved" {
		t.Fatalf("lookup %+v %v", e, ok)
	}
	if _, _, ok := s.lookup("pid:4242", nil, 3); !ok {
		t.Fatal("pid lookup failed")
	}
	if _, _, ok := s.lookup("files", nil, 1); ok {
		t.Fatal("another app's index answered")
	}
	window := 1
	if _, _, ok := s.lookup("gedit", &window, 1); ok {
		t.Fatal("another window's index answered")
	}
	now = now.Add(snapshotTTL + time.Second)
	if _, _, ok := s.lookup("gedit", nil, 1); ok {
		t.Fatal("an expired state answered")
	}
}

func TestStateViewFramesAreWindowLocal(t *testing.T) {
	s := newSnapStore()
	snap := s.record("", "gedit", editorState(true, "Save", helperItem{More: 4, Depth: 1}), true)
	v := s.view(snap, true, false)
	want := "0 frame Editor @-20,-10 440x330\n\t1 push button Save @0,120 80x30\n\t2 drawing area Canvas @0,190 200x100\n\t... 4 more not shown (state limit); read their parent with --element"
	if v.Tree != want || v.Window.Width != 400 || v.Window.Height != 300 || v.Coordinates != "window" {
		t.Fatalf("view %+v\n%s", v, v.Tree)
	}
}

func TestPlaceWindowUsesTheWindowManagerSize(t *testing.T) {
	st := wmState{Geometry: true, Windows: []wmWindow{{ID: "1", Title: "Editor", Pid: 4242, X: 100, Y: 50, Width: 400, Height: 300}}}
	place, err := placeWindow(st, editorApp, editorWindow(true))
	if err != nil || place.X != 100 || place.Y != 50 || place.Width != 400 {
		t.Fatalf("content match: %+v %v", place, err)
	}
	// The window manager's window is the whole frame: (0, 0) of the window
	// starts at the content box inside it.
	st.Windows[0].Width, st.Windows[0].Height = 440, 330
	if place, err = placeWindow(st, editorApp, editorWindow(true)); err != nil || place.X != 120 || place.Y != 60 {
		t.Fatalf("frame match: %+v %v", place, err)
	}
	st.Windows[0].Width = 700
	if _, err = placeWindow(st, editorApp, editorWindow(true)); !isDesktop(err, desktopWindowUnplaced) {
		t.Fatalf("size mismatch: %v", err)
	}
	// Without general geometry only the windows the seam places, or floating
	// ones, have a place; a placed tiled window at the layout origin counts.
	tiled := wmState{Windows: []wmWindow{{ID: "1", Title: "Editor", Pid: 4242, Width: 400, Height: 300}}}
	if _, err = placeWindow(tiled, editorApp, editorWindow(true)); !isDesktop(err, desktopWindowUnplaced) {
		t.Fatalf("tiled: %v", err)
	}
	tiled.Windows[0].Placed = true
	if place, err = placeWindow(tiled, editorApp, editorWindow(true)); err != nil || place.X != 0 || place.Y != 0 {
		t.Fatalf("placed tiled: %+v %v", place, err)
	}
	tiled.Windows[0].Placed, tiled.Windows[0].Floating = false, true
	if _, err = placeWindow(tiled, editorApp, editorWindow(true)); err != nil {
		t.Fatalf("floating: %v", err)
	}
	// Two windows of one process are told apart by title.
	two := wmState{Geometry: true, Windows: []wmWindow{{ID: "1", Title: "Other", Pid: 4242, Width: 400, Height: 300}, {ID: "2", Title: "Editor", Pid: 4242, X: 5, Width: 400, Height: 300}}}
	if place, err = placeWindow(two, editorApp, editorWindow(true)); err != nil || place.WM.ID != "2" {
		t.Fatalf("by title: %+v %v", place, err)
	}
}

func isDesktop(err error, code string) bool {
	var f *desktopFailure
	return errors.As(err, &f) && f.Code == code
}

func TestPointerTargetsStayInsideTheWindowAndLayout(t *testing.T) {
	// The seam reports logical rectangles: the scaled output on the right is a
	// 1280x720 panel at scale 2, 640 logical pixels wide.
	st := wmState{Outputs: []wmOutput{{X: -1920, Width: 1920, Height: 1080}, {X: 0, Width: 1600, Height: 1000}, {X: 1600, Width: 640, Height: 360}, {X: 5000, Width: 10, Height: 10, Disabled: true}}}
	place := screenPlace{X: 100, Y: 50, Width: 400, Height: 300}
	p, err := pointerAt(st, place, desktopPoint{X: 10.6, Y: 20})
	if err != nil || strings.Join(p.args(), " ") != "2030 70 4160 1080" {
		t.Fatalf("target %+v %v", p, err)
	}
	for _, local := range []desktopPoint{{X: 400, Y: 0}, {X: 0, Y: 300}} {
		if _, err := pointerAt(st, place, local); !isDesktop(err, desktopElementOutside) {
			t.Errorf("%+v: %v", local, err)
		}
	}
}

func TestClickFallsBackToTheAbsolutePointer(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("state", editorState(true, "Save"))
	runDesktop(t, "state", "--app", "gedit")
	f.reply("click", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true, Pointer: &desktopPoint{X: 120, Y: 250}})
	out := runDesktop(t, "click", "--app", "gedit", "--element", "2")
	if out["ok"] != true {
		t.Fatalf("reply %v", out)
	}
	action := out["action"].(map[string]any)
	if action["path"] != "pointer" || action["delivery"] != "foreground" || action["verification"].(map[string]any)["reason"] != "synthetic_input" {
		t.Fatalf("action %v", action)
	}
	// Window-local (100, 240) is screen (200, 290); the layout starts at
	// x -1920 and is 3520 wide.
	if got := f.read("input"); got != "onid-pointer click 2120 290 3520 1080 left 1\n" {
		t.Fatalf("pointer got %q", got)
	}
	reqs := f.requests()
	click := reqs[1]
	if click["op"] != "click" || click["app"] != "pid:4242" || click["element"].(map[string]any)["name"] != "Canvas" {
		t.Fatalf("click request %v", click)
	}
	if !strings.Contains(out["state"].(map[string]any)["tree"].(string), "2 drawing area Canvas") {
		t.Fatalf("state after %v", out["state"])
	}
}

func TestPointerNeedsAFocusedWindowOrFocus(t *testing.T) {
	f := newFakeDesktop(t)
	f.wm(true, true, wmWindow{ID: "7", Title: "Editor", Pid: 4242, FocusOrder: 1, X: 100, Y: 50, Width: 400, Height: 300})
	f.reply("focus", helperAct{App: editorApp, Window: editorWindow(false), WasActive: false})
	f.reply("state", editorState(false, "Save"))
	out := runDesktop(t, "click", "--app", "gedit", "--x", "10", "--y", "10")
	if out["ok"] != false || out["error"].(map[string]any)["code"] != desktopWindowNotFocused {
		t.Fatalf("reply %v", out)
	}
	if f.read("input") != "" {
		t.Fatal("input reached an unfocused window")
	}
	// --focus asks the window manager, waits for the window, then clicks.
	toolTestFile(t, filepath.Join(f.dir, "focus.3.json"), `{"ok":true,"app":{"name":"gedit","pid":4242},"window":{"index":0,"title":"Editor"},"wasActive":true}`, 0o644)
	out = runDesktop(t, "click", "--app", "gedit", "--x", "10", "--y", "10", "--focus")
	if out["ok"] != true {
		t.Fatalf("reply %v", out)
	}
	if got := f.read("wm-act"); got != "wm act window.focus 7\n" {
		t.Fatalf("wm act %q", got)
	}
	if got := f.read("input"); got != "onid-pointer click 2030 60 3520 1080 left 1\n" {
		t.Fatalf("pointer got %q", got)
	}
}

func TestUnplacedWindowRefusesThePointer(t *testing.T) {
	f := newFakeDesktop(t)
	f.wm(false, true, wmWindow{ID: "7", Title: "Editor", Pid: 4242, Width: 400, Height: 300})
	f.reply("focus", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true})
	f.reply("state", editorState(true, "Save"))
	out := runDesktop(t, "click", "--app", "gedit", "--x", "10", "--y", "10")
	if out["error"].(map[string]any)["code"] != desktopWindowUnplaced || f.read("input") != "" {
		t.Fatalf("reply %v, input %q", out, f.read("input"))
	}
}

// A tiled window the seam places takes the pointer even where not every
// window has a place.
func TestPlacedTiledWindowTakesThePointer(t *testing.T) {
	f := newFakeDesktop(t)
	f.wm(false, true, wmWindow{ID: "7", Title: "Editor", Pid: 4242, Placed: true, X: 100, Y: 50, Width: 400, Height: 300})
	f.reply("focus", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true})
	f.reply("state", editorState(true, "Save"))
	out := runDesktop(t, "click", "--app", "gedit", "--x", "10", "--y", "10")
	if out["ok"] != true {
		t.Fatalf("reply %v", out)
	}
	if got := f.read("input"); got != "onid-pointer click 2030 60 3520 1080 left 1\n" {
		t.Fatalf("pointer got %q", got)
	}
}

func TestStaleIndexAnswersWithTheWindowAsItIs(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("state", editorState(true, "Save"))
	out := runDesktop(t, "click", "--app", "gedit", "--element", "9")
	errView := out["error"].(map[string]any)
	if out["ok"] != false || errView["code"] != desktopElementNotFound || len(errView["next"].([]any)) == 0 {
		t.Fatalf("reply %v", out)
	}
	if !strings.Contains(out["state"].(map[string]any)["tree"].(string), "1 push button Save") {
		t.Fatalf("no fresh state: %v", out["state"])
	}
	// The helper finding the element changed answers the same way.
	runDesktop(t, "state", "--app", "gedit")
	toolTestFile(t, filepath.Join(f.dir, "click.json"), `{"ok":false,"code":"element_not_found"}`, 0o644)
	out = runDesktop(t, "click", "--app", "gedit", "--element", "1")
	if out["error"].(map[string]any)["code"] != desktopElementNotFound || out["state"] == nil {
		t.Fatalf("reply %v", out)
	}
}

func TestHelperFailuresKeepTheirTextInTheLog(t *testing.T) {
	f := newFakeDesktop(t)
	toolTestFile(t, filepath.Join(os.Getenv("PATH"), "python3"), "#!/bin/sh\nprintf '%s\\n' 'Permission denied: /home/someone/.cache/at-spi/bus' >&2\nexit 1\n", 0o755)
	var log strings.Builder
	diagnostics = &log
	t.Cleanup(func() { diagnostics = os.Stderr })
	_, err := Execute(context.Background(), []string{"desktop", "list"}, allowAll)
	if wire.CodeOf(err) != wire.CodeUnavailable || strings.Contains(err.Error(), "/home/someone") || !strings.Contains(log.String(), "/home/someone") {
		t.Fatalf("err %v, log %q", err, log.String())
	}
	toolTestFile(t, filepath.Join(os.Getenv("PATH"), "python3"), fakeHelper, 0o755)
	toolTestFile(t, filepath.Join(f.dir, "state.json"), `{"ok":false,"code":"bus_unavailable"}`, 0o644)
	if _, err := Execute(context.Background(), []string{"desktop", "state", "--app", "x"}, allowAll); err == nil || err.Error() != desktopBusDown {
		t.Fatalf("bus down: %v", err)
	}
	toolTestFile(t, filepath.Join(f.dir, "state.json"), `{"ok":false,"code":"app_blocked"}`, 0o644)
	out := runDesktop(t, "state", "--app", "x")
	if out["error"].(map[string]any)["code"] != desktopAppBlocked {
		t.Fatalf("blocked: %v", out)
	}
}

// The real helper: an accessibility bus that refuses must give a sentence,
// not a crash.
func TestRealHelperSaysWhenTheBusRefuses(t *testing.T) {
	if exec.Command(desktopPython, "-c", "import gi\ngi.require_version('Atspi', '2.0')\nfrom gi.repository import Atspi").Run() != nil {
		t.Skip("needs Python with PyGObject and AT-SPI 2")
	}
	t.Setenv("AT_SPI_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "no-bus"))
	_, err := Execute(context.Background(), []string{"desktop", "list"}, allowAll)
	if err == nil || err.Error() != desktopBusDown {
		t.Fatalf("a refusing bus gave %v", err)
	}
}

func TestHelperProgramTests(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("needs python3")
	}
	cmd := exec.Command(python, "-B", "-m", "unittest", "-q", "test_onid_atspi")
	cmd.Dir = "atspi"
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestTypeAndKeyWithoutAnApp(t *testing.T) {
	f := newFakeDesktop(t)
	out := runDesktop(t, "type", "--", "private input\nsecond line")
	if out["action"].(map[string]any)["path"] != "keyboard" || out["state"] != nil {
		t.Fatalf("reply %v", out)
	}
	if f.read("typed") != "private input\nsecond line" || f.read("input") != "onid-keyboard type -\n" {
		t.Fatalf("typed %q, input %q", f.read("typed"), f.read("input"))
	}
	runDesktop(t, "key", "Shift+ctrl+p")
	if !strings.HasSuffix(f.read("input"), "onid-keyboard key p ctrl shift\n") {
		t.Fatalf("input %q", f.read("input"))
	}
}

func TestTypeIntoAFocusedFieldUsesAccessibilityFirst(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("insert", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true, Action: &helperDone{Path: "accessibility", ActionName: "insertText", Verification: desktopVerification{State: "verified", Property: "focusedText"}, Delivery: "background"}, State: new(editorState(true, "Save"))})
	out := runDesktop(t, "type", "--app", "gedit", "hello")
	if out["action"].(map[string]any)["path"] != "accessibility" || f.read("input") != "" {
		t.Fatalf("reply %v input %q", out, f.read("input"))
	}
	// No editable focus: keys go to the window, which is active.
	f.reply("insert", helperAct{App: editorApp, Window: editorWindow(true), WasActive: true, Keyboard: true})
	f.reply("state", editorState(true, "Save"))
	out = runDesktop(t, "type", "--app", "gedit", "hello")
	if out["action"].(map[string]any)["path"] != "keyboard" || f.read("typed") != "hello" {
		t.Fatalf("reply %v typed %q", out, f.read("typed"))
	}
}

func TestPasteGivesTheClipboardBack(t *testing.T) {
	f := newFakeDesktop(t)
	bin := os.Getenv("PATH")
	toolTestFile(t, filepath.Join(bin, "wl-copy"), "#!/bin/sh\nprintf 'copy %s\\n' \"$*\" >> \"$FAKE/clip\"\nif [ \"$1\" != --clear ]; then /usr/bin/cat >> \"$FAKE/clip\"; printf '\\n' >> \"$FAKE/clip\"; fi\n", 0o755)
	toolTestFile(t, filepath.Join(bin, "wl-paste"), "#!/bin/sh\nif [ -f \"$FAKE/clip-broken\" ]; then exit 1; fi\nif [ \"$1\" = --list-types ]; then printf 'image/png\\ntext/plain;charset=utf-8\\n'; exit 0; fi\nprintf 'paste %s\\n' \"$*\" >> \"$FAKE/clip\"\nprintf 'old text'\n", 0o755)
	runDesktop(t, "paste", "--", "new text")
	want := "paste --no-newline --type text/plain;charset=utf-8\ncopy --sensitive --type text/plain;charset=utf-8\nnew text\ncopy --type text/plain;charset=utf-8\nold text\n"
	if got := f.read("clip"); got != want {
		t.Fatalf("clipboard:\n%s\nwant:\n%s", got, want)
	}
	if f.read("input") != "onid-keyboard key v ctrl\n" {
		t.Fatalf("input %q", f.read("input"))
	}
	// What cannot be read is not put back, and the pasted text is not left.
	os.Remove(filepath.Join(f.dir, "clip"))
	toolTestFile(t, filepath.Join(f.dir, "clip-broken"), "", 0o644)
	runDesktop(t, "paste", "--chord", "ctrl+shift+v", "secret")
	if got := f.read("clip"); got != "copy --sensitive --type text/plain;charset=utf-8\nsecret\ncopy --clear\n" {
		t.Fatalf("clipboard:\n%s", got)
	}
}

func TestWindowPictureIsBoundedAndMarked(t *testing.T) {
	f := newFakeDesktop(t)
	f.wm(true, true, wmWindow{ID: "7", Title: "Editor", Pid: 4242, X: 100, Y: 50, Width: 2000, Height: 1000})
	big := editorState(true, "Save")
	big.Window.Size = &helperSize{Width: 2000, Height: 1000}
	big.Window.Content = &helperRect{Width: 2000, Height: 1000}
	f.reply("state", big)
	img := image.NewRGBA(image.Rect(0, 0, 2000, 1000))
	for i := range img.Pix {
		img.Pix[i] = 0x40
	}
	fixture := filepath.Join(f.dir, "screen.png")
	file, err := os.Create(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	file.Close()
	toolTestFile(t, filepath.Join(os.Getenv("PATH"), "grim"), "#!/bin/sh\nprintf '%s\\n' \"$*\" > \"$FAKE/grim\"\nexec /usr/bin/cat \"$FAKE/screen.png\"\n", 0o755)
	out := runDesktop(t, "screenshot", "--app", "gedit", "--annotate")
	pic := out["picture"].(map[string]any)
	if pic["width"] != float64(1280) || pic["height"] != float64(640) || pic["scale"] != 0.64 || pic["scope"] != "window" || pic["marks"] != float64(1) {
		t.Fatalf("picture %v", pic)
	}
	if got := f.read("grim"); got != "-t png -s 1 -g 100,50 2000x1000 -\n" {
		t.Fatalf("grim %q", got)
	}
	data, err := os.ReadFile(pic["path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	marked, err := png.Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	// The Save button's mark plate starts at its top left corner.
	r, g, _, _ := marked.At(14, 84).RGBA()
	if r>>8 < 0xc0 || g>>8 > 0x80 {
		t.Fatalf("no mark plate: %v", marked.At(14, 84))
	}
	if !strings.Contains(out["picture"].(map[string]any)["state"].(map[string]any)["tree"].(string), "1 push button Save") {
		t.Fatal("the picture's state is missing")
	}
	if info, err := os.Stat(pic["path"].(string)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", info, err)
	}
}

func TestScaleImageAverages(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		for y := range 2 {
			c := color.RGBA{A: 255}
			if x%2 == 0 {
				c.R = 200
			}
			img.SetRGBA(x, y, c)
		}
	}
	out := scaleImage(img, 0.5)
	if out.Bounds().Dx() != 2 || out.Bounds().Dy() != 1 || out.RGBAAt(0, 0).R != 100 {
		t.Fatalf("scaled %v %v", out.Bounds(), out.RGBAAt(0, 0))
	}
}

func TestWaitPollsUntilTheTextShows(t *testing.T) {
	f := newFakeDesktop(t)
	f.reply("state", editorState(true, "Save", helperItem{Path: []int{0, 1, 6}, Depth: 1, Role: "label", Name: "Saved", Text: "label Saved"}))
	toolTestFile(t, filepath.Join(f.dir, "state.1.json"), mustJSON(t, editorState(true, "Save")), 0o644)
	out := runDesktop(t, "wait", "--app", "gedit", "--text", "saved", "--timeout", "3000")
	if out["ok"] != true || out["wait"].(map[string]any)["kind"] != "text" {
		t.Fatalf("reply %v", out)
	}
	if n := len(f.requests()); n != 2 {
		t.Fatalf("%d reads", n)
	}
	if f.requests()[0]["query"] != "saved" {
		t.Fatalf("wait read the whole tree: %v", f.requests()[0])
	}
	// --enabled waits while a matching element is disabled.
	f.reply("state", editorState(true, "Save", helperItem{Path: []int{0, 1, 7}, Depth: 1, Role: "push button", Name: "Send", States: []string{"disabled"}, Text: "push button (disabled) Send"}))
	out = runDesktop(t, "wait", "--app", "gedit", "--enabled", "send", "--timeout", "300")
	if out["ok"] != false || out["error"].(map[string]any)["code"] != desktopWaitTimeout {
		t.Fatalf("reply %v", out)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	m["ok"] = true
	data, _ = json.Marshal(m)
	return string(data)
}

func TestClientArgsReadsAPlan(t *testing.T) {
	clientStdin = strings.NewReader(`[{"op":"state","target":{"app":"gedit"}}]`)
	t.Cleanup(func() { clientStdin = os.Stdin })
	args, err := ClientArgs([]string{"plan"})
	if err != nil || len(args) != 2 || args[1] != `[{"op":"state","target":{"app":"gedit"}}]` {
		t.Fatalf("%q %v", args, err)
	}
	clientStdin = strings.NewReader(strings.Repeat("x", planBytesLimit+1))
	if _, err := ClientArgs([]string{"plan", "-"}); err == nil {
		t.Fatal("an oversized plan was read")
	}
}
