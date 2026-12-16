package agentdesktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	wm "ryoku-wm"
)

// The accessibility tree, read over AT-SPI: what a screen reader sees of the
// focused app. A numbered element can be clicked, focused or filled by meaning
// rather than by pixels, which keeps working when the window moves.

const (
	atspiAccessible = "org.a11y.atspi.Accessible"
	atspiRegistry   = "org.a11y.atspi.Registry"
	atspiRoot       = "/org/a11y/atspi/accessible/root"
	uiNodeBudget    = 900
	uiElementLimit  = 300
)

// AT-SPI state bits, as AtspiStateType numbers them
var stateNames = map[int]string{4: "checked", 7: "editable", 10: "expanded", 12: "focused", 20: "pressed", 23: "selected", 36: "invalid", 33: "required"}

const (
	stateEnabled   = 8
	stateSensitive = 24
	stateShowing   = 25
	stateActive    = 1
	stateEditable  = 7
	stateFocusable = 11
	stateFocused   = 12
	// AtspiRole PASSWORD_TEXT, read as a number because GTK 4 reports its own
	// role names; a password field's text is never read
	rolePassword = 40
	// AtspiCoordType WINDOW: on Wayland a toolkit only knows where things are
	// inside its own window
	coordWindow = 1
)

var actionableRoles = []string{
	"push button", "toggle button", "check box", "radio button", "menu item", "check menu item",
	"radio menu item", "menu", "link", "entry", "password text", "text", "combo box", "list item",
	"tree item", "page tab", "slider", "spin button", "icon", "table cell", "button", "switch",
	"terminal", "document web", "heading", "image", "dialog", "alert", "tool bar", "status bar",
	// GTK 4 names its roles its own way
	"text box", "search box", "tab", "checkbox",
	// words read from the screen when an app lists nothing
	"screen text",
}

type uiElement struct {
	Ref    string   `json:"ref"`
	Role   string   `json:"role"`
	Name   string   `json:"name,omitempty"`
	Value  string   `json:"value,omitempty"`
	States []string `json:"states,omitempty"`
	// x, y, width and height in pixels of the last screenshot, when the
	// compositor says where the window is; GTK 4 boxes can be a few pixels off
	Box   []int `json:"box,omitempty"`
	Depth int   `json:"-"`
}

type uiRef struct {
	Bus  string          `json:"bus"`
	Path dbus.ObjectPath `json:"path"`
	Name string          `json:"name,omitempty"`
	Box  []int           `json:"box,omitempty"`
	// x, y, width and height in global logical pixels, for voice marks
	Area []int `json:"area,omitempty"`
}

type uiSnapshot struct {
	Snapshot string           `json:"snapshot"`
	App      string           `json:"app"`
	Window   string           `json:"window"`
	Elements []uiElement      `json:"elements"`
	Refs     map[string]uiRef `json:"-"`
	Note     string           `json:"note,omitempty"`
}

