package assist

import (
	"slices"
	"strings"
)

// shieldBase are the only variables of the caller's environment a shielded
// harness gets without its record naming them.
var shieldBase = []string{"PATH", "HOME", "USER", "LANG", "LC_ALL", "TERM", "TZ", "XDG_RUNTIME_DIR"}

// sessionVar carries the session token.
const sessionVar = "ONI_SESSION"

// envList keeps one value per name in the order names first appear, the
// last value given winning, so the shield never sees a name twice.
type envList struct {
	names  []string
	values map[string]string
}

func (e *envList) set(name, value string) {
	if e.values == nil {
		e.values = map[string]string{}
	}
	if _, ok := e.values[name]; !ok {
		e.names = append(e.names, name)
	}
	e.values[name] = value
}

func (e *envList) add(entries []string) {
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if ok && name != "" && !strings.ContainsRune(entry, 0) {
			e.set(name, value)
		}
	}
}

func (e *envList) list() []string {
	out := make([]string, 0, len(e.names))
	for _, name := range e.names {
		out = append(out, name+"="+e.values[name])
	}
	return out
}

// lookup returns the last value env gives name.
func lookup(env []string, name string) (string, bool) {
	value, found := "", false
	for _, entry := range env {
		if k, v, ok := strings.Cut(entry, "="); ok && k == name {
			value, found = v, true
		}
	}
	return value, found
}

// openEnv is an unshielded session's environment: the caller's, then the
// Gate's variables, then the session token.
func openEnv(caller, sessionEnv []string, token string) []string {
	var e envList
	e.add(slices.DeleteFunc(slices.Clone(caller), func(entry string) bool {
		return strings.HasPrefix(entry, sessionVar+"=")
	}))
	e.add(sessionEnv)
	e.set(sessionVar, token)
	return e.list()
}

// shieldEnv is a shielded session's whole environment: the fixed base and
// the names the record passes in, taken from the caller, then the Gate's
// variables and the session token.
func shieldEnv(caller, recordNames, sessionEnv []string, token string) []string {
	var e envList
	for _, name := range slices.Concat(shieldBase, recordNames) {
		if name == sessionVar || name == "PWD" || strings.ContainsAny(name, "=\x00") {
			continue
		}
		if value, ok := lookup(caller, name); ok {
			e.set(name, value)
		}
	}
	e.add(sessionEnv)
	e.set(sessionVar, token)
	return e.list()
}
