package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
	wm "ryoku-wm"
)

var oniGuideSensitive = regexp.MustCompile(`(?i)\b(password|passcode|passwd|pin|cvv|cvc|ssn|passport|otp|secret|verification code|security code|credit card|debit card|bank account|routing number|delete|erase|remove|uninstall|shutdown|restart|reboot|sign out|log out|transfer|purchase|checkout|pay|submit|send|publish)\b`)
var errOniGuideUnavailable = errors.New("No safe accessible controls are available")

type oniGuideCandidate struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	ref   oniRef
	role  uint32
	rect  oniImageRect
}

type oniGuideState struct {
	output     string
	window     string
	pid        int
	candidates []oniGuideCandidate
}

func oniGuideSafeLabel(label string) bool {
	return label != "" && len(label) <= 120 && utf8.ValidString(label) && strings.IndexFunc(label, unicode.IsControl) < 0 && !oniGuideSensitive.MatchString(label)
}

func oniGuideSnapshot(output string) (*oniGuideState, error) {
	if isLocked() {
		return nil, errOniGuideUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := wm.Open()
	defer client.Close()
	state, err := client.StateContext(ctx)
	if err != nil || output != state.FocusedOutput {
		return nil, errOniGuideUnavailable
	}
	pid := oniFocusedPID(state)
	var window string
	windowCount := 0
	var display *wm.Output
	for i := range state.Outputs {
		if state.Outputs[i].Name == output {
			display = &state.Outputs[i]
		}
	}
	for _, w := range state.Windows {
		if w.Pid == pid {
			windowCount++
		}
		if w.Pid == pid && w.FocusOrder == 0 && w.Output == output {
			window = w.ID
		}
	}
	if pid == 0 || window == "" || display == nil {
		return nil, errOniGuideUnavailable
	}

	session, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, errOniGuideUnavailable
	}
	defer session.Close()
	status := session.Object("org.a11y.Bus", "/org/a11y/bus")
	if oniEnsureAccessibility(func() (bool, error) {
		var value dbus.Variant
		if err := status.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.a11y.Status", "IsEnabled").Store(&value); err != nil {
			return false, err
		}
		enabled, ok := value.Value().(bool)
		if !ok {
			return false, errOniGuideUnavailable
		}
		return enabled, nil
	}, func(enabled bool) error {
		return status.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Set", 0, "org.a11y.Status", "IsEnabled", dbus.MakeVariant(enabled)).Err
	}) != nil {
		return nil, errOniGuideUnavailable
	}
	var address string
	if status.CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&address) != nil {
		return nil, errOniGuideUnavailable
	}
	bus, err := dbus.Connect(address)
	if err != nil {
		return nil, errOniGuideUnavailable
	}
	defer bus.Close()
	registry := oniDBusNode{bus, oniRef{"org.a11y.atspi.Registry", "/org/a11y/atspi/accessible/root"}}
	apps, err := registry.descendants(ctx)
	if err != nil {
		return nil, errOniGuideUnavailable
	}
	var active oniDBusNode
	for _, app := range apps {
		n := app.(oniDBusNode)
		var appPID uint32
		if bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetConnectionUnixProcessID", 0, n.ref.Bus).Store(&appPID) != nil || int(appPID) != pid {
			continue
		}
		resolved, err := oniActiveAccessibleWindow(ctx, n, windowCount == 1)
		if err != nil {
			continue
		}
		if active.ref.Bus != "" {
			return nil, errOniGuideUnavailable
		}
		active = resolved.(oniDBusNode)
	}
	if active.ref.Bus == "" {
		return nil, errOniGuideUnavailable
	}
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
	}{[]int32{(1 << 25) | (1 << 30), 0}, 1, map[string]string{}, 1,
		[]int32{1 << 7, (1 << 3) | (1 << 5) | (1 << 11) | (1 << 12) | (1 << 30), 1 << 24, 0}, 2, []string{}, 1, false}
	var refs []oniRef
	if active.call(ctx, "org.a11y.atspi.Collection.GetMatches", rule, uint32(1), int32(151), true).Store(&refs) != nil || len(refs) >= 151 {
		return nil, errOniGuideUnavailable
	}
	result := &oniGuideState{output: output, window: window, pid: pid}
	for _, ref := range refs {
		if ref.Bus != active.ref.Bus || !ref.Path.IsValid() {
			continue
		}
		node := oniDBusNode{bus, ref}
		role, err := node.roleID(ctx)
		if err != nil || (role != 7 && role != 35 && role != 37 && role != 43 && role != 44 && role != 62 && role != 88) {
			continue
		}
		states, err := node.states(ctx)
		if err != nil || !oniHasState(states, 8) || !oniHasState(states, 24) {
			continue
		}
		var value dbus.Variant
		if node.call(ctx, "org.freedesktop.DBus.Properties.Get", "org.a11y.atspi.Accessible", "Name").Store(&value) != nil {
			continue
		}
		label, ok := value.Value().(string)
		label = strings.TrimSpace(label)
		if !ok || !oniGuideSafeLabel(label) {
			continue
		}
		var rect oniImageRect
		if node.call(ctx, "org.a11y.atspi.Component.GetExtents", uint32(0)).Store(&rect) != nil || rect.Width < 1 || rect.Height < 1 ||
			rect.X < int32(display.X) || rect.Y < int32(display.Y) || int64(rect.X)+int64(rect.Width) > int64(display.X+display.Width) ||
			int64(rect.Y)+int64(rect.Height) > int64(display.Y+display.Height) || int64(rect.Width)*int64(rect.Height)*4 > int64(display.Width)*int64(display.Height) {
			continue
		}
		rect.X -= int32(display.X)
		rect.Y -= int32(display.Y)
		result.candidates = append(result.candidates, oniGuideCandidate{ID: fmt.Sprintf("c%d", len(result.candidates)+1), Label: label, ref: ref, role: role, rect: rect})
		if len(result.candidates) == 40 {
			break
		}
	}
	if len(result.candidates) == 0 {
		return nil, errOniGuideUnavailable
	}
	current, err := client.StateContext(ctx)
	if err != nil || current.FocusedOutput != output || oniFocusedPID(current) != pid {
		return nil, errOniGuideUnavailable
	}
	found := false
	for _, w := range current.Windows {
		if w.ID == window && w.Pid == pid && w.FocusOrder == 0 {
			found = true
		}
	}
	if !found {
		return nil, errOniGuideUnavailable
	}
	return result, nil
}

