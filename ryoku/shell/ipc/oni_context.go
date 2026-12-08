package main

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
	wm "ryoku-wm"
)

var errOniProtectedField = errors.New("Oni cannot read a protected field")
var errOniContextUnavailable = errors.New("No accessible writing field")
var errOniNoSelection = errors.New("No text selection")

type oniContext struct {
	Text   string `json:"text"`
	Source string `json:"source"`
	target *oniReplaceTarget
	// extents is the selection's box, for placing Oni Helper at it.
	extents *oniTextExtents
}

type oniAccessible interface {
	states(context.Context) ([]uint32, error)
	roleID(context.Context) (uint32, error)
	parent(context.Context) (oniAccessible, error)
	descendants(context.Context) ([]oniAccessible, error)
	selectedText(context.Context) (string, error)
	fieldText(context.Context) (string, error)
}

type oniFocusFinder interface {
	focusedDescendant(context.Context) (oniAccessible, error)
}

func oniActiveAccessibleWindow(ctx context.Context, app oniAccessible, allowSingleWindow bool) (oniAccessible, error) {
	windows, err := app.descendants(ctx)
	if err != nil {
		return nil, errOniContextUnavailable
	}
	var active oniAccessible
	for _, window := range windows {
		states, err := window.states(ctx)
		if err == nil && oniHasState(states, 1) {
			if active != nil {
				return nil, errOniContextUnavailable
			}
			active = window
		}
	}
	if active == nil {
		if !allowSingleWindow || len(windows) != 1 {
			return nil, errOniContextUnavailable
		}
		active = windows[0]
	}
	return active, nil
}

func oniResolveActiveWindow(ctx context.Context, app oniAccessible, allowSingleWindow bool) (oniContext, error) {
	active, err := oniActiveAccessibleWindow(ctx, app, allowSingleWindow)
	if err != nil {
		return oniContext{}, err
	}
	return oniResolveAccessible(ctx, active)
}

func oniHasState(states []uint32, state uint) bool {
	index := int(state / 32)
	return index < len(states) && states[index]&(uint32(1)<<(state%32)) != 0
}

// Inspect only the focused accessible in the compositor's focused application.
func oniResolveAccessible(ctx context.Context, root oniAccessible) (oniContext, error) {
	if finder, ok := root.(oniFocusFinder); ok {
		focused, err := finder.focusedDescendant(ctx)
		if err == nil {
			if focused == nil {
				return oniContext{}, errOniContextUnavailable
			}
			for node, depth := focused, 0; depth < 128; depth++ {
				role, err := node.roleID(ctx)
				if err != nil {
					return oniContext{}, errOniContextUnavailable
				}
				if role == 40 {
					return oniContext{}, errOniProtectedField
				}
				if node == root {
					return oniReadFocused(ctx, focused)
				}
				node, err = node.parent(ctx)
				if err != nil || node == nil {
					return oniContext{}, errOniContextUnavailable
				}
			}
			return oniContext{}, errOniContextUnavailable
		}
	}
	queue := []oniAccessible{root}
	protected := false
	for visited := 0; len(queue) > 0 && visited < 1000; visited++ {
		node := queue[0]
		queue = queue[1:]
		states, err := node.states(ctx)
		if err != nil {
			continue
		}
		role, err := node.roleID(ctx)
		if err != nil {
			continue
		}
		if role == 40 {
			protected = true
			continue
		}
		if oniHasState(states, 12) {
			return oniReadFocused(ctx, node)
		}
		children, err := node.descendants(ctx)
		if err == nil {
			queue = append(queue, children...)
		}
	}
	if protected {
		return oniContext{}, errOniProtectedField
	}
	return oniContext{}, errOniContextUnavailable
}

func oniReadFocused(ctx context.Context, node oniAccessible) (oniContext, error) {
	states, err := node.states(ctx)
	if err != nil || !oniHasState(states, 12) {
		return oniContext{}, errOniContextUnavailable
	}
	selected, err := node.selectedText(ctx)
	if err == nil && strings.TrimSpace(selected) != "" {
		if strings.ContainsRune(selected, '\ufffc') {
			return oniContext{}, errOniContextUnavailable
		}
		return oniContext{Text: selected, Source: "selection", target: oniCaptureTarget(ctx, node, selected, true), extents: oniSelectionExtents(ctx, node)}, nil
	}
	if err != nil && !errors.Is(err, errOniNoSelection) {
		return oniContext{}, err
	}
	if oniHasState(states, 7) {
		text, err := node.fieldText(ctx)
		if err != nil {
			return oniContext{}, err
		}
		if strings.ContainsRune(text, '\ufffc') {
			return oniContext{}, errOniContextUnavailable
		}
		return oniContext{Text: text, Source: "field", target: oniCaptureTarget(ctx, node, text, false)}, nil
	}
	return oniContext{}, errOniContextUnavailable
}

