package harness

import (
	"encoding/json"
	"reflect"
	"slices"
)

// promptHook is Oni's UserPromptSubmit group in a harness's JSON settings
// (Claude Code's settings.json, Codex's hooks.json). The group is Oni's by
// its exact content; every other byte of the file is the harness's.
type promptHook struct {
	label   string
	command string
	// legacy are the commands older releases installed; connect and refresh
	// replace them.
	legacy []string
}

var hookPath = []string{"hooks", "UserPromptSubmit"}

func hookGroup(command string) map[string]any {
	return map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command}}}
}

// owned classifies one group: this release's, an older release's, or
// someone else's. A group that names Oni's command but was edited is an error.
func (h promptHook) owned(raw []byte) (current, legacy bool, err error) {
	var group map[string]any
	if err := json.Unmarshal(raw, &group); err != nil || group == nil {
		return false, false, nil
	}
	if reflect.DeepEqual(group, hookGroup(h.command)) {
		return true, false, nil
	}
	for _, old := range h.legacy {
		if reflect.DeepEqual(group, hookGroup(old)) {
			return false, true, nil
		}
	}
	if entries, ok := group["hooks"].([]any); ok {
		for _, entry := range entries {
			if m, ok := entry.(map[string]any); ok {
				if c, _ := m["command"].(string); c == h.command || slices.Contains(h.legacy, c) {
					return false, false, conflictf("Oni's %s hook was edited, so Oni leaves it alone.", h.label)
				}
			}
		}
	}
	return false, false, nil
}

// groups is the prompt hook array and its parent hooks object, nil where
// the file has none.
func (h promptHook) groups(content []byte) (hooks, list *jnode, err error) {
	_, root, err := jsonRoot(content)
	if err != nil {
		return nil, nil, conflictf("The %s file is not a JSON object, so Oni leaves it alone.", h.label)
	}
	_, hooks = root.member("hooks")
	if hooks == nil {
		return nil, nil, nil
	}
	if hooks.kind != '{' {
		return nil, nil, conflictf("The hooks in the %s file are not an object, so Oni leaves the file alone.", h.label)
	}
	_, list = hooks.member("UserPromptSubmit")
	if list != nil && list.kind != '[' {
		return nil, nil, conflictf("The UserPromptSubmit hooks in the %s file are not a list, so Oni leaves the file alone.", h.label)
	}
	return hooks, list, nil
}

// locate finds Oni's group: its index in the list, and whether it is this
// release's.
func (h promptHook) locate(content []byte) (list *jnode, index int, current bool, err error) {
	_, list, err = h.groups(content)
	if err != nil || list == nil {
		return list, -1, false, err
	}
	index = -1
	for i, g := range list.elems {
		cur, leg, err := h.owned(content[g.start:g.end])
		if err != nil {
			return nil, -1, false, err
		}
		if cur || leg {
			if index >= 0 {
				return nil, -1, false, conflictf("The %s file holds Oni's hook twice, so Oni leaves it alone.", h.label)
			}
			index, current = i, cur
		}
	}
	return list, index, current, nil
}

func (h promptHook) find(content []byte) ([]byte, bool, error) {
	list, i, _, err := h.locate(content)
	if err != nil || i < 0 {
		return nil, false, err
	}
	part, err := canonical(content[list.elems[i].start:list.elems[i].end])
	return part, err == nil, err
}

func (h promptHook) foreign([]byte) string { return "" }

// put adds this release's group last, replaces an older release's in
// place, and leaves a current one as it is.
func (h promptHook) put(content []byte, _ Endpoint, _ string) ([]byte, []byte, int, error) {
	group := hookGroup(h.command)
	part, err := marshalPlain(group)
	if err == nil {
		part, err = canonical(part)
	}
	if err != nil {
		return nil, nil, 0, err
	}
	list, i, current, err := h.locate(content)
	switch {
	case err != nil:
		return nil, nil, 0, err
	case current:
		return content, part, 0, nil
	case i >= 0:
		return splice(content, list.elems[i].start, list.elems[i].end, part), part, 0, nil
	case list != nil:
		starts, ends := elemSpans(list)
		out, err := insertItem(content, list, starts, ends, func(sep []byte) ([]byte, error) { return shaped(group, sep) })
		return out, part, 0, err
	}
	// The new list counts as a parent Oni created, with the objects above it.
	out, created, err := setPath(content, hookPath, []any{group})
	return out, part, created + 1, err
}

// drop removes Oni's group, then the list and hooks object Oni added for it
// when they are empty.
func (h promptHook) drop(content []byte, parents int) ([]byte, error) {
	list, i, _, err := h.locate(content)
	if err != nil || i < 0 {
		return content, err
	}
	starts, ends := elemSpans(list)
	out := removeItem(content, starts, ends, i)
	if len(list.elems) > 1 || parents == 0 {
		return out, nil
	}
	// The list is empty now; dropPath removes it and, within the parents
	// Oni added, the hooks object.
	_, root, err := jsonRoot(out)
	if err != nil {
		return nil, err
	}
	_, hooks := root.member("hooks")
	_, rest := hooks.member("UserPromptSubmit")
	if rest == nil || len(rest.elems) > 0 {
		return out, nil
	}
	return dropPath(out, hookPath, parents-1)
}

func (h promptHook) empty(content []byte) bool { return jsonEmpty(content) }

// hookEntry is a prompt hook installed through the shared edit ledger.
type hookEntry struct{ hook promptHook }

func (e hookEntry) edit(path string) editFile {
	return editFile{path: path, format: e.hook, hook: true}
}

func (e hookEntry) state(path string) (present, current bool, err error) {
	st, err := readState(path)
	if err != nil {
		return false, false, err
	}
	_, i, current, err := e.hook.locate(st.data)
	return i >= 0, current, err
}

func (e hookEntry) set(path string, connect bool) error {
	var err error
	if connect {
		_, err = applyEdit("", e.edit(path), Endpoint{})
	} else {
		_, err = undoEdit(e.edit(path))
	}
	return err
}

func (e hookEntry) dirs(path string) []string { return editDirs(e.edit(path)) }
