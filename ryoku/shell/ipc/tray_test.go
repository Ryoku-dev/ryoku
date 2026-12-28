package main

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	wm "ryoku-wm"
)

// argbToRGBA rewrites each pixel from ARGB (network order) to RGBA.
func TestArgbToRGBA(t *testing.T) {
	in := []byte{1, 2, 3, 4, 5, 6, 7, 8} // (A,R,G,B) = (1,2,3,4) and (5,6,7,8)
	want := []byte{2, 3, 4, 1, 6, 7, 8, 5}
	if got := argbToRGBA(in); !bytes.Equal(got, want) {
		t.Errorf("argbToRGBA = %v, want %v", got, want)
	}
}

// selectBestPixmap picks the size closest to the target and rejects a pixmap
// whose byte length cannot hold its claimed dimensions.
func TestSelectBestPixmap(t *testing.T) {
	px := func(w, h int) trayPixmap { return trayPixmap{W: w, H: h, Data: make([]byte, w*h*4)} }
	pixmaps := []trayPixmap{px(16, 16), px(32, 32), px(22, 22), px(48, 48)}
	if best := selectBestPixmap(pixmaps, 24); best == nil || best.W != 22 {
		t.Fatalf("selectBestPixmap picked %v, want 22x22 (nearest 24)", best)
	}
	invalid := []trayPixmap{{W: 24, H: 24, Data: []byte{1, 2, 3}}, {W: 0, H: 0}}
	if selectBestPixmap(invalid, 24) != nil {
		t.Errorf("selectBestPixmap accepted an undersized or empty pixmap")
	}
	if selectBestPixmap(nil, 24) != nil {
		t.Errorf("selectBestPixmap(nil) = non-nil")
	}
}

// resolveTrayIcon is the full precedence chain: per-item themed path, then theme
// name, then nearest pixmap converted to RGBA, then the generic fallback, with
// the Ryoku attention-icon override on top.
func TestResolveTrayIcon(t *testing.T) {
	none := func(string) bool { return false }

	got := resolveTrayIcon(trayIconInput{IconName: "app", IconThemePath: "/icons"},
		func(p string) bool { return p == "/icons/app.png" })
	if got.Path != "/icons/app.png" || got.Name != "" {
		t.Errorf("themed path = %+v, want Path=/icons/app.png", got)
	}

	got = resolveTrayIcon(trayIconInput{IconName: "app", IconThemePath: "/icons"}, none)
	if got.Name != "app" || got.Path != "" {
		t.Errorf("theme-name fallback = %+v, want Name=app", got)
	}

	got = resolveTrayIcon(trayIconInput{IconName: "app"}, none)
	if got.Name != "app" {
		t.Errorf("plain name = %+v, want Name=app", got)
	}

	px := trayPixmap{W: 2, H: 1, Data: []byte{1, 2, 3, 4, 5, 6, 7, 8}}
	got = resolveTrayIcon(trayIconInput{IconPixmaps: []trayPixmap{px}}, none)
	if got.RGBA == nil || got.W != 2 || !bytes.Equal(got.RGBA, []byte{2, 3, 4, 1, 6, 7, 8, 5}) {
		t.Errorf("pixmap fallback = %+v, want converted rgba", got)
	}

	got = resolveTrayIcon(trayIconInput{}, none)
	if got.Name != "application-x-executable-symbolic" {
		t.Errorf("empty input = %+v, want the generic executable icon", got)
	}

	// Ryoku divergence: NeedsAttention prefers the attention icon.
	got = resolveTrayIcon(trayIconInput{Status: "NeedsAttention", IconName: "app", AttentionName: "urgent"}, none)
	if got.Name != "urgent" {
		t.Errorf("attention name = %+v, want Name=urgent", got)
	}
	apx := trayPixmap{W: 1, H: 1, Data: []byte{9, 8, 7, 6}}
	got = resolveTrayIcon(trayIconInput{Status: "NeedsAttention", IconName: "ordinary", AttentionPixmaps: []trayPixmap{apx}}, none)
	if got.RGBA == nil || !bytes.Equal(got.RGBA, []byte{8, 7, 6, 9}) {
		t.Errorf("attention pixmap = %+v, want converted attention rgba", got)
	}
}

