package shell

import (
	"context"
	"sync/atomic"

	"ryoku/oni/app/internal/app/desktop"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/paths"
)

// the work runs off the frame goroutine and comes back through posts
func windowDesktop(ctx context.Context, posts *postQueue) env.Desktop {
	var choosing atomic.Bool
	return env.Desktop{
		Choose: func(request desktop.ChooseRequest, done func([]string, error)) {
			// one chooser at a time, a second press while it's up is ignored
			if !choosing.CompareAndSwap(false, true) {
				return
			}
			go func() {
				chosen, err := desktop.Choose(ctx, request)
				posts.Post(func() {
					choosing.Store(false)
					done(chosen, err)
				})
			}()
		},
		ClipboardImage: func(done func(string)) {
			go func() {
				if path, ok := desktop.ClipboardImage(ctx, paths.PastedDir()); ok {
					posts.Post(func() { done(path) })
				}
			}()
		},
		Launch: func(request desktop.LaunchRequest, done func(error)) {
			if hidden := request.Hidden; hidden != nil {
				request.Hidden = func() { posts.Post(hidden) }
			}
			go func() {
				err := desktop.Launch(ctx, request)
				if done != nil {
					posts.Post(func() { done(err) })
				}
			}()
		},
	}
}