func (s *oniService) prepareGuide(output string) (any, error) {
	s.mu.Lock()
	s.guideID++
	id := s.guideID
	s.guide = nil
	s.mu.Unlock()
	state, err := oniGuideSnapshot(output)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != s.guideID {
		return nil, errOniGuideUnavailable
	}
	s.guide = state
	return map[string]any{"controls": state.candidates}, nil
}

func (s *oniService) clearGuide() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guideID++
	s.guide = nil
}

func oniGuideMatch(previous, current *oniGuideState, id string) (oniImageRect, error) {
	if previous == nil || current == nil || previous.output != current.output || previous.window != current.window || previous.pid != current.pid {
		return oniImageRect{}, errOniGuideUnavailable
	}
	for _, old := range previous.candidates {
		if old.ID != id {
			continue
		}
		for _, candidate := range current.candidates {
			if old.ref == candidate.ref && old.role == candidate.role && old.Label == candidate.Label && old.rect == candidate.rect {
				return old.rect, nil
			}
		}
	}
	return oniImageRect{}, errOniGuideUnavailable
}

func (s *oniService) resolveGuide(target string) (any, error) {
	s.mu.Lock()
	previous, id := s.guide, s.guideID
	s.mu.Unlock()
	if previous == nil {
		return nil, errOniGuideUnavailable
	}
	current, err := oniGuideSnapshot(previous.output)
	if err != nil {
		return nil, err
	}
	rect, err := oniGuideMatch(previous, current, target)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.guideID != id {
		return nil, errOniGuideUnavailable
	}
	return map[string]any{"x": rect.X, "y": rect.Y, "width": rect.Width, "height": rect.Height, "window": previous.window, "output": previous.output}, nil
}

func oniGuideWindowMatches(state wm.Snapshot, guide *oniGuideState) bool {
	if guide == nil || state.FocusedOutput != guide.output || oniFocusedPID(state) != guide.pid {
		return false
	}
	for _, window := range state.Windows {
		if window.ID == guide.window && window.Pid == guide.pid && window.FocusOrder == 0 && window.Output == guide.output {
			return true
		}
	}
	return false
}

func (s *oniService) guideFocused(output string) bool {
	s.mu.Lock()
	guide, id := s.guide, s.guideID
	s.mu.Unlock()
	if guide == nil || guide.output != output || isLocked() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	client := wm.Open()
	defer client.Close()
	state, err := client.StateContext(ctx)
	if err != nil || !oniGuideWindowMatches(state, guide) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.guideID == id
}