// parseTrayService splits a registration string into bus name and object path,
// defaulting the path and falling back to the caller when only a path is given.
func TestParseTrayService(t *testing.T) {
	cases := []struct {
		service, sender, wantBus, wantPath string
	}{
		{":1.42", "", ":1.42", "/StatusNotifierItem"},
		{"", ":1.7", ":1.7", "/StatusNotifierItem"},
		{"/org/x/Item", ":1.9", ":1.9", "/org/x/Item"},
		{":1.5/org/ayatana/NotificationItem/x", "", ":1.5", "/org/ayatana/NotificationItem/x"},
	}
	for _, c := range cases {
		bus, path := parseTrayService(c.service, c.sender)
		if bus != c.wantBus || string(path) != c.wantPath {
			t.Errorf("parseTrayService(%q,%q) = (%q,%q), want (%q,%q)", c.service, c.sender, bus, path, c.wantBus, c.wantPath)
		}
	}
}

func trayTestBus(t *testing.T) func() *dbus.Conn {
	t.Helper()
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon not installed")
	}
	cmd := exec.Command(bin, "--session", "--nofork", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	connect := func() *dbus.Conn {
		c, err := dbus.Connect(strings.TrimSpace(addr))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	return connect
}

func TestTrayRegisteredSignalCarriesBusName(t *testing.T) {
	connect := trayTestBus(t)
	watcher, host, app := connect(), connect(), connect()
	ts := &trayState{conn: watcher, items: map[string]*trayItem{}, isWatcher: true}
	if err := watcher.Export(ts, dbus.ObjectPath(watcherPath), watcherIface); err != nil {
		t.Fatal(err)
	}
	if err := host.AddMatchSignal(dbus.WithMatchInterface(watcherIface)); err != nil {
		t.Fatal(err)
	}
	sigs := make(chan *dbus.Signal, 16)
	host.Signal(sigs)
	if err := watcher.AddMatchSignal(dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged")); err != nil {
		t.Fatal(err)
	}
	owners := make(chan *dbus.Signal, 16)
	watcher.Signal(owners)
	go func() {
		for sig := range owners {
			ts.dispatchSignal(sig)
		}
	}()
	register := func(service string) error {
		return app.Object(watcher.Names()[0], dbus.ObjectPath(watcherPath)).
			Call(watcherIface+".RegisterStatusNotifierItem", 0, service).Err
	}
	waitSignal := func(member, want string) {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case sig := <-sigs:
				if sig.Name != watcherIface+"."+member {
					continue
				}
				if len(sig.Body) != 1 || sig.Body[0] != want {
					t.Fatalf("%s body = %v, want [%s]", member, sig.Body, want)
				}
				return
			case <-timeout:
				t.Fatalf("no %s signal", member)
			}
		}
	}
	path := "/org/ayatana/NotificationItem/x"
	want := app.Names()[0] + path
	if err := register(path); err != nil {
		t.Fatal(err)
	}
	waitSignal("StatusNotifierItemRegistered", want)
	if err := register(path); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"/bad-path", "/bad//path", "/bad\npath", host.Names()[0]} {
		if err := register(bad); err == nil {
			t.Fatalf("accepted invalid or foreign registration %q", bad)
		}
	}
	ts.addItem("/bad-path", app.Names()[0])
	if got := ts.serviceList(); len(got) != 1 || got[0] != want {
		t.Fatalf("items = %v, want [%s]", got, want)
	}
	select {
	case sig := <-sigs:
		t.Fatalf("duplicate registration emitted %s", sig.Name)
	case <-time.After(50 * time.Millisecond):
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	waitSignal("StatusNotifierItemUnregistered", want)
	if got := ts.serviceList(); len(got) != 0 {
		t.Fatalf("disconnected app left items: %v", got)
	}

	// Simulate a late registration worker finishing after NameOwnerChanged
	// was already consumed. The failed property read must remove it.
	ts.addItem(want, "")
	waitSignal("StatusNotifierItemRegistered", want)
	waitSignal("StatusNotifierItemUnregistered", want)
	if got := ts.serviceList(); len(got) != 0 {
		t.Fatalf("late registration left a ghost: %v", got)
	}

	app = connect()
	name := "org.example.TrayTest"
	if _, err := app.RequestName(name, dbus.NameFlagAllowReplacement); err != nil {
		t.Fatal(err)
	}
	if err := register(name); err != nil {
		t.Fatal(err)
	}
	want = app.Names()[0] + "/StatusNotifierItem"
	waitSignal("StatusNotifierItemRegistered", want)
	if _, err := host.RequestName(name, dbus.NameFlagReplaceExisting); err != nil {
		t.Fatal(err)
	}
	waitSignal("StatusNotifierItemUnregistered", want)
}

