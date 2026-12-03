package main

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
	wm "ryoku-wm"
)

var errOniReplaceUnavailable = errors.New("Could not safely replace this text. Copy the result instead.")

type oniReplaceTarget struct {
	ref        oniRef
	contentRef oniRef
	window     string
	pid        int
	original   string
	start, end int32
	selected   bool
	multiline  bool
}

func oniContinuationText(target *oniReplaceTarget, continuation string) (string, error) {
	if target == nil {
		return "", errOniReplaceUnavailable
	}
	runes := []rune(target.original)
	if target.start < 0 || target.end < target.start || int(target.end) > len(runes) {
		return "", errOniReplaceUnavailable
	}
	selected := string(runes[target.start:target.end])
	if selected != "" && continuation != "" {
		last, _ := utf8.DecodeLastRuneInString(selected)
		first, _ := utf8.DecodeRuneInString(continuation)
		if !unicode.IsSpace(last) && !unicode.IsSpace(first) {
			selected += " "
		}
	}
	return selected + continuation, nil
}

func oniReplacementText(target *oniReplaceTarget, original, text string, start, end int32, selected bool) (string, error) {
	if target == nil || original != target.original || selected != target.selected ||
		(selected && (start != target.start || end != target.end)) ||
		text == "" || len(text) > 65536 || !utf8.ValidString(text) ||
		strings.ContainsRune(text, '\ufffc') ||
		(!target.multiline && strings.ContainsAny(text, "\r\n\u2028\u2029")) {
		return "", errOniReplaceUnavailable
	}
	runes := []rune(original)
	if target.start < 0 || target.end < target.start || int(target.end) > len(runes) {
		return "", errOniReplaceUnavailable
	}
	return string(runes[:target.start]) + text + string(runes[target.end:]), nil
}

func oniEditableState(role uint32, states []uint32) bool {
	if !oniHasState(states, 7) || !oniHasState(states, 12) {
		return false
	}
	single, multi := oniHasState(states, 26), oniHasState(states, 17)
	return (role == 61 || role == 79) && single && !multi || role == 79 && multi && !single
}

// Structured entries are accepted only when they contain one unformatted text section.
func oniReplacementContent(ctx context.Context, n oniDBusNode) (oniDBusNode, string, int32, error) {
	children, err := n.descendants(ctx)
	if err != nil {
		return oniDBusNode{}, "", 0, errOniReplaceUnavailable
	}
	content := n
	if len(children) != 0 {
		if len(children) != 1 {
			return oniDBusNode{}, "", 0, errOniReplaceUnavailable
		}
		content = children[0].(oniDBusNode)
		role, roleErr := content.roleID(ctx)
		nested, childErr := content.descendants(ctx)
		length, lenErr := n.textLength(ctx)
		rootText, textErr := n.textRange(ctx, 0, length)
		embedded, embeddedErr := n.embeddedText(ctx, 0)
		if roleErr != nil || role != 85 || childErr != nil || len(nested) != 0 ||
			lenErr != nil || textErr != nil || rootText != "\ufffc" || embeddedErr != nil || embedded.ref != content.ref {
			return oniDBusNode{}, "", 0, errOniReplaceUnavailable
		}
	}
	length, err := content.textLength(ctx)
	if err != nil {
		return oniDBusNode{}, "", 0, errOniReplaceUnavailable
	}
	text, err := content.textRange(ctx, 0, length)
	if err != nil || strings.ContainsRune(text, '\ufffc') {
		return oniDBusNode{}, "", 0, errOniReplaceUnavailable
	}
	if content.ref != n.ref {
		for offset, runs := int32(0), 0; offset < length; runs++ {
			if runs >= 128 {
				return oniDBusNode{}, "", 0, errOniReplaceUnavailable
			}
			var attrs map[string]string
			var start, end int32
			if content.call(ctx, "org.a11y.atspi.Text.GetAttributeRun", offset, false).Store(&attrs, &start, &end) != nil ||
				len(attrs) != 0 || start > offset || end <= offset || end > length {
				return oniDBusNode{}, "", 0, errOniReplaceUnavailable
			}
			offset = end
		}
	}
	return content, text, length, nil
}

