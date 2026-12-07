package kura

import (
	"image"

	"gioui.org/layout"
	"gioui.org/text"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

// fileNotices says what the keeper reports about Kura's file when it is not
// the plain case: the main copy could not be read, or the file is not the
// one this machine last used. Each is one calm sentence. asking adds the way
// forward where the passphrase is what the person types next.
func fileNotices(state wire.KuraState, asking bool) []string {
	var notices []string
	if state.FromBackup {
		if state.Locked {
			notices = append(notices, i18n.T("Kura's main file could not be read, so Oni will open its backup copy."))
		} else {
			notices = append(notices, i18n.T("Kura's main file could not be read, so Oni opened its backup copy."))
		}
	}
	var changed string
	switch state.Changed {
	case wire.KuraChangedOther:
		changed = i18n.T("This is not the Kura this machine last opened.")
	case wire.KuraChangedOlder:
		changed = i18n.T("Kura's file is older than the one this machine last saved. Changes made since then are missing.")
	}
	if changed != "" {
		if asking {
			changed = i18n.Tf("%s Type your passphrase to open it.", changed)
		}
		notices = append(notices, changed)
	}
	return notices
}

// layoutNotices draws the notices one under another, or nothing when there
// are none, in the ink of the page's own words so they read on any plate.
func layoutNotices(th *theme.Theme, state wire.KuraState, asking bool, align text.Alignment) layout.Widget {
	notices := fileNotices(state, asking)
	return func(gtx layout.Context) layout.Dimensions {
		if len(notices) == 0 {
			return layout.Dimensions{}
		}
		parts := make([]layout.Widget, len(notices))
		for i, words := range notices {
			parts[i] = func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return kit.Label{Style: th.T.Detail, Color: th.R.Fg, Align: align}.Layout(gtx, th, words)
			}
		}
		return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return stack(gtx, parts...)
		})
	}
}
