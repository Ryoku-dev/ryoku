package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	wm "ryoku-wm"
)

// Two properties must survive any rewrite here:
//
// A focus change emits straight from the event line without waiting for a
// compositor query, because the shell daemon resolves a surface target on every
// keypress from it.
//
// Other changes are debounced into a refresh of only the affected sections, so
// a burst costs one query pass instead of a storm.

// Half a 60 Hz frame: folds a burst, never a visible stale beat.
const resyncDebounce = 8 * time.Millisecond

// Hyprland publishes no native move/resize event. A visible floating window can
// therefore move without another event, so sample only while one is present.
// Unchanged frames are suppressed by watchState.publish.
const geometryPoll = 250 * time.Millisecond

const reconnectBackoff = 500 * time.Millisecond

// runWatch streams every frame kind, or only the ones named in args. A narrowed
// watch skips the reads it does not need, which keeps a burst cheap for a
// consumer that only wants one kind.
func runWatch(args []string) error {
	want := map[wm.FrameKind]bool{}
	for _, a := range args {
		want[wm.FrameKind(a)] = true
	}
	wants := func(k wm.FrameKind) bool { return len(want) == 0 || want[k] }
	return streamWatch(wants)
}

func streamWatch(wants func(wm.FrameKind) bool) error {
	enc := json.NewEncoder(stdout)
	emit := func(f wm.Frame) {
		// Flush per frame: the consumer is a live shell, and an unflushed focus
		// frame is a bar that never updates.
		if enc.Encode(f) != nil || stdout.Flush() != nil {
			os.Exit(0)
		}
	}

	for {
		ensureLiveSignature()
		path := eventSocketPath()
		if path == "" {
			time.Sleep(reconnectBackoff)
			continue
		}
		conn, err := net.Dial("unix", path)
		if err != nil {
			time.Sleep(reconnectBackoff)
			continue
		}
		// focusedmon only fires on change, so a single-monitor session would
		// never populate the cache from events alone.
		consume(conn, emit, wants)
		_ = conn.Close()
		time.Sleep(reconnectBackoff)
	}
}

func consume(conn net.Conn, emit func(wm.Frame), wants func(wm.FrameKind) bool) {
	consumeWithGeometryPoll(conn, emit, wants, geometryPoll)
}

func consumeWithGeometryPoll(conn net.Conn, emit func(wm.Frame), wants func(wm.FrameKind) bool, poll time.Duration) {
	state := newWatchState(emit, wants)
	state.refresh(refreshAll)
	emit(wm.Frame{Kind: wm.FrameReady})
	pending := time.NewTimer(time.Hour)
	if !pending.Stop() {
		<-pending.C
	}
	defer pending.Stop()

	var geometryTicker *time.Ticker
	var geometryTick <-chan time.Time
	geometryPolling := false
	setGeometryPolling := func(enabled bool) {
		if enabled == geometryPolling {
			return
		}
		geometryPolling = enabled
		if enabled {
			if geometryTicker == nil {
				geometryTicker = time.NewTicker(poll)
			} else {
				geometryTicker.Reset(poll)
			}
			geometryTick = geometryTicker.C
			return
		}
		geometryTicker.Stop()
		select {
		case <-geometryTicker.C:
		default:
		}
		geometryTick = nil
	}
	defer func() {
		if geometryTicker != nil {
			geometryTicker.Stop()
		}
	}()
	updateGeometryPolling := func() {
		setGeometryPolling(wants(wm.FrameWindows) && visibleFloatingWindow(state))
	}
	updateGeometryPolling()

	done := make(chan struct{})
	defer close(done)
	lines := make(chan string, 256)
	go func() {
		defer close(lines)
		scan := bufio.NewScanner(conn)
		for scan.Scan() {
			select {
			case lines <- scan.Text():
			case <-done:
				return
			}
		}
	}()

	armed := false
	var dirty refreshMask
	geometryDirty := false
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return
			}
			if mon, isFocus := parseFocusedMon(line); isFocus {
				state.publish(wm.Frame{Kind: wm.FrameFocus, FocusedOutput: mon})
			}
			if name, removed := parseMonitorRemoved(line); removed {
				// A removed output must not linger until the debounce: the next
				// keybind would target a dead monitor.
				state.publish(wm.Frame{Kind: wm.FrameFocus, FocusedOutput: focusedFallback(name)})
			}
			eventDirty := state.event(line)
			if refreshGeometryOnEvent(line) {
				geometryDirty = true
				eventDirty &^= refreshWindows
			}
			dirty |= eventDirty
			if dirty == 0 && !geometryDirty {
				continue
			}
			if !armed {
				armed = true
				pending.Reset(resyncDebounce)
			}
		case <-pending.C:
			armed = false
			state.refresh(dirty)
			if geometryDirty && dirty&refreshWindows == 0 {
				state.refreshWindowGeometry()
			}
			dirty = 0
			geometryDirty = false
			updateGeometryPolling()
		case <-geometryTick:
			state.refreshWindowGeometry()
			updateGeometryPolling()
		}
	}
}

