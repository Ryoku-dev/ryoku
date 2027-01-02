package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	wm "ryoku-wm"
)

// Only the shell's session watch owns convergence. CLI and vault watches are
// observers. Resume requests share the event loop with layout changes.
func keyboardRequests(r io.Reader) <-chan struct{} {
	requests := make(chan struct{}, 1)
	go func() {
		scan := bufio.NewScanner(r)
		for scan.Scan() {
			if scan.Text() == "keyboard" {
				select {
				case requests <- struct{}{}:
				default:
				}
			}
		}
	}()
	return requests
}

type keyboard struct {
	Address string
	Name    string
	Layout  string
	Variant string
	Main    bool
	Active  string `json:"active_keymap"`
	Index   *int   `json:"active_layout_index"`
}

// These interfaces can receive the seat's main flag but cannot type text.
var auxiliaryKeyboard = regexp.MustCompile(`(?i)(\((avrcp|mcs)\)|-consumer-control|-system-control|^hotkeys|-wmi-hotkeys|^power-button|^sleep-button|^video-bus)(-[0-9]+)?$`)

func typingKeyboard(name string) bool { return !auxiliaryKeyboard.MatchString(name) }

// Typing tools and input methods add these with a keymap of their own, while
// Hyprland reports the session's layout list for them. The names are
// Hyprland's own: hl-virtual-keyboard, with the process name appended under
// misc:name_vk_after_proc.
func virtualKeyboard(name string) bool { return strings.HasPrefix(name, "hl-virtual-keyboard") }

func keyboards() ([]keyboard, error) {
	out, err := query("devices")
	if err != nil {
		return nil, err
	}
	var devices struct{ Keyboards []keyboard }
	if err := json.Unmarshal(out, &devices); err != nil {
		return nil, err
	}
	return devices.Keyboards, nil
}

func (k keyboard) usable() bool {
	active := strings.TrimSpace(k.Active)
	return typingKeyboard(k.Name) && active != "" && !strings.EqualFold(active, "error")
}

func (k keyboard) layouts() []string {
	return strings.FieldsFunc(k.Layout, func(r rune) bool { return r == ',' || r == ' ' })
}

func (k keyboard) sameMap(other keyboard) bool {
	return k.Layout == other.Layout && k.Variant == other.Variant
}

// A board follows k when it is real and takes the same layout list.
func (k keyboard) follows(other keyboard) bool {
	return typingKeyboard(other.Name) && !virtualKeyboard(other.Name) && k.sameMap(other)
}

// A changed group on a known board is an XKB switch. A new board starting
// on group zero must instead follow the board already in the session.
func selectKeyboard(keys, previous []keyboard, sources []string) keyboard {
	var main, existing, unchanged, first, switched keyboard
	latest := -1
	// a virtual keyboard only speaks for the session when there is no real one
	real := slices.DeleteFunc(slices.Clone(keys), func(k keyboard) bool { return virtualKeyboard(k.Name) || !k.usable() })
	if len(real) > 0 {
		keys = real
	}
	// Without layout indexes nothing can be brought into line: the main board speaks.
	if !slices.ContainsFunc(keys, func(k keyboard) bool { return k.Index != nil }) {
		if i := slices.IndexFunc(keys, func(k keyboard) bool { return k.Main && k.usable() }); i >= 0 {
			return keys[i]
		}
	}
	for _, k := range keys {
		if !k.usable() {
			continue
		}
		if !first.usable() {
			first = k
		}
		if k.Main {
			main = k
		}
		for _, old := range previous {
			if old.Name != k.Name || old.Address != k.Address || !old.sameMap(k) || !old.usable() {
				continue
			}
			if !old.sameGroup(k) {
				if i := slices.Index(sources, k.Name); i > latest {
					switched, latest = k, i
				}
			}
			if old.sameGroup(k) && (!unchanged.usable() || k.Main) {
				unchanged = k
			}
			if !existing.usable() || k.Main {
				existing = k
			}
		}
	}
	if latest >= 0 {
		return switched
	}
	if unchanged.usable() {
		return unchanged
	}
	if existing.usable() {
		return existing
	}
	if main.usable() {
		return main
	}
	return first
}

func readKeyboard() (string, []string, string) {
	keys, _ := keyboards()
	k := selectKeyboard(keys, nil, nil)
	return k.Active, k.layouts(), k.Name
}

// An index means something only within its own layout list, and "all" fails on
// a board that has fewer groups, so each follower is switched by name.
func switchGroup(keys []keyboard, reference keyboard, index int) error {
	for _, k := range keys {
		if !reference.follows(k) || !k.usable() || (k.Index != nil && *k.Index == index) {
			continue
		}
		out, err := ctl("--", "switchxkblayout", k.Name, strconv.Itoa(index))
		if err != nil {
			return err
		}
		if result := strings.TrimSpace(string(out)); result != "ok" && result != "" {
			return fmt.Errorf("switch keyboard layout: %s", result)
		}
	}
	return nil
}

func (k keyboard) sameGroup(other keyboard) bool {
	return k.Active == other.Active && (k.Index == nil || other.Index == nil || *k.Index == *other.Index)
}

func aligned(keys []keyboard, k keyboard) bool {
	if !k.usable() {
		return false
	}
	for _, other := range keys {
		if k.Index != nil && other.usable() && k.follows(other) && !k.sameGroup(other) {
			return false
		}
	}
	return true
}

func canSync(keys []keyboard, k keyboard) bool {
	if k.Index == nil || *k.Index < 0 || *k.Index >= len(k.layouts()) {
		return false
	}
	for _, other := range keys {
		if other.usable() && k.follows(other) && !k.sameGroup(other) {
			return true
		}
	}
	return false
}

func (s *watchState) refreshKeyboard() {
	keys, err := keyboards()
	k := selectKeyboard(keys, s.keyboards, s.layoutSources)
	if s.session && canSync(keys, k) {
		if switchGroup(keys, k, *k.Index) == nil {
			keys, err = keyboards()
		}
	}
	s.keyboardPending = s.session && (err != nil || !aligned(keys, k))
	if s.keyboardPending {
		s.publish(wm.Frame{Kind: wm.FrameKeyboard})
		return
	}
	s.layoutSources = s.layoutSources[:0]
	s.keyboards = keys
	if k.usable() {
		s.publish(wm.Frame{Kind: wm.FrameKeyboard, KeyboardLayout: k.Active, KeyboardLayouts: k.layouts()})
	}
}
