package main

import (
	"context"
	"errors"
	"testing"

	wm "ryoku-wm"
)

type oniFakeAccessible struct {
	state           []uint32
	role            uint32
	children        []*oniFakeAccessible
	selected, field string
	fieldReads      int
	parentNode      oniAccessible
}

func TestOniFocusedPIDDoesNotReadOffWorkspace(t *testing.T) {
	state := wm.Snapshot{
		FocusedOutput: "screen",
		Outputs:       []wm.Output{{Name: "screen", ActiveWorkspace: "visible"}},
		Windows:       []wm.Window{{Pid: 123, FocusOrder: 0, Output: "screen", Workspace: "hidden"}},
	}
	if got := oniFocusedPID(state); got != 0 {
		t.Fatalf("read hidden window: %d", got)
	}
	state.Windows[0].Workspace = "visible"
	if got := oniFocusedPID(state); got != 123 {
		t.Fatalf("missing focused window: %d", got)
	}
}

func (n *oniFakeAccessible) parent(context.Context) (oniAccessible, error) { return n.parentNode, nil }

func (n *oniFakeAccessible) states(context.Context) ([]uint32, error) { return n.state, nil }
func (n *oniFakeAccessible) roleID(context.Context) (uint32, error)   { return n.role, nil }
func (n *oniFakeAccessible) descendants(context.Context) ([]oniAccessible, error) {
	out := make([]oniAccessible, 0, len(n.children))
	for _, child := range n.children {
		out = append(out, child)
	}
	return out, nil
}
func (n *oniFakeAccessible) selectedText(context.Context) (string, error) { return n.selected, nil }
func (n *oniFakeAccessible) fieldText(context.Context) (string, error) {
	n.fieldReads++
	return n.field, nil
}

func TestOniContextPrefersActualSelectionThenEditableField(t *testing.T) {
	field := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, selected: "selected", field: "entire draft"}
	root := &oniFakeAccessible{children: []*oniFakeAccessible{field}}
	got, err := oniResolveAccessible(context.Background(), root)
	if err != nil || got.Text != "selected" || got.Source != "selection" || field.fieldReads != 0 {
		t.Fatalf("selection: %#v, %v", got, err)
	}
	field.selected = ""
	got, err = oniResolveAccessible(context.Background(), root)
	if err != nil || got.Text != "entire draft" || got.Source != "field" || field.fieldReads != 1 {
		t.Fatalf("field: %#v, %v", got, err)
	}
}

func TestOniContextNeverReadsPasswordOrUnfocusedField(t *testing.T) {
	password := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, role: 40, field: "secret"}
	_, err := oniResolveAccessible(context.Background(), password)
	if !errors.Is(err, errOniProtectedField) || password.fieldReads != 0 {
		t.Fatalf("password: %v, reads %d", err, password.fieldReads)
	}
	unfocused := &oniFakeAccessible{state: []uint32{1 << 7}, field: "private"}
	_, err = oniResolveAccessible(context.Background(), unfocused)
	if err == nil || unfocused.fieldReads != 0 {
		t.Fatalf("unfocused: %v, reads %d", err, unfocused.fieldReads)
	}
}

func TestOniContextDoesNotDescendIntoPasswordField(t *testing.T) {
	child := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "secret"}
	parent := &oniFakeAccessible{role: 40, children: []*oniFakeAccessible{child}}
	_, err := oniResolveAccessible(context.Background(), parent)
	if !errors.Is(err, errOniProtectedField) || child.fieldReads != 0 {
		t.Fatalf("password subtree: %v, reads %d", err, child.fieldReads)
	}
}

func TestOniContextSearchesOnlyActiveWindow(t *testing.T) {
	oldField := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "old window"}
	activeField := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "active window"}
	app := &oniFakeAccessible{children: []*oniFakeAccessible{
		{children: []*oniFakeAccessible{oldField}},
		{state: []uint32{1 << 1}, children: []*oniFakeAccessible{activeField}},
	}}
	got, err := oniResolveActiveWindow(context.Background(), app, false)
	if err != nil || got.Text != "active window" || oldField.fieldReads != 0 {
		t.Fatalf("wrong window: %#v %v", got, err)
	}
}