type oniRef struct {
	Bus  string
	Path dbus.ObjectPath
}
type oniDBusNode struct {
	conn *dbus.Conn
	ref  oniRef
}

func (n oniDBusNode) call(ctx context.Context, method string, args ...any) *dbus.Call {
	return n.conn.Object(n.ref.Bus, n.ref.Path).CallWithContext(ctx, method, 0, args...)
}
func (n oniDBusNode) states(ctx context.Context) ([]uint32, error) {
	var value []uint32
	err := n.call(ctx, "org.a11y.atspi.Accessible.GetState").Store(&value)
	return value, err
}
func (n oniDBusNode) roleID(ctx context.Context) (uint32, error) {
	var value uint32
	err := n.call(ctx, "org.a11y.atspi.Accessible.GetRole").Store(&value)
	return value, err
}
func (n oniDBusNode) parent(ctx context.Context) (oniAccessible, error) {
	var value dbus.Variant
	if err := n.call(ctx, "org.freedesktop.DBus.Properties.Get", "org.a11y.atspi.Accessible", "Parent").Store(&value); err != nil {
		return nil, err
	}
	var ref oniRef
	if err := dbus.Store([]any{value.Value()}, &ref); err != nil || ref.Bus == "" || !ref.Path.IsValid() {
		return nil, errOniContextUnavailable
	}
	return oniDBusNode{n.conn, ref}, nil
}

func (n oniDBusNode) focusedDescendant(ctx context.Context) (oniAccessible, error) {
	rule := struct {
		States         []int32
		StateMatch     int32
		Attributes     map[string]string
		AttributeMatch int32
		Roles          []int32
		RoleMatch      int32
		Interfaces     []string
		InterfaceMatch int32
		Invert         bool
	}{[]int32{1 << 12, 0}, 1, map[string]string{}, 1, []int32{0, 0, 0, 0}, 1, []string{}, 1, false}
	var refs []oniRef
	if err := n.call(ctx, "org.a11y.atspi.Collection.GetMatches", rule, uint32(1), int32(2), true).Store(&refs); err != nil {
		return nil, err
	}
	if len(refs) != 1 || refs[0].Bus == "" || !refs[0].Path.IsValid() {
		return nil, errOniContextUnavailable
	}
	return oniDBusNode{n.conn, refs[0]}, nil
}
func (n oniDBusNode) descendants(ctx context.Context) ([]oniAccessible, error) {
	var refs []oniRef
	if err := n.call(ctx, "org.a11y.atspi.Accessible.GetChildren").Store(&refs); err != nil {
		return nil, err
	}
	if len(refs) > 1000 {
		return nil, errOniContextUnavailable
	}
	children := make([]oniAccessible, 0, len(refs))
	for _, ref := range refs {
		if ref.Bus != "" && ref.Path.IsValid() {
			children = append(children, oniDBusNode{n.conn, ref})
		}
	}
	return children, nil
}
func (n oniDBusNode) textRange(ctx context.Context, start, end int32) (string, error) {
	if start < 0 || end < start || end-start > 65536 {
		return "", errors.New("Writing field is too large")
	}
	var text string
	if err := n.call(ctx, "org.a11y.atspi.Text.GetText", start, end).Store(&text); err != nil {
		return "", errOniContextUnavailable
	}
	if len(text) > 65536 || !utf8.ValidString(text) {
		return "", errors.New("Writing field is too large")
	}
	return text, nil
}
func (n oniDBusNode) selectedRange(ctx context.Context) (int32, int32, error) {
	var count int32
	if err := n.call(ctx, "org.a11y.atspi.Text.GetNSelections").Store(&count); err != nil {
		return 0, 0, errOniContextUnavailable
	}
	if count < 1 {
		return 0, 0, errOniNoSelection
	}
	var start, end int32
	if err := n.call(ctx, "org.a11y.atspi.Text.GetSelection", int32(0)).Store(&start, &end); err != nil {
		return 0, 0, errOniContextUnavailable
	}
	return start, end, nil
}
func (n oniDBusNode) textLength(ctx context.Context) (int32, error) {
	var count dbus.Variant
	if err := n.call(ctx, "org.freedesktop.DBus.Properties.Get", "org.a11y.atspi.Text", "CharacterCount").Store(&count); err != nil {
		return 0, errOniContextUnavailable
	}
	length, ok := count.Value().(int32)
	if !ok {
		return 0, errOniContextUnavailable
	}
	return length, nil
}
func (n oniDBusNode) selectedText(ctx context.Context) (string, error) {
	start, end, err := n.selectedRange(ctx)
	if err != nil {
		return "", err
	}
	return oniExpandText(ctx, n, start, end, true)
}
func (n oniDBusNode) fieldText(ctx context.Context) (string, error) {
	length, err := n.textLength(ctx)
	if err != nil {
		return "", err
	}
	return oniExpandText(ctx, n, 0, length, false)
}