func refreshGeometryOnEvent(line string) bool {
	name, _, ok := strings.Cut(line, ">>")
	if !ok {
		return false
	}
	switch name {
	case "activewindow", "activewindowv2", "togglegroup", "moveintogroup", "moveoutofgroup", "pin":
		return true
	}
	return false
}

func visibleFloatingWindow(state *watchState) bool {
	for _, window := range state.windows {
		if !window.Floating {
			continue
		}
		for _, monitor := range state.monitors {
			if monitorDisabled(monitor) {
				continue
			}
			if window.Workspace == workspaceKey(monitor.ActiveWorkspace.ID, monitor.ActiveWorkspace.Name) {
				return true
			}
			if (monitor.SpecialWorkspace.ID != 0 || monitor.SpecialWorkspace.Name != "") &&
				window.Workspace == workspaceKey(monitor.SpecialWorkspace.ID, monitor.SpecialWorkspace.Name) {
				return true
			}
		}
	}
	return false
}

type hyprMonitor struct {
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Scale         float64 `json:"scale"`
	Focused       bool    `json:"focused"`
	Make          string  `json:"make"`
	Model         string  `json:"model"`
	PhysicalWidth int     `json:"physicalWidth"`
	// Read through monitorDisabled, never on its own: hyprland-git reported it
	// true for a live DPMS-awake output.
	Disabled              bool     `json:"disabled"`
	X                     int      `json:"x"`
	Y                     int      `json:"y"`
	RefreshRate           float64  `json:"refreshRate"`
	Transform             int      `json:"transform"`
	VRR                   bool     `json:"vrr"`
	AvailableModes        []string `json:"availableModes"`
	MirrorOf              string   `json:"mirrorOf"`
	ColorManagementPreset string   `json:"colorManagementPreset"`
	SdrBrightness         float64  `json:"sdrBrightness"`
	ActiveWorkspace       struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"activeWorkspace"`
	SpecialWorkspace struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"specialWorkspace"`
}

// monitorDisabled says whether an output is off. Hyprland's own flag is not
// enough: hyprland-git reported it true on a plainly active output, focused and
// holding a workspace. Neither is the size: 0.56 keeps a disabled output's last
// mode, so a phantom turned off in Displays read as on and the next Apply turned
// it back on. An output is off when it has no mode, or when Hyprland flags it and
// it holds no workspace and mirrors nothing (a mirror has no workspace of its
// own). The same rule lives in ryoku-monitor's monitors_json.
func monitorDisabled(m hyprMonitor) bool {
	if m.Width <= 0 || m.Height <= 0 {
		return true
	}
	mirroring := m.MirrorOf != "" && m.MirrorOf != "none"
	return m.Disabled && m.ActiveWorkspace.ID == 0 && m.ActiveWorkspace.Name == "" && !mirroring
}

// Read once per resync and threaded through, so workspaces and windows do not
// each re-query the monitor list to resolve a name.
func readMonitors() ([]hyprMonitor, error) {
	out, err := query("monitors", "all")
	if err != nil {
		return nil, err
	}
	var mons []hyprMonitor
	if err := json.Unmarshal(out, &mons); err != nil {
		return nil, err
	}
	return mons, nil
}