func oniCaptureTarget(ctx context.Context, node oniAccessible, text string, selected bool) *oniReplaceTarget {
	n, ok := node.(oniDBusNode)
	if !ok {
		return nil
	}
	role, err := n.roleID(ctx)
	if err != nil {
		return nil
	}
	states, err := n.states(ctx)
	if err != nil || !oniEditableState(role, states) {
		return nil
	}
	content, original, length, err := oniReplacementContent(ctx, n)
	if err != nil || (!oniHasState(states, 17) && strings.ContainsAny(original, "\r\n\u2028\u2029")) {
		return nil
	}
	start, end := int32(0), length
	if selected {
		start, end, err = content.selectedRange(ctx)
		if err != nil {
			return nil
		}
	} else if original != text {
		return nil
	}
	runes := []rune(original)
	if start < 0 || end < start || int(end) > len(runes) || string(runes[start:end]) != text {
		return nil
	}
	return &oniReplaceTarget{ref: n.ref, contentRef: content.ref, original: original, start: start, end: end, selected: selected, multiline: oniHasState(states, 17)}
}

func oniApplyReplacement(ctx context.Context, target *oniReplaceTarget, text string) error {
	if target == nil || target.window == "" || target.pid <= 0 || text == "" || len(text) > 65536 || !utf8.ValidString(text) || strings.ContainsRune(text, '\ufffc') || (!target.multiline && strings.ContainsAny(text, "\r\n\u2028\u2029")) {
		return errOniReplaceUnavailable
	}
	client := wm.Open()
	defer client.Close()
	state, err := client.StateContext(ctx)
	if err != nil || oniFocusedPID(state) != target.pid {
		return errOniReplaceUnavailable
	}
	found := false
	for _, w := range state.Windows {
		if w.ID == target.window && w.Pid == target.pid && w.FocusOrder == 0 && w.Output == state.FocusedOutput {
			found = true
			break
		}
	}
	if !found {
		return errOniReplaceUnavailable
	}
	session, err := dbus.ConnectSessionBus()
	if err != nil {
		return errOniReplaceUnavailable
	}
	defer session.Close()
	var address string
	if session.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(ctx, "org.a11y.Bus.GetAddress", 0).Store(&address) != nil {
		return errOniReplaceUnavailable
	}
	bus, err := dbus.Connect(address)
	if err != nil {
		return errOniReplaceUnavailable
	}
	defer bus.Close()
	var pid uint32
	if bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetConnectionUnixProcessID", 0, target.ref.Bus).Store(&pid) != nil || int(pid) != target.pid {
		return errOniReplaceUnavailable
	}
	n := oniDBusNode{conn: bus, ref: target.ref}
	role, err := n.roleID(ctx)
	if err != nil {
		return errOniReplaceUnavailable
	}
	states, err := n.states(ctx)
	if err != nil || !oniEditableState(role, states) || oniHasState(states, 17) != target.multiline {
		return errOniReplaceUnavailable
	}
	content, original, _, err := oniReplacementContent(ctx, n)
	if err != nil || content.ref != target.contentRef || original != target.original {
		return errOniReplaceUnavailable
	}
	_, _, rootSelectionErr := n.selectedRange(ctx)
	if rootSelectionErr != nil && !errors.Is(rootSelectionErr, errOniNoSelection) {
		return errOniReplaceUnavailable
	}
	start, end, selectionErr := content.selectedRange(ctx)
	if selectionErr != nil && !errors.Is(selectionErr, errOniNoSelection) || (rootSelectionErr == nil) != (selectionErr == nil) {
		return errOniReplaceUnavailable
	}
	updated, err := oniReplacementText(target, original, text, start, end, selectionErr == nil)
	if err != nil {
		return err
	}
	var ok bool
	if n.call(ctx, "org.a11y.atspi.EditableText.SetTextContents", updated).Store(&ok) != nil || !ok {
		return errOniReplaceUnavailable
	}
	deadline := time.NewTimer(750 * time.Millisecond)
	defer deadline.Stop()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		actual, readErr := n.fieldText(ctx)
		if readErr == nil && actual == updated {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("Could not confirm the replacement. Check the field before copying the result.")
		case <-deadline.C:
			return errors.New("Could not confirm the replacement. Check the field before copying the result.")
		case <-tick.C:
		}
	}
}

func oniReplace(target *oniReplaceTarget, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return oniApplyReplacement(ctx, target, text)
}
