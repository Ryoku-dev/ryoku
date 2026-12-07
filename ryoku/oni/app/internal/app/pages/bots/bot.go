package bots

import (
	"image"
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

const headerHeight = 64

// botHeader is a bot's picture, name and where it works, its state, the
// page's one filled action, Ask, and the overflow.
type botHeader struct {
	ask  kit.Plaque
	more kit.IconPlaque
	name kit.Click
}

func (s *state) layoutBot(gtx layout.Context, e *env.Env, bot wire.BotSummary) layout.Dimensions {
	e.Client.Bots().Want(bot.ID)
	detail, ok := snapshot(e).Detail(bot.ID)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.header.layout(gtx, e, s, bot) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutTabs(gtx, e, bot.ID) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if !ok {
				return layout.UniformInset(look.PlaceBarInset).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return look.SkeletonRows(gtx, e.Theme, 4, true)
				})
			}
			return s.rise.layout(gtx, bot.ID+"\x00"+s.place.View, func(gtx layout.Context) layout.Dimensions {
				switch s.place.View {
				case env.BotWork:
					return s.work.layout(gtx, e, s, detail)
				case env.BotSchedules:
					return s.schedules.layoutBot(gtx, e, s, detail)
				case env.BotMind:
					return s.mind.layout(gtx, e, s, detail)
				case env.BotSettings:
					return s.settings.layout(gtx, e, s, detail)
				}
				return s.overview.layout(gtx, e, s, detail)
			})
		}),
	)
}

// layoutTabs is the bot's views in a strip under its header.
func (s *state) layoutTabs(gtx layout.Context, e *env.Env, bot string) layout.Dimensions {
	th := e.Theme
	s.tabs.Labels = []string{i18n.T("Overview"), i18n.T("Work"), i18n.T("Schedules"), i18n.T("Mind"), i18n.T("Settings")}
	for index, view := range botViews {
		if view == s.place.View {
			s.tabs.Selected = index
		}
	}
	dims := layout.Inset{Left: unitOf(gutter(gtx, th), gtx)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return s.tabs.Layout(gtx, th.Theme)
	})
	if index, changed := s.tabs.Changed(); changed && index < len(botViews) {
		openBot(e, bot, botViews[index])
	}
	width := gtx.Constraints.Max.X
	look.FillRect(gtx, image.Rect(0, dims.Size.Y-max(1, gtx.Dp(1)), width, dims.Size.Y), th.R.Vein)
	return layout.Dimensions{Size: image.Pt(width, dims.Size.Y)}
}

func (h *botHeader) layout(gtx layout.Context, e *env.Env, s *state, bot wire.BotSummary) layout.Dimensions {
	th := e.Theme
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	pad := gutter(gtx, th)
	h.ask.Kind, h.ask.Small, h.ask.Icon, h.ask.Label = kit.PlaqueGold, true, look.Icon.Ask, i18n.Tf("Ask %s", bot.Name)
	h.more.Kind, h.more.Small, h.more.Icon, h.more.Description = kit.PlaqueQuiet, true, look.Icon.More, i18n.Tf("More for %s", bot.Name)
	if h.ask.Clicked(gtx) {
		askBot(e, bot.Bot)
	}
	if h.more.Clicked(gtx) {
		box := gtx.Dp(32)
		s.dialogs.botMenuAt(e, s, bot, e.Overlays.AnchorOf(&h.more.Clickable, image.Pt(box, box)))
	}
	if h.name.Clicked(gtx) {
		s.dialogs.rename(bot.Bot)
	}
	moreCall, moreDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return h.more.Layout(gtx, th.Theme) })
	askCall, askDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return h.ask.Layout(gtx, th.Theme) })
	word, tone, glyph := stateOf(bot.State)
	if bot.State == wire.BotStateIdle && bot.NextRun != nil {
		word = i18n.Tf("Idle · next %s", nextShort(gtx.Now, *bot.NextRun))
	}
	tagCall, tagDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return look.Tag(gtx, th, tone, glyph, word) })
	moreAt := image.Pt(size.X-pad-moreDims.Size.X, (size.Y-moreDims.Size.Y)/2)
	askAt := image.Pt(moreAt.X-gtx.Dp(th.Sp.S2)-askDims.Size.X, (size.Y-askDims.Size.Y)/2)
	tagAt := image.Pt(askAt.X-gtx.Dp(th.Sp.S3)-tagDims.Size.X, (size.Y-tagDims.Size.Y)/2)
	place(gtx, moreAt, moreCall)
	place(gtx, askAt, askCall)
	place(gtx, tagAt, tagCall)

	side := gtx.Dp(36)
	look.Place(gtx, image.Rect(pad, (size.Y-side)/2, pad+side, (size.Y+side)/2), func(gtx layout.Context) layout.Dimensions {
		return avatarTile(gtx, th, bot.Avatar, "", side)
	})
	text := pad + side + gtx.Dp(th.Sp.S3)
	room := max(0, tagAt.X-gtx.Dp(th.Sp.S3)-text)
	nameCall, nameDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return h.name.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Section, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, bot.Name)
		})
	})
	words := []string{harnessName(e, bot.Harness), where(bot.Bot), i18n.T("own computer")}
	if bot.Manager {
		words = append(words, i18n.T("runs dreams"))
	}
	factCall, factDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = room
		return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, strings.Join(words, " · "))
	})
	top := (size.Y - nameDims.Size.Y - factDims.Size.Y) / 2
	place(gtx, image.Pt(text, top), nameCall)
	place(gtx, image.Pt(text, top+nameDims.Size.Y), factCall)
	return layout.Dimensions{Size: size}
}

// askBot opens the bot's own chat with its composer ready.
func askBot(e *env.Env, bot wire.Bot) {
	if bot.Home == "" {
		e.Notify(i18n.Tf("%s has no chat yet; it gets one with its first run.", bot.Name))
		return
	}
	e.Attach(bot.Home, nil)
	e.Navigate(protocol.TabAgent, bot.Home)
}

func unitOf(px int, gtx layout.Context) unitDp { return dpOf(gtx, px) }
