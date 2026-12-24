package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestAppLocksArePerUser(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/test")
	if got := qsLockPath("ryoku-hub"); got != "/run/user/test/ryoku-hub.lock" {
		t.Fatal(got)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if got := qsLockPath("ryoku-card-studio"); got != "/tmp/ryoku-card-studio-"+strconv.Itoa(os.Getuid())+".lock" {
		t.Fatal(got)
	}
}

// The bar's wheel has to land where the key lands, so the volume verbs run the
// same helper the media keys run, and mute stays a direct sink toggle.
func TestAudioCmd(t *testing.T) {
	cases := map[string]struct {
		name string
		argv []string
	}{
		"up":   {"ryoku-volume", []string{"up"}},
		"down": {"ryoku-volume", []string{"down"}},
		"mute": {"wpctl", []string{"set-mute", "@DEFAULT_AUDIO_SINK@", "toggle"}},
	}
	for sub, want := range cases {
		name, argv, ok := audioCmd(sub)
		if !ok || name != want.name || !reflect.DeepEqual(argv, want.argv) {
			t.Errorf("audioCmd(%q) = (%q,%v,%v), want (%q,%v,true)", sub, name, argv, ok, want.name, want.argv)
		}
	}
	if _, _, ok := audioCmd("sideways"); ok {
		t.Errorf("audioCmd(sideways) accepted, want rejection")
	}
}

func TestSetAudioStepPersistsAndValidates(t *testing.T) {
	store := newTestStore(t)
	d := &daemon{settings: store}

	for _, step := range []string{"2", "20"} {
		if got := d.dispatch("audio set-step " + step); got != "ok" {
			t.Fatalf("dispatch audio set-step %q = %q, want ok", step, got)
		}
		if got := frameNum(t, store.frameLocked(), "audio.volumeStep"); got != float64(mustAtoi(t, step)) {
			t.Fatalf("audio.volumeStep = %v, want %s", got, step)
		}
	}

	for _, step := range []string{"", "0", "21", "2.5", "abc"} {
		if got := d.dispatch("audio set-step " + step); !strings.HasPrefix(got, "err audio:") {
			t.Errorf("dispatch audio set-step %q = %q, want audio error", step, got)
		}
	}

	// The saved preference survives loading a fresh settings store.
	reloaded := newSettingsStore(store.path)
	if got := frameNum(t, reloaded.frameLocked(), "audio.volumeStep"); got != 20 {
		t.Fatalf("persisted audio.volumeStep = %v, want 20", got)
	}
}

func mustAtoi(t *testing.T, value string) int {
	t.Helper()
	n, err := strconv.Atoi(value)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// The brightness verb hands the helper its word, so the helper's own setting and
// clamping are the only ones in play.
func TestBrightnessArgv(t *testing.T) {
	for sub, want := range map[string][]string{"up": {"up"}, "down": {"down"}} {
		got, ok := brightnessArgv(sub)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("brightnessArgv(%q) = (%v,%v), want (%v,true)", sub, got, ok, want)
		}
	}
	if _, ok := brightnessArgv("sideways"); ok {
		t.Errorf("brightnessArgv(sideways) accepted, want rejection")
	}
}

// menuID accepts only `menu <id>` for an id in the current frame menu catalog;
// retired sidebar/power menu ids, the old bar-prefixed form, and unknown ids
// must miss.
func TestMenuID(t *testing.T) {
	if id, ok := menuID("menu theme"); !ok || id != "theme" {
		t.Errorf("menuID(menu theme) = (%q,%v), want (theme,true)", id, ok)
	}
	// #page suffix: the full id (base#page) is returned for QML's deep-link.
	if id, ok := menuID("menu wallpaper#gallery"); !ok || id != "wallpaper#gallery" {
		t.Errorf("menuID(menu wallpaper#gallery) = (%q,%v), want (wallpaper#gallery,true)", id, ok)
	}
	for _, cmd := range []string{"menu", "menu bogus", "menu clock", "menu clipboard", "menu recording", "menu system", "menu quick-settings", "menu quick-settings#clipboard", "menu clock extra", "bar clock", "clipboard", "menu bogus#page"} {
		if _, ok := menuID(cmd); ok {
			t.Errorf("menuID(%q) accepted, want rejection", cmd)
		}
	}
}

// Every new control verb rejects a missing or malformed argument with a
// verb-scoped error rather than opening the wrong thing or a bare "unknown
// command"; these paths return before any IPC or subprocess.
func TestDispatchControlErrors(t *testing.T) {
	d := &daemon{}
	cases := map[string]string{
		"menu":                            "err menu",
		"menu bogus":                      "err menu",
		"audio":                           "err audio",
		"audio sideways":                  "err audio",
		"brightness":                      "err brightness",
		"brightness sideways":             "err brightness",
		"hub":                             "err hub",
		"hub bogus":                       "err hub",
		"hub open display users":          "err hub",
		"hub close now":                   "err hub",
		"hub open users a b":              "err hub",
		"studio":                          "err studio",
		"studio close":                    "err studio",
		"studio open picture now":         "err studio",
		"lock-quiesce now":                "err lock-quiesce",
		"sleep-ready":                     "err sleep-ready",
		"sleep-ready now":                 "err sleep-ready",
		"suspend":                         "err suspend",
		"suspend now":                     "err suspend",
		"suspend transaction":             "err suspend",
		"suspend-cancel":                  "err suspend-cancel",
		"suspend-cancel transaction":      "err suspend-cancel",
		"suspend-cancel transaction bad/": "err suspend-cancel",
	}
	for cmd, prefix := range cases {
		got := d.dispatch(cmd)
		if !strings.HasPrefix(got, prefix) {
			t.Errorf("dispatch(%q) = %q, want prefix %q", cmd, got, prefix)
		}
	}
}

// a Hub that isn't a bus client (older build, or its bus never connected) still gets found by the qs probe
func TestHubOpenUsersProfile(t *testing.T) {
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	launches, _ := fakeHubLaunch(t, nil)
	d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
	if got := d.dispatch("hub open users hacker"); got != "ok" {
		t.Fatalf("dispatch = %q, want ok", got)
	}
	want := [][]string{
		{"-c", "hub", "ipc", "call", "nav", "section"},
		{"-c", "hub", "ipc", "call", "users", "fromProfile", "hacker"},
	}
	hubWaitFor(t, func() bool { return len(calls()) >= len(want) })
	if got := calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("hub qs calls = %q, want %q", got, want)
	}
	if n := launches(); n != 0 {
		t.Fatalf("a running Hub was launched again (%d)", n)
	}
}