func oniFocusedPID(state wm.Snapshot) int {
	activeWorkspace := ""
	for _, output := range state.Outputs {
		if output.Name == state.FocusedOutput {
			activeWorkspace = output.ActiveWorkspace
			break
		}
	}
	if activeWorkspace == "" {
		return 0
	}
	pid := 0
	for _, window := range state.Windows {
		if window.FocusOrder != 0 || window.Pid <= 0 || window.Output != state.FocusedOutput || window.Workspace != activeWorkspace {
			continue
		}
		if pid != 0 {
			return 0
		}
		pid = window.Pid
	}
	return pid
}

// oniEnsureAccessibility turns session accessibility on for an AT-SPI read.
// When this turned it on, the lease in oni_a11y.go turns it back off once the
// reads stop.
func oniEnsureAccessibility(get func() (bool, error), set func(bool) error) error {
	enabled, err := get()
	if err != nil {
		return err
	}
	if enabled {
		oniA11y.used()
		return nil
	}
	if err := set(true); err != nil {
		return err
	}
	oniA11y.took()
	return nil
}

func oniFocusedContext() (oniContext, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	client := wm.Open()
	defer client.Close()
	state, err := client.StateContext(ctx)
	if err != nil {
		return oniContext{}, errOniContextUnavailable
	}
	pid := oniFocusedPID(state)
	if pid == 0 {
		return oniContext{}, errOniContextUnavailable
	}
	windowCount := 0
	for _, window := range state.Windows {
		if window.Pid == pid {
			windowCount++
		}
	}
	session, err := dbus.ConnectSessionBus()
	if err != nil {
		return oniContext{}, errOniContextUnavailable
	}
	defer session.Close()
	status := session.Object("org.a11y.Bus", "/org/a11y/bus")
	if err := oniEnsureAccessibility(func() (bool, error) {
		var value dbus.Variant
		if err := status.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.a11y.Status", "IsEnabled").Store(&value); err != nil {
			return false, err
		}
		enabled, ok := value.Value().(bool)
		if !ok {
			return false, errOniContextUnavailable
		}
		return enabled, nil
	}, func(enabled bool) error {
		return status.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Set", 0, "org.a11y.Status", "IsEnabled", dbus.MakeVariant(enabled)).Err
	}); err != nil {
		return oniContext{}, errOniContextUnavailable
	}
	var address string
	if err := status.CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&address); err != nil {
		return oniContext{}, errOniContextUnavailable
	}
	bus, err := dbus.Connect(address)
	if err != nil {
		return oniContext{}, errOniContextUnavailable
	}
	defer bus.Close()
	registry := oniDBusNode{bus, oniRef{"org.a11y.atspi.Registry", "/org/a11y/atspi/accessible/root"}}
	deadline := time.Now().Add(800 * time.Millisecond)
	for {
		apps, err := registry.descendants(ctx)
		if err != nil {
			return oniContext{}, errOniContextUnavailable
		}
		for _, app := range apps {
			node := app.(oniDBusNode)
			var appPID uint32
			err := bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetConnectionUnixProcessID", 0, node.ref.Bus).Store(&appPID)
			if err == nil && int(appPID) == pid {
				result, err := oniResolveActiveWindow(ctx, node, windowCount == 1)
				if result.target != nil {
					for _, window := range state.Windows {
						if window.Pid == pid && window.FocusOrder == 0 && window.Output == state.FocusedOutput {
							result.target.window = window.ID
							result.target.pid = pid
						}
					}
					if result.target.window == "" {
						result.target = nil
					}
				}
				return result, err
			}
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return oniContext{}, errOniContextUnavailable
		case <-time.After(50 * time.Millisecond):
		}
	}
	return oniContext{}, errOniContextUnavailable
}