func TestTrayPublishesOnlyReadyRegistrations(t *testing.T) {
	const key = ":1.27/StatusNotifierItem"
	item := &trayItem{Service: key}
	ts := &trayState{topic: newStateTopic(), items: map[string]*trayItem{key: item}, order: []string{key}}
	ts.publish()
	if !bytes.Equal(ts.topic.last, []byte(`{"items":[]}`)) {
		t.Fatalf("incomplete item leaked into the frame: %s", ts.topic.last)
	}
	item.ready = true
	item.Title = "Telegram"
	ts.publish()
	if !bytes.Contains(ts.topic.last, []byte("Telegram")) {
		t.Fatalf("ready item missing from the frame: %s", ts.topic.last)
	}
	ts.removeRegistration(key, &trayItem{Service: key})
	if ts.items[key] != item {
		t.Fatal("a stale read removed the replacement item")
	}
}

func TestPixmapIconPathFollowsContent(t *testing.T) {
	tr := &trayState{cacheDir: t.TempDir()}
	first, ok := tr.writeIcon(":1.5/StatusNotifierItem", []byte("idle"))
	if !ok {
		t.Fatal("write failed")
	}
	second, _ := tr.writeIcon(":1.5/StatusNotifierItem", []byte("in a call"))
	if first == second {
		t.Fatalf("a changed icon kept its path %s", first)
	}
	tr.dropCachedIcon(first, second)
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("old icon %s was not removed", first)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("current icon removed: %v", err)
	}
	tr.dropCachedIcon("/usr/share/icons/x.png", "")
}

func TestTraySignalPaths(t *testing.T) {
	a := &trayItem{owner: ":1.1", path: "/One", menuPath: "/Shared"}
	b := &trayItem{owner: a.owner, path: "/Two", menuPath: a.menuPath}
	state := trayState{items: map[string]*trayItem{"a": a, "b": b, "other": {owner: ":1.2", path: b.path, menuPath: a.menuPath}}}
	sig := &dbus.Signal{Sender: a.owner, Path: b.path}
	if got := state.signalItems(sig, false); len(got) != 1 || got[0] != b {
		t.Fatalf("item matches %v", got)
	}
	if len(state.signalItems(sig, true)) != 0 {
		t.Fatal("item path matched menu")
	}
	sig.Path = a.menuPath
	if len(state.signalItems(sig, true)) != 2 {
		t.Fatal("shared menu must refresh both items")
	}
}