func TestHubOpenWarmBusSendsOneCmd(t *testing.T) {
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	launches, _ := fakeHubLaunch(t, nil)
	fb := fakeBusClient(t, "hub", 4242, "nav", "users", "hub")
	d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
	for _, tc := range []struct {
		line string
		want busCmd
	}{
		{"hub open displays/night-light", busCmd{Target: "nav", Fn: "open", Args: []string{"displays/night-light"}}},
		// an old section name passes through for the Hub's alias table
		{"hub open gpu", busCmd{Target: "nav", Fn: "open", Args: []string{"gpu"}}},
		{"hub open users hacker", busCmd{Target: "users", Fn: "fromProfile", Args: []string{"hacker"}}},
	} {
		before := len(fb.cmds())
		if got := d.dispatch(tc.line); got != "ok" {
			t.Fatalf("dispatch %q = %q, want ok", tc.line, got)
		}
		hubWaitFor(t, func() bool { return len(fb.cmds()) > before })
		time.Sleep(50 * time.Millisecond)
		cmds := fb.cmds()[before:]
		if len(cmds) != 1 || !sameBusCmd(cmds[0], tc.want) {
			t.Fatalf("%s: bus cmds = %+v, want one %+v", tc.line, cmds, tc.want)
		}
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("warm open ran qs: %q", got)
	}
	if n := launches(); n != 0 {
		t.Fatalf("warm open launched the Hub (%d)", n)
	}
}

// Super+, right after Settings was closed: the closing Hub still holds the lock while
// its saves land but answers nothing, so the open waits for it to let go and starts the
// next one on the page instead of finding the lock held and doing nothing
func TestHubOpenColdPastAQuittingHub(t *testing.T) {
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances for this config.\n"), nil
	})
	registered := make(chan *fakeBus, 1)
	launches, starts := fakeQuittingHubLaunch(t, 2, func() {
		registered <- fakeBusClient(t, "hub", 4646, "nav", "users", "hub")
	})
	d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
	if got := d.dispatch("hub open displays"); got != "ok" {
		t.Fatalf("dispatch = %q, want ok", got)
	}
	var fb *fakeBus
	select {
	case fb = <-registered:
	case <-time.After(5 * time.Second):
		t.Fatal("the open never started a Hub after the quitting one let go")
	}
	time.Sleep(100 * time.Millisecond)
	if n := launches(); n != 3 {
		t.Fatalf("launches = %d, want 3 (two refused while the old Hub quit, then one)", n)
	}
	if got := starts(); !reflect.DeepEqual(got, []string{"displays", "displays", "displays"}) {
		t.Fatalf("launch start pages = %q, want displays each time", got)
	}
	if cmds := fb.cmds(); len(cmds) != 0 {
		t.Fatalf("bus cmds = %+v, want none: the page goes with the launch", cmds)
	}
}

// a cold open names its page in the launch itself, so the Hub never builds Home first
// and nothing waits on the bus for it
func TestHubOpenColdPassesStartPage(t *testing.T) {
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances for this config.\n"), nil
	})
	registered := make(chan *fakeBus, 1)
	launches, starts := fakeHubLaunch(t, func() {
		registered <- fakeBusClient(t, "hub", 4343, "nav", "users", "hub")
	})
	d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
	if got := d.dispatch("hub open displays"); got != "ok" {
		t.Fatalf("dispatch = %q, want ok", got)
	}
	var fb *fakeBus
	select {
	case fb = <-registered:
	case <-time.After(2 * time.Second):
		t.Fatal("the cold open never launched the Hub")
	}
	time.Sleep(100 * time.Millisecond)
	if got := starts(); !reflect.DeepEqual(got, []string{"displays"}) {
		t.Fatalf("launch start pages = %q, want [displays]", got)
	}
	if cmds := fb.cmds(); len(cmds) != 0 {
		t.Fatalf("bus cmds = %+v, want none", cmds)
	}
	probe := [][]string{{"-c", "hub", "ipc", "call", "nav", "section"}}
	if got := calls(); !reflect.DeepEqual(got, probe) {
		t.Fatalf("qs calls = %q, want only the probe %q", got, probe)
	}
	if n := launches(); n != 1 {
		t.Fatalf("launches = %d, want 1", n)
	}
}

func TestHubCloseOverBus(t *testing.T) {
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	fb := fakeBusClient(t, "hub", 4444, "nav", "users", "hub")
	d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
	if got := d.dispatch("hub close"); got != "ok" {
		t.Fatalf("dispatch = %q, want ok", got)
	}
	hubWaitFor(t, func() bool { return len(fb.cmds()) >= 1 })
	want := busCmd{Target: "hub", Fn: "close"}
	if cmds := fb.cmds(); len(cmds) != 1 || !sameBusCmd(cmds[0], want) {
		t.Fatalf("bus cmds = %+v, want one %+v", cmds, want)
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("close ran qs: %q", got)
	}
}

