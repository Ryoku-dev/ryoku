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
	"sync"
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
	uiNodeBudget    = 3000
	uiElementLimit  = 300
)

// AT-SPI state bits, as AtspiStateType numbers them
var stateNames = map[int]string{17: "multi-line", 4: "checked", 7: "editable", 10: "expanded", 12: "focused", 20: "pressed", 23: "selected", 36: "invalid", 33: "required"}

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
	rolePassword  = 40
	roleMenu      = 33
	roleMenuPopup = 41
	// AtspiCoordType WINDOW: on Wayland a toolkit only knows where things are
	// inside its own window
	coordScreen = 0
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

// Toolkits spell some roles in their own way, and libatspi hides it. An alert
// of GTK 4 was not known as a dialog, so nothing told that it asks something.
var roleAlias = map[string]string{
	"alert dialog": "alert", "message box": "alert", "option pane": "dialog",
	"file chooser": "dialog", "color chooser": "dialog", "font chooser": "dialog",
	"menu item checkbox": "check menu item", "menu item radio": "radio menu item",
	"radio": "radio button", "grid cell": "table cell", "option": "list item",
	"push button": "button",
}

// The number is the same in every toolkit, so it says what an unknown name is:
// Qt has a "popup menu", a "spin box" and an "alert message".
var roleNumber = map[uint32]string{
	2: "alert", 7: "check box", 8: "check menu item", 9: "dialog", 11: "combo box", 16: "dialog", 19: "dialog",
	22: "dialog", 27: "image", 32: "list item", 33: "menu", 35: "menu item", 36: "dialog", 37: "page tab",
	roleMenuPopup: "menu", 43: "button", 44: "radio button", 45: "radio menu item", 51: "slider", 52: "spin button",
	54: "status bar", 56: "table cell", 60: "terminal", 61: "text", 62: "toggle button", 63: "tool bar", 79: "entry",
	83: "heading", 88: "link", 91: "tree item", 95: "document web", 129: "button", 130: "switch",
}

func roleOf(name string, number uint32) string {
	if number == rolePassword {
		return "password text"
	}
	if known := roleAlias[name]; known != "" {
		return known
	}
	if known := roleNumber[number]; known != "" && !slices.Contains(actionableRoles, name) {
		return known
	}
	return name
}