func TestTrayCalls(t *testing.T) {
	connect := trayTestBus(t)
	host, app := connect(), connect()
	it := &trayItem{busName: app.Names()[0], path: "/Item", menuPath: "/Menu"}
	state := &trayState{conn: host, items: map[string]*trayItem{"app": it}, cacheDir: t.TempDir()}
	d := &daemon{}
	d.registerTrayCalls(state)
	calls := make(chan string, 8)
	methods := map[string]any{}
	for _, name := range []string{"Activate", "SecondaryActivate", "ContextMenu"} {
		methods[name] = func(x, y int32) *dbus.Error {
			if x == 12 && y == 34 {
				calls <- name
			}
			return nil
		}
	}
	methods["Scroll"] = func(delta int32, axis string) *dbus.Error {
		if delta == -120 {
			calls <- axis
		}
		return nil
	}
	if err := app.ExportMethodTable(methods, it.path, itemIface); err != nil {
		t.Fatal(err)
	}
	type layout struct {
		ID       int32
		Props    map[string]dbus.Variant
		Children []dbus.Variant
	}
	if err := app.ExportMethodTable(map[string]any{
		"AboutToShow": func(id int32) (bool, *dbus.Error) {
			if id == 42 {
				calls <- "child"
			} else if id == 0 {
				calls <- "root"
			}
			return true, nil
		},
		"GetLayout": func(int32, int32, []string) (uint32, layout, *dbus.Error) {
			return 1, layout{Props: map[string]dbus.Variant{
				"children-display": dbus.MakeVariant("submenu"),
				"shortcut":         dbus.MakeVariant([][]string{{"Control", "Q"}}),
			}}, nil
		},
		"Event": func(id int32, event string, _ dbus.Variant, _ uint32) *dbus.Error {
			if id == 7 {
				calls <- event
			}
			return nil
		},
	}, it.menuPath, menuIface); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, args, want string }{
		{"activate", `"x":12,"y":34`, "Activate"},
		{"secondaryActivate", `"x":12,"y":34`, "SecondaryActivate"},
		{"contextMenu", `"x":12,"y":34`, "ContextMenu"},
		{"scroll", `"delta":-120`, "vertical"},
		{"scroll", `"delta":-120,"orientation":"horizontal"`, "horizontal"},
		{"aboutToShow", `"item":0`, "root"},
		{"aboutToShow", `"item":42`, "child"},
		{"menuEvent", `"item":7`, "clicked"},
	} {
		if _, err := d.calls["tray."+tc.method]([]byte(`{"service":"app",` + tc.args + "}")); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-calls:
			if got != tc.want {
				t.Fatalf("%s got %s", tc.method, got)
			}
		case <-time.After(time.Second):
			t.Fatalf("missing %s", tc.want)
		}
	}
	if it.Menu == nil || !it.Menu.Submenu || it.Menu.Shortcut != "Control+Q" {
		t.Fatalf("layout: %+v", it.Menu)
	}
}

