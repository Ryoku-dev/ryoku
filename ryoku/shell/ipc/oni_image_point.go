package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/godbus/dbus/v5"
	wm "ryoku-wm"
)

type oniImageRect struct{ X, Y, Width, Height int32 }

func oniPointedImage(output string, localX, localY int32) (string, error) {
	unavailable := errors.New("No accessible image at the pointer")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := wm.Open()
	defer client.Close()
	state, err := client.StateContext(ctx)
	if err != nil {
		return "", unavailable
	}
	pid := oniFocusedPID(state)
	var window string
	for _, w := range state.Windows {
		if w.Pid == pid && w.FocusOrder == 0 && w.Output == state.FocusedOutput {
			window = w.ID
		}
	}
	var out *wm.Output
	for i := range state.Outputs {
		if state.Outputs[i].Name == output {
			out = &state.Outputs[i]
		}
	}
	if pid == 0 || window == "" || out == nil || localX < 0 || localY < 0 || int(localX) >= out.Width || int(localY) >= out.Height {
		return "", unavailable
	}
	x, y := int32(out.X)+localX, int32(out.Y)+localY
	session, err := dbus.ConnectSessionBus()
	if err != nil {
		return "", unavailable
	}
	defer session.Close()
	busObj := session.Object("org.a11y.Bus", "/org/a11y/bus")
	if oniEnsureAccessibility(func() (bool, error) {
		var value dbus.Variant
		if err := busObj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.a11y.Status", "IsEnabled").Store(&value); err != nil {
			return false, err
		}
		enabled, ok := value.Value().(bool)
		if !ok {
			return false, unavailable
		}
		return enabled, nil
	}, func(enabled bool) error {
		return busObj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Set", 0, "org.a11y.Status", "IsEnabled", dbus.MakeVariant(enabled)).Err
	}) != nil {
		return "", unavailable
	}
	var address string
	if busObj.CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&address) != nil {
		return "", unavailable
	}
	bus, err := dbus.Connect(address)
	if err != nil {
		return "", unavailable
	}
	defer bus.Close()
	registry := oniDBusNode{bus, oniRef{"org.a11y.atspi.Registry", "/org/a11y/atspi/accessible/root"}}
	apps, err := registry.descendants(ctx)
	if err != nil {
		return "", unavailable
	}
	var active oniDBusNode
	for _, app := range apps {
		n := app.(oniDBusNode)
		var appPID uint32
		if bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetConnectionUnixProcessID", 0, n.ref.Bus).Store(&appPID) != nil || int(appPID) != pid {
			continue
		}
		windows, _ := n.descendants(ctx)
		for _, candidate := range windows {
			states, e := candidate.states(ctx)
			if e == nil && oniHasState(states, 1) {
				if active.ref.Bus != "" {
					return "", unavailable
				}
				active = candidate.(oniDBusNode)
			}
		}
	}
	if active.ref.Bus == "" {
		return "", unavailable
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
	}{[]int32{1 << 25, 0}, 1, map[string]string{}, 1, []int32{1 << 27, 0, 0, 1 << 4}, 2, []string{}, 1, false}
	var refs []oniRef
	if active.call(ctx, "org.a11y.atspi.Collection.GetMatches", rule, uint32(1), int32(512), true).Store(&refs) != nil || len(refs) >= 512 {
		return "", unavailable
	}
	var rect oniImageRect
	found := false
	for _, ref := range refs {
		if ref.Bus != active.ref.Bus || !ref.Path.IsValid() {
			continue
		}
		node := oniDBusNode{bus, ref}
		var candidate oniImageRect
		if node.call(ctx, "org.a11y.atspi.Component.GetExtents", uint32(0)).Store(&candidate) != nil ||
			candidate.Width <= 0 || candidate.Height <= 0 || x < candidate.X || y < candidate.Y ||
			int64(x) >= int64(candidate.X)+int64(candidate.Width) || int64(y) >= int64(candidate.Y)+int64(candidate.Height) {
			continue
		}
		if found {
			return "", unavailable
		}
		rect, found = candidate, true
	}
	if !found || rect.Width < 1 || rect.Height < 1 || rect.Width > 4096 || rect.Height > 4096 || int64(rect.Width)*int64(rect.Height) > 12_000_000 ||
		rect.X < int32(out.X) || rect.Y < int32(out.Y) || int64(rect.X)+int64(rect.Width) > int64(out.X+out.Width) || int64(rect.Y)+int64(rect.Height) > int64(out.Y+out.Height) ||
		x < rect.X || y < rect.Y || int64(x) >= int64(rect.X)+int64(rect.Width) || int64(y) >= int64(rect.Y)+int64(rect.Height) {
		return "", unavailable
	}
	current, err := client.StateContext(ctx)
	if err != nil || oniFocusedPID(current) != pid {
		return "", unavailable
	}
	matched := false
	for _, w := range current.Windows {
		if w.ID == window && w.Pid == pid && w.FocusOrder == 0 {
			matched = true
		}
	}
	if !matched {
		return "", unavailable
	}
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return "", unavailable
	}
	file, err := os.CreateTemp(runtime, "oni-shot-*.png")
	if err != nil {
		return "", unavailable
	}
	path := file.Name()
	_ = file.Close()
	geometry := fmt.Sprintf("%d,%d %dx%d", rect.X, rect.Y, rect.Width, rect.Height)
	if exec.CommandContext(ctx, "grim", "-g", geometry, path).Run() != nil {
		_ = os.Remove(path)
		return "", unavailable
	}
	return path, nil
}
