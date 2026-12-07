package harnesses

import (
	"os"
	"path/filepath"
	"strings"

	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/wire"
)

// level is how one of a harness's three marks stands.
type level uint8

const (
	levelOff level = iota
	levelOn
	// levelWarn is a state the reader has to look at: half done, or changed by hand.
	levelWarn
)

func connectedLevel(h wire.Harness) level {
	switch h.Connected {
	case wire.ConnectedYes:
		return levelOn
	case wire.ConnectedPartial, wire.ConnectedConflict:
		return levelWarn
	}
	return levelOff
}

func connectedWords(h wire.Harness) string {
	switch h.Connected {
	case wire.ConnectedYes:
		return i18n.T("Connected")
	case wire.ConnectedPartial:
		return i18n.T("Partly connected")
	case wire.ConnectedConflict:
		return i18n.T("Files changed by hand")
	}
	if !h.Installed {
		return i18n.T("Not installed")
	}
	return i18n.T("Not connected")
}

func wiredLevel(h wire.Harness) level {
	switch h.WireState {
	case wire.WireOn:
		return levelOn
	case wire.WireConflict:
		return levelWarn
	}
	return levelOff
}

func wiredWords(h wire.Harness) string {
	switch h.WireState {
	case wire.WireOn:
		return i18n.T("Wired to the Gate")
	case wire.WireConflict:
		return i18n.T("Gate entry changed by hand")
	case wire.WireUnsupported:
		return i18n.T("Never wired")
	}
	return i18n.T("Not wired")
}

// shielded is whether asks on h run in the shield: its own switch when it
// has one, Oni's default otherwise.
func shielded(h wire.Harness, shield wire.ShieldState) bool {
	if h.Shield != nil {
		return *h.Shield
	}
	return shield.Default
}

func shieldLevel(h wire.Harness, shield wire.ShieldState) level {
	if !shielded(h, shield) {
		return levelOff
	}
	// with nothing to enforce, a shielded run is refused: that needs a look
	if shield.Level == wire.ShieldNone {
		return levelWarn
	}
	return levelOn
}

func shieldWords(h wire.Harness, shield wire.ShieldState) string {
	switch shieldLevel(h, shield) {
	case levelOn:
		return i18n.T("Shielded")
	case levelWarn:
		return i18n.T("Shield cannot run here")
	}
	return i18n.T("Runs unconfined")
}

// pathWords are the three marks said short, for the picture of the path:
// there each stands at the part it means, so it need not name it again.
func pathWords(h wire.Harness, shield wire.ShieldState) [3]string {
	words := [3]string{connectedWords(h), wiredWords(h), shieldWords(h, shield)}
	if h.Connected == wire.ConnectedConflict {
		words[0] = i18n.T("Changed by hand")
	}
	switch h.WireState {
	case wire.WireOn:
		words[1] = i18n.T("Wired")
	case wire.WireConflict:
		words[1] = i18n.T("Changed by hand")
	}
	switch shieldLevel(h, shield) {
	case levelWarn:
		words[2] = i18n.T("No shield here")
	case levelOff:
		words[2] = i18n.T("Unconfined")
	}
	return words
}

// rowStatus is the state a list row says in words under its version: the
// one of the three marks that needs the reader most, so the icons stay the
// quick read and are not the only one.
func rowStatus(h wire.Harness, shield wire.ShieldState) string {
	switch {
	case h.Connected != wire.ConnectedYes:
		return connectedWords(h)
	case wiredLevel(h) == levelWarn:
		return wiredWords(h)
	case shieldLevel(h, shield) == levelWarn:
		return shieldWords(h, shield)
	case wiredLevel(h) == levelOn:
		return i18n.T("Connected and wired")
	case h.WireState == wire.WireUnsupported:
		return i18n.T("Connected")
	}
	return i18n.T("Connected, not wired")
}

// tone is the mark a harness's row wears: amber when it waits for the reader.
func tone(h wire.Harness) palette.Tone {
	if connectedLevel(h) == levelWarn || wiredLevel(h) == levelWarn {
		return palette.Attention
	}
	return palette.Idle
}

// shortPath writes a path under the home folder with a tilde, as people do.
func shortPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == "/" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return path
}

// files are the paths of what connecting installs, as the record names
// them: the Oni skill's folder and, when the harness takes one, the prompt hook.
func files(h wire.Harness) []string {
	var out []string
	if h.SkillDir != "" {
		out = append(out, "~/"+filepath.Join(h.SkillDir, "ryoku-oni"))
	}
	if h.HookFile != "" {
		out = append(out, "~/"+h.HookFile)
	}
	return out
}

// fileWords says how one installed file stands when it needs a look. A file
// as Oni wrote it has no word: the list says so once for all of them.
func fileWords(state string) (string, bool) {
	switch state {
	case wire.FileIntact:
		return "", false
	case wire.FileChanged:
		return i18n.T("Changed by hand"), true
	case wire.FileMissing:
		return i18n.T("Missing"), true
	}
	return state, true
}

// sourceWords says where a harness's model list came from.
func sourceWords(source string, h wire.Harness) string {
	switch source {
	case "acp":
		return i18n.Tf("%s listed these models itself.", h.Name)
	case "command":
		return i18n.Tf("The list is what %s prints.", h.ModelCommand)
	case "config":
		return i18n.Tf("The list was read from %s's own settings.", h.Name)
	}
	return ""
}

// title sets a level name such as "medium" as a label.
func title(word string) string {
	if word == "" {
		return word
	}
	return strings.ToUpper(word[:1]) + word[1:]
}

// mayWriteWords says what the plates in the Shield section stand for: the
// outlined ones are the harness's own, and the folder a session starts in
// is writable without being named.
func mayWriteWords(h wire.Harness) string {
	if len(h.DefaultStateDirs) == 0 {
		return i18n.T("The folder a session starts in can always be written.")
	}
	return i18n.Tf("%s keeps its own state in the outlined ones. The folder a session starts in can always be written too.", h.Name)
}
