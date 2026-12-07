package approvals

import (
	"image"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

var (
	iconTakeBack = kit.Icon(symbols.Undo)
	iconGo       = kit.Icon(symbols.ArrowForward)
)

// grant is one standing permission, the broker's or the keeper's, as a row.
type grant struct {
	id string
	// kura is true for a grant the keeper holds for one of its items.
	kura    bool
	subject string
	// what names the class or the kind of use.
	what    string
	scope   string
	created int64

	take    kit.Plaque
	sending bool
	problem string
	// open is 1 while the row stands and travels to 0 once it was taken back.
	open anim.Tween
	gone bool
}

// grantsPane lists what earlier answers still allow: the broker's tool
// grants and, while Kura is open in this app, the keeper's grants for its
// items, newest first.
type grantsPane struct {
	rows []*grant
	// tool and kura are the two lists as last read.
	tool       []wire.Grant
	kura       []wire.KuraGrant
	loaded     bool
	problem    string
	kuraNote   string
	begun      bool
	retry      kit.Plaque
	toKura     kit.Plaque
	scroll     scroller
	generation int
}

// load reads both lists. The keeper's is read only while this app's Kura
// connection has proved the passphrase; otherwise it cannot be.
func (g *grantsPane) load(env *pages.Env) {
	g.generation++
	generation := g.generation
	env.Conn.ApprovalsGrants(func(result wire.ApprovalsGrantsResult, err error) {
		if generation != g.generation {
			return
		}
		if err != nil {
			g.problem = problem(err)
			return
		}
		g.tool, g.loaded, g.problem = result.Grants, true, ""
	})
	if !env.Snap.KuraOpen {
		g.kura, g.kuraNote = nil, ""
		return
	}
	env.Conn.KuraGrants(func(result wire.KuraGrantsResult, err error) {
		if generation != g.generation {
			return
		}
		if err != nil {
			g.kura, g.kuraNote = nil, i18n.Tf("Kura's grants could not be read. %s", problem(err))
			return
		}
		g.kura, g.kuraNote = result.Grants, ""
	})
}

// count is how many grants stand.
func (g *grantsPane) count() int {
	return len(g.tool) + len(g.kura)
}

// sync matches the rows to the two lists, newest first. A grant that is no
// longer listed closes out of the list.
func (g *grantsPane) sync(gtx layout.Context, th *theme.Theme) {
	type listed struct {
		id, subject, what, scope string
		kura                     bool
		created                  int64
	}
	all := make([]listed, 0, g.count())
	for _, t := range g.tool {
		all = append(all, listed{id: t.ID, subject: t.Subject, what: className(t.Kind), scope: t.Scope, created: t.Created})
	}
	for _, k := range g.kura {
		what := useName(k.Kind)
		// the keeper names a harness, or else the whole program path, which is shown whole because two programs can share a name
		if k.Requester != "" {
			what = i18n.Tf("%s, for %s", what, k.Requester)
		}
		all = append(all, listed{id: k.ID, subject: i18n.Tf("%s at %s", k.Item, k.Target), what: what, scope: k.Scope, kura: true, created: k.Created})
	}
	slices.SortStableFunc(all, func(x, y listed) int { return int(y.created - x.created) })

	have := make(map[string]*grant, len(g.rows))
	for _, row := range g.rows {
		have[grantKey(row.kura, row.id)] = row
	}
	still := make(map[string]bool, len(all))
	next := make([]*grant, 0, len(all)+1)
	for _, l := range all {
		still[grantKey(l.kura, l.id)] = true
		row := have[grantKey(l.kura, l.id)]
		if row == nil {
			row = &grant{id: l.id, kura: l.kura}
			row.open.Duration, row.open.Ease = th.Motion.Move, anim.EaseChisel
			if g.begun {
				row.open.Set(gtx, 0)
			}
			row.open.Set(gtx, 1)
		}
		row.subject, row.what, row.scope, row.created = l.subject, l.what, l.scope, l.created
		next = append(next, row)
	}
	// a row that left the lists stays where it stood until it has closed
	for index, row := range g.rows {
		if still[grantKey(row.kura, row.id)] {
			continue
		}
		if !row.gone {
			row.gone = true
			row.open.Duration, row.open.Ease = th.Motion.Move, anim.EaseChisel
			row.open.Set(gtx, 0)
		}
		if row.open.Value(gtx) > 0 {
			next = slices.Insert(next, min(index, len(next)), row)
		}
	}
	g.rows = next
	if g.loaded {
		g.begun = true
	}
}

func grantKey(kura bool, id string) string {
	if kura {
		return "kura:" + id
	}
	return "tool:" + id
}

// update takes the presses on "Take back".
func (g *grantsPane) update(gtx layout.Context, env *pages.Env) {
	if g.retry.Clicked(gtx) {
		g.problem = ""
		g.load(env)
	}
	if g.toKura.Clicked(gtx) {
		env.Navigate(pages.Kura, "")
	}
	for _, row := range g.rows {
		if !row.take.Clicked(gtx) || row.gone || row.sending {
			continue
		}
		row.sending, row.problem = true, ""
		done := func(err error) {
			row.sending = false
			if err == nil {
				g.load(env)
				return
			}
			// a grant that is already gone leaves the list, so its sentence goes to the window's foot
			if wire.CodeOf(err) == wire.CodeNotFound {
				env.Toast(problem(err))
				g.load(env)
				return
			}
			row.problem = problem(err)
		}
		if row.kura {
			env.Conn.KuraGrantRevoke(row.id, done)
		} else {
			env.Conn.ApprovalsGrantRevoke(row.id, done)
		}
	}
}

func (g *grantsPane) layout(gtx layout.Context, th *theme.Theme, env *pages.Env, head layout.Widget) layout.Dimensions {
	g.update(gtx, env)
	g.sync(gtx, th)
	now := env.Now()
	parts := []layout.Widget{head}
	switch {
	case !g.loaded && g.problem != "":
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
				g.retry.Kind, g.retry.Small, g.retry.Label = kit.PlaqueTonal, true, i18n.T("Read the grants again")
				return stack(gtx, gtx.Dp(th.Sp.S3),
					func(gtx layout.Context) layout.Dimensions {
						return prose(gtx, th, th.T.Body, th.R.Fg, i18n.Tf("The grants could not be read. %s", g.problem))
					},
					func(gtx layout.Context) layout.Dimensions { return g.retry.Layout(gtx, th) },
				)
			})
		})
	case !g.loaded:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: 3}.Layout(gtx, th)
		})
	case len(g.rows) == 0:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return stack(gtx, gtx.Dp(th.Sp.S1),
				func(gtx layout.Context) layout.Dimensions {
					return line(gtx, th, th.T.Title, th.R.Fg, i18n.T("Nothing stands."))
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
					return prose(gtx, th, th.T.Body, th.R.Fg2, i18n.T("An answer of \"For this session\" or \"Always allow\" leaves a grant here, and Oni stops asking for that exact thing."))
				},
			)
		})
	default:
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				rows := make([]layout.Widget, len(g.rows))
				first := true
				for i, row := range g.rows {
					lead := first
					if !row.gone {
						first = false
					}
					rows[i] = func(gtx layout.Context) layout.Dimensions { return g.layoutRow(gtx, th, row, now, lead) }
				}
				return stack(gtx, 0, rows...)
			})
		})
	}
	if note := g.kuraLine(env); note != nil {
		parts = append(parts, space(gtx.Dp(th.Sp.S4)), note)
	}
	return g.scroll.layout(gtx, th, parts...)
}

