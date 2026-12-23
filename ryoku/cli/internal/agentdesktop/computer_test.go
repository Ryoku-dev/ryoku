package agentdesktop

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestNormalizeSpeech(t *testing.T) {
	for heard, want := range map[string]string{
		"Hey Ryoku, set the volume to forty five, please.": "set volume to 45",
		"Open Firefox!":           "open firefox",
		"Switch to workspace two": "switch to workspace 2",
		"close the window":        "close window",
	} {
		if got := normalizeSpeech(heard, true); got != want {
			t.Errorf("normalizeSpeech(%q) = %q, want %q", heard, got, want)
		}
	}
	if got := normalizeSpeech("play One Direction", false); got != "play one direction" {
		t.Errorf("free text lost its words: %q", got)
	}
}

// "open firefox and search for ryoku on youtube" is two commands, not an app
// called "firefox and search for ryoku on youtube".
func TestVoiceStepsAndTasks(t *testing.T) {
	if got := voiceSteps("Open Firefox and search for ryoku on YouTube."); !slices.Equal(got, []string{"Open Firefox", "search for ryoku on YouTube."}) {
		t.Errorf("steps = %q", got)
	}
	if got := voiceSteps("open files, then go to the top"); len(got) != 2 {
		t.Errorf("then-steps = %q", got)
	}
	for _, whole := range []string{"type bread and butter", "search for cats and dogs", "volume up",
		"play simon and garfunkel", "click Save and Close"} {
		if got := voiceSteps(whole); got != nil {
			t.Errorf("%q split into %q", whole, got)
		}
		if rule, _, _ := findVoiceRule(whole); voiceTask(whole, rule) {
			t.Errorf("%q handed to the agent", whole)
		}
	}
	rule, _, _ := findVoiceRule("open firefox and make a post about ryoku rices on x")
	if !voiceTask("open firefox and make a post about ryoku rices on x", rule) {
		t.Error("a task with a step the grammar lacks must go to the agent, not open an app by that name")
	}
	// a long job that starts like a command typed itself into the find bar
	for _, job := range []string{"find the GitHub pages for the niri and Hyprland compositors and tell me which one has more stars",
		"open the youtube studio page of my channel and list my best videos", "search for the three best rated wayland compositors and tell me their licences",
		"go to hacker news, open the top three stories one at a time, and write each title with its points as a handwritten note"} {
		if voiceSteps(job) != nil {
			t.Errorf("%q split into commands", job)
		}
		if rule, _, _ := findVoiceRule(job); !voiceTask(job, rule) {
			t.Errorf("%q kept by a command rule", job)
		}
	}
	for _, short := range []string{"find next", "type I will be there in ten minutes and then we can go", "play bohemian rhapsody by queen", "open firefox"} {
		if rule, _, _ := findVoiceRule(short); voiceTask(short, rule) {
			t.Errorf("%q handed to the agent", short)
		}
	}
	rule, _, _ = findVoiceRule("search for cats and dogs")
	if voiceTask("search for cats and dogs", rule) {
		t.Error("a search for two words is still a search")
	}
}

// "show me where X is" circles X with no agent in between; a step that names
// a thing keeps the rest of the sentence, so "save and close" never closes.
func TestShowWhereIsHeard(t *testing.T) {
	for said, want := range map[string]string{"show me where the search box is": "search box",
		"where is the post button": "post button", "point at the blue Post button": "blue Post button"} {
		rule, m, ok := findVoiceRule(said)
		if !ok || rule.run == nil || m[len(m)-1] != want {
			t.Errorf("%q -> %q, %v", said, m, ok)
		}
	}
	got := voiceSteps("Open Firefox and show me where the save and close button is")
	if !slices.Equal(got, []string{"Open Firefox", "show me where the save and close button is"}) {
		t.Errorf("steps = %q", got)
	}
}