func TestTrayActivatePrefersWindow(t *testing.T) {
	connect := trayTestBus(t)
	host, app := connect(), connect()
	item := &trayItem{busName: app.Names()[0], path: "/Item"}
	activations := make(chan [2]int32, 4)
	if err := app.ExportMethodTable(map[string]any{
		"Activate": func(x, y int32) *dbus.Error {
			activations <- [2]int32{x, y}
			return nil
		},
	}, item.path, itemIface); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	focusLog := filepath.Join(dir, "focus")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TRAY_TEST_FOCUS", focusLog)
	script := `#!/bin/sh
if [ "$1" = caps ]; then
    printf '%s\n' "$TRAY_TEST_CAPS"
else
    printf '%s\n' "$*" > "$TRAY_TEST_FOCUS"
fi
`
	if err := os.WriteFile(filepath.Join(dir, "ryoku-wm-testwm"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &daemon{}
	d.registerTrayCalls(&trayState{conn: host, items: map[string]*trayItem{"app": item}})
	const click = `call tray.activate {"service":"app","x":12,"y":34}`
	window := func(id string, order int) wm.Window {
		return wm.Window{ID: id, Pid: os.Getpid(), FocusOrder: order}
	}
	old, recent, active := window("old", 5), window("recent", 2), window("active", 0)
	for _, tc := range []struct {
		name     string
		windows  []wm.Window
		history  bool
		focus    string
		activate bool
	}{
		{name: "one unfocused", windows: []wm.Window{recent}, focus: "act window.focus recent\n"},
		{name: "one focused toggles", windows: []wm.Window{active}, activate: true},
		{name: "no window", activate: true},
		{name: "MRU not first in frame", windows: []wm.Window{old, recent}, history: true, focus: "act window.focus recent\n"},
		{name: "MRU still selected after reordering", windows: []wm.Window{recent, old}, history: true, focus: "act window.focus recent\n"},
		{name: "active among several toggles", windows: []wm.Window{old, active, recent}, history: true, activate: true},
		{name: "no focus history", windows: []wm.Window{old, recent}, activate: true},
		{name: "tied ranks", windows: []wm.Window{recent, window("tied", 2)}, history: true, activate: true},
		{name: "unknown ranks", windows: []wm.Window{window("first", -1), window("second", -1)}, history: true, activate: true},
		{name: "known rank before unknown", windows: []wm.Window{window("unknown", -1), recent}, history: true, focus: "act window.focus recent\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caps := `{"name":"testwm"}`
			if tc.history {
				caps = `{"name":"testwm","supports":["focusHistory"]}`
			}
			t.Setenv("TRAY_TEST_CAPS", caps)
			d.wmc = wm.OpenNamed("testwm")
			d.wmWindows = tc.windows
			if reply := d.handleCall(click); reply != `{"ok":true}` {
				t.Fatal(reply)
			}
			select {
			case point := <-activations:
				if !tc.activate || point != [2]int32{12, 34} || len(activations) != 0 {
					t.Fatalf("unexpected Activate(%v)", point)
				}
			default:
				if tc.activate {
					t.Fatal("missing Activate")
				}
			}
			focus, err := os.ReadFile(focusLog)
			if tc.focus == "" && os.IsNotExist(err) {
				return
			}
			if err != nil || string(focus) != tc.focus {
				t.Fatalf("focus = %q, want %q, err = %v", focus, tc.focus, err)
			}
			if err := os.Remove(focusLog); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTrayWindowMatch(t *testing.T) {
	d := daemon{wmWindows: []wm.Window{{ID: "a", Pid: 10, FocusOrder: 1}, {ID: "b", Pid: 11, FocusOrder: 0}}}
	if id, needsHistory := d.trayWindow(10); id != "a" || needsHistory {
		t.Fatalf("unfocused match = %q, needs history = %t", id, needsHistory)
	}
	if id, _ := d.trayWindow(11); id != "" {
		t.Fatalf("active PID should not refocus %q", id)
	}
	if id, _ := d.trayWindow(0); id != "" {
		t.Fatalf("unknown PID selected %q", id)
	}
	d.wmWindows = append(d.wmWindows, wm.Window{ID: "c", Pid: 10, FocusOrder: 2})
	if id, needsHistory := d.trayWindow(10); id != "a" || !needsHistory {
		t.Fatalf("MRU match = %q, needs history = %t", id, needsHistory)
	}
}

func TestTrayArtworkUpdates(t *testing.T) {
	connect := trayTestBus(t)
	host, app := connect(), connect()
	it := &trayItem{Service: "app", busName: app.Names()[0], path: "/Item"}
	state := trayState{conn: host, cacheDir: t.TempDir(), items: map[string]*trayItem{"app": it}}
	type pixmap struct {
		W, H int32
		Data []byte
	}
	type tooltip struct {
		Name               string
		Pixels             []pixmap
		Title, Description string
	}
	pixels := []pixmap{{1, 1, []byte{255, 10, 20, 30}}}
	frames := make(chan map[string]dbus.Variant, 2)
	frames <- map[string]dbus.Variant{
		"IconName":            dbus.MakeVariant("ordinary"),
		"Status":              dbus.MakeVariant("NeedsAttention"),
		"AttentionIconPixmap": dbus.MakeVariant(pixels),
		"AttentionMovieName":  dbus.MakeVariant("alert"),
		"OverlayIconPixmap":   dbus.MakeVariant(pixels),
		"ToolTip":             dbus.MakeVariant(tooltip{"", pixels, "Title", "Body"}),
		"ItemIsMenu":          dbus.MakeVariant(true),
	}
	frames <- map[string]dbus.Variant{"IconName": dbus.MakeVariant("ordinary")}
	if err := app.ExportMethodTable(map[string]any{
		"GetAll": func(string) (map[string]dbus.Variant, *dbus.Error) { return <-frames, nil },
	}, it.path, propsIface); err != nil {
		t.Fatal(err)
	}
	state.refreshItem(it)
	if it.IconName != "" || !it.ItemIsMenu || it.AttentionMovie != "alert" || it.Tooltip.Title != "Title" || it.Tooltip.Description != "Body" {
		t.Fatalf("bad attention frame: %+v", it)
	}
	paths := []string{it.IconPath, it.OverlayPath, it.Tooltip.IconPath}
	for _, p := range paths {
		if !fileExists(p) {
			t.Fatalf("missing pixmap %q: %+v", p, it)
		}
	}
	state.refreshItem(it)
	if it.IconName != "ordinary" || it.OverlayName != "" || it.AttentionMovie != "" || it.ItemIsMenu {
		t.Fatalf("stale frame: %+v", it)
	}
	for _, p := range paths {
		if fileExists(p) {
			t.Fatalf("stale pixmap %q", p)
		}
	}
}