// two cold opens race for the one Hub; the open that loses the lock hands its page to the
// instance the other started, instead of dropping it
func TestHubOpenLosingColdOpenHandsItsPageOver(t *testing.T) {
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances for this config.\n"), nil
	})
	prev := hubLaunch
	release := make(chan struct{})
	registered := make(chan *fakeBus, 1)
	var mu sync.Mutex
	winner := ""
	hubLaunch = func(_, start string) (func() error, error) {
		mu.Lock()
		first := winner == ""
		if first {
			winner = start
		}
		mu.Unlock()
		if !first {
			return func() error { return errHubStarting }, nil
		}
		go func() {
			time.Sleep(100 * time.Millisecond)
			registered <- fakeBusClient(t, "hub", 4545, "nav", "users", "hub")
		}()
		return func() error { <-release; return nil }, nil
	}
	t.Cleanup(func() {
		close(release)
		hubLaunch = prev
	})
	d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
	for _, line := range []string{"hub open about", "hub open power"} {
		if got := d.dispatch(line); got != "ok" {
			t.Fatalf("dispatch %q = %q, want ok", line, got)
		}
	}
	var fb *fakeBus
	select {
	case fb = <-registered:
	case <-time.After(2 * time.Second):
		t.Fatal("neither open launched the Hub")
	}
	hubWaitFor(t, func() bool { return len(fb.cmds()) >= 1 })
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	loser := map[string]string{"about": "power", "power": "about"}[winner]
	mu.Unlock()
	want := busCmd{Target: "nav", Fn: "open", Args: []string{loser}}
	if cmds := fb.cmds(); len(cmds) != 1 || !sameBusCmd(cmds[0], want) {
		t.Fatalf("bus cmds = %+v, want one %+v (the page of the open that lost the lock)", cmds, want)
	}
}

// with the daemon down, `hub open` still opens Settings on the page
func TestHubOpenWithoutTheDaemonLaunchesOnThePage(t *testing.T) {
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances for this config.\n"), nil
	})
	launches, starts := fakeHubLaunch(t, nil)
	if err := sendCommand("hub open displays"); err != nil {
		t.Fatalf("hub open with the daemon down: %v", err)
	}
	if n := launches(); n != 1 {
		t.Fatalf("launches = %d, want 1", n)
	}
	if got := starts(); !reflect.DeepEqual(got, []string{"displays"}) {
		t.Fatalf("launch start pages = %q, want [displays]", got)
	}
}

// with the daemon down and Settings running, `hub open` navigates it over qs ipc
func TestHubOpenWithoutTheDaemonNavigatesARunningHub(t *testing.T) {
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	launches, _ := fakeHubLaunch(t, nil)
	if err := sendCommand("hub open power"); err != nil {
		t.Fatalf("hub open with the daemon down: %v", err)
	}
	want := [][]string{
		{"-c", "hub", "ipc", "call", "nav", "section"},
		{"-c", "hub", "ipc", "call", "nav", "open", "power"},
	}
	if got := calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("qs calls = %q, want %q", got, want)
	}
	if n := launches(); n != 0 {
		t.Fatalf("a running Hub was launched again (%d)", n)
	}
}

// with the daemon down, an open right after Settings was closed waits out the quitting
// Hub the same way
func TestHubOpenWithoutTheDaemonPastAQuittingHub(t *testing.T) {
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances for this config.\n"), nil
	})
	launches, starts := fakeQuittingHubLaunch(t, 1, nil)
	if err := sendCommand("hub open power"); err != nil {
		t.Fatalf("hub open with the daemon down: %v", err)
	}
	if n := launches(); n != 2 {
		t.Fatalf("launches = %d, want 2", n)
	}
	if got := starts(); !reflect.DeepEqual(got, []string{"power", "power"}) {
		t.Fatalf("launch start pages = %q, want power both times", got)
	}
}

// fakeQuittingHubLaunch: the first held launches find the lock taken by a Hub on its way
// out (refused at once); the later ones start a Hub that runs until the test ends
func fakeQuittingHubLaunch(t *testing.T, held int, start func()) (func() int, func() []string) {
	t.Helper()
	prev, prevRetry := hubLaunch, hubRetryWait
	done := make(chan struct{})
	var mu sync.Mutex
	var pages []string
	hubLaunch = func(_, page string) (func() error, error) {
		mu.Lock()
		pages = append(pages, page)
		busy := len(pages) <= held
		mu.Unlock()
		if busy {
			return func() error { return errHubStarting }, nil
		}
		if start != nil {
			go start()
		}
		return func() error { <-done; return nil }, nil
	}
	hubRetryWait = 20 * time.Millisecond
	t.Cleanup(func() {
		close(done)
		hubLaunch, hubRetryWait = prev, prevRetry
	})
	launches := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(pages)
	}
	starts := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), pages...)
	}
	return launches, starts
}

func fakeHubLaunch(t *testing.T, start func()) (func() int, func() []string) {
	t.Helper()
	return fakeLaunch(t, &hubLaunch, start)
}

