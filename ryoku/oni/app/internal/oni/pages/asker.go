package pages

import (
	"path/filepath"

	"ryoku-i18n"

	"ryoku/oni/wire"
)

// HarnessNames maps each registered harness's id to the name people know
// it by.
func HarnessNames(harnesses []wire.Harness) map[string]string {
	names := make(map[string]string, len(harnesses))
	for _, h := range harnesses {
		if h.Name != "" {
			names[h.ID] = h.Name
		}
	}
	return names
}

// Asker names who asked, the one way every page does: the harness of the
// request's session, else the harness the program ran under, by the name
// people know it, else the program by its file. raw reports whether the
// words are a name as the system has it, to set in the value face, rather
// than words of the app's own. A requester that carries nothing gives "".
func Asker(r wire.Requester, names map[string]string) (name string, raw bool) {
	id := r.Harness
	if id == "" {
		id = r.Via
	}
	switch {
	case id != "":
		if name, ok := names[id]; ok {
			return name, false
		}
		return id, true
	case r.Exe != "":
		return Program(filepath.Base(r.Exe))
	case r.Pid > 0:
		return i18n.Tf("process %d", r.Pid), false
	}
	return "", false
}

// AskerName is Asker for a line that must name someone.
func AskerName(r wire.Requester, names map[string]string) string {
	if name, _ := Asker(r, names); name != "" {
		return name
	}
	return i18n.T("an unnamed program")
}

// Program names a process by its file for people: Oni's own parts in
// words, anything else as the file is called.
func Program(file string) (name string, raw bool) {
	switch file {
	case "ryoni-app":
		return i18n.T("The Oni app"), false
	case "ryoku-shell":
		return i18n.T("The desktop"), false
	}
	return file, true
}
