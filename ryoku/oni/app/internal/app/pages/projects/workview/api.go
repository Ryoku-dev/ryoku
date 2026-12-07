// Package workview holds the parts of Work that stand in more than one
// place: the Changes panel (a checkout's changed files and the diff of the
// one picked) and the branch menu (switch a checkout's branch, go to the
// checkout holding one, make a new one). The Work page and the chat's right
// panel both use them. They read through Ryoni's work methods
// (protocol/work.go), which the conn package answers from onid's work ops
// while onid serves them, and never on a timer: a host calls Shown when it
// becomes visible and after an action.
package workview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/app/env"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// Icons the Work parts draw that the shared set does not hold.
var (
	IconHome     = kit.Icon(symbols.Home)
	IconWorktree = kit.Icon(symbols.DeviceHub)
	IconRefresh  = kit.Icon(symbols.Refresh)
	IconChats    = kit.Icon(symbols.Forum)
	IconHistory  = kit.Icon(symbols.History)
	IconUp       = kit.Icon(symbols.ArrowUpward)
	IconDown     = kit.Icon(symbols.ArrowDownward)
	IconCreating = kit.Icon(symbols.HourglassEmpty)
	IconFile     = kit.Icon(symbols.Description)
	IconList     = kit.Icon(symbols.FormatListBulleted)
)

// Located is the project and checkout holding a folder, with every
// checkout of that project, main first.
type Located = protocol.WorktreeLocateResult

// Locate finds the project and checkout holding folder; done runs on the
// window's goroutine.
func Locate(e *env.Env, folder string, done func(Located, error)) {
	var result protocol.WorktreeLocateResult
	e.Call(protocol.MWorktreesLocate, protocol.WorktreeRef{Path: folder}, &result, func(err error) {
		if done != nil {
			done(result, err)
		}
	})
}

// BusyChat is the first chat in sessions that is working or waiting on the
// person right now, the one that keeps a checkout from changing under it.
func BusyChat(snapshot appstate.Snapshot, sessions []string) (protocol.SessionInfo, bool) {
	for _, id := range sessions {
		info, ok := snapshot.Sessions[id]
		if ok && (info.State == protocol.StateWorking || info.State == protocol.StateWaiting) {
			return info, true
		}
	}
	return protocol.SessionInfo{}, false
}

// ChatTitle is how a chat is named in a sentence.
func ChatTitle(info protocol.SessionInfo) string {
	if info.Title != "" {
		return info.Title
	}
	return info.ID
}

func measure(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	// a measured part takes the room it needs, never all it is offered
	gtx.Constraints.Min = image.Point{}
	record := op.Record(gtx.Ops)
	dimensions := w(gtx)
	return record.Stop(), dimensions
}

func place(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}