func TestVoiceBabbleIsNotACommand(t *testing.T) {
	if !babble("Stop listening. Runny brown, brownie brown, brownie brown, brownie brown, brownie brown, runny.") {
		t.Error("a model's loop over noise must not run")
	}
	for _, said := range []string{"scroll down three", "next next", "open firefox and search for ryoku on youtube"} {
		if babble(said) {
			t.Errorf("%q taken for babble", said)
		}
	}
	if result := handleVoice(context.Background(), "brownie brown brownie brown brownie brown brownie brown", false); result.OK || result.Reply != "I didn't catch that." {
		t.Errorf("babble result = %+v", result)
	}
	for _, said := range []string{"cancel", "that's all", "thank you"} {
		if result := handleVoice(context.Background(), said, false); !result.Done {
			t.Errorf("%q must end the conversation: %+v", said, result)
		}
	}
}

func TestMisheardAppNameStillMatches(t *testing.T) {
	if got := bestMatch("firebox", []string{"Files", "Firefox", "Fire Emblem"}); got != 1 {
		t.Errorf("firebox matched %d", got)
	}
	if got := bestMatch("kitchen", []string{"Files", "Firefox"}); got != -1 {
		t.Errorf("an unrelated word matched %d", got)
	}
}

func TestVoiceRouting(t *testing.T) {
	cases := map[string]string{
		"open firefox":            "firefox",
		"close tab":               "",
		"close this window":       "this window",
		"go to the top":           "top",
		"volume 40":               "40",
		"set the volume to forty": "40",
		"workspace three":         "3",
		"play one direction":      "one direction",
		"press control shift t":   "control shift t",
		"click Save As":           "save as",
		"Type Hello, World.":      "Hello, World.",
		"ask Ryoni what's my IP?": "what's my IP?",
		"next song":               "next",
		"scroll down three":       "3",
	}
	for heard, capture := range cases {
		_, m, ok := findVoiceRule(heard)
		if !ok {
			t.Errorf("%q matched no rule", heard)
			continue
		}
		if capture != "" && m[len(m)-1] != capture && !slices.Contains(m, capture) {
			t.Errorf("%q captured %q, want %q", heard, m, capture)
		}
	}
	if rule, m, _ := findVoiceRule("close tab"); rule.pattern.String() != "^close tab$" {
		t.Errorf("close tab went to %s %q", rule.pattern, m)
	}
	if _, _, ok := findVoiceRule("what is the weather in Lima"); ok {
		t.Error("an open question must fall through to Ryoni")
	}
	if rule, _, _ := findVoiceRule("ryoni book a meeting"); rule.run != nil {
		t.Error("ryoni requests must go to Ryoni")
	}
}

func TestDialogOrigin(t *testing.T) {
	dialog, frame := a11yNode{path: "/dialog"}, a11yNode{path: "/frame"}
	screen := func(node a11yNode) []int {
		if node.path == dialog.path {
			return []int{510, 307, 460, 246}
		}
		return []int{100, 30, 1280, 800}
	}
	if x, y := dialogOrigin([]int{0, 0, 460, 246}, screen, dialog, frame); x != 410 || y != 277 {
		t.Errorf("a dialog measured from itself starts at %d,%d", x, y)
	}
	if x, y := dialogOrigin([]int{410, 277, 460, 246}, screen, dialog, frame); x != 0 || y != 0 {
		t.Errorf("one measured from the window moved by %d,%d", x, y)
	}
	if x, y := dialogOrigin([]int{0, 0, 460, 246}, func(a11yNode) []int { return nil }, dialog, frame); x != 0 || y != 0 {
		t.Errorf("one that does not say moved by %d,%d", x, y)
	}
}