// kuraLine says why the keeper's grants are not in the list, with the way
// to the page that opens Kura. It is nil when they are, or when there is no
// Kura to hold any.
func (g *grantsPane) kuraLine(env *pages.Env) layout.Widget {
	th := env.Th
	sentence := g.kuraNote
	switch {
	case !env.Snap.Kura.Exists:
		return nil
	case env.Snap.KuraOpen && sentence == "":
		return nil
	case sentence != "":
	case env.Snap.Kura.Locked:
		sentence = i18n.T("Kura keeps the grants for its own items inside its seal. Unlock Kura to list them here.")
	default:
		sentence = i18n.T("Kura lists the grants for its items only to a window that has proved the passphrase. Open Kura and prove it there.")
	}
	return func(gtx layout.Context) layout.Dimensions {
		g.toKura.Kind, g.toKura.Small, g.toKura.Icon, g.toKura.Label = kit.PlaqueTonal, true, iconGo, i18n.T("Open Kura")
		button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return g.toKura.Layout(gtx, th) })
		width := gtx.Constraints.Max.X
		text := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, min(width-buttonDims.Size.X-gtx.Dp(th.Sp.S4), gtx.Dp(560)))
			return prose(gtx, th, th.T.Detail, th.R.Fg2, sentence)
		})
		height := max(text.Size.Y, buttonDims.Size.Y)
		place(gtx, image.Pt(width-buttonDims.Size.X, (height-buttonDims.Size.Y)/2), button)
		return layout.Dimensions{Size: image.Pt(width, height)}
	}
}