func TestOniEnablesAccessibilityOnlyWhenNeeded(t *testing.T) {
	var enabled bool
	var writes int
	set := func(value bool) error { enabled = value; writes++; return nil }
	if err := oniEnsureAccessibility(func() (bool, error) { return enabled, nil }, set); err != nil || !enabled || writes != 1 {
		t.Fatalf("enable: %v, %d", err, writes)
	}
	if err := oniEnsureAccessibility(func() (bool, error) { return enabled, nil }, set); err != nil || writes != 1 {
		t.Fatalf("already enabled: %v, %d", err, writes)
	}
}

type oniFastWindow struct {
	*oniFakeAccessible
	focusedNode oniAccessible
}

func (n *oniFastWindow) focusedDescendant(context.Context) (oniAccessible, error) {
	return n.focusedNode, nil
}

func TestOniContextFindsFocusedFieldInLargeWindow(t *testing.T) {
	root := &oniFastWindow{oniFakeAccessible: &oniFakeAccessible{}}
	for i := 0; i < 1100; i++ {
		root.children = append(root.children, &oniFakeAccessible{})
	}
	field := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "focused draft", parentNode: root}
	root.children = append(root.children, field)
	root.focusedNode = field
	got, err := oniResolveAccessible(context.Background(), root)
	if err != nil || got.Text != "focused draft" || got.Source != "field" {
		t.Fatalf("large window: %#v %v", got, err)
	}
}

func TestOniFastFocusRejectsProtectedAncestor(t *testing.T) {
	root := &oniFastWindow{oniFakeAccessible: &oniFakeAccessible{}}
	protected := &oniFakeAccessible{role: 40, parentNode: root}
	field := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "secret", parentNode: protected}
	root.focusedNode = field
	_, err := oniResolveAccessible(context.Background(), root)
	if !errors.Is(err, errOniProtectedField) || field.fieldReads != 0 {
		t.Fatalf("protected ancestor: %v, reads %d", err, field.fieldReads)
	}
}

func TestOniFastFocusRejectsOtherWindow(t *testing.T) {
	root := &oniFastWindow{oniFakeAccessible: &oniFakeAccessible{}}
	other := &oniFakeAccessible{}
	field := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "private", parentNode: other}
	root.focusedNode = field
	_, err := oniResolveAccessible(context.Background(), root)
	if !errors.Is(err, errOniContextUnavailable) || field.fieldReads != 0 {
		t.Fatalf("other window: %v, reads %d", err, field.fieldReads)
	}
}

func TestOniNeverShowsUnresolvedEmbeddedObject(t *testing.T) {
	field := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "\ufffc"}
	_, err := oniReadFocused(context.Background(), field)
	if !errors.Is(err, errOniContextUnavailable) {
		t.Fatalf("unresolved object must not be used as text: %v", err)
	}
	field.selected = "\ufffc"
	_, err = oniReadFocused(context.Background(), field)
	if !errors.Is(err, errOniContextUnavailable) {
		t.Fatalf("unresolved selected object must not be used as text: %v", err)
	}
}

func TestOniSingleElectronWindowDoesNotRequireActiveAccessibilityState(t *testing.T) {
	field := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "focused draft"}
	app := &oniFakeAccessible{children: []*oniFakeAccessible{{children: []*oniFakeAccessible{field}}}}
	got, err := oniResolveActiveWindow(context.Background(), app, true)
	if err != nil || got.Text != "focused draft" {
		t.Fatalf("single window: %#v %v", got, err)
	}
}

func TestOniSingleAccessibleWindowIsRejectedWhenCompositorHasMultiple(t *testing.T) {
	field := &oniFakeAccessible{state: []uint32{1<<12 | 1<<7}, field: "private"}
	app := &oniFakeAccessible{children: []*oniFakeAccessible{{children: []*oniFakeAccessible{field}}}}
	_, err := oniResolveActiveWindow(context.Background(), app, false)
	if !errors.Is(err, errOniContextUnavailable) || field.fieldReads != 0 {
		t.Fatalf("ambiguous window: %v, reads %d", err, field.fieldReads)
	}
}