func a11yBus() (*dbus.Conn, error) {
	session, err := dbus.SessionBus()
	if err != nil {
		return nil, fmt.Errorf("the session bus is not reachable: %w", err)
	}
	var address string
	if err := session.Object("org.a11y.Bus", "/org/a11y/bus").Call("org.a11y.Bus.GetAddress", 0).Store(&address); err != nil {
		return nil, fmt.Errorf("the accessibility bus is not running: %w", err)
	}
	conn, err := dbus.Dial(address)
	if err != nil {
		return nil, err
	}
	if err := conn.Auth(nil); err != nil {
		conn.Close()
		return nil, err
	}
	if err := conn.Hello(); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// enableAccessibility asks Qt, Chromium and Electron apps to publish their
// trees; GTK always does.
func enableAccessibility() error {
	session, err := dbus.SessionBus()
	if err != nil {
		return err
	}
	return session.Object("org.a11y.Bus", "/org/a11y/bus").SetProperty("org.a11y.Status.IsEnabled", dbus.MakeVariant(true))
}

type a11yNode struct {
	conn *dbus.Conn
	bus  string
	path dbus.ObjectPath
}

func (n a11yNode) call(ctx context.Context, iface, method string, out any, args ...any) error {
	call := n.conn.Object(n.bus, n.path).CallWithContext(ctx, iface+"."+method, 0, args...)
	if out == nil {
		return call.Err
	}
	return call.Store(out)
}

func (n a11yNode) children(ctx context.Context) []a11yNode {
	var refs []struct {
		Bus  string
		Path dbus.ObjectPath
	}
	if n.call(ctx, atspiAccessible, "GetChildren", &refs) != nil {
		return nil
	}
	nodes := make([]a11yNode, 0, len(refs))
	for _, ref := range refs {
		if ref.Bus != "" && ref.Path != "/org/a11y/atspi/null" {
			nodes = append(nodes, a11yNode{n.conn, ref.Bus, ref.Path})
		}
	}
	return nodes
}

func (n a11yNode) name(ctx context.Context) string {
	value, err := n.conn.Object(n.bus, n.path).GetProperty(atspiAccessible + ".Name")
	if err != nil {
		return ""
	}
	text, _ := value.Value().(string)
	return cleanLabel(text)
}

func (n a11yNode) states(ctx context.Context) map[int]bool {
	var words []uint32
	out := map[int]bool{}
	if n.call(ctx, atspiAccessible, "GetState", &words) != nil {
		return out
	}
	for w, word := range words {
		for bit := range 32 {
			if word&(1<<bit) != 0 {
				out[w*32+bit] = true
			}
		}
	}
	return out
}

func (n a11yNode) has(ctx context.Context, iface string) bool {
	var ifaces []string
	_ = n.call(ctx, atspiAccessible, "GetInterfaces", &ifaces)
	return slices.Contains(ifaces, "org.a11y.atspi."+iface)
}

func (n a11yNode) extents(ctx context.Context, coord uint32) ([]int, bool) {
	var box struct{ X, Y, W, H int32 }
	if n.call(ctx, "org.a11y.atspi.Component", "GetExtents", &box, coord) != nil || box.W <= 0 || box.H <= 0 {
		return nil, false
	}
	return []int{int(box.X), int(box.Y), int(box.W), int(box.H)}, true
}

func (n a11yNode) text(ctx context.Context) string {
	var text string
	if n.call(ctx, "org.a11y.atspi.Text", "GetText", &text, int32(0), int32(240)) != nil {
		return ""
	}
	return cleanLabel(text)
}

func (n a11yNode) pid() uint32 {
	var pid uint32
	_ = n.conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, n.bus).Store(&pid)
	return pid
}

func targetWindow(ctx context.Context, client *wm.Client, id string) (wm.Window, error) {
	state, err := client.StateContext(ctx)
	if err != nil {
		return wm.Window{}, err
	}
	for _, window := range state.Windows {
		if (id != "" && window.ID == id) || (id == "" && window.FocusOrder == 0) {
			return window, nil
		}
	}
	if id != "" {
		return wm.Window{}, fmt.Errorf("no window with ID %q in current state", id)
	}
	return wm.Window{}, errors.New("no window has focus")
}

// focusedFrame finds the window's app in the accessibility tree, by pid
// and else by name, and the frame in it that is the window: the active one,
// else the one titled like it.
func focusedFrame(ctx context.Context, conn *dbus.Conn, window wm.Window) (*a11yNode, a11yNode) {
	root := a11yNode{conn, atspiRegistry, atspiRoot}
	var app *a11yNode
	for _, candidate := range root.children(ctx) {
		if window.Pid > 0 && candidate.pid() == uint32(window.Pid) {
			app = &candidate
			break
		}
	}
	if app == nil {
		for _, candidate := range root.children(ctx) {
			name := strings.ToLower(candidate.name(ctx))
			if name != "" && strings.Contains(strings.ToLower(window.AppID), name) {
				app = &candidate
				break
			}
		}
	}
	if app == nil {
		return nil, a11yNode{}
	}
	frames := app.children(ctx)
	for _, f := range frames {
		if f.states(ctx)[stateActive] {
			return app, f
		}
	}
	for _, f := range frames {
		if f.name(ctx) == cleanLabel(window.Title) {
			return app, f
		}
	}
	if len(frames) > 0 {
		return app, frames[0]
	}
	return app, a11yNode{}
}