type uiElement struct {
	Ref    string   `json:"ref"`
	Role   string   `json:"role"`
	Name   string   `json:"name,omitempty"`
	Value  string   `json:"value,omitempty"`
	States []string `json:"states,omitempty"`
	// x, y, width and height in pixels of the last screenshot, when the
	// compositor says where the window is; GTK 4 boxes can be a few pixels off
	Box []int `json:"box,omitempty"`
	// scrolled out of view: its action still works, a click on it cannot
	Off bool `json:"off,omitempty"`
	// a word of the picture that belongs to another window
	Outside bool `json:"outside,omitempty"`
	Depth   int  `json:"-"`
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
	windowID string
	cut      bool // something of the window is not listed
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

// property keeps to the deadline. Without one, an app busy with its own
// dialog left the agent waiting for good.
func (n a11yNode) property(ctx context.Context, iface, name string) any {
	var value dbus.Variant
	if n.call(ctx, "org.freedesktop.DBus.Properties", "Get", &value, iface, name) != nil {
		return nil
	}
	return value.Value()
}

func (n a11yNode) name(ctx context.Context) string {
	text, _ := n.property(ctx, atspiAccessible, "Name").(string)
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
	// Firefox answers a range past the end with nothing
	count, _ := n.property(ctx, "org.a11y.atspi.Text", "CharacterCount").(int32)
	var text string
	if count <= 0 || n.call(ctx, "org.a11y.atspi.Text", "GetText", &text, int32(0), min(count, 240)) != nil {
		return ""
	}
	const embedded = "\uFFFC" // stands for a child in the text
	text = cleanLabel(strings.ReplaceAll(text, embedded, " "))
	if count > 240 {
		text += "…"
	}
	return text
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
	if !app.answers(ctx) {
		return app, a11yNode{}
	}
	frames := app.children(ctx)
	for _, f := range frames {
		if f.states(ctx)[stateActive] && !f.holdsMenu(ctx) {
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

// openMenus are the menus an app shows in a window of their own, as GTK 3 does.
// Unlisted, Enter in one was taken for a key in the window behind it.
func openMenus(ctx context.Context, app *a11yNode, frame a11yNode) []a11yNode {
	var menus []a11yNode
	for _, f := range app.children(ctx) {
		if f != frame && f.states(ctx)[stateShowing] && f.holdsMenu(ctx) {
			menus = append(menus, f)
		}
	}
	return menus
}

func (n a11yNode) holdsMenu(ctx context.Context) bool {
	return slices.ContainsFunc(n.children(ctx), func(kid a11yNode) bool {
		var number uint32
		return kid.call(ctx, atspiAccessible, "GetRole", &number) == nil && (number == roleMenu || number == roleMenuPopup)
	})
}

// silent holds the apps that did not answer last time, asked briefly since.
var silent sync.Map

// answers is whether the app replies at all. A GTK 3 app is silent for as
// long as a dialog opened through its accessible action is up, and reading it
// took the whole deadline each time; a picture still shows that dialog.
func (n a11yNode) answers(ctx context.Context) bool {
	wait := 1500 * time.Millisecond
	if _, was := silent.Load(n.bus); was {
		wait = 200 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if n.property(ctx, atspiAccessible, "ChildCount") == nil && ctx.Err() != nil {
		silent.Store(n.bus, true)
		return false
	}
	silent.Delete(n.bus)
	return true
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
	if state, err := client.StateContext(ctx); err == nil {
		place(ctx, &window, state)
	}
	snap, err := readWindow(ctx, window)
	if err != nil || len(snap.Elements) > 0 {
		return snap, err
	}
	// with nothing listed, the words on screen stand in for controls
	if readScreenText(ctx, client, window, &snap) {
		return snap, saveUI(snap)
	}
	return snap, nil
}

// readWindow lists a window's controls and saves their refs. An empty list
// comes with a note saying why.
func readWindow(ctx context.Context, window wm.Window) (uiSnapshot, error) {
	_ = enableAccessibility()
	conn, err := a11yBus()
	if err != nil {
		return uiSnapshot{}, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	app, frame := focusedFrame(ctx, conn, window)
	snap := uiSnapshot{Snapshot: strconv.FormatInt(time.Now().UnixMilli(), 36), Window: cleanLabel(window.Title), Refs: map[string]uiRef{}, windowID: window.ID}
	empty := func(note string) (uiSnapshot, error) {
		snap.Note = note
		return snap, saveUI(snap)
	}
	if app == nil {
		return empty("This app publishes no accessibility tree. Use a screenshot and pointer actions instead.")
	}
	if frame.conn == nil {
		return empty("The app lists no controls for this window right now. Use the picture and the keyboard.")
	}

	snap.App = app.name(ctx)
	shot, shotErr := lastCapture()
	toShot := boxMapper(window, shot, shotErr == nil)
	tree := &uiNode{node: frame}
	snap.cut = tree.read(ctx)
	dx, dy := shadowInset(tree.box, window)
	placed := true // a menu's window does not say where it is
	var walk func(n *uiNode, depth, ox, oy int)
	walk = func(n *uiNode, depth, ox, oy int) {
		if depth > 0 && !n.states[stateShowing] {
			return
		}
		if n.listed() {
			el := uiElement{Ref: "e" + strconv.Itoa(len(snap.Elements)+1), Role: n.role, Name: n.name, Value: n.value, Depth: depth}
			for bit, label := range stateNames {
				if n.states[bit] {
					el.States = append(el.States, label)
				}
			}
			if !n.states[stateEnabled] && !n.states[stateSensitive] {
				el.States = append(el.States, "disabled")
			}
			slices.Sort(el.States)
			var area []int
			if n.prose {
				el.Role = "label"
			}
			if depth > 0 && (n.role == "dialog" || n.role == "alert") {
				ox, oy = dialogOrigin(n.box, func(node a11yNode) []int { box, _ := node.extents(ctx, coordScreen); return box }, n.node, frame)
			}
			if n.box != nil && placed {
				n.box[0], n.box[1] = n.box[0]-dx+ox, n.box[1]-dy+oy
				el.Box = toShot(n.box)
				el.Off = el.Box == nil && window.Placed && shotErr == nil && window.Output == shot.Output
				if window.Placed {
					area = []int{n.box[0] + window.X, n.box[1] + window.Y, n.box[2], n.box[3]}
				}
			}
			snap.Elements = append(snap.Elements, el)
			snap.Refs[el.Ref] = uiRef{Bus: n.node.bus, Path: n.node.path, Name: el.Name, Box: el.Box, Area: area}
		}
		for _, kid := range n.kids {
			walk(kid, depth+1, ox, oy)
		}
	}
	walk(tree, 0, 0, 0)
	placed = false
	for _, f := range openMenus(ctx, app, frame) {
		menu := &uiNode{node: f}
		snap.cut = menu.read(ctx) || snap.cut
		walk(menu, 0, 0, 0)
	}
	snap.dropRepeats()
	snap.shorten()
	switch {
	case snap.cut:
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

// uiNode is one widget of a window and everything a reading says about it.
type uiNode struct {
	node       a11yNode
	states     map[int]bool
	role, name string
	value      string
	box        []int
	kids       []*uiNode
	prose      bool // name is the words it shows
}

func (n *uiNode) listed() bool {
	if n.prose && slices.ContainsFunc(n.kids, func(kid *uiNode) bool { return kid.role == "static" || kid.role == "label" }) {
		n.name, n.prose = "", false
	}
	return n.prose || slices.Contains(actionableRoles, n.role) || n.states[stateEditable] ||
		(n.name != "" && (n.states[stateFocusable] || n.role == "label" || n.role == "static"))
}

// proseRoles hold a page's plain text. Firefox lists no widget for the text
// itself, so a shop's prices were missing from every reading.
var proseRoles = []string{"paragraph", "section", "text", "list item", "table cell", "description value"}

// says takes a block's own words as its name, unless its children carry them
// as Chromium's do.
func (n *uiNode) says(ctx context.Context) {
	if n.name != "" || !slices.Contains(proseRoles, n.role) || n.states[stateEditable] {
		return
	}
	n.name = n.node.text(ctx)
	n.prose = n.name != ""
}

// dialogOrigin is where a dialog drawn inside the window starts. Qt measures
// what is in one from its corner, and every button in it was listed near the
// corner of the window: the owner was shown the wrong place to press.
func dialogOrigin(box []int, onScreen func(a11yNode) []int, dialog, frame a11yNode) (int, int) {
	if len(box) != 4 || box[0] != 0 || box[1] != 0 {
		return 0, 0
	}
	at, from := onScreen(dialog), onScreen(frame)
	if len(at) != 4 || len(from) != 4 {
		return 0, 0
	}
	return at[0] - from[0], at[1] - from[1]
}

// shadowInset is how far an app's own coordinates start outside the window.
// Chromium counts the shadow it draws, so every box was ten pixels low and
// right and a click on a small link missed it.
func shadowInset(frame []int, window wm.Window) (int, int) {
	if len(frame) != 4 || window.Width <= 0 || window.Height <= 0 {
		return 0, 0
	}
	dx, dy := (frame[2]-window.Width)/2, (frame[3]-window.Height)/2
	if dx < 0 || dy < 0 || dx > 80 || dy > 80 {
		return 0, 0 // not a shadow: the window is mid-resize or the app is wrong
	}
	return dx, dy
}

// fill asks the app about one widget and names its children.
func (n *uiNode) fill(ctx context.Context, top bool) {
	n.states = n.node.states(ctx)
	if !top && !n.states[stateShowing] {
		return
	}
	var number uint32
	_ = n.node.call(ctx, atspiAccessible, "GetRoleName", &n.role)
	_ = n.node.call(ctx, atspiAccessible, "GetRole", &number)
	n.role = roleOf(n.role, number)
	n.name = n.node.name(ctx)
	n.says(ctx)
	if top {
		n.box, _ = n.node.extents(ctx, coordWindow)
	} else if n.listed() {
		if n.role != "password text" && (n.states[stateEditable] || n.role == "entry" || n.role == "combo box" || n.role == "spin button") {
			n.value = n.node.text(ctx)
		}
		n.box, _ = n.node.extents(ctx, coordWindow)
	}
	for _, kid := range n.node.children(ctx) {
		n.kids = append(n.kids, &uiNode{node: kid})
	}
}

// read fills the tree one level at a time, many widgets at once: every
// question is a round trip to the app, and one after another a long list took
// a quarter of a second. It says whether anything was left out.
func (n *uiNode) read(ctx context.Context) bool {
	visited, level, cut := 0, []*uiNode{n}, false
	for depth := 0; len(level) > 0 && depth <= 40 && visited < uiNodeBudget && ctx.Err() == nil; depth++ {
		room := min(len(level), uiNodeBudget-visited)
		level, cut = level[:room], room < len(level)
		visited += room
		var wait sync.WaitGroup
		slots := make(chan struct{}, 32)
		for _, node := range level {
			wait.Add(1)
			slots <- struct{}{}
			go func() {
				defer func() { <-slots; wait.Done() }()
				node.fill(ctx, depth == 0)
			}()
		}
		wait.Wait()
		var next []*uiNode
		for _, node := range level {
			next = append(next, node.kids...)
		}
		level = next
	}
	return cut || len(level) > 0 || ctx.Err() != nil
}

// shorten keeps a long page to uiElementLimit lines. What is in view and what
// has the focus stay: a password field under 300 links was not listed, and
// what was typed there was taken for plain text.
func (s *uiSnapshot) shorten() {
	over := len(s.Elements) - uiElementLimit
	if over <= 0 {
		return
	}
	s.cut = true
	keep := func(el uiElement) bool {
		return slices.Contains(el.States, "focused") || el.Role == "document web" || el.Role == "dialog" || el.Role == "alert" || el.Role == "password text"
	}
	// GTK 3 lists every file of a folder and gives no place for those out of
	// view: they pushed Save and Cancel off the end
	for _, drop := range []func(uiElement) bool{
		func(el uiElement) bool { return el.Off },
		func(el uiElement) bool {
			return el.Box == nil && slices.Contains([]string{"list item", "table cell", "tree item"}, el.Role)
		},
		func(uiElement) bool { return true },
	} {
		for i := len(s.Elements) - 1; i >= 0 && over > 0; i-- {
			if el := s.Elements[i]; drop(el) && !keep(el) {
				delete(s.Refs, el.Ref)
				s.Elements = slices.Delete(s.Elements, i, i+1)
				over--
			}
		}
	}
}

// dropRepeats leaves out what costs a line of every reading and says nothing:
// a caption that repeats the control it names, and a nameless row around the
// controls listed under it.
func (s *uiSnapshot) dropRepeats() {
	caption := func(role string) bool { return role == "label" || role == "static" }
	named := map[string]bool{}
	for _, el := range s.Elements {
		if !caption(el.Role) {
			named[el.Name] = true
		}
	}
	kept := make([]uiElement, 0, len(s.Elements))
	for i, el := range s.Elements {
		row := el.Name == "" && el.Value == "" && slices.Contains([]string{"list item", "table cell", "tree item"}, el.Role) &&
			i+1 < len(s.Elements) && s.Elements[i+1].Depth > el.Depth
		if row || caption(el.Role) && named[el.Name] {
			delete(s.Refs, el.Ref)
			continue
		}
		kept = append(kept, el)
	}
	s.Elements = kept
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

type savedUI struct {
	Snapshot string           `json:"snapshot"`
	Window   string           `json:"window,omitempty"`
	Refs     map[string]uiRef `json:"refs"`
}

// A long-lived server keeps what it read to itself. The files are shared, and
// a voice command reading the screen meanwhile gave an approved e12 to another
// control.
var session struct {
	own  bool
	ui   *savedUI
	shot *capture
}

func saveUI(s uiSnapshot) error {
	if session.own {
		session.ui = &savedUI{s.Snapshot, s.windowID, s.Refs}
	}
	dir, err := agentRuntime()
	if err != nil {
		return err
	}
	body, err := json.Marshal(savedUI{s.Snapshot, s.windowID, s.Refs})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "ui.json"), body, 0o600)
}

// loadRef finds a ref of the last snapshot and the window it was read from.
func loadRef(ref string) (uiRef, string, error) {
	dir, err := agentRuntime()
	if err != nil {
		return uiRef{}, "", err
	}
	var saved savedUI
	if session.ui != nil {
		saved = *session.ui
	} else if body, err := os.ReadFile(filepath.Join(dir, "ui.json")); err != nil || json.Unmarshal(body, &saved) != nil {
		return uiRef{}, "", errors.New("read the app first with ui.snapshot")
	}
	found, ok := saved.Refs[ref]
	if !ok {
		return uiRef{}, "", fmt.Errorf("%s is not in the last snapshot. Read the app again", ref)
	}
	return found, saved.Window, nil
}

// bringForward focuses the window a ref was read from. Another window can be
// over it by now, and a click would land there, or the next keys would.
func bringForward(ctx context.Context, client *wm.Client, id string) error {
	if id == "" {
		return nil
	}
	front, err := targetWindow(ctx, client, "")
	if err == nil && front.ID == id {
		return nil
	}
	if _, err := targetWindow(ctx, client, id); err != nil {
		return errors.New("that window is gone. Read the screen again")
	}
	if err := client.ActContext(ctx, wm.ActionWindowFocus, id); err != nil {
		return err
	}
	for range 20 {
		if front, err = targetWindow(ctx, client, ""); err == nil && front.ID == id {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return errors.New("another window stays in front. Read the screen again")
}

// Only these press a control. GTK 4 lists others on a check box, and running
// the first of those copied to the clipboard and reported a click.
var preferredActions = []string{"click", "press", "activate", "jump", "toggle", "open", "select", "switch", "showmenu"}

// GTK shows a button pressed for a quarter of a second before it does its
// job. A look taken sooner saw nothing happen, and the agent saved twice.
const gtkPress = 270 * time.Millisecond

// toolkit is the kit an element's app is drawn with, in lower case.
func (n a11yNode) toolkit(ctx context.Context) string {
	name, _ := a11yNode{n.conn, n.bus, atspiRoot}.property(ctx, "org.a11y.atspi.Application", "ToolkitName").(string)
	return strings.ToLower(name)
}

// pressAction picks the action a click stands for, or -1 for none. A text
// field has none: its "activate" is Enter, which can send a form.
func pressAction(names []string, field bool) int {
	if field {
		return -1
	}
	for _, want := range preferredActions {
		if i := slices.IndexFunc(names, func(name string) bool { return strings.EqualFold(name, want) }); i >= 0 {
			return i
		}
	}
	return -1
}

// actOnElement clicks, focuses, fills or runs a named action of an element
// from the last snapshot.
func actOnElement(ctx context.Context, verb, ref, value string) (string, error) {
	if err := allowComputer(true); err != nil {
		return "", err
	}
	target, window, err := loadRef(ref)
	if err != nil {
		return "", err
	}
	if err := bringForward(ctx, wm.Open(), window); err != nil {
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
	var number uint32
	if err := node.call(ctx, atspiAccessible, "GetRole", &number); err != nil {
		return "", fmt.Errorf("%s is gone from the app. Read the app again", ref)
	}
	// GTK 4 names a password field its own way
	role = roleOf(role, number)
	if err := node.still(ctx, ref, target); err != nil {
		return "", err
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
		if role == "password text" && !ownerSpeaking {
			return "", fmt.Errorf("%s is a password field. Passwords are the owner's to type: ask them to", ref)
		}
		if node.has(ctx, "EditableText") {
			var ok bool
			if err := node.call(ctx, "org.a11y.atspi.EditableText", "SetTextContents", &ok, value); err == nil && ok {
				return "set the text of " + ref, nil
			}
		}
		// typed at a button, a space presses it
		var ok bool
		field := node.states(ctx)[stateEditable] || slices.Contains([]string{"entry", "combo box", "spin button", "text", "text box", "search box"}, role)
		if !field || node.call(ctx, "org.a11y.atspi.Component", "GrabFocus", &ok) != nil || !ok {
			return "", fmt.Errorf("%s is not a text field", ref)
		}
		if strings.ContainsAny(value, lineBreaks+"\t") {
			return "", fmt.Errorf("%s can only be typed into, where a line break or a tab presses something. Type it instead", ref)
		}
		if err := refuseSecret(ctx); err != nil {
			return "", err
		}
		if err := pressKey(ctx, "ctrl+a", 1); err != nil {
			return "", err
		}
		if err := typeText(ctx, value); err != nil {
			return "", err
		}
		return "typed into " + ref, nil
	}
	// one at a time: Chromium's list has no names in it and Firefox's is
	// empty or broken, so a link in either was never followed
	var names []string
	if node.has(ctx, "Action") {
		count, _ := node.property(ctx, "org.a11y.atspi.Action", "NActions").(int32)
		names = make([]string, min(max(count, 0), 20))
		for i := range names {
			_ = node.call(ctx, "org.a11y.atspi.Action", "GetName", &names[i], int32(i))
		}
	}
	field := node.states(ctx)[stateEditable]
	index := pressAction(names, field)
	if verb == "action" {
		index = slices.IndexFunc(names, func(name string) bool { return strings.EqualFold(name, value) })
		if index < 0 {
			return "", fmt.Errorf("%s has no action %q; it has: %s", ref, value, strings.Join(names, ", "))
		}
	}
	if index >= 0 {
		var ok bool
		gtk := strings.EqualFold(names[index], "click") && node.toolkit(ctx) == "gtk"
		if err := node.call(ctx, "org.a11y.atspi.Action", "DoAction", &ok, int32(index)); err == nil && ok {
			if gtk {
				time.Sleep(gtkPress)
			}
			return fmt.Sprintf("%s %s", names[index], ref), nil
		}
	}
	if verb == "click" && len(target.Box) == 4 {
		return clickScreenText(ctx, verb, ref, target)
	}
	// no action and no known place: the keyboard still reaches it
	var focused bool
	if verb == "click" && node.call(ctx, "org.a11y.atspi.Component", "GrabFocus", &focused) == nil && focused {
		if field {
			return "focused " + ref, nil
		}
		key := "space"
		if role == "link" {
			key = "enter"
		}
		return "pressed " + ref, pressKey(ctx, key, 1)
	}
	return "", fmt.Errorf("%s (%s) has no action to run. Click it on the screenshot instead", ref, role)
}

// still refuses a control that changed its name since it was read: "Next"
// that turned into "Place order" in the same place is not what was agreed to.
func (n a11yNode) still(ctx context.Context, ref string, read uiRef) error {
	if now := n.name(ctx); now != "" && now != read.Name {
		return fmt.Errorf("%s now says %q. Read the screen again", ref, clip(now, 60))
	}
	return nil
}

// showRef puts the shell's agent cursor on the control an accessibility
// action is about to use, which moves no real pointer.
func showRef(verb, ref string, target uiRef) {
	action := map[string]string{"click": "click", "focus": "move", "set": "type", "show": "ask"}[verb]
	shot, err := lastCapture()
	if action == "" || len(target.Box) != 4 || err != nil {
		return
	}
	x, y := shot.logical(target.Box[0]+target.Box[2]/2, target.Box[1]+target.Box[3]/2)
	e := cursorEvent{Output: shot.Output, X: x, Y: y, Action: action, Label: cmp.Or(target.Name, ref)}
	e.place(shot, target.Box)
	showCursor(e)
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
	session.label, session.box = cmp.Or(target.Name, ref), target.Box
	return "clicked the middle of " + ref, session.click(target.Box[0]+target.Box[2]/2, target.Box[1]+target.Box[3]/2, "left", 1, nil)
}

// pointAtElement moves the real pointer to a ref: a hover, or a click no
// accessibility action stands for, such as a right or double click.
func pointAtElement(ctx context.Context, verb, ref, button string, count int) (string, error) {
	// show only draws: the owner is asked about a control and should see which
	if verb == "show" {
		target, _, err := loadRef(ref)
		if err == nil {
			showRef(verb, ref, target)
		}
		return "showing " + ref, err
	}
	if err := allowComputer(true); err != nil {
		return "", err
	}
	target, window, err := loadRef(ref)
	if err != nil {
		return "", err
	}
	if len(target.Box) != 4 {
		return "", fmt.Errorf("%s has no known place on screen. Scroll it into view, or use the screenshot", ref)
	}
	if err := bringForward(ctx, wm.Open(), window); err != nil {
		return "", err
	}
	if target.Bus != "" {
		conn, err := a11yBus()
		if err != nil {
			return "", err
		}
		defer conn.Close()
		check, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := (a11yNode{conn, target.Bus, target.Path}).still(check, ref, target); err != nil {
			return "", err
		}
	}
	session, err := openPointerSession(ctx, wm.Open())
	if err != nil {
		return "", err
	}
	defer session.close()
	session.label, session.box = cmp.Or(target.Name, ref), target.Box
	x, y := target.Box[0]+target.Box[2]/2, target.Box[1]+target.Box[3]/2
	if verb == "hover" {
		return "pointing at " + ref, session.hover(x, y)
	}
	return "clicked " + ref, session.click(x, y, button, count, nil)
}

// frontMiddle is the middle of the window in front in the last screenshot's
// pixels, where a wheel turn with no point of its own goes.
func frontMiddle(ctx context.Context) (int, int) {
	shot, err := lastCapture()
	if err != nil {
		return 0, 0
	}
	if window, err := targetWindow(ctx, wm.Open(), ""); err == nil {
		if box := boxMapper(window, shot, true)([]int{0, 0, window.Width, window.Height}); box != nil {
			left, top := max(0, box[0]), max(0, box[1])
			right, bottom := min(shot.ImageWidth, box[0]+box[2]), min(shot.ImageHeight, box[1]+box[3])
			return (left + right) / 2, (top + bottom) / 2
		}
	}
	return shot.ImageWidth / 2, shot.ImageHeight / 2
}
