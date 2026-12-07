package env

import (
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// a temporary conversation is never saved or learned from and ends when it is closed, so the switch stands only where one can start
type Temporary struct {
	On bool
}

// Ctrl Shift N, wherever a new conversation can start
func (temporary *Temporary) Pressed(gtx layout.Context) bool {
	pressed := false
	for {
		event, ok := gtx.Event(key.Filter{Name: "N", Required: key.ModShortcut | key.ModShift})
		if !ok {
			return pressed
		}
		if event, ok := event.(key.Event); ok && event.State == key.Press {
			pressed = true
		}
	}
}

// the header's icon plaque, in the sel fill while on
func (temporary *Temporary) Action() look.HeaderAction {
	return look.HeaderAction{Icon: look.Icon.Temporary, Description: i18n.T("Temporary conversation") + "  Ctrl Shift N", On: temporary.On}
}

// amber because it will be destroyed, first among the header's facts
func TemporaryMark() look.HeaderFact {
	return look.HeaderFact{Text: i18n.T("Temporary"), Kind: look.FactMark}
}

// TemporaryMarkWidget draws the mark where a chat's title row has room for it.
func TemporaryMarkWidget(th *theme.Theme) layout.Widget {
	mark := kit.Marks(th, []kit.Mark{{Text: i18n.T("Temporary"), Attention: true}})
	return func(gtx layout.Context) layout.Dimensions {
		// the mark takes the height it is given, so a row that centres it needs it one line tall
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = 0, min(gtx.Constraints.Max.Y, gtx.Dp(20))
		return mark(gtx)
	}
}

// the composer's field says what the conversation is, where it always fits
func TemporaryHint() string {
	return i18n.T("Temporary: not saved, nothing remembered. It ends when you close it.")
}

// an agent's own program keeps its log wherever it does, so its hint promises only what Ryoni keeps
func TemporaryAgentHint() string {
	return i18n.T("Temporary: Ryoni keeps and learns nothing. The agent's own program may keep its log.")
}

// nothing asks and nothing can bring it back; one that was kept has its copy to show instead of a word
func (e *Env) EndTemporary(id string, say bool) {
	e.Call(protocol.MSessionDelete, protocol.SessionRef{ID: id}, new(protocol.Empty), func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		if say {
			e.Notify(i18n.T("Temporary conversation closed."))
		}
	})
}

// the copy goes to history and is still never learned from; the caller ends the temporary one as it leaves it
func (e *Env) KeepTemporary(info protocol.SessionInfo, kept func(protocol.SessionInfo)) {
	var copied protocol.SessionInfo
	e.Call(protocol.MSessionFork, protocol.ForkParams{ID: info.ID, Seq: info.LastSeq}, &copied, func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		kept(copied)
	})
}