// snapshotUI reads the focused window, or the window with the given ID.
func snapshotUI(ctx context.Context, client *wm.Client, windowID string) (uiSnapshot, error) {
	if err := allowComputer(false); err != nil {
		return uiSnapshot{}, err
	}
	window, err := targetWindow(ctx, client, windowID)
	if err != nil {
		return uiSnapshot{}, err
	}
	_ = enableAccessibility()
	conn, err := a11yBus()
	if err != nil {
		return uiSnapshot{}, err
	}
	defer conn.Close()
	outer := ctx
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	app, frame := focusedFrame(ctx, conn, window)
	snap := uiSnapshot{Snapshot: strconv.FormatInt(time.Now().UnixMilli(), 36), Window: cleanLabel(window.Title), Refs: map[string]uiRef{}}
	// with nothing listed, the words on screen stand in for controls
	empty := func(note string) (uiSnapshot, error) {
		if !readScreenText(outer, client, window, &snap) {
			snap.Note = note
		}
		return snap, saveUI(snap)
	}
	if app == nil {
		return empty("This app publishes no accessibility tree. Use a screenshot and pointer actions instead.")
	}
	snap.App = app.name(ctx)
	if frame.conn == nil {
		return empty("The app has no open window in its accessibility tree.")
	}

	shot, shotErr := lastCapture()
	toShot := boxMapper(window, shot, shotErr == nil)
	visited := 0
	var walk func(node a11yNode, depth int)
	walk = func(node a11yNode, depth int) {
		if visited >= uiNodeBudget || len(snap.Elements) >= uiElementLimit || ctx.Err() != nil || depth > 40 {
			return
		}
		visited++
		states := node.states(ctx)
		if depth > 0 && !states[stateShowing] {
			return
		}
		var role string
		var roleNumber uint32
		_ = node.call(ctx, atspiAccessible, "GetRoleName", &role)
		if node.call(ctx, atspiAccessible, "GetRole", &roleNumber) == nil && roleNumber == rolePassword {
			role = "password text"
		}
		name := node.name(ctx)
		if slices.Contains(actionableRoles, role) || states[stateEditable] || (name != "" && (states[stateFocusable] || role == "label" || role == "static")) {
			el := uiElement{Ref: "e" + strconv.Itoa(len(snap.Elements)+1), Role: role, Name: name, Depth: depth}
			for bit, label := range stateNames {
				if states[bit] {
					el.States = append(el.States, label)
				}
			}
			if !states[stateEnabled] && !states[stateSensitive] {
				el.States = append(el.States, "disabled")
			}
			slices.Sort(el.States)
			if role != "password text" && (states[stateEditable] || role == "entry" || role == "combo box" || role == "spin button") {
				el.Value = node.text(ctx)
			}
			var area []int
			if box, ok := node.extents(ctx, coordWindow); ok {
				el.Box = toShot(box)
				if window.Placed {
					area = []int{box[0] + window.X, box[1] + window.Y, box[2], box[3]}
				}
			}
			snap.Elements = append(snap.Elements, el)
			snap.Refs[el.Ref] = uiRef{Bus: node.bus, Path: node.path, Name: el.Name, Box: el.Box, Area: area}
		}
		for _, child := range node.children(ctx) {
			walk(child, depth+1)
		}
	}
	walk(frame, 0)
	switch {
	case visited >= uiNodeBudget || len(snap.Elements) >= uiElementLimit:
		snap.Note = "The tree was cut short. Act on what is listed or use the screenshot."
	case len(snap.Elements) == 0 && snap.App == "electron":
		// Electron does not notice AT-SPI on Linux: an app lists its controls
		// only after app.setAccessibilitySupportEnabled or the flag below
		return empty("This Electron app lists no controls unless it was started with --force-renderer-accessibility: `ryoku agent config set web-apps true` adds it, then the app needs a restart.")
	case len(snap.Elements) == 0:
		return empty("The window lists no controls. Use a screenshot and pointer actions instead.")
	}
	return snap, saveUI(snap)
}