func TestStudioOpensFiles(t *testing.T) {
	card := "/home/me/Two words.ryocard"
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"studio", "open", card, "/b.ryokucard"}, []string{card, "/b.ryokucard"}},
		{[]string{"studio", "open", "binder"}, nil},
		{[]string{"studio", "open", "design", "0123456789ab"}, nil},
		{[]string{"hub", "open", "/x.ryocard"}, nil},
	} {
		if got := studioFiles(tc.args); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("studioFiles(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	t.Setenv("LOG", log)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	stubStudioLauncher(t, bin)
	prev := studioHandover
	t.Cleanup(func() { studioHandover = prev })
	studioHandover = 300 * time.Millisecond
	// the first Card Studio stays: the paths reach it whole and nothing waits for it
	writeCommandStub(t, bin, "ryoku-card-studio", `for a; do echo "$a"; done > "$LOG"; sleep 2`)
	if err := openStudioFiles([]string{card}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(log); string(got) != card+"\n" {
		t.Fatalf("the launcher got %q, want %q", got, card)
	}
	// one that fails says so
	writeCommandStub(t, bin, "ryoku-card-studio", "exit 3")
	if err := openStudioFiles([]string{card}); err == nil {
		t.Fatal("a launcher that failed was reported as opened")
	}
}

func fakeStudioLaunch(t *testing.T) (func() int, func() []string) {
	t.Helper()
	var launch func(string, string) (func() error, error)
	count, starts := fakeLaunch(t, &launch, nil)
	prev := studioLaunch
	studioLaunch = func(_ studioTarget, scales, start string) (func() error, error) {
		return launch(scales, start)
	}
	t.Cleanup(func() { studioLaunch = prev })
	return count, starts
}

func fakeLaunch(t *testing.T, launch *func(string, string) (func() error, error), start func()) (func() int, func() []string) {
	t.Helper()
	prev := *launch
	done := make(chan struct{})
	var mu sync.Mutex
	n := 0
	var pages []string
	*launch = func(_, page string) (func() error, error) {
		mu.Lock()
		n++
		pages = append(pages, page)
		mu.Unlock()
		if start != nil {
			go start()
		}
		return func() error { <-done; return nil }, nil
	}
	t.Cleanup(func() {
		close(done)
		*launch = prev
	})
	launches := func() int {
		mu.Lock()
		defer mu.Unlock()
		return n
	}
	starts := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), pages...)
	}
	return launches, starts
}

func stubStudioLauncher(t *testing.T, bin string) {
	t.Helper()
	t.Setenv("RYOKU_CARD_STUDIO", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	prev := studioLauncher
	t.Cleanup(func() { studioLauncher = prev })
	studioLauncher = func() (string, error) {
		if bin == "" {
			return "", os.ErrNotExist
		}
		return filepath.Join(bin, "ryoku-card-studio"), nil
	}
}

// Card Studio lives inside the Hub's tree, which `qs -c` cannot name
func TestQsSelectStudio(t *testing.T) {
	stubStudioLauncher(t, "")
	prev := shellDir
	t.Cleanup(func() { shellDir = prev })
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	shellDir = ""
	if got, want := qsSelect("studio"), []string{"-p", "/cfg/quickshell/hub/studio"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("packaged qsSelect(studio) = %q, want %q", got, want)
	}
	shellDir = "/src/ryoku/shell"
	if got, want := qsSelect("studio"), []string{"-p", "/src/ryoku/hub/quickshell/studio"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("dev qsSelect(studio) = %q, want %q", got, want)
	}
}

// a running studio switches section over its own ipc and is never launched twice;
// no section keeps the one it shows, an unknown one opens Design
func TestStudioOpenWarmCallsItsIpc(t *testing.T) {
	stubStudioLauncher(t, "")
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	launches, _ := fakeStudioLaunch(t)
	d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
	for _, tc := range []struct{ line, section string }{
		{"studio open picture", "picture"},
		{"studio open create", "create"},
		{"studio open current", "current"},
		{"studio open import", "import"},
		{"studio open binder", "binder"},
		{"studio open assistant 0123456789ab", "assistant/0123456789ab"},
		{"studio open resources", "resources"},
		{"studio open", ""},
		{"studio open emblem", "design"},
	} {
		before := len(calls())
		if got := d.dispatch(tc.line); got != "ok" {
			t.Fatalf("dispatch %q = %q, want ok", tc.line, got)
		}
		hubWaitFor(t, func() bool { return len(calls()) > before })
		time.Sleep(50 * time.Millisecond)
		want := [][]string{{"-p", "/cfg/quickshell/hub/studio", "ipc", "call", "studio", "open", tc.section}}
		if got := calls()[before:]; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: qs calls = %q, want %q", tc.line, got, want)
		}
	}
	if n := launches(); n != 0 {
		t.Fatalf("a running studio was launched again (%d)", n)
	}
}

