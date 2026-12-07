package run

import (
	"os"
	"path/filepath"
	"strings"
)

// maxPlain is the longest value a caller variable may carry into a run; real
// terminal, locale and zone names are far shorter.
const maxPlain = 64

// zoneDirs are where the C library and Go look up a zone name. Only a name
// that resolves to a file inside one of them is passed.
var zoneDirs = []string{"/usr/share/zoneinfo", "/usr/lib/zoneinfo", "/etc/zoneinfo"}

// passedRule holds the caller variables a run keeps, each with the shape its
// value must have. They describe the caller's terminal, locale and zone. A
// value that names a path, or could resolve outside the system's own locale,
// terminfo and zone folders, is dropped.
var passedRule = map[string]func(string) bool{
	"TERM":        plainName,
	"COLORTERM":   plainName,
	"NO_COLOR":    flag,
	"FORCE_COLOR": flag,
	"CLICOLOR":    flag,
	"LANG":        localeName,
	"TZ":          zoneName,
	"COLUMNS":     cells,
	"LINES":       cells,
}

// Passed reports whether a caller variable may reach a run.
func Passed(name, value string) bool {
	rule := passedRule[name]
	if rule == nil && strings.HasPrefix(name, "LC_") && validName(name) {
		rule = localeName
	}
	return rule != nil && len(value) <= maxPlain && rule(value)
}

// plainName is a terminal type such as xterm-256color or screen.xterm. The
// first character is a letter or digit so it is never . or .. on lookup.
func plainName(v string) bool {
	return v != "" && alnum(v[0]) && only(v, "_.+-")
}

// flag is a colour switch value such as 1, 0, true or always.
func flag(v string) bool {
	return len(v) <= 16 && only(v, "_-")
}

// localeName is a locale such as C, C.UTF-8, en_GB.utf8 or sr_RS@latin. The
// C library reads a name with a slash as a folder path, so none is allowed,
// and an empty value is the same as unset.
func localeName(v string) bool {
	return v == "" || alnum(v[0]) && only(v, "_.@+-")
}

// cells is a terminal width or height.
func cells(v string) bool {
	if v == "" || len(v) > 5 {
		return false
	}
	for i := range len(v) {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	return true
}

// zoneName is a zone such as UTC, EST5EDT or Europe/Berlin, passed only when
// it names a regular file inside a system zone folder. A leading colon, an
// absolute path, a . or .. part and a POSIX rule string with no zone file of
// that name are all dropped, so a zone value never makes a program read a
// file the caller chose.
func zoneName(v string) bool {
	if v == "" || !alnum(v[0]) || !only(v, "_+-/") {
		return false
	}
	for _, part := range strings.Split(v, "/") {
		if part == "" || !alnum(part[0]) {
			return false
		}
	}
	for _, dir := range zoneDirs {
		root, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(filepath.Join(dir, v))
		if err != nil || !strings.HasPrefix(real, root+string(filepath.Separator)) {
			continue
		}
		if info, err := os.Stat(real); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func alnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// only reports whether every byte of v is a letter, a digit or one of extra.
func only(v, extra string) bool {
	for i := range len(v) {
		if !alnum(v[i]) && strings.IndexByte(extra, v[i]) < 0 {
			return false
		}
	}
	return true
}
