package ui

import (
	"context"
	"log"

	lithicPalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

func (a *App) watchTheme(ctx context.Context) {
	if err := lithicPalette.WatchDesktop(ctx, func(d lithicPalette.Desktop) {
		select {
		case a.desktopChanges <- d:
		default:
			select {
			case <-a.desktopChanges:
			default:
			}
			select {
			case a.desktopChanges <- d:
			default:
			}
		}
		a.win.Invalidate()
	}); err != nil {
		log.Printf("RyoMarket: desktop appearance watch: %v", err)
	}
}