func configuredHyprVRR() map[string]bool {
	path := os.Getenv("RYOKU_MONITORS_APPLIED")
	if path == "" {
		path = filepath.Join(configHome(), "ryoku", "monitors-applied.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var saved struct {
		Monitors []struct {
			Output string `json:"output"`
			VRR    int    `json:"vrr"`
		} `json:"monitors"`
	}
	if json.Unmarshal(raw, &saved) != nil {
		return nil
	}
	out := make(map[string]bool, len(saved.Monitors))
	for _, monitor := range saved.Monitors {
		if monitor.Output != "" {
			out[monitor.Output] = monitor.VRR != 0
		}
	}
	return out
}

// Position always rides the frame because Wm.windows uses global logical
// geometry and consumers need an output origin to recover output-local placement.
// Width and Height are the logical rectangle the seam promises (Hyprland's own
// width and height are the mode's pixels); the physical mode rides Mode.
// full adds rotation, VRR and physical modes for the display editor.
func monitorOutputs(mons []hyprMonitor, full bool) []wm.Output {
	outputs := make([]wm.Output, 0, len(mons))
	var configuredVRR map[string]bool
	if full {
		configuredVRR = configuredHyprVRR()
	}
	for _, m := range mons {
		width, height := logicalSize(m)
		o := wm.Output{
			Name:            m.Name,
			Width:           width,
			Height:          height,
			Scale:           m.Scale,
			Focused:         m.Focused,
			ActiveWorkspace: workspaceKey(m.ActiveWorkspace.ID, m.ActiveWorkspace.Name),
			Make:            m.Make,
			Model:           m.Model,
			PhysicalWidth:   m.PhysicalWidth,
			Disabled:        monitorDisabled(m),
			X:               m.X,
			Y:               m.Y,
		}
		if full {
			o.Transform = m.Transform
			o.VRR = m.VRR
			if configured, ok := configuredVRR[m.Name]; ok {
				o.VRR = configured
			}
			modes := make([]string, 0, len(m.AvailableModes))
			for _, am := range m.AvailableModes {
				modes = append(modes, hyprModeString(am))
			}
			o.Modes = modes
			o.Mode = currentHyprMode(m, modes)
			o.Mirror = mirrorName(m.MirrorOf, mons)
			o.ColorMode = hyprColorMode(m.ColorManagementPreset)
			o.SdrBrightness = m.SdrBrightness
		}
		outputs = append(outputs, o)
	}
	return outputs
}

// logicalSize is the rectangle an output covers in the global layout: its mode
// divided by its scale, turned on its side by a quarter-turn transform, as
// Hyprland lays it out (its x and y are already logical). A scale Hyprland does
// not report leaves the mode as it is.
func logicalSize(m hyprMonitor) (int, int) {
	w, h := float64(m.Width), float64(m.Height)
	if m.Scale > 0 {
		w, h = w/m.Scale, h/m.Scale
	}
	if m.Transform%2 == 1 {
		w, h = h, w
	}
	return int(math.Round(w)), int(math.Round(h))
}

// hyprModeString strips Hyprland's trailing "Hz" so an advertised mode reads the
// same as niri's "WxH@rate" and round-trips cleanly back to hl.monitor.
func hyprModeString(s string) string {
	s = strings.TrimSpace(s)
	if n := len(s); n >= 2 && strings.EqualFold(s[n-2:], "Hz") {
		s = strings.TrimSpace(s[:n-2])
	}
	return s
}

// currentHyprMode picks the advertised mode matching the monitor's live width,
// height and refresh, so the editor's current mode is one the picker also lists.
func currentHyprMode(m hyprMonitor, modes []string) string {
	prefix := fmt.Sprintf("%dx%d@", m.Width, m.Height)
	want := int(m.RefreshRate + 0.5)
	for _, s := range modes {
		if !strings.HasPrefix(s, prefix) {
			continue
		}
		if f, err := strconv.ParseFloat(s[len(prefix):], 64); err == nil && int(f+0.5) == want {
			return s
		}
	}
	return fmt.Sprintf("%dx%d@%d", m.Width, m.Height, want)
}

// mirrorName turns Hyprland's mirrorOf into the source output's name. Hyprland
// reports the source's numeric monitor ID, but the editor and hl.monitor's
// mirror field key outputs by name, and an ID saved as a mirror can point at
// another display after a replug. The "none" sentinel reads as the empty
// string the neutral shape uses; a value that is already a name, or an ID no
// listed output holds, passes through.
func mirrorName(s string, mons []hyprMonitor) string {
	if s == "" || s == "none" {
		return ""
	}
	for _, m := range mons {
		if m.Name == s {
			return s
		}
	}
	for _, m := range mons {
		if strconv.Itoa(m.ID) == s {
			return m.Name
		}
	}
	return s
}

// hyprColorMode folds Hyprland's colour-management preset onto the neutral colour
// mode the editor shows: an HDR preset is hdr, sRGB/auto/none are srgb, anything
// else is a wide-gamut profile.
func hyprColorMode(preset string) string {
	switch preset {
	case "hdr", "hdredid":
		return "hdr"
	case "", "srgb", "auto":
		return "srgb"
	case "edid":
		return "edid"
	}
	return "wide"
}

func focusedName(mons []hyprMonitor) string {
	for _, m := range mons {
		if m.Focused {
			return m.Name
		}
	}
	return ""
}

func readWorkspaces(mons []hyprMonitor) []wm.Workspace {
	out, err := query("workspaces")
	if err != nil {
		return nil
	}
	var raw []struct {
		ID            int    `json:"id"`
		Name          string `json:"name"`
		Monitor       string `json:"monitor"`
		Windows       int    `json:"windows"`
		HasFullscreen bool   `json:"hasfullscreen"`
		TiledLayout   string `json:"tiledLayout"`
	}
	if json.Unmarshal(out, &raw) != nil {
		return nil
	}
	// Active is per output, not per session, so it comes from the monitor list.
	active := make(map[string]bool, len(mons))
	for _, m := range mons {
		if k := workspaceKey(m.ActiveWorkspace.ID, m.ActiveWorkspace.Name); k != "" {
			active[k] = true
		}
	}
	list := make([]wm.Workspace, 0, len(raw))
	for _, w := range raw {
		key := workspaceKey(w.ID, w.Name)
		index := 0
		if w.ID > 0 {
			index = w.ID
		} else if parsed, err := strconv.Atoi(w.Name); err == nil && parsed > 0 {
			index = parsed
		}
		list = append(list, wm.Workspace{
			ID:     key,
			Name:   w.Name,
			Output: w.Monitor,
			Index:  index,
			Active: active[key],
			// A negative id is how Hyprland marks a scratchpad workspace.
			Special:    w.ID < 0 || strings.HasPrefix(w.Name, "special:"),
			Windows:    w.Windows,
			Fullscreen: w.HasFullscreen,
			Layout:     w.TiledLayout,
		})
	}
	return list
}

type hyprClient struct {
	Address   string `json:"address"`
	Class     string `json:"class"`
	Title     string `json:"title"`
	Pid       int    `json:"pid"`
	Monitor   int    `json:"monitor"`
	Floating  bool   `json:"floating"`
	At        []int  `json:"at"`
	Size      []int  `json:"size"`
	Workspace struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"workspace"`
	FocusHistoryID int `json:"focusHistoryID"`
}

func readWindows(mons []hyprMonitor) []wm.Window {
	out, err := query("clients")
	if err != nil {
		return nil
	}
	return decodeWindows(out, mons)
}

func decodeWindows(raw []byte, mons []hyprMonitor) []wm.Window {
	var clients []hyprClient
	if json.Unmarshal(raw, &clients) != nil {
		return nil
	}
	// The client list reports a monitor index while everything else uses names.
	names := make(map[int]string, len(mons))
	for _, m := range mons {
		names[m.ID] = m.Name
	}
	list := make([]wm.Window, 0, len(clients))
	for _, c := range clients {
		w := wm.Window{
			ID:         c.Address,
			AppID:      c.Class,
			Title:      c.Title,
			Pid:        c.Pid,
			Workspace:  workspaceKey(c.Workspace.ID, c.Workspace.Name),
			Output:     names[c.Monitor],
			FocusOrder: c.FocusHistoryID,
			Floating:   c.Floating,
		}
		if len(c.At) == 2 {
			w.X, w.Y = c.At[0], c.At[1]
			w.Placed = true
		}
		if len(c.Size) == 2 {
			w.Width, w.Height = c.Size[0], c.Size[1]
		}
		list = append(list, w)
	}
	return list
}

// BlueZ media controls can take the seat's main flag on hotplug.
// Hyprland appends a number when several devices share a name.
var mediaKeyboard = regexp.MustCompile(`(?i)\((avrcp|mcs)\)(-[0-9]+)?$`)

func readKeyboard(previous string) (string, []string, string) {
	out, err := query("devices")
	if err != nil {
		return "", nil, ""
	}
	var devs struct {
		Keyboards []struct {
			Name         string `json:"name"`
			ActiveKeymap string `json:"active_keymap"`
			Layout       string `json:"layout"`
			Main         bool   `json:"main"`
		} `json:"keyboards"`
	}
	if json.Unmarshal(out, &devs) != nil {
		return "", nil, ""
	}
	main, fallback := -1, -1
	for i, k := range devs.Keyboards {
		if k.Main {
			main = i
		}
		if mediaKeyboard.MatchString(k.Name) {
			continue
		}
		// Follow the previous keyboard across a switch affecting all
		// devices. At startup use the first usable non-media keyboard.
		if previous != "" && k.Name == previous {
			fallback = i
		} else if fallback < 0 && usableKeymap(k.ActiveKeymap) {
			fallback = i
		}
	}
	if main < 0 {
		return "", nil, ""
	}
	k := devs.Keyboards[main]
	if mediaKeyboard.MatchString(k.Name) {
		if fallback < 0 {
			return "", nil, ""
		}
		k = devs.Keyboards[fallback]
	}
	if !usableKeymap(k.ActiveKeymap) {
		return "", nil, ""
	}
	var all []string
	for _, l := range strings.Split(k.Layout, ",") {
		if l = strings.TrimSpace(l); l != "" {
			all = append(all, l)
		}
	}
	return k.ActiveKeymap, all, k.Name
}

// usableKeymap reports whether an active_keymap is a real layout rather than the
// empty string or Hyprland's transient "ERROR" transition sentinel.
func usableKeymap(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && !strings.EqualFold(s, "error")
}

// runState is one snapshot for callers that ask once and exit.
func runState() error {
	if !live() {
		return fmt.Errorf("state: no live Hyprland session")
	}
	mons, err := readMonitors()
	if err != nil {
		return err
	}
	active, all, _ := readKeyboard("")
	snap := wm.Snapshot{
		FocusedOutput:   focusedName(mons),
		Outputs:         monitorOutputs(mons, true),
		Workspaces:      readWorkspaces(mons),
		Windows:         readWindows(mons),
		KeyboardLayout:  active,
		KeyboardLayouts: all,
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(snap)
}

// The name is what a dispatcher accepts and what a user recognises; the id is
// the fallback for an unnamed workspace.
func workspaceKey(id int, name string) string {
	if name != "" {
		return name
	}
	if id == 0 {
		return ""
	}
	return strconv.Itoa(id)
}

// Queried, not guessed: Hyprland refocuses a survivor on unplug, and naming the
// wrong one would send the next surface to a monitor that is gone.
func focusedFallback(gone string) string {
	mons, err := readMonitors()
	if err != nil {
		return ""
	}
	if focused := focusedName(mons); focused != gone {
		return focused
	}
	return ""
}

// Both event versions carry the monitor name first; v2 only changes the
// workspace field from a name to an ID.
func parseFocusedMon(line string) (string, bool) {
	ev, data, ok := strings.Cut(line, ">>")
	if !ok || (ev != "focusedmon" && ev != "focusedmonv2") {
		return "", false
	}
	mon, _, _ := strings.Cut(data, ",")
	if mon == "" {
		return "", false
	}
	return mon, true
}

func parseMonitorRemoved(line string) (string, bool) {
	ev, data, ok := strings.Cut(line, ">>")
	if !ok || ev != "monitorremoved" {
		return "", false
	}
	name := strings.TrimSpace(data)
	if name == "" {
		return "", false
	}
	return name, true
}
