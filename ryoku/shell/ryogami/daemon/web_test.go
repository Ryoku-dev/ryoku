package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestOutputLaunchInfoKeepsLogicalDimensions(t *testing.T) {
	prev := outputs
	outputs = &outputCache{
		outs: []wm.Output{{
			Name: "DP-1", X: -1600, Y: 0, Width: 1600, Height: 900,
			Scale: 1.2, Model: "KG272 S",
		}},
		probed: true,
	}
	t.Cleanup(func() { outputs = prev })

	x, y, width, height, scale, model := outputLaunchInfo("DP-1")
	if x != -1600 || y != 0 || width != 1600 || height != 900 {
		t.Fatalf("launch rect = %d,%d %dx%d, want -1600,0 1600x900", x, y, width, height)
	}
	if scale != 1.2 || model != "KG272 S" {
		t.Fatalf("scale=%v model=%q", scale, model)
	}
}

func TestWebPayloadMergesOverridesAndFps(t *testing.T) {
	d := newSettingsDaemon(t)
	cache := t.TempDir()
	d.cfg.Paths.Cache = cache
	d.store = openStore(cache)
	d.workshop = newWorkshopLib(d)
	root := t.TempDir()
	if err := d.persistSetting("paths.steamWorkshop", root); err != nil {
		t.Fatal(err)
	}
	if err := d.persistSetting("weRender.fps", 60); err != nil {
		t.Fatal(err)
	}
	const id = "3388459280"
	dir := filepath.Join(root, id)
	writeWEProject(t, dir, map[string]interface{}{
		"type": "web", "file": "index.html", "title": "Matrix Rain",
		"general": map[string]interface{}{"properties": map[string]interface{}{
			"color": map[string]interface{}{"type": "color", "value": "0 1 0"},
			"speed": map[string]interface{}{"type": "slider", "value": 30},
			"font":  map[string]interface{}{"type": "textinput", "value": "monospace"},
		}},
	})
	touch(t, filepath.Join(dir, "index.html"))
	d.workshop.props.setValue(id, "color", "1 0 0")
	d.workshop.props.setValue(id, "font", "serif")

	var payload struct {
		Properties map[string]map[string]interface{} `json:"properties"`
		General    map[string]interface{}            `json:"general"`
	}
	if err := json.Unmarshal([]byte(d.webPayloadJSON(id, dir)), &payload); err != nil {
		t.Fatalf("payload json: %v", err)
	}
	if got := payload.Properties["color"]["value"]; got != "1 0 0" {
		t.Fatalf("color override = %v", got)
	}
	if got := payload.Properties["speed"]["value"]; got != float64(30) {
		t.Fatalf("speed default = %v", got)
	}
	if got := payload.Properties["font"]["value"]; got != "serif" {
		t.Fatalf("font override = %v", got)
	}
	if got := payload.General["fps"]; got != float64(60) {
		t.Fatalf("general fps = %v", got)
	}
	root, entry, err := webEntry(dir, "index.html")
	if err != nil || root == "" || entry != "index.html" {
		t.Fatalf("webEntry = %q, %q, %v", root, entry, err)
	}
	if _, _, err := webEntry(dir, "../outside.html"); err == nil {
		t.Fatal("webEntry accepted a path outside the item directory")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}

func TestWebManagerSharesHelperAndRoutesOutputs(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false // never pkill the user's live helper from a unit test
	defer m.Stop()

	waitLog := func(want string, count int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			b, _ := os.ReadFile(logPath)
			if strings.Count(string(b), want) >= count {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("helper log missing %d x %q; got:\n%s", count, want, b)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	helperPID := func() int {
		t.Helper()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.helper == nil || m.helper.cmd == nil || m.helper.cmd.Process == nil {
			t.Fatal("helper is not running")
		}
		return m.helper.cmd.Process.Pid
	}
	countInLog := func(sub string) int {
		b, _ := os.ReadFile(logPath)
		return strings.Count(string(b), sub)
	}

	props1 := `{"properties":{"a":{"value":1}},"general":{"fps":60}}`
	if _, _, err := m.Show("3388459280", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, props1, "Cover"); err != nil {
		t.Fatalf("Show: %v", err)
	}
	waitLog("VDP-1\t/tmp/item\tindex.html\tCover\t", 1)
	waitLog("VDP-2\t/tmp/item\tindex.html\tCover\t", 1)
	waitLog("PDP-1\t"+props1, 1)
	waitLog("PDP-2\t"+props1, 1)
	pid := helperPID()
	m.mu.Lock()
	firstGen := m.slots["DP-1"].viewGen
	m.mu.Unlock()
	if firstGen == 0 {
		t.Fatal("Show did not assign a view generation")
	}

	props2 := `{"properties":{"a":{"value":2}},"general":{"fps":60}}`
	if _, _, err := m.Show("3388459280", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, props2, "Cover"); err != nil {
		t.Fatalf("Show update: %v", err)
	}
	waitLog("PDP-1\t"+props2, 1)
	waitLog("PDP-2\t"+props2, 1)
	if got := countInLog("VDP-1\t"); got != 1 {
		t.Fatalf("property update recreated DP-1 view: %d V lines", got)
	}
	if got := countInLog("VDP-2\t"); got != 1 {
		t.Fatalf("property update recreated DP-2 view: %d V lines", got)
	}
	if helperPID() != pid {
		t.Fatal("property update restarted the shared helper")
	}
	m.mu.Lock()
	sameGen := m.slots["DP-1"].viewGen
	m.mu.Unlock()
	if sameGen != firstGen {
		t.Fatalf("property update changed view generation: %d -> %d", firstGen, sameGen)
	}

	props3 := `{"properties":{"a":{"value":3}},"general":{"fps":60}}`
	if _, _, err := m.Show("3388459280", "/tmp/item", "other.html", []string{"DP-1"}, props3, "Cover"); err != nil {
		t.Fatalf("Show replace: %v", err)
	}
	waitLog("VDP-1\t/tmp/item\tother.html\tCover\t", 1)
	waitLog("PDP-1\t"+props3, 1)
	if got := countInLog("VDP-2\t"); got != 1 {
		t.Fatalf("changing DP-1 recreated DP-2 view: %d V lines", got)
	}
	if helperPID() != pid {
		t.Fatal("changing one output restarted the shared helper")
	}
	m.mu.Lock()
	nextGen := m.slots["DP-1"].viewGen
	m.mu.Unlock()
	if nextGen <= firstGen {
		t.Fatalf("replacing the page kept view generation %d", firstGen)
	}

	m.StopOutputs([]string{"DP-1"})
	waitLog("RDP-1\n", 1)
	m.mu.Lock()
	_, stillDP2 := m.slots["DP-2"]
	stillHelper := m.helper != nil
	m.mu.Unlock()
	if !stillDP2 || !stillHelper {
		t.Fatalf("after removing DP-1: dp2=%v helper=%v", stillDP2, stillHelper)
	}

	m.StopOutputs([]string{"DP-2"})
	m.mu.Lock()
	remaining := len(m.slots)
	helperGone := m.helper == nil
	m.mu.Unlock()
	if remaining != 0 || !helperGone {
		t.Fatalf("after removing last output: slots=%d helperGone=%v", remaining, helperGone)
	}
}

func TestWebRespawnSurvivesPartialStop(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false
	defer m.Stop()

	waitFor := func(cond func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", what)
	}
	countLog := func(sub string) int {
		b, _ := os.ReadFile(logPath)
		return strings.Count(string(b), sub)
	}
	props := `{"properties":{},"general":{"fps":60}}`
	if _, _, err := m.Show("3388459280", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, props, "Cover"); err != nil {
		t.Fatalf("Show: %v", err)
	}
	waitFor(func() bool {
		return countLog("VDP-1\t") >= 1 && countLog("VDP-2\t") >= 1
	}, "initial views")

	m.mu.Lock()
	proc := m.helper.cmd.Process
	m.mu.Unlock()
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}
	waitFor(func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.helper == nil
	}, "helper exit")
	// Both a stop for an output with no web view and a real partial stop may
	// happen during the respawn delay; the surviving slot must still recover.
	m.StopOutputs([]string{"UNKNOWN"})
	m.StopOutputs([]string{"DP-1"})

	waitFor(func() bool {
		return countLog("VDP-2\t") >= 2
	}, "respawned DP-2 view")
	m.mu.Lock()
	_, dp2 := m.slots["DP-2"]
	_, dp1 := m.slots["DP-1"]
	helperUp := m.helper != nil
	m.mu.Unlock()
	if !dp2 || dp1 || !helperUp {
		t.Fatalf("after respawn: dp2=%v dp1=%v helper=%v", dp2, dp1, helperUp)
	}
	if got := countLog("VDP-1\t"); got != 1 {
		t.Fatalf("removed DP-1 was recreated on respawn: %d V lines", got)
	}
}

func TestWebViewStateReportsReadyAndLost(t *testing.T) {
	m := newWebManager()
	m.reap = false
	h := &webHelper{}
	m.helper = h
	m.slots["DP-1"] = &webSlot{output: "DP-1", weID: "42", viewGen: 42, live: false}
	type event struct {
		output, weID string
		live         bool
	}
	var events []event
	m.onViewLive = func(output, weID string, live bool) {
		events = append(events, event{output, weID, live})
	}

	m.handleHelperLine(h, "READY DP-1 41")
	if m.outputLive("DP-1") || len(events) != 0 {
		t.Fatal("a superseded view generation changed DP-1")
	}
	m.handleHelperLine(h, "READY DP-1 42")
	if !m.outputLive("DP-1") {
		t.Fatal("READY did not mark DP-1 live")
	}
	m.handleHelperLine(h, "LOST DP-1 41")
	if !m.outputLive("DP-1") {
		t.Fatal("a superseded LOST cleared the current view")
	}
	m.handleHelperLine(h, "LOST DP-1 42")
	if m.outputLive("DP-1") {
		t.Fatal("LOST did not clear DP-1 live")
	}
	if len(events) != 2 || events[0] != (event{"DP-1", "42", true}) || events[1] != (event{"DP-1", "42", false}) {
		t.Fatalf("state callbacks = %+v", events)
	}
	m.handleHelperLine(&webHelper{}, "READY DP-1 42")
	if len(events) != 2 {
		t.Fatal("a stale helper changed view state")
	}
}

func TestWebPausedSelectionLoadsThenStops(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	body := "#!/bin/sh\nwhile IFS= read -r line; do\n" +
		"  printf '%s\\n' \"$line\" >> \"$FAKE_WEB_LOG\"\n" +
		"  case \"$line\" in\n" +
		"    V*)\n" +
		"      part=${line#V}\n" +
		"      out=${part%%\t*}\n" +
		"      gen=${line##*\t}\n" +
		"      printf 'READY %s %s\\n' \"$out\" \"$gen\"\n" +
		"      ;;\n" +
		"  esac\n" +
		"done\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false
	defer m.Stop()
	ready := make(chan struct{}, 1)
	m.onViewLive = func(_ string, _ string, live bool) {
		if live {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	}
	m.Pause(true)
	if _, _, err := m.Show("42", "/tmp/item", "index.html", []string{"DP-1"}, `{"properties":{},"general":{}}`, "Cover"); err != nil {
		t.Fatalf("Show while paused: %v", err)
	}
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("paused selection never reported ready")
	}
	m.mu.Lock()
	h := m.helper
	pid := h.cmd.Process.Pid
	m.mu.Unlock()
	readState := func() string {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		if err != nil {
			return ""
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "State:") {
				return strings.TrimSpace(strings.TrimPrefix(line, "State:"))
			}
		}
		return ""
	}
	deadline := time.Now().Add(2 * time.Second)
	for !strings.HasPrefix(readState(), "T") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := readState(); !strings.HasPrefix(got, "T") {
		t.Fatalf("paused ready helper state = %q, want stopped", got)
	}
	if !m.outputLive("DP-1") {
		t.Fatal("paused ready view should remain live over its still")
	}
	m.Pause(false)
	deadline = time.Now().Add(2 * time.Second)
	for strings.HasPrefix(readState(), "T") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := readState(); strings.HasPrefix(got, "T") {
		t.Fatalf("resumed helper state = %q, want running", got)
	}
}

