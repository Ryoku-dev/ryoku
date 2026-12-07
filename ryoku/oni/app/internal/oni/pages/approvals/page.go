// Package approvals is the page of what Oni may do without asking: the
// approvals that wait for an answer, the rules that decide what asks, the
// grants earlier answers left, and the Shield.
package approvals

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var icon = kit.Icon(symbols.VerifiedUser)

// Page is the approvals page: an index of its four sections beside the
// pane of the one that is open.
type Page struct {
	section section
	index   index
	// shown is the section the pane last drew; a change of it plays the rise.
	shown section
	drawn bool
	rise  anim.Rise

	waiting waitingPane
	rules   rulesPane
	grants  grantsPane
	shield  shieldPane

	// linked and kuraOpen are how the daemon and Kura stood when the page
	// last read what no topic brings: the rules, the grants and the paths.
	linked, kuraOpen bool
	// pending is how many approvals waited last frame.
	pending int
}

// New makes the page.
func New() *Page { return &Page{} }

func (*Page) ID() string         { return pages.Approvals }
func (*Page) Title() string      { return i18n.T("Approvals") }
func (*Page) Icon() *widget.Icon { return icon }

// Route opens a section: waiting, rules, grants or shield.
func (p *Page) Route(sub string) { p.section = sectionFor(sub) }

// read fetches what the subscription does not carry, when the link comes up
// and when something that changes it happened.
func (p *Page) read(env *pages.Env) {
	snap := env.Snap
	ready := snap.Phase == conn.Ready
	if ready && !p.linked {
		p.rules.load(env)
		p.grants.load(env)
		p.shield.hide.load(env)
	}
	// an answer of "session" or "always" leaves a grant, here or on the desktop
	changed := snap.KuraOpen != p.kuraOpen || len(snap.Pending) < p.pending
	if ready && p.linked && changed {
		p.grants.load(env)
	}
	p.linked, p.kuraOpen, p.pending = ready, snap.KuraOpen, len(snap.Pending)
}

// entries says how each section stands, for the index.
func (p *Page) entries(snap conn.Snapshot) [sectionCount]entry {
	var out [sectionCount]entry
	waits := p.waiting.standing()
	out[waitingSection] = entry{fact: i18n.Tf("%d", waits)}
	if waits > 0 {
		out[waitingSection].tone = palette.Attention
	}
	switch {
	case snap.Status.FullAccess:
		out[rulesSection] = entry{fact: i18n.T("full access"), tone: palette.Attention}
	case p.rules.loaded:
		asking := p.rules.asking()
		out[rulesSection] = entry{fact: i18n.Tf("%d ask, %d allow", asking, len(classes)-asking)}
	}
	if p.grants.loaded {
		out[grantsSection] = entry{fact: i18n.Tf("%d", p.grants.count())}
	}
	shield := snap.Status.Shield
	switch {
	case !shield.Default:
		out[shieldSection] = entry{fact: i18n.T("off"), tone: palette.Attention}
	case shield.Level == wire.ShieldFull:
		out[shieldSection] = entry{fact: levelWord(shield)}
	default:
		out[shieldSection] = entry{fact: levelWord(shield), tone: levelTone(shield.Level)}
	}
	return out
}

// lead is the one sentence under a section's head.
func lead(s section) string {
	switch s {
	case rulesSection:
		return i18n.T("What Oni's tools may do without asking you first. A class that asks puts its question under Waiting now.")
	case grantsSection:
		return i18n.T("What earlier answers still allow without asking. Take one back and Oni asks again.")
	case shieldSection:
		return i18n.T("The sandbox a harness runs in when Oni asks it something. Inside it a harness can work in its workspace and talk to Oni, and little else.")
	}
	return i18n.T("Answer here or on the desktop. The program that asked can never answer for itself.")
}

// Layout draws the index and the open section's pane.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, snap := env.Th, env.Snap
	size := gtx.Constraints.Max
	p.read(env)
	p.waiting.sync(gtx, th, snap.Pending)
	p.waiting.update(gtx, env)

	x, width := widgets.Column(gtx, size.X, 0)
	entries := p.entries(snap)
	pane := image.Rect(x-gtx.Dp(bleed), 0, min(size.X, x+width+gtx.Dp(th.Sp.S4)), size.Y)
	if width >= gtx.Dp(720) {
		indexWidth := gtx.Dp(236)
		// the first line's name stands level with the section's title beside it
		offset := op.Offset(image.Pt(x, gtx.Dp(th.Sp.S4)-gtx.Dp(8))).Push(gtx.Ops)
		side := gtx
		side.Constraints = layout.Exact(image.Pt(indexWidth, size.Y))
		p.index.layout(side, th, entries, p.section)
		offset.Pop()
		pane.Min.X += indexWidth + gtx.Dp(th.Sp.S5)
	} else {
		offset := op.Offset(image.Pt(x, gtx.Dp(th.Sp.S1))).Push(gtx.Ops)
		strip := gtx
		strip.Constraints = layout.Constraints{Max: image.Pt(width, size.Y)}
		tabs := p.index.layoutTabs(strip, th, entries, p.section)
		offset.Pop()
		pane.Min.Y = gtx.Dp(th.Sp.S1) + tabs.Size.Y
	}
	if picked, ok := p.index.Chosen(); ok {
		env.Navigate(pages.Approvals, routes[picked])
	}

	// a section that opens rises into place; the first one arrives with the page itself
	if p.drawn && p.shown != p.section {
		p.rise = anim.Rise{Fade: th.Motion.Navigate, Slide: th.Motion.Navigate, Shift: 8}
		p.rise.Start(gtx)
	}
	p.shown, p.drawn = p.section, true
	opacity, shift := p.rise.Value(gtx)

	area := clip.Rect(pane).Push(gtx.Ops)
	offset := op.Offset(pane.Min.Add(image.Pt(0, int(shift+.5)))).Push(gtx.Ops)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	work := gtx
	work.Constraints = layout.Exact(pane.Size())
	p.layoutSection(work, th, env)
	fade.Pop()
	offset.Pop()
	area.Pop()
	return layout.Dimensions{Size: size}
}

// layoutSection draws the open section in the pane.
func (p *Page) layoutSection(gtx layout.Context, th *theme.Theme, env *pages.Env) layout.Dimensions {
	top := gtx.Dp(th.Sp.S4)
	head := func(gtx layout.Context) layout.Dimensions {
		dims := put(gtx, image.Pt(0, top), sectionHead(th, p.section, lead(p.section)))
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, top+dims.Size.Y)}
	}
	switch p.section {
	case rulesSection:
		return p.rules.layout(gtx, th, env, head)
	case grantsSection:
		return p.grants.layout(gtx, th, env, head)
	case shieldSection:
		return p.shield.layout(gtx, th, env, head)
	}
	return p.waiting.layout(gtx, th, env, p.rules.tools, head)
}