// boxMapper turns window-relative extents into screenshot pixels. Wayland
// toolkits only know positions inside their own window, so the compositor's
// window origin is added; a box is left out when it does not say where that is.
func boxMapper(window wm.Window, shot capture, haveShot bool) func([]int) []int {
	if !haveShot || !window.Placed || window.Output != shot.Output {
		return func([]int) []int { return nil }
	}
	return func(box []int) []int {
		x, y := box[0]+window.X-shot.X, box[1]+window.Y-shot.Y
		scaled := []int{
			int(math.Round(float64(x) * shot.Scale)), int(math.Round(float64(y) * shot.Scale)),
			int(math.Round(float64(box[2]) * shot.Scale)), int(math.Round(float64(box[3]) * shot.Scale)),
		}
		if scaled[0]+scaled[2] <= 0 || scaled[1]+scaled[3] <= 0 || scaled[0] >= shot.ImageWidth || scaled[1] >= shot.ImageHeight {
			return nil
		}
		return scaled
	}
}

func (s uiSnapshot) render() string {
	var out strings.Builder
	fmt.Fprintf(&out, "snapshot %s  app %q  window %q\n", s.Snapshot, s.App, s.Window)
	for _, el := range s.Elements {
		out.WriteString(strings.Repeat("  ", min(el.Depth, 12)))
		fmt.Fprintf(&out, "- [%s] %s", el.Ref, el.Role)
		if el.Name != "" {
			fmt.Fprintf(&out, " %q", el.Name)
		}
		if el.Value != "" {
			fmt.Fprintf(&out, " value=%q", el.Value)
		}
		if len(el.States) > 0 {
			out.WriteString(" (" + strings.Join(el.States, ", ") + ")")
		}
		if len(el.Box) == 4 {
			fmt.Fprintf(&out, " @%d,%d %dx%d", el.Box[0], el.Box[1], el.Box[2], el.Box[3])
		}
		out.WriteByte('\n')
	}
	if s.Note != "" {
		out.WriteString(s.Note + "\n")
	}
	return out.String()
}

func saveUI(s uiSnapshot) error {
	dir, err := agentRuntime()
	if err != nil {
		return err
	}
	body, err := json.Marshal(struct {
		Snapshot string           `json:"snapshot"`
		Refs     map[string]uiRef `json:"refs"`
	}{s.Snapshot, s.Refs})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "ui.json"), body, 0o600)
}

func loadRef(ref string) (uiRef, error) {
	dir, err := agentRuntime()
	if err != nil {
		return uiRef{}, err
	}
	var saved struct {
		Refs map[string]uiRef `json:"refs"`
	}
	body, err := os.ReadFile(filepath.Join(dir, "ui.json"))
	if err != nil || json.Unmarshal(body, &saved) != nil {
		return uiRef{}, errors.New("read the app first with ui.snapshot")
	}
	found, ok := saved.Refs[ref]
	if !ok {
		return uiRef{}, fmt.Errorf("%s is not in the last snapshot. Read the app again", ref)
	}
	return found, nil
}

var preferredActions = []string{"click", "press", "activate", "jump", "toggle", "open", "select", "showmenu"}

