package tools

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A chord is a key with up to four modifiers: "Return", "ctrl+s",
// "ctrl+shift+p", "+" or "ctrl+plus". The key is an XKB keysym name or one
// printable character. The grammar and the blocked system shortcuts follow
// Orca's computer-use key spec (shared/computer/computer-use-key-spec.js and
// the Linux table in main/computer-sidecar.js, github.com/stablyai/orca,
// MIT); Oni lets a blocked shortcut through only when the person approves
// that one press, never on a flag the caller sets.
type keyChord struct {
	Key  string   // keysym as onid-keyboard takes it
	Mods []string // ctrl, alt, shift, logo, in that order
}

func (c keyChord) String() string {
	return strings.Join(append(append([]string(nil), c.Mods...), c.Key), "+")
}

var chordModifiers = map[string]string{
	"ctrl": "ctrl", "control": "ctrl", "alt": "alt", "shift": "shift",
	"super": "logo", "logo": "logo", "meta": "logo", "win": "logo", "mod4": "logo",
}

var modifierOrder = []string{"ctrl", "alt", "shift", "logo"}

var keysymName = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// parseChord reads one chord, or says why it is not one.
func parseChord(raw string) (keyChord, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 128 {
		return keyChord{}, invalid("A key chord needs one key, such as Return or ctrl+s.")
	}
	if s == "+" {
		return keyChord{Key: "plus"}, nil
	}
	parts := strings.Split(s, "+")
	if strings.HasSuffix(s, "++") {
		parts = append(parts[:len(parts)-2], "plus")
	}
	var chord keyChord
	seen := map[string]bool{}
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return keyChord{}, invalid("A key chord has an empty part; write it like ctrl+shift+p.")
		}
		if i < len(parts)-1 {
			mod, ok := chordModifiers[strings.ToLower(part)]
			if !ok {
				return keyChord{}, invalid("Only ctrl, alt, shift and super may come before the key in a chord.")
			}
			if seen[mod] {
				return keyChord{}, invalid("A key chord names the same modifier twice.")
			}
			seen[mod] = true
			continue
		}
		if _, isMod := chordModifiers[strings.ToLower(part)]; isMod {
			return keyChord{}, invalid("A key chord must end with a key, not a modifier.")
		}
		switch {
		case len(part) == 1 && part[0] > 32 && part[0] < 127 && !keysymName.MatchString(part):
			chord.Key = punctuationKeysym[part[0]]
			if chord.Key == "" {
				return keyChord{}, invalid("That character is not a key Oni can press.")
			}
		case keysymName.MatchString(part):
			chord.Key = part
		default:
			return keyChord{}, invalid("The key must be a key name such as Return, Tab, F5 or a, or one printable character.")
		}
	}
	for _, mod := range modifierOrder {
		if seen[mod] {
			chord.Mods = append(chord.Mods, mod)
		}
	}
	return chord, nil
}

var punctuationKeysym = map[byte]string{
	'!': "exclam", '"': "quotedbl", '#': "numbersign", '$': "dollar", '%': "percent", '&': "ampersand",
	'\'': "apostrophe", '(': "parenleft", ')': "parenright", '*': "asterisk", '+': "plus", ',': "comma",
	'-': "minus", '.': "period", '/': "slash", ':': "colon", ';': "semicolon", '<': "less", '=': "equal",
	'>': "greater", '?': "question", '@': "at", '[': "bracketleft", '\\': "backslash", ']': "bracketright",
	'^': "asciicircum", '_': "underscore", '`': "grave", '{': "braceleft", '|': "bar", '}': "braceright",
	'~': "asciitilde",
}

// systemShortcut returns what a chord would do to the session when it is
// one Oni does not press without the person's own yes, or "".
func systemShortcut(c keyChord) string {
	key := strings.ToLower(c.Key)
	mods := strings.Join(c.Mods, "+")
	if strings.HasPrefix(key, "0x") || (len(key) > 1 && strings.Trim(key, "0123456789") == "") {
		return "it names a key by number, which could be any key, including a system one"
	}
	if strings.HasPrefix(key, "xf86") {
		for _, word := range []string{"power", "suspend", "sleep", "hibernate", "standby", "logoff", "screensaver", "halt", "reboot", "shutdown"} {
			if strings.Contains(key, word) {
				return "it would put the computer to sleep, end the session or turn it off"
			}
		}
		if strings.HasPrefix(key, "xf86switch_vt_") || key == "xf86terminate_server" || key == "xf86ungrab" || key == "xf86cleargrab" {
			return "it would switch to a text console or end the graphical session"
		}
	}
	switch {
	case mods == "ctrl+alt" && (key == "delete" || key == "kp_delete"):
		return "it would ask the session to restart or log out"
	case mods == "ctrl+alt" && key == "backspace":
		return "it would end the graphical session"
	case mods == "ctrl+alt" && isFunctionKey(key):
		return "it would switch to a text console"
	case (mods == "ctrl+alt" || mods == "logo") && key == "l":
		return "it would lock the screen"
	case mods == "alt" && key == "f4":
		return "it would close the focused window"
	case mods == "ctrl" && key == "q":
		return "it would quit the focused app"
	case slices.Contains(c.Mods, "logo") && slices.Contains(c.Mods, "shift") && key == "e":
		return "it would end the session"
	}
	return ""
}

func isFunctionKey(key string) bool {
	if !strings.HasPrefix(key, "f") {
		return false
	}
	n, err := strconv.Atoi(key[1:])
	return err == nil && n >= 1 && n <= 12
}

// keyboardArgs is the onid-keyboard command line that presses c.
func (c keyChord) keyboardArgs() []string {
	return append([]string{"key", c.Key}, c.Mods...)
}
