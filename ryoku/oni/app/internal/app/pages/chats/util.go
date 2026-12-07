package chats

import (
	"io"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op/paint"

	"ryoku/oni/app/internal/app/env"
)

// dim draws what follows at alpha until the returned func is called.
func dim(gtx layout.Context, alpha float32) func() {
	stack := paint.PushOpacity(gtx.Ops, alpha)
	return stack.Pop
}

// chatReader is a dragged chat's id as transfer data.
func chatReader(id string) io.ReadCloser { return io.NopCloser(strings.NewReader(id)) }

// after runs fn on the window's goroutine once d has passed.
func after(e *env.Env, d time.Duration, fn func()) {
	time.AfterFunc(d, func() {
		if e.Post != nil {
			e.Post(fn)
		}
	})
}