func TestParseCombo(t *testing.T) {
	cases := map[string][2]string{
		"ctrl+s":       {"ctrl", "s"},
		"CTRL+SHIFT+T": {"ctrl shift", "t"},
		"enter":        {"", "Return"},
		"alt+f4":       {"alt", "F4"},
		"ctrl++":       {"ctrl", "plus"},
		"Page_Down":    {"", "Page_Down"},
		"control+a":    {"ctrl", "a"},
	}
	for combo, want := range cases {
		mods, key, err := parseCombo(combo)
		if err != nil {
			t.Errorf("parseCombo(%q): %v", combo, err)
			continue
		}
		if strings.Join(mods, " ") != want[0] || key != want[1] {
			t.Errorf("parseCombo(%q) = %v %q, want %v", combo, mods, key, want)
		}
	}
	for _, refused := range []string{"super+l", "ctrl+alt+delete", "ctrl+alt+f2", "ctrl+", "shift", "0xff0d", "U000d", "KP_Space", "ctrl+0xff0d", "enter\u0085", "\u0085enter", "ctrl+\u0085enter", "enter\u200b", "enter\n"} {
		if _, _, err := parseCombo(refused); err == nil {
			t.Errorf("parseCombo(%q) should be refused", refused)
		}
	}
	if got := spokenChord("control shift t"); got != "ctrl+shift+t" {
		t.Errorf("spokenChord = %q", got)
	}
	if got := spokenChord("alt f 4"); got != "alt+f4" {
		t.Errorf("spokenChord = %q", got)
	}
}

func TestCaptureMapping(t *testing.T) {
	shot := capture{Width: 1920, Height: 1200, ImageWidth: 1568, ImageHeight: 980, Scale: 1568.0 / 1920}
	if x, y := shot.logical(784, 490); x != 960 || y != 600 {
		t.Errorf("centre maps to %d,%d", x, y)
	}
	if x, y := shot.logical(5000, -3); x != 1919 || y != 0 {
		t.Errorf("out of range maps to %d,%d", x, y)
	}
}

func TestWaylandString(t *testing.T) {
	// The length counts the NUL, and the body pads to four bytes.
	body := []byte{8, 0, 0, 0, 'w', 'l', '_', 's', 'e', 'a', 't', 0, 9, 0, 0, 0}
	got, rest := wlString(body)
	if got != "wl_seat" || len(rest) != 4 {
		t.Errorf("wlString = %q, rest %d", got, len(rest))
	}
}

func TestMCPHandshake(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"click","arguments":{"x":1,"y":2}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"nope"}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := serveMCP(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("want 4 replies, got %d:\n%s", len(lines), out.String())
	}
	var init struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	_ = json.Unmarshal([]byte(lines[0]), &init)
	if init.Result.ProtocolVersion != "2025-03-26" {
		t.Errorf("negotiated %q", init.Result.ProtocolVersion)
	}
	var list struct {
		Result struct {
			Tools []mcpTool `json:"tools"`
		} `json:"result"`
	}
	_ = json.Unmarshal([]byte(lines[1]), &list)
	names := []string{}
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	for _, want := range []string{"screenshot", "click", "type", "key", "ui_snapshot", "ui_act", "run_confirmed"} {
		if !slices.Contains(names, want) {
			t.Errorf("tools/list lacks %s: %v", want, names)
		}
	}
	// computer use is off in a fresh config, and the refusal says how to turn it on
	if !strings.Contains(lines[2], `"isError":true`) || !strings.Contains(lines[2], "computer use is off") {
		t.Errorf("click with computer use off: %s", lines[2])
	}
	if !strings.Contains(lines[3], "-32601") {
		t.Errorf("unknown method: %s", lines[3])
	}
}

func TestComputerUseConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent")
	if computerUseEnabled() {
		t.Fatal("computer use must start off")
	}
	if err := runConfig([]string{"set", "computer-use", "true"}); err != nil {
		t.Fatal(err)
	}
	if !computerUseEnabled() {
		t.Fatal("set true did not stick")
	}
	if err := runConfig([]string{"set", "computer-use", "maybe"}); err == nil {
		t.Fatal("a value other than true or false must be refused")
	}
}

func TestSetupMergesJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"other":{"command":"x"}},"keep":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runSetup([]string{"cursor", "--write"}, &out); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(path)
	var config map[string]any
	if err := json.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	servers := config["mcpServers"].(map[string]any)
	if servers["other"] == nil || servers["ryoku"] == nil || config["keep"] == nil {
		t.Errorf("merge lost something: %s", body)
	}
	if err := os.WriteFile(path, []byte("// comment\n{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runSetup([]string{"cursor", "--write"}, &out); err == nil {
		t.Error("a file that is not plain JSON must be left alone")
	}
}

