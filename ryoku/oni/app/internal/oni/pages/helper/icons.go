package helper

import (
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

// actionIcons draws the icon names onid gives its actions, by what each does.
var actionIcons = map[string]*widget.Icon{
	"translate": kit.Icon(symbols.Lyrics),
	"explain":   kit.Icon(symbols.Lightbulb),
	"summarize": kit.Icon(symbols.FormatListBulleted),
	"answer":    kit.Icon(symbols.Forum),
	"code":      kit.Icon(symbols.Terminal),
	"improve":   kit.Icon(symbols.AutoFixHigh),
	"grammar":   kit.Icon(symbols.DoneAll),
	"shorter":   kit.Icon(symbols.Sort),
	"longer":    kit.Icon(symbols.Description),
	"reply":     kit.Icon(symbols.Undo),
	"ask":       kit.Icon(symbols.EditNote),
	"saved":     kit.Icon(symbols.Keep),
}

// actionIconFallback stands for a name this page does not know.
var actionIconFallback = kit.Icon(symbols.Stars)

// actionIcon is the icon for an action's icon name.
func actionIcon(name string) *widget.Icon {
	if icon, ok := actionIcons[name]; ok {
		return icon
	}
	return actionIconFallback
}
