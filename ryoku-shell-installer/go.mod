module ryoku-shell-install

go 1.26.4

require (
	charm.land/bubbletea/v2 v2.0.2
	charm.land/lipgloss/v2 v2.0.6
)

require (
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/x/ansi v0.11.8 // indirect
	github.com/charmbracelet/x/term v0.2.2 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/mattn/go-runewidth v0.0.24 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/xo/terminfo v0.0.0-20220910002029-abceb7e1c41e // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
)

// the shared translation runtime + the catalogs compiled in: this binary is
// downloaded onto a foreign distro with no Ryoku catalog on disk.
require ryoku-i18n v0.0.0

replace ryoku-i18n => ../ryoku/i18n

require ryoku-wm v0.0.0

replace ryoku-wm => ../ryoku/wm

require (
	github.com/charmbracelet/ultraviolet v0.0.0-20260811164956-006e29f97886
	ryoku-installerplan v0.0.0
)

replace ryoku-installerplan => ../installation/installerplan

require github.com/ryoku-dev/ryoku/docs/lithic/library/go v0.0.0

replace github.com/ryoku-dev/ryoku/docs/lithic/library/go => ../docs/lithic/library/go

// the one list of boot packages a converted machine does not get, shared with
// doctor. Only ryoku-cli/bootchain is imported, which needs nothing else.
require ryoku-cli v0.0.0

replace ryoku-cli => ../ryoku/cli