func TestJevCommandsMatchRules(t *testing.T) {
	// "hop over to the third desktop" needs a workspace for Jev to pick
	if _, ok := jevCommands["workspace 3"]; !ok {
		t.Error("jev cannot choose a workspace")
	}
	for phrase := range jevCommands {
		if rule, _, ok := findVoiceRule(phrase); !ok || rule.run == nil {
			t.Errorf("jev command %q matches no voice rule", phrase)
		}
	}
}

func TestJevDecide(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{"model":"jev-latest","answers":{"command":{"type":"choice","choice":"volume up","confidence":0.7,"probabilities":{"volume up":0.82,"none":0.18}},"control":{"type":"choice","choice":"e2","probabilities":{"e2":0.4,"none":0.6}}}}`)
	}))
	defer server.Close()
	jevURL = server.URL
	defer func() { jevURL = jevEndpoint }()
	answers, err := jevDecide(context.Background(), "k1", map[string]string{"said": "crank it"}, map[string]jevQuestion{
		"command": {Type: "choice", Instructions: "?", Criteria: map[string]string{"volume up": "louder", "none": "none"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got["model"] != "jev-latest" || got["state"].(map[string]any)["said"] != "crank it" {
		t.Errorf("request = %v", got)
	}
	if answers["command"].sure() != "volume up" || answers["control"].sure() != "" {
		t.Errorf("answers = %+v", answers)
	}
	if _, err := jevDecide(context.Background(), "bad", nil, nil); err == nil || !strings.Contains(err.Error(), "refused the key") {
		t.Errorf("bad key error = %v", err)
	}
}

// ui.locate sends the screenshot to Jev with a box and a "can you see it"
// question, and answers with the box's centre in screenshot pixels.
func TestJevLocate(t *testing.T) {
	png := []byte("\x89PNG fake")
	seen := 0.93
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			State     map[string]string                 `json:"state"`
			Assets    map[string]map[string]string      `json:"assets"`
			Questions map[string]map[string]interface{} `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		ref := got.State["screen"]
		if r.Header.Get("TypeSafe-Danger-Zone-Images") != "true" || got.Assets[ref]["format"] != "png" ||
			got.Assets[ref]["data_base64"] != base64.StdEncoding.EncodeToString(png) ||
			got.Questions["where"]["type"] != "box" || got.Questions["seen"]["type"] != "noul" ||
			!strings.Contains(got.Questions["where"]["instructions"].(string), "the Post button") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, ok := got.Questions["where"]["criteria"]; ok {
			t.Error("a box question takes no criteria")
		}
		fmt.Fprintf(w, `{"answers":{"seen":{"type":"noul","noul":%g},"where":{"type":"box","box":{"top":0.5,"bottom":0.6,"left":0.2,"right":0.4},"confidence":0.88}}}`, seen)
	}))
	defer server.Close()
	jevURL = server.URL
	defer func() { jevURL = jevEndpoint }()

	spot, err := jevLocate(context.Background(), "k1", png, 1000, 800, "the Post button")
	if err != nil {
		t.Fatal(err)
	}
	if spot.X != 300 || spot.Y != 440 || spot.Box != [4]int{200, 400, 400, 480} || spot.Confidence != 0.88 {
		t.Errorf("spot = %+v", spot)
	}
	seen = 0.2
	if _, err := jevLocate(context.Background(), "k1", png, 1000, 800, "the Post button"); err == nil || !strings.Contains(err.Error(), "not on screen") {
		t.Errorf("an unseen target must be refused, got %v", err)
	}
}

