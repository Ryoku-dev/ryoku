package approvals

import (
	"image"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

var (
	iconUnfold = kit.Icon(symbols.ExpandMore)
	iconFold   = kit.Icon(symbols.ExpandLess)
)

// shieldPane is the sandbox Oni's asks run in: its switch, how much of it
// this machine can enforce, what it hides, and what it does not do.
type shieldPane struct {
	asks    flag
	asksRow kit.SettingRow
	// bare opens the sentence on what running without the Shield gives up.
	bare     kit.Disclosure
	bareTone anim.Tween

	// steps is the level as a meter: 3 full, 2 partial, 0 none.
	steps anim.Tween

	alwaysRow kit.SettingRow
	always    kit.Disclosure
	hide      hiddenPaths
	scroll    scroller
}

// levelWord is the Shield's level as the index and the pane say it.
func levelWord(st wire.ShieldState) string {
	switch st.Level {
	case wire.ShieldFull:
		return i18n.T("full")
	case wire.ShieldPartial:
		return i18n.T("partial")
	}
	return i18n.T("none")
}

func levelTone(level string) palette.Tone {
	switch level {
	case wire.ShieldFull:
		return palette.Alive
	case wire.ShieldPartial:
		return palette.Attention
	}
	return palette.Failed
}

func (s *shieldPane) layout(gtx layout.Context, th *theme.Theme, env *pages.Env, head layout.Widget) layout.Dimensions {
	st := env.Snap.Status.Shield
	on := st.Default
	if s.asks.holding {
		on = s.asks.held
	}
	if s.alwaysRow.Row.Clicked(gtx) && len(st.Hidden) > 0 {
		s.always.Open = !s.always.Open
	}
	if len(st.Hidden) == 0 {
		s.always.Open = false
	}
	parts := []layout.Widget{
		head,
		func(gtx layout.Context) layout.Dimensions {
			return tonedSlab(gtx, th, palette.Attention, lit(gtx, th, &s.bareTone, !on), func(gtx layout.Context) layout.Dimensions {
				s.asksRow.Title = i18n.T("Run Oni's asks in the Shield")
				s.asksRow.Detail = i18n.T("Asks from Alt+Space and by voice run their harness inside it. A harness can be set to run unconfined on its own page.")
				s.asksRow.First, s.asksRow.NoReset = true, true
				s.bare.Open = !on
				return stack(gtx, 0,
					func(gtx layout.Context) layout.Dimensions {
						return s.asksRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
							return s.asks.layout(gtx, th, env, i18n.T("Run Oni's asks in the Shield"), wire.SettingShield, st.Default)
						})
					},
					func(gtx layout.Context) layout.Dimensions {
						return s.bare.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
							top := gtx.Dp(th.Sp.S3)
							dims := put(gtx, image.Pt(0, top), func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(680))
								return prose(gtx, th, th.T.Detail, th.R.Fg, i18n.T("Without the Shield, a program running as you can read the environment of a program Kura started, fake a window, watch the keyboard, and drive Oni's own app. The Shield is what keeps a harness away from all of that."))
							})
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, top+dims.Size.Y)}
						})
					},
					refusal(th, s.asks.problem),
				)
			})
		},
		space(gtx.Dp(th.Sp.S4)),
		subhead(th, i18n.T("This machine")),
		func(gtx layout.Context) layout.Dimensions { return s.layoutLevel(gtx, th, st) },
		space(gtx.Dp(th.Sp.S4)),
		subhead(th, i18n.T("Hidden from a shielded session")),
		func(gtx layout.Context) layout.Dimensions {
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return stack(gtx, 0,
					func(gtx layout.Context) layout.Dimensions { return s.layoutAlways(gtx, th, st.Hidden) },
					func(gtx layout.Context) layout.Dimensions {
						width := gtx.Constraints.Max.X
						gap := gtx.Dp(th.Sp.S3)
						fill(gtx, image.Rect(0, gap/2, width, gap/2+1), th.R.Vein)
						dims := put(gtx, image.Pt(0, gap), func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
							return stack(gtx, gtx.Dp(th.Sp.S1),
								func(gtx layout.Context) layout.Dimensions {
									return line(gtx, th, th.T.Row, th.R.Fg, i18n.T("Also hidden, by you"))
								},
								func(gtx layout.Context) layout.Dimensions { return s.hide.layout(gtx, th, env) },
							)
						})
						return layout.Dimensions{Size: image.Pt(width, gap+dims.Size.Y)}
					},
				)
			})
		},
		space(gtx.Dp(th.Sp.S4)),
		subhead(th, i18n.T("What the Shield does not do")),
		func(gtx layout.Context) layout.Dimensions {
			limits := []string{
				i18n.T("Inside the Shield the network is open."),
				i18n.T("Everything in the workspace is readable."),
				i18n.T("A secret folder created after the session started is visible until the session ends."),
			}
			rows := make([]layout.Widget, len(limits))
			for i, limit := range limits {
				rows[i] = func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Detail, th.R.Fg2, limit) }
			}
			return stack(gtx, gtx.Dp(th.Sp.S1), rows...)
		},
	}
	return s.scroll.layout(gtx, th, parts...)
}