func TestStudioOpenWithElectron(t *testing.T) {
	bin := t.TempDir()
	stubStudioLauncher(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	t.Setenv("FOCUS", filepath.Join(bin, "focus"))
	writeCommandStub(t, bin, "ryoku-card-studio", "exit 1")
	writeCommandStub(t, bin, "ryoku-wm-test", `echo "$*" >> "$FOCUS"`)
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	bus := fakeBusClient(t, "studio", 4701, "studio")
	d := &daemon{wmc: wm.OpenNamed("test")}
	for _, section := range []string{"design", "picture", "adjust", "words", "layout", "badge", "share", "submit"} {
		const appID = "ryoku-card-studio"
		beforeBus, beforeQS := len(bus.cmds()), len(calls())
		if got := d.dispatch("studio open " + section + " 0123456789ab"); got != "ok" {
			t.Fatal(got)
		}
		focus := func() string {
			data, _ := os.ReadFile(os.Getenv("FOCUS"))
			return strings.TrimSpace(string(data))
		}
		hubWaitFor(t, func() bool { return focus() != "" })
		if got := focus(); got != "act app.focus "+appID {
			t.Fatalf("%s focus = %q, want %s", section, got, appID)
		}
		if err := os.Remove(os.Getenv("FOCUS")); err != nil {
			t.Fatal(err)
		}
		arg := section + "/0123456789ab"
		cmds, qs := bus.cmds()[beforeBus:], calls()[beforeQS:]
		if len(qs) != 0 || len(cmds) != 1 || !sameBusCmd(cmds[0], busCmd{Target: "studio", Fn: "open", Args: []string{arg}}) {
			t.Fatalf("%s: bus %+v, qs %q", section, cmds, qs)
		}
	}
}

func TestStudioQMLOverride(t *testing.T) {
	bin := t.TempDir()
	stubStudioLauncher(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	writeCommandStub(t, bin, "ryoku-card-studio", "exit 1")
	t.Setenv("RYOKU_CARD_STUDIO", "qml")
	bus := fakeBusClient(t, "studio", 4702, "studio")
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	for _, section := range []string{"picture", "design"} {
		target := studioRoute()
		if target.launcher != "" || target.config != "studio" || !studioOpen(target, section) {
			t.Fatalf("override routed %s to %+v", section, target)
		}
	}
	if len(calls()) != 2 || len(bus.cmds()) != 0 {
		t.Fatalf("override sent qs %v and bus %v", calls(), bus.cmds())
	}
}

func TestDirectStudioUsesElectronSingleInstance(t *testing.T) {
	bin := t.TempDir()
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances"), nil
	})
	stubStudioLauncher(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("LOG", filepath.Join(bin, "log"))
	writeCommandStub(t, bin, "ryoku-card-studio", `echo "$*" > "$LOG"`)
	writeCommandStub(t, bin, "flock", "exit 75")
	if err := directStudio([]string{"open", "assistant", "0123456789ab"}); err != nil {
		t.Fatal(err)
	}
	hubWaitFor(t, func() bool {
		b, _ := os.ReadFile(os.Getenv("LOG"))
		return string(b) == "--section assistant --project 0123456789ab\n"
	})
	if b, _ := os.ReadFile(os.Getenv("LOG")); string(b) != "--section assistant --project 0123456789ab\n" {
		t.Fatalf("direct open lost its arguments: %q", b)
	}
}

func TestStudioColdFocusAndReconnect(t *testing.T) {
	bin := t.TempDir()
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances"), nil
	})
	stubStudioLauncher(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FOCUS", filepath.Join(bin, "focus"))
	writeCommandStub(t, bin, "ryoku-card-studio", "exit 1")
	writeCommandStub(t, bin, "ryoku-wm-test", `echo "$*" >> "$FOCUS"`)
	d := &daemon{wmc: wm.OpenNamed("test")}
	focused := func() string {
		raw, _ := os.ReadFile(os.Getenv("FOCUS"))
		return string(raw)
	}
	launched := make(chan string, 3)
	quit := make(chan struct{})
	prev := studioLaunch
	defer func() { close(quit); studioLaunch = prev }()
	studioLaunch = func(target studioTarget, _, start string) (func() error, error) {
		launched <- start
		return func() error {
			if start == "share" {
				return errStudioStarting
			}
			<-quit
			return nil
		}, nil
	}
	for _, section := range []string{"design", "share"} {
		d.studio([]string{"open", section})
		select {
		case got := <-launched:
			if got != section {
				t.Fatal(got)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no launch for %s", section)
		}
	}
	if focused() != "" {
		t.Fatal("focused before startup")
	}
	bus := fakeBusClient(t, "studio", 4703, "studio")
	hubWaitFor(t, func() bool { return strings.Count(focused(), "act app.focus ryoku-card-studio") == 2 })
	if cmds := bus.cmds(); len(cmds) != 2 || strings.Count(focused(), "act app.focus ryoku-card-studio") != 2 ||
		!((cmds[0].Args[0] == "" && cmds[1].Args[0] == "share") || (cmds[1].Args[0] == "" && cmds[0].Args[0] == "share")) {
		t.Fatalf("cold race: commands %v, focus %q", cmds, focused())
	}
	bus.conn.Close()
	busWaitFor(t, "old client to leave", func() bool { return !busServing("studio", "studio") })
	d = &daemon{wmc: wm.OpenNamed("test")}
	reconnected := fakeBusClient(t, "studio", 4703, "studio")
	d.studio([]string{"open", "assistant"})
	hubWaitFor(t, func() bool { return strings.Count(focused(), "act app.focus ryoku-card-studio") == 3 })
	if got := reconnected.cmds(); len(got) != 1 || got[0].Args[0] != "assistant" || len(launched) != 0 {
		t.Fatalf("restart: commands %v, focus %q", got, focused())
	}
}

func TestStudioFormSectionOpensElectronCold(t *testing.T) {
	bin := t.TempDir()
	stubStudioLauncher(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FOCUS", filepath.Join(bin, "focus"))
	writeCommandStub(t, bin, "ryoku-card-studio", "exit 1")
	writeCommandStub(t, bin, "ryoku-wm-test", `echo "$*" > "$FOCUS"`)
	calls := fakeQs(t, func(_ context.Context, n int) ([]byte, []byte, error) {
		if n == 1 {
			return nil, []byte("No running instances"), nil
		}
		return nil, nil, nil
	})
	_, starts := fakeStudioLaunch(t)
	d := &daemon{wmc: wm.OpenNamed("test")}
	d.studio([]string{"open", "layout"})
	hubWaitFor(t, func() bool { b, _ := os.ReadFile(os.Getenv("FOCUS")); return len(b) > 0 })
	if b, _ := os.ReadFile(os.Getenv("FOCUS")); string(b) != "act app.focus ryoku-card-studio\n" || len(calls()) != 2 || !reflect.DeepEqual(starts(), []string{"layout"}) {
		t.Fatalf("form section cold: qs %v, start %v, focus %q", calls(), starts(), b)
	}
}

// R14, both ways with the real launcher script and no daemon: Electron is the Studio, and when it
// cannot start (exit 78, no WebGL2) the same open lands in the QML Studio on the same section;
// RYOKU_CARD_STUDIO=qml never runs Electron at all.
func TestDirectStudioElectronFallsBackToQML(t *testing.T) {
	launcherScript, err := os.ReadFile("../../../apps/card-studio/bin/ryoku-card-studio")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, mode, electron, want string }{
		{"electron runs", "", "echo electron \"$@\" >> \"$LOG\"", "--section design --project 0123456789ab"},
		{"no WebGL2", "", "echo electron >> \"$LOG\"; exit 78", "qs -p /cfg/quickshell/hub/studio design/0123456789ab"},
		{"qml override", "qml", "echo electron >> \"$LOG\"", "qs -p /cfg/quickshell/hub/studio design/0123456789ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, bin := t.TempDir(), t.TempDir()
			stubStudioLauncher(t, filepath.Join(app, "bin"))
			t.Setenv("XDG_CONFIG_HOME", "/cfg")
			t.Setenv("RYOKU_CARD_STUDIO", tc.mode)
			t.Setenv("XDG_RUNTIME_DIR", bin)
			t.Setenv("RYOKU_STUDIO_START", "")
			t.Setenv("LOG", filepath.Join(bin, "log"))
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			for _, dir := range []string{"bin", "electron"} {
				if err := os.Mkdir(filepath.Join(app, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(app, "bin/ryoku-card-studio"), launcherScript, 0o755); err != nil {
				t.Fatal(err)
			}
			writeCommandStub(t, filepath.Join(app, "electron"), "electron", tc.electron)
			// an `ipc call` finds no running studio; any other call is a start
			writeCommandStub(t, bin, "qs", `case "$*" in *" ipc "*) echo "No running instances" >&2; exit 1;; esac; echo "qs $* $RYOKU_STUDIO_START" >> "$LOG"`)
			if err := directStudio([]string{"open", "design", "0123456789ab"}); err != nil {
				t.Fatal(err)
			}
			hubWaitFor(t, func() bool { b, _ := os.ReadFile(os.Getenv("LOG")); return strings.Contains(string(b), tc.want) })
			if b, _ := os.ReadFile(os.Getenv("LOG")); tc.mode == "qml" && strings.Contains(string(b), "electron") {
				t.Fatalf("the override ran Electron: %q", b)
			}
		})
	}
}

func TestStudioColdCommands(t *testing.T) {
	for _, tc := range []struct {
		installed              bool
		section, lock, command string
	}{
		{false, "picture", "ryoku-card-studio", "qs -p /cfg/quickshell/hub/studio picture"},
		{false, "design", "ryoku-card-studio", "qs -p /cfg/quickshell/hub/studio design"},
		{true, "words/0123456789ab", "ryoku-card-studio", "ryoku-card-studio --section words --project 0123456789ab"},
		{true, "design/0123456789ab", "ryoku-card-studio", "ryoku-card-studio --section design --project 0123456789ab"},
		{true, "create", "ryoku-card-studio", "ryoku-card-studio --section create"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			bin := t.TempDir()
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			t.Setenv("XDG_RUNTIME_DIR", bin)
			t.Setenv("RYOKU_STUDIO_START", "")
			t.Setenv("LOG", filepath.Join(bin, "log"))
			writeCommandStub(t, bin, "qs", `echo "qs $* $RYOKU_STUDIO_START" > "$LOG"`)
			if tc.installed {
				stubStudioLauncher(t, bin)
				writeCommandStub(t, bin, "ryoku-card-studio", `echo "ryoku-card-studio $*" > "$LOG"`)
			} else {
				stubStudioLauncher(t, "")
			}
			t.Setenv("XDG_CONFIG_HOME", "/cfg")
			wait, err := studioLaunch(studioRoute(), "", tc.section)
			if err != nil {
				t.Fatal(err)
			}
			if err := wait(); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(os.Getenv("LOG")); err != nil || strings.TrimSpace(string(b)) != tc.command {
				t.Fatalf("launch = %q, want %q: %v", b, tc.command, err)
			}
			if _, err := os.Stat(qsLockPath(tc.lock)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// a cold open starts the one studio on its section, Create when none is named
func TestStudioOpenColdStartsOnTheSection(t *testing.T) {
	stubStudioLauncher(t, "")
	for _, tc := range []struct{ line, start string }{
		{"studio open words", "words"},
		{"studio open resources", "resources"},
		{"studio open", "create"},
		{"studio open nonsense", "design"},
		{"studio open submit 0123456789ab", "submit/0123456789ab"},
	} {
		t.Run(tc.line, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", "/cfg")
			calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
				return nil, []byte("No running instances for this config.\n"), nil
			})
			launches, starts := fakeStudioLaunch(t)
			d := &daemon{wmc: wm.OpenNamed("does-not-exist")}
			if got := d.dispatch(tc.line); got != "ok" {
				t.Fatalf("dispatch = %q, want ok", got)
			}
			hubWaitFor(t, func() bool { return launches() == 1 })
			time.Sleep(50 * time.Millisecond)
			if got := starts(); !reflect.DeepEqual(got, []string{tc.start}) {
				t.Fatalf("launch start sections = %q, want [%s]", got, tc.start)
			}
			if got := calls(); len(got) != 1 {
				t.Fatalf("qs calls = %q, want only the one probe", got)
			}
		})
	}
}

// with the daemon down, `studio open` still starts the studio on the section
func TestStudioOpenWithoutTheDaemonLaunchesOnTheSection(t *testing.T) {
	stubStudioLauncher(t, "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances for this config.\n"), nil
	})
	launches, starts := fakeStudioLaunch(t)
	if err := sendCommand("studio open badge"); err != nil {
		t.Fatalf("studio open with the daemon down: %v", err)
	}
	if n := launches(); n != 1 {
		t.Fatalf("launches = %d, want 1", n)
	}
	if got := starts(); !reflect.DeepEqual(got, []string{"badge"}) {
		t.Fatalf("launch start sections = %q, want [badge]", got)
	}
}

func TestHubScreenScales(t *testing.T) {
	cases := []struct {
		name     string
		settings map[string]any
		want     string
	}{
		{"no displays", map[string]any{}, ""},
		{"no scales", map[string]any{"displays": map[string]any{"bar": map[string]any{}}}, ""},
		{"sorted, unscaled skipped", map[string]any{"displays": map[string]any{"ui_scale": map[string]any{
			"HDMI-A-1": 1.25, "eDP-1": 1.0, "DP-2": 0.8,
		}}}, "DP-2=0.8;HDMI-A-1=1.25"},
		{"clamped like the shell", map[string]any{"displays": map[string]any{"ui_scale": map[string]any{
			"DP-1": 3.0, "DP-2": 0.2,
		}}}, "DP-1=2;DP-2=0.5"},
		{"bad entries dropped", map[string]any{"displays": map[string]any{"ui_scale": map[string]any{
			"DP-1": "1.5", "DP-2": -1.0, "a=b": 1.5, "c;d": 1.5, "DP-3": 1.5,
		}}}, "DP-3=1.5"},
	}
	for _, c := range cases {
		if got := hubScreenScales(c.settings); got != c.want {
			t.Errorf("%s: hubScreenScales = %q, want %q", c.name, got, c.want)
		}
	}
}

func sameBusCmd(got, want busCmd) bool {
	if got.Target != want.Target || got.Fn != want.Fn || got.Prop != want.Prop || len(got.Args) != len(want.Args) {
		return false
	}
	for i := range want.Args {
		if got.Args[i] != want.Args[i] {
			return false
		}
	}
	return true
}

func hubWaitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

// lock status is the reference check: it prints locked or unlocked and, per the
// exit-0-either-way contract, never fails. With no lock marker it is unlocked; a
// marker left behind by a killed locker is stale and cleared, so a crash does
// not report a locked screen that is really open.
func TestLockStatus(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("XDG_SESSION_ID", "test")
	oldRunning, oldProof := lockProcessRunning, lockProofValid
	lockProcessRunning = func() bool { return false }
	lockProofValid = func() bool { return false }
	defer func() {
		lockProcessRunning, lockProofValid = oldRunning, oldProof
	}()
	d := &daemon{}
	if got := d.dispatch("lock status"); got != "unlocked" {
		t.Fatalf("dispatch(lock status) with no marker = %q, want unlocked", got)
	}
	marker := lockMarker()
	if err := os.WriteFile(marker, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := d.dispatch("lock status"); got != "unlocked" {
		t.Fatalf("dispatch(lock status) with a stale marker = %q, want unlocked", got)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Errorf("stale lock marker not cleared")
	}
}

func TestLockQuiesceRejectsNewLaunches(t *testing.T) {
	d := &daemon{}
	if got := d.dispatch("lock-quiesce"); got != "ok" {
		t.Fatalf("lock-quiesce = %q, want ok", got)
	}
	if got := d.dispatch("lock"); got != "err lock: generation cutover is in progress" {
		t.Fatalf("lock after quiesce = %q", got)
	}
}

func TestLockSessionRejectsAnotherLogin1Session(t *testing.T) {
	t.Setenv("XDG_SESSION_ID", "session-a")
	d := &daemon{}
	const want = "err lock: requested login1 session is not owned by this daemon"
	if got := d.dispatch("lock session session-b"); got != want {
		t.Fatalf("dispatch(lock session session-b) = %q, want %q", got, want)
	}
}

func TestUnlockPrepareRejectsAnotherLogin1Session(t *testing.T) {
	t.Setenv("XDG_SESSION_ID", "session-a")
	d := &daemon{}
	const want = "err unlock-prepare: requested login1 session is not owned by this daemon"
	if got := d.dispatch("unlock-prepare session session-b"); got != want {
		t.Fatalf("dispatch(unlock-prepare session session-b) = %q, want %q", got, want)
	}
}

func TestStudioAndHubUseShellGarbageCollection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("PATH", dir)
	t.Setenv(gcTimeLimitEnv, "")
	if err := os.Unsetenv(gcTimeLimitEnv); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/flock", []byte("#!/bin/sh\nprintf %s \"$QV4_GC_TIMELIMIT\" > \"$XDG_RUNTIME_DIR/gc\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0", "7"} {
		if want != "0" {
			t.Setenv(gcTimeLimitEnv, want)
		}
		qmlStudio := func(scales, start string) (func() error, error) {
			return studioLaunch(studioTarget{appID: "ryoku-card-studio", config: "studio"}, scales, start)
		}
		for _, launch := range []func(string, string) (func() error, error){qmlStudio, hubLaunch} {
			wait, err := launch("", "")
			if err != nil {
				t.Fatal(err)
			}
			if err = wait(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(dir + "/gc")
			if err != nil || string(got) != want {
				t.Fatalf("GC limit %q, want %q (%v)", got, want, err)
			}
		}
	}
}

func TestStudioUse(t *testing.T) {
	bin := t.TempDir()
	d := &daemon{}
	for _, installed := range []string{bin, ""} {
		stubStudioLauncher(t, installed)
		for _, mode := range []string{"electron", "qml", "electron"} {
			if got := d.dispatch("studio use " + mode); got != "ok" {
				t.Fatal(got)
			}
			_, err := os.Stat(filepath.Join(ryokuConfigDir(), "card-studio-qml"))
			if (err == nil) != (mode == "qml") {
				t.Fatalf("marker after use %s: %v", mode, err)
			}
			for _, override := range []string{"", "qml", "electron"} {
				t.Setenv("RYOKU_CARD_STUDIO", override)
				want := installed != "" && (override == "electron" || override == "" && mode == "electron")
				if got := studioRoute(); (got.launcher != "") != want {
					t.Fatalf("installed %q, marker %s, override %q: %+v", installed, mode, override, got)
				}
			}
		}
		if err := directStudio([]string{"use", "qml"}); err != nil {
			t.Fatal(err)
		}
		t.Setenv("RYOKU_CARD_STUDIO", "")
		if studioRoute().config != "studio" {
			t.Fatal("direct switch ignored")
		}
		if err := directStudio([]string{"use", "electron"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"use"}, {"use", "other"}, {"use", "qml", "extra"}} {
		if !strings.HasPrefix(d.studio(args), "err ") || directStudio(args) == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestStudioElectronFindsWarmFallback(t *testing.T) {
	bin := t.TempDir()
	stubStudioLauncher(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FOCUS", filepath.Join(bin, "focus"))
	writeCommandStub(t, bin, "ryoku-wm-test", `echo "$*" >> "$FOCUS"`)
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, nil, nil })
	launches, _ := fakeStudioLaunch(t)
	d := &daemon{wmc: wm.OpenNamed("test")}
	if got := d.dispatch("studio open design 0123456789ab"); got != "ok" {
		t.Fatal(got)
	}
	hubWaitFor(t, func() bool {
		data, _ := os.ReadFile(os.Getenv("FOCUS"))
		return string(data) == "act app.focus ryoku-card-studio\n"
	})
	want := ipcArgv("studio", "studio", "open", "design/0123456789ab")
	if !reflect.DeepEqual(calls(), [][]string{want}) || launches() != 0 {
		t.Fatalf("warm fallback: calls %v, launches %d", calls(), launches())
	}
}

func TestStudioLaunchEnvironment(t *testing.T) {
	bin := t.TempDir()
	stubStudioLauncher(t, bin)
	fakeQs(t, func(context.Context, int) ([]byte, []byte, error) { return nil, []byte("No running instances"), nil })
	t.Setenv("LOG", filepath.Join(bin, "log"))
	t.Setenv("XDG_RUNTIME_DIR", bin)
	writeCommandStub(t, bin, "ryoku-card-studio", `echo "$*|$RYOKU_STUDIO_START|$QT_SCREEN_SCALE_FACTORS|$RYOKU_STUDIO_QML|$RYOKU_STUDIO_LOCK" > "$LOG"`)
	if err := os.MkdirAll(ryokuConfigDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ryokuConfigDir(), "shell.json"), []byte(`{"displays":{"ui_scale":{"DP-1":0.8}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, direct := range []bool{true, false} {
		os.Remove(os.Getenv("LOG"))
		if direct {
			if err := directStudio([]string{"open"}); err != nil {
				t.Fatal(err)
			}
		} else {
			wait, err := studioLaunch(studioRoute(), "DP-1=0.8", studioStart(""))
			if err != nil {
				t.Fatal(err)
			}
			if err = wait(); err != nil {
				t.Fatal(err)
			}
		}
		var got []byte
		hubWaitFor(t, func() bool {
			got, _ = os.ReadFile(os.Getenv("LOG"))
			return len(got) > 0
		})
		// A bare direct open keeps a running window's section, and its
		// fallback takes the lock the daemon's flock would have held.
		want := "--section create|create|DP-1=0.8|" + qsSelect("studio")[1] + "|\n"
		if direct {
			want = "|create|DP-1=0.8|" + qsSelect("studio")[1] + "|" + qsLockPath("ryoku-card-studio") + "\n"
		}
		if string(got) != want {
			t.Fatalf("direct=%v: %q, want %q", direct, got, want)
		}
	}
}

// R28: while Electron starts, the bus is asked every tick and qs, a process
// each time, only about once a second for a QML fallback
func TestStudioColdStartProbesQsSparingly(t *testing.T) {
	bin := t.TempDir()
	calls := fakeQs(t, func(context.Context, int) ([]byte, []byte, error) {
		return nil, []byte("No running instances"), nil
	})
	stubStudioLauncher(t, bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FOCUS", filepath.Join(bin, "focus"))
	writeCommandStub(t, bin, "ryoku-wm-test", `echo "$*" >> "$FOCUS"`)
	launches, _ := fakeStudioLaunch(t)
	d := &daemon{wmc: wm.OpenNamed("test")}
	d.studio([]string{"open", "design"})
	time.Sleep(1500 * time.Millisecond)
	bus := fakeBusClient(t, "studio", 4704, "studio")
	focused := func() bool {
		b, _ := os.ReadFile(os.Getenv("FOCUS"))
		return string(b) == "act app.focus ryoku-card-studio\n"
	}
	hubWaitFor(t, focused)
	if n := len(calls()); !focused() || launches() != 1 || len(bus.cmds()) != 1 || n > 3 {
		t.Fatalf("cold start: %d qs probes, %d launches, bus %v, focused %v", n, launches(), bus.cmds(), focused())
	}
}

// Electron waits up to 20 s for its WebGL2 check before it serves the bus.
func TestStudioWaitOutlastsElectronsStartupCheck(t *testing.T) {
	if studioStartWait < 25*time.Second {
		t.Fatalf("studioStartWait = %v, shorter than Electron's 20 s check plus margin", studioStartWait)
	}
}

// With the QML Studio asked for while Electron holds the lock, the person is
// told at once instead of watching nothing happen for the whole wait.
func TestStudioModeSwitchWhileElectronRunsNotifies(t *testing.T) {
	fakeBusClient(t, "studio", 4710, "studio")
	var said []string
	prev := studioNotify
	t.Cleanup(func() { studioNotify = prev })
	studioNotify = func(text string) { said = append(said, text) }
	start := time.Now()
	target := studioTarget{appID: "ryoku-card-studio", config: "studio"}
	if studioAwait(target, "design", func() error { return errStudioStarting }) {
		t.Fatal("reported a QML Studio that never opened")
	}
	if len(said) != 1 || said[0] == "" || time.Since(start) > 5*time.Second {
		t.Fatalf("notices %q after %v", said, time.Since(start))
	}
}