// Jev boxed "the blue Post button" around Cancel and Post together, but the
// word "Post" alone it boxed tightly; a named label inside the box wins.
func TestJevLocatePrefersTheNamedLabel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			Questions map[string]map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		if got.Questions["label"]["instructions"] != "the text \"Post\" in `screen`" {
			t.Errorf("label question = %v", got.Questions["label"])
		}
		_, _ = io.WriteString(w, `{"answers":{"seen":{"noul":0.99},"where":{"box":{"top":0.67,"bottom":0.76,"left":0.49,"right":0.77},"confidence":0.43},"label":{"box":{"top":0.68,"bottom":0.73,"left":0.65,"right":0.77},"confidence":0.37}}}`)
	}))
	defer server.Close()
	jevURL = server.URL
	defer func() { jevURL = jevEndpoint }()
	spot, err := jevLocate(context.Background(), "k1", []byte("png"), 1000, 700, "the blue Post button")
	if err != nil || spot.X != 710 || spot.Y != 493 || spot.Label != "Post" {
		t.Errorf("spot %+v, %v", spot, err)
	}
	for what, want := range map[string]string{"the blue Post button": "Post", `the button that says "Save as"`: "Save as",
		"Log Out": "Log Out", "the text box for writing the post": "", "the search field": "",
		"1991 in the sentence describing the announcement": "1991", "version 0.02 in the first official version sentence": "0.02"} {
		if got := labelOf(what); got != want {
			t.Errorf("labelOf(%q) = %q, want %q", what, got, want)
		}
	}
}

func TestOwnerInputHoldsAgent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	if err := setAgentSetting("typesafe", "true"); err != nil || !computerUseEnabled() || agentSetting("typesafe") != "true" {
		t.Fatalf("settings lost a key: %v", err)
	}
	ownerWatching.Do(func() {})
	ownerInputAt.Store(time.Now().UnixNano())
	if err := allowComputer(true); err != errOwnerBusy {
		t.Errorf("input while the owner types = %v", err)
	}
	ownerInputAt.Store(time.Now().Add(-time.Minute).UnixNano())
	if err := allowComputer(false); err != nil {
		t.Errorf("reading the screen = %v", err)
	}
}

// GTK 4 on Wayland reports every screen position as 0,0; window-relative
// extents plus the compositor's window origin are what land on the button.
func TestBoxMapperUsesWindowOrigin(t *testing.T) {
	window := wm.Window{X: 490, Y: 264, Output: "eDP-1", Placed: true}
	shot := capture{Output: "eDP-1", X: 0, Y: 0, Scale: 0.5, ImageWidth: 960, ImageHeight: 600}
	if got := boxMapper(window, shot, true)([]int{132, 190, 120, 46}); !slices.Equal(got, []int{311, 227, 60, 23}) {
		t.Errorf("OK button box = %v", got)
	}
	tiled := window
	tiled.Placed = false
	if got := boxMapper(tiled, shot, true)([]int{132, 190, 120, 46}); got != nil {
		t.Errorf("a window with no known place got box %v", got)
	}
}

// Two "Delete" buttons must not reach Jev as the same option.
func TestControlCriteriaTellsRepeatsApart(t *testing.T) {
	snap := uiSnapshot{
		Elements: []uiElement{
			{Ref: "w", Role: "list", Name: "Photos"},
			{Ref: "a", Role: "label", Name: "June 2"}, {Ref: "b", Role: "push button", Name: "Delete"},
			{Ref: "c", Role: "label", Name: "May 9"}, {Ref: "d", Role: "push button", Name: "Delete"},
			{Ref: "e", Role: "push button", Name: "Share"},
		},
		Refs: map[string]uiRef{
			"w": {Area: []int{0, 0, 900, 600}},
			"a": {Area: []int{10, 10, 100, 30}}, "b": {Area: []int{800, 12, 80, 26}},
			"c": {Area: []int{10, 500, 100, 30}}, "d": {Area: []int{800, 502, 80, 26}},
			"e": {Area: []int{400, 280, 80, 26}},
		},
	}
	controls, labels := controlCriteria(snap)
	want := map[string]string{
		"b": `push button "Delete" (top-right; in the row of "June 2")`,
		"d": `push button "Delete" (bottom-right; in the row of "May 9")`,
		"e": `push button "Share"`,
	}
	for ref, text := range want {
		if controls[ref] != text {
			t.Errorf("%s: got %q, want %q", ref, controls[ref], text)
		}
	}
	if labels["d"] != "Delete" || controls["none"] == "" || len(controls) != 7 {
		t.Fatalf("labels or options wrong: %v %v", labels, controls)
	}
}

