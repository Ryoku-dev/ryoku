package approvals

import (
	"image"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// classes are the tool classes in the order the page lists them.
var classes = [...]string{wire.ClassApps, wire.ClassBrowser, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot, wire.ClassChat}

// rule is one tool class with its two-way choice.
type rule struct {
	class   string
	row     kit.SettingRow
	choice  kit.Segmented
	sending bool
	problem string
	// cost opens the sentence on what allowing the class gives up.
	cost kit.Disclosure
}

// rulesPane is how much Oni's tools may do without asking: a mode for each
// class, and full access set apart from them.
type rulesPane struct {
	rules [len(classes)]rule
	// tools is the mode of each class as the daemon last gave it.
	tools   map[string]string
	loaded  bool
	problem string
	retry   kit.Plaque

	full     flag
	fullRow  kit.SettingRow
	fullTone anim.Tween
	scroll   scroller
}

// load reads the rules.
func (r *rulesPane) load(env *pages.Env) {
	env.Conn.RulesGet(func(result wire.RulesGetResult, err error) {
		if err != nil {
			r.problem = problem(err)
			return
		}
		r.tools, r.loaded, r.problem = result.Tools, true, ""
	})
}

// asking counts the classes that ask first.
func (r *rulesPane) asking() int {
	count := 0
	for _, class := range classes {
		if r.tools[class] != wire.ModeAllow {
			count++
		}
	}
	return count
}

func (r *rulesPane) layout(gtx layout.Context, th *theme.Theme, env *pages.Env, head layout.Widget) layout.Dimensions {
	if r.retry.Clicked(gtx) {
		r.problem = ""
		r.load(env)
	}
	full := env.Snap.Status.FullAccess
	parts := []layout.Widget{head}
	switch {
	case r.loaded:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				rows := make([]layout.Widget, len(r.rules))
				for i := range r.rules {
					rows[i] = func(gtx layout.Context) layout.Dimensions { return r.layoutRule(gtx, th, env, i, full) }
				}
				return stack(gtx, 0, rows...)
			})
		})
	case r.problem != "":
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
				r.retry.Kind, r.retry.Small, r.retry.Label = kit.PlaqueTonal, true, i18n.T("Read the rules again")
				return stack(gtx, gtx.Dp(th.Sp.S3),
					func(gtx layout.Context) layout.Dimensions {
						return prose(gtx, th, th.T.Body, th.R.Fg, i18n.Tf("The rules could not be read. %s", r.problem))
					},
					func(gtx layout.Context) layout.Dimensions { return r.retry.Layout(gtx, th) },
				)
			})
		})
	default:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: len(classes)}.Layout(gtx, th)
		})
	}
	parts = append(parts, space(gtx.Dp(th.Sp.S5)), func(gtx layout.Context) layout.Dimensions {
		return r.layoutFull(gtx, th, env, full)
	})
	return r.scroll.layout(gtx, th, parts...)
}

// layoutRule draws one class: what it covers and its choice. While full
// access is on no class is asked, so the row says that and shows how the
// class is set as words: a choice that changed nothing would be a control
// that does nothing, and the kit's disabled choice is too dim to read.
func (r *rulesPane) layoutRule(gtx layout.Context, th *theme.Theme, env *pages.Env, index int, full bool) layout.Dimensions {
	rule := &r.rules[index]
	rule.class = classes[index]
	rule.row.Title, rule.row.Detail = className(rule.class), classCovers(rule.class)
	rule.row.First, rule.row.NoReset = index == 0, true
	if full {
		rule.row.Detail = i18n.T("Not asked while full access is on.")
	}
	return stack(gtx, gtx.Dp(th.Sp.S1),
		func(gtx layout.Context) layout.Dimensions {
			return rule.row.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				if full {
					// as tall as the choice it stands in for, so the rows do not move when full access is switched
					height := gtx.Dp(tokens.SizeSegmentHeight)
					words, wordsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
						return line(gtx, th, th.T.Label, th.R.Fg2, setWords(r.tools[rule.class]))
					})
					place(gtx, image.Pt(0, max(0, (height-wordsDims.Size.Y)/2)), words)
					return layout.Dimensions{Size: image.Pt(wordsDims.Size.X, max(height, wordsDims.Size.Y))}
				}
				rule.choice.Labels = []string{i18n.T("Ask first"), i18n.T("Allow")}
				if !rule.sending {
					rule.choice.Selected = 0
					if r.tools[rule.class] == wire.ModeAllow {
						rule.choice.Selected = 1
					}
				}
				control := gtx
				if rule.sending {
					control = gtx.Disabled()
				}
				dims := rule.choice.Layout(control, th)
				if picked, ok := rule.choice.Changed(); ok {
					r.set(env, rule, picked)
				}
				return dims
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			// said only where it is true now: under full access the slab below says it for every tool
			sentence := allowCost(rule.class)
			rule.cost.Open = sentence != "" && !full && rule.choice.Selected == 1
			return rule.cost.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(tokens.SizeSettingsTextMeasureMax))
				dims := prose(gtx, th, th.T.Detail, th.R.Fg, sentence)
				return layout.Dimensions{Size: image.Pt(dims.Size.X, dims.Size.Y+gtx.Dp(th.Sp.S2))}
			})
		},
		refusal(th, rule.problem),
	)
}

// set sends one class's new mode. The choice already shows it; a refusal
// lets it fall back to what the daemon holds.
func (r *rulesPane) set(env *pages.Env, rule *rule, picked int) {
	mode := wire.ModeAsk
	if picked == 1 {
		mode = wire.ModeAllow
	}
	rule.sending, rule.problem = true, ""
	env.Conn.RulesSet(rule.class, mode, func(result wire.RulesGetResult, err error) {
		rule.sending = false
		if err != nil {
			rule.problem = problem(err)
			return
		}
		r.tools = result.Tools
	})
}

// layoutFull draws full access on a slab of its own, lit amber while it is on.
func (r *rulesPane) layoutFull(gtx layout.Context, th *theme.Theme, env *pages.Env, full bool) layout.Dimensions {
	shown := full
	if r.full.holding {
		shown = r.full.held
	}
	return tonedSlab(gtx, th, palette.Attention, lit(gtx, th, &r.fullTone, shown), func(gtx layout.Context) layout.Dimensions {
		// while it is on the card says so in its own title and a chip in the warning tone; off, it stays as calm as a rule
		r.fullRow.Title = i18n.T("Full access")
		if shown {
			r.fullRow.Title = i18n.T("Full access is on")
		}
		r.fullRow.Detail = i18n.T("Every tool acts without asking, whatever the rules above say: it runs commands, types, clicks and looks at the screen on its own. A shielded harness can then run any program outside the Shield. Kura still asks before an item set to ask first is used.")
		r.fullRow.First, r.fullRow.NoReset = true, true
		return stack(gtx, gtx.Dp(th.Sp.S1),
			func(gtx layout.Context) layout.Dimensions {
				return r.fullRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
					if !shown {
						return r.full.layout(gtx, th, env, i18n.T("Full access"), wire.SettingFullAccess, full)
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return widgets.Chip{Text: i18n.T("On"), Tone: palette.Attention}.Layout(gtx, th)
						}),
						layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return r.full.layout(gtx, th, env, i18n.T("Full access"), wire.SettingFullAccess, full)
						}),
					)
				})
			},
			refusal(th, r.full.problem),
		)
	})
}