// layoutRow draws one grant: how long it lasts in the gutter, the exact
// thing it allows, what kind of thing that is, and the way to take it back.
func (g *grantsPane) layoutRow(gtx layout.Context, th *theme.Theme, row *grant, now time.Time, first bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	open := row.open.Value(gtx)
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gutter := gtx.Dp(108)
		if width < gtx.Dp(520) {
			gutter = 0
		}
		gap := gtx.Dp(th.Sp.S3)
		y := 0
		if !first {
			fill(gtx, image.Rect(0, gap/2, width, gap/2+1), th.R.Vein)
			y = gap
		}
		row.take.Kind, row.take.Small, row.take.Icon, row.take.Label = kit.PlaqueTonal, true, iconTakeBack, i18n.T("Take back")
		row.take.Busy = row.sending
		control := gtx
		if row.gone {
			control = gtx.Disabled()
		}
		button, buttonDims := record(control, func(gtx layout.Context) layout.Dimensions { return row.take.Layout(gtx, th) })
		room := max(0, width-gutter-buttonDims.Size.X-gtx.Dp(th.Sp.S4))
		scope := scopeName(row.scope)
		facts := i18n.Tf("%s, %s", row.what, since(time.UnixMilli(row.created), now))
		if gutter == 0 {
			facts = i18n.Tf("%s, %s, %s", scope, row.what, since(time.UnixMilli(row.created), now))
		}
		subject := put(gtx, image.Pt(gutter, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return wrapped(gtx, th, mono(th, 12), th.R.Fg, 2, row.subject)
		})
		detail := put(gtx, image.Pt(gutter, y+subject.Size.Y+gtx.Dp(2)), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return line(gtx, th, th.T.Detail, th.R.Fg2, facts)
		})
		text := subject.Size.Y + gtx.Dp(2) + detail.Size.Y
		height := max(text, buttonDims.Size.Y)
		if gutter > 0 {
			ink := th.R.Fg2
			if row.scope == wire.VerdictAlways {
				ink = th.R.Fg
			}
			put(gtx, image.Pt(0, y+(gtx.Sp(mono(th, 12).Line)-gtx.Sp(th.T.MonoSm.Line))/2), func(gtx layout.Context) layout.Dimensions {
				return caps(gtx, th, ink, scope)
			})
		}
		place(gtx, image.Pt(width-buttonDims.Size.X, y+(height-buttonDims.Size.Y)/2), button)
		named(gtx, image.Rect(0, y, max(0, width-buttonDims.Size.X), y+height), row.subject, i18n.Tf("%s, %s", scope, facts))
		y += height
		if row.problem != "" {
			y += gtx.Dp(th.Sp.S1)
			y += put(gtx, image.Pt(gutter, y), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, width-gutter)
				return prose(gtx, th, th.T.Detail, th.R.Jasper, row.problem)
			}).Size.Y
		}
		return layout.Dimensions{Size: image.Pt(width, y)}
	})
	height := int(float32(dims.Size.Y)*open + .5)
	if height == 0 {
		return layout.Dimensions{Size: image.Pt(width, 0)}
	}
	window := clip.Rect(image.Rect(-gtx.Dp(bleed), 0, width+gtx.Dp(bleed), height)).Push(gtx.Ops)
	fade := paint.PushOpacity(gtx.Ops, open)
	call.Add(gtx.Ops)
	fade.Pop()
	window.Pop()
	return layout.Dimensions{Size: image.Pt(width, height)}
}