// The glide eases in and out and lands exactly on the target; a tiny move
// is one step.
func TestGlidePathEases(t *testing.T) {
	path := glidePath([2]int{0, 0}, [2]int{1200, -600})
	if len(path) != glideSteps || path[len(path)-1] != [2]int{1200, -600} {
		t.Fatalf("path %v", path)
	}
	first, middle := path[0][0], path[glideSteps/2][0]-path[glideSteps/2-1][0]
	if first >= middle {
		t.Errorf("no ease in: first step %d, middle step %d", first, middle)
	}
	for i := 1; i < len(path); i++ {
		if path[i][0] < path[i-1][0] || path[i][1] > path[i-1][1] {
			t.Errorf("went back at %d: %v", i, path)
		}
	}
	if got := glidePath([2]int{5, 5}, [2]int{6, 7}); len(got) != 1 {
		t.Errorf("a short move glides: %v", got)
	}
}

// An accessibility action shows the agent cursor on the control's middle,
// in output pixels, named after it; key and type show where it was last.
func TestCursorAnnouncements(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	ownerWatching.Do(func() {})
	ownerInputAt.Store(0)
	dir, _ := agentRuntime()
	body, _ := json.Marshal(capture{Output: "DP-1", Width: 1920, Height: 1080, ImageWidth: 3840, ImageHeight: 2160, Scale: 2})
	if err := os.WriteFile(filepath.Join(dir, "screen.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	var seen []cursorEvent
	announce := announceCursor
	t.Cleanup(func() { announceCursor = announce })
	announceCursor = func(e cursorEvent) { seen = append(seen, e) }

	showRef("click", "e4", uiRef{Name: "Post", Box: []int{1600, 860, 48, 40}})
	showRef("set", "e5", uiRef{Box: []int{0, 0, 10, 10}})
	showRef("action", "e6", uiRef{Name: "Menu", Box: []int{0, 0, 10, 10}})
	showAtCursor("type", clip("a long sentence typed into the field by the agent", 30))
	showAtCursor("key", "ctrl+s")
	want := []cursorEvent{
		{Output: "DP-1", X: 812, Y: 440, Action: "click", Label: "Post", Box: []int{800, 430, 24, 20}},
		{Output: "DP-1", X: 3, Y: 3, Action: "type", Label: "e5", Box: []int{0, 0, 5, 5}},
		{Output: "DP-1", X: 3, Y: 3, Action: "type", Label: "a long sentence typed into th…", Box: []int{0, 0, 5, 5}},
		{Output: "DP-1", X: 3, Y: 3, Action: "key", Label: "ctrl+s"},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("announced %+v\nwant %+v", seen, want)
	}
	if raw, _ := json.Marshal(want[0]); string(raw) != `{"output":"DP-1","x":812,"y":440,"action":"click","label":"Post","box":[800,430,24,20]}` {
		t.Errorf("cursor JSON %s", raw)
	}
	// a stopped agent shows nothing
	seen = nil
	if err := stopComputerUse(); err != nil {
		t.Fatal(err)
	}
	showAtCursor("key", "enter")
	if len(seen) != 0 {
		t.Errorf("announced while stopped: %+v", seen)
	}
}

// open, clipboard and save_screenshot are listed, gated, and open refuses
// schemes that would start an arbitrary handler.
func TestShareTools(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	names := []string{}
	for _, tool := range mcpTools() {
		names = append(names, tool.Name)
	}
	for _, want := range []string{"open", "clipboard", "save_screenshot", "annotate"} {
		if !slices.Contains(names, want) {
			t.Errorf("tools lack %s", want)
		}
	}
	if _, err := openTarget("https://ryoku.dev"); err != errComputerOff {
		t.Errorf("open with computer use off = %v", err)
	}
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	ownerWatching.Do(func() {})
	ownerInputAt.Store(0)
	var opened []string
	var copied []string
	open, cp := xdgOpen, wlCopy
	t.Cleanup(func() { xdgOpen, wlCopy = open, cp })
	xdgOpen = func(target string) error { opened = append(opened, target); return nil }
	wlCopy = func(mime string, data io.Reader) error {
		body, _ := io.ReadAll(data)
		copied = append(copied, mime+" "+string(body[:min(len(body), 4)]))
		return nil
	}
	file := filepath.Join(t.TempDir(), "notes.txt")
	_ = os.WriteFile(file, []byte("hi"), 0o600)
	for _, ok := range []string{"https://ryoku.dev/x?y=1", "http://localhost:8080", "mailto:someone@example.com", file, "file://" + file} {
		if _, err := openTarget(ok); err != nil {
			t.Errorf("open %q: %v", ok, err)
		}
	}
	// opening a launcher or a program runs it
	launcher, program := filepath.Join(t.TempDir(), "x.desktop"), filepath.Join(t.TempDir(), "run.sh")
	_ = os.WriteFile(launcher, []byte("[Desktop Entry]"), 0o600)
	_ = os.WriteFile(program, []byte("#!/bin/sh"), 0o700)
	for _, bad := range []string{"javascript:alert(1)", "steam://run/1", "ftp://host/x", "notes.txt", "-h", "/no/such/file", "https://", launcher, "file://" + program} {
		if _, err := openTarget(bad); err == nil {
			t.Errorf("open %q must be refused", bad)
		}
	}
	if len(opened) != 5 {
		t.Errorf("opened %q", opened)
	}
	png := filepath.Join(t.TempDir(), "a.png")
	_ = os.WriteFile(png, append([]byte("\x89PNG\r\n\x1a\n"), 0), 0o600)
	if _, err := setClipboard("hello", ""); err != nil {
		t.Error(err)
	}
	if _, err := setClipboard("", png); err != nil {
		t.Error(err)
	}
	if _, err := setClipboard("", file); err == nil {
		t.Error("a text file copied as an image")
	}
	if _, err := setClipboard("a", png); err == nil {
		t.Error("text and image at once")
	}
	if !slices.Equal(copied, []string{"text/plain;charset=utf-8 hell", "image/png \x89PNG"}) {
		t.Errorf("copied %q", copied)
	}
}

// A launched app keeps gtk-launch's stdout open. app.launch must return once
// gtk-launch exits, or every tool call after it waits for the app to close.
func TestAppLaunchDoesNotWaitForTheApp(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = missing.desktop ] && exit 1\nsleep 30 &\n"
	if err := os.WriteFile(filepath.Join(bin, "gtk-launch"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var launch operation
	for _, op := range catalog {
		if op.ID == "app.launch" {
			launch = op
		}
	}
	if launch.execute == nil {
		t.Fatal("app.launch has no executor")
	}
	start := time.Now()
	if _, err := launch.execute(context.Background(), []string{"app.desktop"}); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("app.launch waited %s for the app", took)
	}
	if _, err := launch.execute(context.Background(), []string{"missing.desktop"}); err == nil {
		t.Fatal("a failed launch must report an error")
	}
}

// A saved screenshot is for keeping or posting: the agent's own pointer and
// pill must be off the screen while grim captures, and back afterwards.
func TestSavedShotHidesTheAgent(t *testing.T) {
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	for name, line := range map[string]string{"ryoku-shell": "shell $4", "grim": "grim"} {
		script := "#!/bin/sh\necho " + line + " >> " + log + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	frame := tuckFrame
	t.Cleanup(func() { tuckFrame = frame })
	tuckFrame = 0
	if _, err := cleanShot(context.Background(), "-g", "0,0 10x10", "x.png"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(log)
	if string(got) != "shell tuck\ngrim\nshell untuck\n" {
		t.Errorf("calls %q", got)
	}
}

// wtype uploads a keymap and sends the first key at once, and Umbriel 1.1.0
// dropped about half of those keys. Every wtype call settles first.
func TestWtypeSettlesBeforeTheFirstKey(t *testing.T) {
	for _, args := range [][]string{chordArgs([]string{"ctrl"}, "a", 2), typeArgs} {
		if len(args) < 2 || args[0] != "-s" || args[1] != keymapSettleMs {
			t.Errorf("wtype %q does not wait for its keymap first", args)
		}
	}
	if got := chordArgs([]string{"ctrl", "shift"}, "t", 1); !slices.Equal(got, []string{"-s", keymapSettleMs, "-M", "ctrl", "-M", "shift", "-k", "t", "-m", "shift", "-m", "ctrl"}) {
		t.Errorf("chord = %q", got)
	}
}

// A freehand stroke in a drawing app needs up to 40 points; past that the
// drag is refused before the pointer moves.
func TestDragTakesAFreehandStroke(t *testing.T) {
	for _, tool := range mcpTools() {
		if tool.Name != "drag" {
			continue
		}
		path := tool.InputSchema["properties"].(map[string]any)["path"].(map[string]any)
		if path["maxItems"] != 40 {
			t.Fatalf("drag advertises %v points", path["maxItems"])
		}
		long := make([]any, 41)
		for i := range long {
			long[i] = []any{float64(i), float64(i)}
		}
		if _, err := tool.run(context.Background(), map[string]any{"path": long}); err == nil || !strings.Contains(err.Error(), "2 to 40") {
			t.Fatalf("41 points: %v", err)
		}
		return
	}
	t.Fatal("no drag tool")
}

// Esc twice stops an agent at work; with none at work it is the owner's own.
func TestEscTwiceStopsAnAgentAtWork(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	event := func(kind, code uint16, value uint32) []byte {
		b := make([]byte, 24)
		binary.NativeEndian.PutUint16(b[16:], kind)
		binary.NativeEndian.PutUint16(b[18:], code)
		binary.NativeEndian.PutUint32(b[20:], value)
		return b
	}
	tap := func(code uint16) []byte {
		return slices.Concat(event(4, 4, 1), event(1, code, 1), event(0, 0, 0), event(1, code, 0), event(0, 0, 0))
	}
	stops := 0
	old := onEscTwice
	t.Cleanup(func() { onEscTwice = old; ownerInputAt.Store(0) })
	onEscTwice = func() { stops++ }
	run := func(keys ...uint16) int {
		stops = 0
		var stream []byte
		for _, k := range keys {
			stream = append(stream, tap(k)...)
		}
		readOwnerInput(io.NopCloser(bytes.NewReader(stream)))
		return stops
	}
	if n := run(1, 1); n != 0 {
		t.Errorf("stopped %d times with no agent at work", n)
	}
	dir, err := agentRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "driving"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		keys []uint16
		want int
	}{{[]uint16{1, 1}, 1}, {[]uint16{1}, 0}, {[]uint16{1, 30, 1}, 0}, {[]uint16{1, 1, 1}, 1}} {
		if n := run(c.keys...); n != c.want {
			t.Errorf("keys %v stopped %d times, want %d", c.keys, n, c.want)
		}
	}
	var s stopKeys
	at := time.Now()
	if s.press(1, at) || s.press(1, at.Add(time.Second)) {
		t.Error("two slow presses stopped the agent")
	}
	// a held key repeats with value 2 and is one press
	stops = 0
	readOwnerInput(io.NopCloser(bytes.NewReader(slices.Concat(event(1, 1, 1), event(1, 1, 2), event(1, 1, 2)))))
	if stops != 0 {
		t.Error("a held Esc stopped the agent")
	}
}

func TestYesByVoiceNeedsAQuestion(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	dir, err := agentRuntime()
	if err != nil {
		t.Fatal(err)
	}
	task := func(body string) {
		if err := os.WriteFile(filepath.Join(dir, "task.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	task(`{"state":"working"}`)
	if _, handled, _ := taskVoice(context.Background(), "yes"); handled {
		t.Error("yes was taken with nothing asked")
	}
	task(`{"state":"paused","question":"Press “Send” in New message?"}`)
	reply, handled, err := taskVoice(context.Background(), "keep going")
	if err != nil || !handled || !strings.Contains(reply, "Press “Send”") {
		t.Errorf("keep going answered a question: %q %v %v", reply, handled, err)
	}
}