func TestWebSurfaceLivePreservesStill(t *testing.T) {
	w := newWallSurface()
	w.showWeb("/still.png", "Cover")
	def := w.snapshot().Default
	if def.Live || !def.web || def.Path != "/still.png" {
		t.Fatalf("web still entry = %+v", def)
	}
	w.setWebLive([]string{"DP-1"}, true)
	out, ok := w.snapshot().Outputs["DP-1"]
	if !ok || !out.Live || out.Path != "/still.png" || out.Revision != def.Revision {
		t.Fatalf("live override = %+v ok=%v", out, ok)
	}
	w.setWebLive([]string{"DP-1"}, false)
	if out := w.snapshot().Outputs["DP-1"]; out.Live || out.Revision != def.Revision {
		t.Fatalf("still override after LOST = %+v", out)
	}
	w.show("/other.png", "Cover", nil, false, false, videoClip{})
	w.setWebLive([]string{"DP-1"}, true)
	if w.snapshot().Default.Live {
		t.Fatal("setWebLive changed a non-web frame")
	}
}

func TestWebAudioSettingsReachHelper(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false
	defer m.Stop()

	waitLog := func(want string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			b, _ := os.ReadFile(logPath)
			if strings.Contains(string(b), want) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("helper log missing %q; got:\n%s", want, b)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	const props = `{"properties":{},"general":{"fps":60}}`
	if _, _, err := m.ShowWithAudio("42", "/tmp/item", "index.html", []string{"DP-1"}, props, "Cover",
		map[string]bool{"DP-1": false}, map[string]int{"DP-1": 35}); err != nil {
		t.Fatalf("Show: %v", err)
	}
	waitLog("VDP-1\t/tmp/item\tindex.html\tCover\t")
	b, _ := os.ReadFile(logPath)
	var viewLine string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VDP-1\t") {
			viewLine = line
			break
		}
	}
	fields := strings.Split(viewLine, "\t")
	if len(fields) != 13 || fields[10] != "0" || fields[11] != "35" {
		t.Fatalf("view command audio fields = %#v (line %q)", fields, viewLine)
	}

	if _, _, err := m.ShowWithAudio("42", "/tmp/item", "index.html", []string{"DP-1"}, props, "Cover",
		map[string]bool{"DP-1": true}, map[string]int{"DP-1": 20}); err != nil {
		t.Fatalf("Show audio update: %v", err)
	}
	waitLog("SDP-1\t1\t20")
	if got := strings.Count(string(mustReadFile(t, logPath)), "VDP-1\t"); got != 1 {
		t.Fatalf("audio update recreated the view: %d V lines", got)
	}

	unmute := false
	vol := 55
	m.SetAudio(&unmute, &vol, []string{"DP-1"})
	waitLog("SDP-1\t0\t55")
	m.mu.Lock()
	slot := m.slots["DP-1"]
	gotMute, gotVol := slot.mute, slot.volume
	m.mu.Unlock()
	if gotMute || gotVol != 55 {
		t.Fatalf("slot audio = mute %v volume %d, want false 55", gotMute, gotVol)
	}

	if muted, got := webOutputAudio("DP-1", map[string]bool{"*": false}, map[string]int{"*": 30}, wallAudio{mute: true, volume: 100}); muted || got != 30 {
		t.Fatalf("wildcard audio = %v %d, want false 30", muted, got)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWebPausedPropertyEditBrieflyResumesHelper(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	body := "#!/bin/sh\nwhile IFS= read -r line; do\n" +
		"  printf '%s\\n' \"$line\" >> \"$FAKE_WEB_LOG\"\n" +
		"  case \"$line\" in\n" +
		"    V*)\n" +
		"      part=${line#V}\n" +
		"      out=${part%%\t*}\n" +
		"      gen=${line##*\t}\n" +
		"      printf 'READY %s %s\\n' \"$out\" \"$gen\"\n" +
		"      ;;\n" +
		"  esac\n" +
		"done\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false
	defer m.Stop()
	ready := make(chan struct{}, 1)
	m.onViewLive = func(_ string, _ string, live bool) {
		if live {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	}
	m.Pause(true)
	props1 := `{"properties":{"a":{"value":1}},"general":{}}`
	if _, _, err := m.Show("42", "/tmp/item", "index.html", []string{"DP-1"}, props1, "Cover"); err != nil {
		t.Fatalf("Show while paused: %v", err)
	}
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("paused selection never reported ready")
	}
	m.mu.Lock()
	h := m.helper
	pid := h.cmd.Process.Pid
	m.mu.Unlock()
	readState := func() string {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		if err != nil {
			return ""
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "State:") {
				return strings.TrimSpace(strings.TrimPrefix(line, "State:"))
			}
		}
		return ""
	}
	waitStopped := func() {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for !strings.HasPrefix(readState(), "T") && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if got := readState(); !strings.HasPrefix(got, "T") {
			t.Fatalf("paused helper state = %q, want stopped", got)
		}
	}
	waitStopped()

	waitLog := func(want string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			b, _ := os.ReadFile(logPath)
			if strings.Contains(string(b), want) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("paused helper did not process %q; log:\n%s", want, b)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	props2 := `{"properties":{"a":{"value":2}},"general":{}}`
	if _, _, err := m.Show("42", "/tmp/item", "index.html", []string{"DP-1"}, props2, "Cover"); err != nil {
		t.Fatalf("paused property update: %v", err)
	}
	waitLog("PDP-1\t" + props2)
	waitStopped()

	if _, _, err := m.ShowWithAudio("42", "/tmp/item", "index.html", []string{"DP-1"}, props2, "Cover",
		map[string]bool{"DP-1": true}, map[string]int{"DP-1": 25}); err != nil {
		t.Fatalf("paused audio update: %v", err)
	}
	waitLog("SDP-1\t1\t25")
	waitStopped()

	unmute := false
	volume := 60
	m.SetAudio(&unmute, &volume, []string{"DP-1"})
	waitLog("SDP-1\t0\t60")
	waitStopped()

	if _, _, err := m.Show("42", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, props2, "Cover"); err != nil {
		t.Fatalf("paused second output: %v", err)
	}
	waitLog("VDP-2\t")
	waitStopped()
	m.StopOutputs([]string{"DP-2"})
	waitLog("RDP-2")
	waitStopped()
	m.mu.Lock()
	_, hasDP1 := m.slots["DP-1"]
	_, hasDP2 := m.slots["DP-2"]
	m.mu.Unlock()
	if !hasDP1 || hasDP2 {
		t.Fatalf("after paused removal: DP-1=%v DP-2=%v", hasDP1, hasDP2)
	}
}

func TestDriveWEWebMissingHelperKeepsStill(t *testing.T) {
	prev := outputs
	outputs = &outputCache{outs: []wm.Output{{Name: "DP-1", Width: 1600, Height: 900, Scale: 1}}, probed: true}
	t.Cleanup(func() { outputs = prev })

	d, root, _ := newWorkshopScanDaemon(t)
	d.surface = newWallSurface()
	d.video = newVideoPlayer()
	d.web = newWebManager()
	d.web.bin = filepath.Join(t.TempDir(), "missing-web")
	d.web.reap = false
	defer d.web.Stop()
	const id = "3739550944"
	dir := writeWorkshopItem(t, root, id, `{"type":"web","file":"index.html","preview":"preview.jpg"}`,
		map[string]string{"index.html": "<html></html>", "preview.jpg": "x"})
	if err := d.driveWE(id, dir, nil, nil, nil, nil); err != nil {
		t.Fatalf("missing web helper should keep the still, got error: %v", err)
	}
	frame := d.surface.snapshot().Default
	if frame.Preview || frame.Live || !frame.web || frame.Path != filepath.Join(dir, "preview.jpg") {
		t.Fatalf("fallback frame = %+v", frame)
	}
}

func TestWebCommitReplacesPreviewWhenViewReused(t *testing.T) {
	prev := outputs
	outputs = &outputCache{outs: []wm.Output{{Name: "DP-1", Width: 1600, Height: 900, Scale: 1}}, probed: true}
	t.Cleanup(func() { outputs = prev })

	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	d, root, _ := newWorkshopScanDaemon(t)
	d.surface = newWallSurface()
	d.video = newVideoPlayer()
	d.web = newWebManager()
	d.web.bin = script
	d.web.reap = false
	defer d.web.Stop()
	const id = "3739550945"
	itemDir := writeWorkshopItem(t, root, id, `{"type":"web","file":"index.html","preview":"preview.jpg"}`,
		map[string]string{"index.html": "<html></html>", "preview.jpg": "x"})
	if err := d.driveWE(id, itemDir, nil, nil, nil, nil); err != nil {
		t.Fatalf("initial web apply: %v", err)
	}
	if err := d.previewWallpaper(filepath.Join(itemDir, "preview.jpg"), nil); err != nil {
		t.Fatalf("preview: %v", err)
	}
	if !d.surface.snapshot().Default.Preview {
		t.Fatal("preview did not publish")
	}
	if err := d.driveWE(id, itemDir, nil, nil, nil, nil); err != nil {
		t.Fatalf("re-commit web wallpaper: %v", err)
	}
	frame := d.surface.snapshot().Default
	if frame.Preview || !frame.web || frame.Live || frame.Path != filepath.Join(itemDir, "preview.jpg") {
		t.Fatalf("committed web frame still covered by preview: %+v", frame)
	}
}

func TestSetAudioRoutesToWebManager(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	m := newWebManager()
	m.bin = script
	m.reap = false
	defer m.Stop()
	d := newSettingsDaemon(t)
	d.cfg.Paths.Cache = t.TempDir()
	d.surface = newWallSurface()
	d.web = m
	saveJSON(filepath.Join(d.cfg.Paths.Cache, "outputs.json"), map[string]map[string]interface{}{
		"*": {"type": "we", "path": "/tmp/item", "mute": true, "volume": 40},
	})
	if _, _, err := m.ShowWithAudio("42", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, `{"properties":{},"general":{}}`, "Cover",
		map[string]bool{"DP-1": true, "DP-2": true}, map[string]int{"DP-1": 40, "DP-2": 40}); err != nil {
		t.Fatalf("Show: %v", err)
	}
	unmute := false
	vol := 25
	d.setAudio(&unmute, &vol, []string{"DP-1"})
	deadline := time.Now().Add(3 * time.Second)
	for {
		b, _ := os.ReadFile(logPath)
		if strings.Contains(string(b), "SDP-1\t0\t25") {
			if strings.Contains(string(b), "SDP-2") {
				t.Fatalf("audio change for DP-1 reached DP-2; log:\n%s", b)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("daemon audio change did not reach web helper; log:\n%s", b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	m.mu.Lock()
	dp1, dp2 := m.slots["DP-1"], m.slots["DP-2"]
	got1Mute, got1Vol := dp1.mute, dp1.volume
	got2Mute, got2Vol := dp2.mute, dp2.volume
	m.mu.Unlock()
	if got1Mute || got1Vol != 25 {
		t.Fatalf("DP-1 audio = mute %v volume %d, want false 25", got1Mute, got1Vol)
	}
	if !got2Mute || got2Vol != 40 {
		t.Fatalf("DP-2 audio = mute %v volume %d, want true 40", got2Mute, got2Vol)
	}
}

func TestRestoreDuckedAudioUsesEffectiveAssignments(t *testing.T) {
	prev := outputs
	outputs = &outputCache{outs: []wm.Output{
		{Name: "DP-1", Width: 1600, Height: 900, Scale: 1},
		{Name: "DP-2", Width: 1600, Height: 900, Scale: 1},
	}, probed: true}
	t.Cleanup(func() { outputs = prev })

	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat >> \"$FAKE_WEB_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WEB_LOG", logPath)
	t.Setenv("PATH", dir)

	d, _, cache := newWorkshopScanDaemon(t)
	d.surface = newWallSurface()
	d.web = newWebManager()
	d.web.bin = script
	d.web.reap = false
	defer d.web.Stop()
	m := d.web
	if _, _, err := m.ShowWithAudio("42", "/tmp/item", "index.html", []string{"DP-1", "DP-2"}, `{"properties":{},"general":{}}`, "Cover",
		map[string]bool{"DP-1": true, "DP-2": true}, map[string]int{"DP-1": 10, "DP-2": 10}); err != nil {
		t.Fatalf("Show: %v", err)
	}
	saveJSON(filepath.Join(cache, "outputs.json"), map[string]map[string]interface{}{
		"*": {"type": "we", "path": "/tmp/item", "mute": true, "volume": 30},
	})
	d.workspaces = newWorkspaceManager(d)
	target := workspaceTarget{Provider: "test", ID: "ws-2", Name: "two", Output: "DP-2"}
	key := workspaceKey(target.Provider, target.ID)
	d.workspaces.active = map[string]workspaceTarget{"DP-2": target}
	d.workspaces.state.Assignments = map[string]workspaceWall{
		key: {Provider: "test", ID: "ws-2", Name: "two", Output: "DP-2", Type: "we", WeID: "42", Mute: false, Volume: 70},
	}
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d.restoreDuckedAudio()
	deadline := time.Now().Add(3 * time.Second)
	for {
		b, _ := os.ReadFile(logPath)
		if strings.Contains(string(b), "SDP-1\t1\t30") && strings.Contains(string(b), "SDP-2\t0\t70") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("duck restore did not use effective assignments; log:\n%s", b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	m.mu.Lock()
	dp1, dp2 := m.slots["DP-1"], m.slots["DP-2"]
	got1Mute, got1Vol := dp1.mute, dp1.volume
	got2Mute, got2Vol := dp2.mute, dp2.volume
	m.mu.Unlock()
	if !got1Mute || got1Vol != 30 {
		t.Fatalf("DP-1 restored mute %v volume %d, want true 30", got1Mute, got1Vol)
	}
	if got2Mute || got2Vol != 70 {
		t.Fatalf("DP-2 restored mute %v volume %d, want false 70", got2Mute, got2Vol)
	}
}

func TestRestartHelperPublishesLostBeforeReplacement(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-web")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec /bin/cat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := newWebManager()
	m.bin = script
	m.reap = false
	defer m.Stop()
	m.slots = map[string]*webSlot{
		"DP-1": {
			output: "DP-1", weID: "42", live: true,
			viewCmd: "VDP-1\t/tmp/item\tindex.html\tCover\t0\t0\t1600\t900\t1\tModel\t1\t100\t1",
		},
		"DP-2": {
			output: "DP-2", weID: "42", live: false,
			viewCmd: "VDP-2\t/tmp/item\tindex.html\tCover\t0\t0\t1600\t900\t1\tModel\t1\t100\t2",
		},
	}
	type event struct {
		output, weID string
		live         bool
	}
	var events []event
	sawNoHelper := false
	m.onViewLive = func(output, weID string, live bool) {
		if m.helper == nil {
			sawNoHelper = true
		}
		events = append(events, event{output, weID, live})
	}
	m.helper = &webHelper{}

	m.mu.Lock()
	err := m.restartHelperLocked()
	m.mu.Unlock()
	if err != nil {
		t.Fatalf("restartHelperLocked: %v", err)
	}
	if len(events) != 1 || events[0] != (event{"DP-1", "42", false}) {
		t.Fatalf("lost callbacks = %+v, want DP-1 false", events)
	}
	if !sawNoHelper {
		t.Fatal("lost callback fired after the replacement helper started")
	}
	if m.outputLive("DP-1") {
		t.Fatal("restarted slot still reports live")
	}
}