// actOnElement clicks, focuses, fills or runs a named action of an element
// from the last snapshot.
func actOnElement(ctx context.Context, verb, ref, value string) (string, error) {
	if err := allowComputer(true); err != nil {
		return "", err
	}
	target, err := loadRef(ref)
	if err != nil {
		return "", err
	}
	if target.Bus == "" {
		return clickScreenText(ctx, verb, ref, target)
	}
	conn, err := a11yBus()
	if err != nil {
		return "", err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	node := a11yNode{conn, target.Bus, target.Path}
	var role string
	if err := node.call(ctx, atspiAccessible, "GetRoleName", &role); err != nil {
		return "", fmt.Errorf("%s is gone from the app. Read the app again", ref)
	}
	showRef(verb, ref, target)
	switch verb {
	case "focus":
		var ok bool
		if err := node.call(ctx, "org.a11y.atspi.Component", "GrabFocus", &ok); err != nil || !ok {
			return "", fmt.Errorf("%s cannot take focus", ref)
		}
		return "focused " + ref, nil
	case "set":
		if node.has(ctx, "EditableText") {
			var ok bool
			if err := node.call(ctx, "org.a11y.atspi.EditableText", "SetTextContents", &ok, value); err == nil && ok {
				return "set the text of " + ref, nil
			}
		}
		var ok bool
		if node.call(ctx, "org.a11y.atspi.Component", "GrabFocus", &ok) != nil || !ok {
			return "", fmt.Errorf("%s is not a text field", ref)
		}
		if err := pressKey(ctx, "ctrl+a", 1); err != nil {
			return "", err
		}
		if err := typeText(ctx, value); err != nil {
			return "", err
		}
		return "typed into " + ref, nil
	}
	var actions []struct{ Name, Description, Binding string }
	if node.has(ctx, "Action") {
		_ = node.call(ctx, "org.a11y.atspi.Action", "GetActions", &actions)
	}
	index := -1
	if verb == "action" {
		index = slices.IndexFunc(actions, func(a struct{ Name, Description, Binding string }) bool {
			return strings.EqualFold(a.Name, value)
		})
		if index < 0 {
			names := []string{}
			for _, a := range actions {
				names = append(names, a.Name)
			}
			return "", fmt.Errorf("%s has no action %q; it has: %s", ref, value, strings.Join(names, ", "))
		}
	} else {
		for _, want := range preferredActions {
			if index = slices.IndexFunc(actions, func(a struct{ Name, Description, Binding string }) bool {
				return strings.EqualFold(a.Name, want)
			}); index >= 0 {
				break
			}
		}
		if index < 0 && len(actions) > 0 {
			index = 0
		}
	}
	if index >= 0 {
		var ok bool
		if err := node.call(ctx, "org.a11y.atspi.Action", "DoAction", &ok, int32(index)); err == nil && ok {
			return fmt.Sprintf("%s %s", actions[index].Name, ref), nil
		}
	}
	if verb == "click" && len(target.Box) == 4 {
		return clickScreenText(ctx, verb, ref, target)
	}
	return "", fmt.Errorf("%s (%s) has no action to run. Click it on the screenshot instead", ref, role)
}

// showRef puts the shell's agent cursor on the control an accessibility
// action is about to use, which moves no real pointer.
func showRef(verb, ref string, target uiRef) {
	action := map[string]string{"click": "click", "focus": "move", "set": "type"}[verb]
	shot, err := lastCapture()
	if action == "" || len(target.Box) != 4 || err != nil {
		return
	}
	x, y := shot.logical(target.Box[0]+target.Box[2]/2, target.Box[1]+target.Box[3]/2)
	showCursor(cursorEvent{Output: shot.Output, X: x, Y: y, Action: action, Label: cmp.Or(target.Name, ref)})
}

// clickScreenText clicks the middle of an element's box, for text read from
// the screen and for controls with no action of their own.
func clickScreenText(ctx context.Context, verb, ref string, target uiRef) (string, error) {
	if verb != "click" || len(target.Box) != 4 {
		return "", fmt.Errorf("%s was read from the screen and can only be clicked. Click it, then use the keyboard", ref)
	}
	session, err := openPointerSession(ctx, wm.Open())
	if err != nil {
		return "", err
	}
	defer session.close()
	session.label = cmp.Or(target.Name, ref)
	return "clicked the middle of " + ref, session.click(target.Box[0]+target.Box[2]/2, target.Box[1]+target.Box[3]/2, "left", 1, nil)
}