// layoutLevel draws what this machine can enforce: the level as a word and
// a three-step meter, and in sentences what that means and why.
func (s *shieldPane) layoutLevel(gtx layout.Context, th *theme.Theme, st wire.ShieldState) layout.Dimensions {
	return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		tone := levelTone(st.Level)
		filled := float32(0)
		switch st.Level {
		case wire.ShieldFull:
			filled = 3
		case wire.ShieldPartial:
			filled = 2
		}
		s.steps.Duration, s.steps.Ease = th.Motion.Field, anim.EaseChisel
		s.steps.Set(gtx, filled)
		now := s.steps.Value(gtx)

		gutter := gtx.Dp(168)
		if width < gtx.Dp(480) {
			gutter = gtx.Dp(120)
		}
		word := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, mono(th, 19), th.R.Fg, levelWord(st))
		})
		step, stepGap, bar := gtx.Dp(30), gtx.Dp(th.Sp.S1), gtx.Dp(6)
		top := word.Size.Y + gtx.Dp(th.Sp.S2)
		for i := range 3 {
			box := image.Rect(i*(step+stepGap), top, i*(step+stepGap)+step, top+bar)
			kit.FillBlade(gtx, th, box, th.R.Vein)
			if share := min(max(now-float32(i), 0), 1); share > 0 {
				box.Max.X = box.Min.X + int(float32(step)*share+.5)
				kit.FillBlade(gtx, th, box, th.R.Stone(tone))
			}
		}
		named(gtx, image.Rect(0, 0, gutter, top+bar), i18n.T("Shield level"), levelWord(st))

		summary := i18n.T("This machine enforces every part of the Shield.")
		switch st.Level {
		case wire.ShieldPartial:
			summary = i18n.T("This machine enforces the Shield in part.")
		case wire.ShieldNone, "":
			summary = i18n.T("This machine cannot enforce the Shield, so a shielded ask is refused rather than run open.")
		}
		text := put(gtx, image.Pt(gutter, 0), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-gutter)
			rows := make([]layout.Widget, 0, len(st.Reasons)+1)
			rows = append(rows, func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Body, th.R.Fg, summary) })
			for _, reason := range st.Reasons {
				rows = append(rows, func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Detail, th.R.Fg2, reason) })
			}
			return stack(gtx, gtx.Dp(th.Sp.S1), rows...)
		})
		return layout.Dimensions{Size: image.Pt(width, max(top+bar, text.Size.Y))}
	})
}

// layoutAlways draws the Shield's own list, as the daemon reports it,
// behind a row that opens it. The list is not the reader's to change.
func (s *shieldPane) layoutAlways(gtx layout.Context, th *theme.Theme, hidden []wire.ShieldHidden) layout.Dimensions {
	paths := 0
	for _, group := range hidden {
		paths += len(group.Paths)
	}
	s.alwaysRow.Title = i18n.T("Always hidden")
	s.alwaysRow.First, s.alwaysRow.NoReset = true, true
	s.alwaysRow.Activatable = len(hidden) > 0
	if !s.alwaysRow.Activatable {
		s.alwaysRow.Detail = i18n.T("Oni did not say which paths the Shield always hides.")
		return s.alwaysRow.Layout(gtx, th, func(layout.Context) layout.Dimensions { return layout.Dimensions{} })
	}
	s.alwaysRow.Detail = i18n.Tf("%d paths in %d groups that no shielded session can see, wherever they exist. The list is the Shield's own and cannot be changed.", paths, len(hidden))
	icon := iconUnfold
	if s.always.Open {
		icon = iconFold
	}
	return stack(gtx, 0,
		func(gtx layout.Context) layout.Dimensions {
			return s.alwaysRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				return glyph(gtx, icon, gtx.Dp(20), th.R.Fg2)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return s.always.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				width := gtx.Constraints.Max.X
				dims := put(gtx, image.Pt(0, gtx.Dp(th.Sp.S3)), func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
					return layoutAlways(gtx, th, hidden)
				})
				return layout.Dimensions{Size: image.Pt(width, dims.Size.Y+gtx.Dp(th.Sp.S3))}
			})
		},
	)
}
