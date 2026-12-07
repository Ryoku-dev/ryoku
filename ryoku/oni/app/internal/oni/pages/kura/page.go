// Package kura is the Kura page: the sealed store's lock, what it holds,
// where each thing may be used, and the store's own settings.
package kura

import (
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// What the work pane shows.
const (
	viewItem = iota
	viewItself
	viewDraft
)

// slugs name the tabs in a route, in the order of kinds; routeNew in an
// item's place opens the pane that adds one.
var slugs = [...]string{"variables", "keys", "logins"}

const routeNew = "new"

// narrowBelow is the stage width under which the list and the work pane
// take turns instead of standing side by side.
const narrowBelow = 720

// Page is the Kura page.
type Page struct {
	env *pages.Env

	d     data
	guard guard
	seal  seal
	lock  lockPane
	setup setupFlow

	tab      int
	query    kit.Search
	selected [len(kinds)]string
	view     int
	// narrow is a stage too slim for both panes; working is true when it
	// shows the work pane and not the list.
	narrow, working bool
	// want is a route waiting for the lists it names an item in.
	want string
	// told is the place the shell last had for this page; telling is true
	// while the page itself is the one giving it.
	told    string
	telling bool
	// copy is text an answer put aside for the next frame's clipboard.
	copy string

	list   listPane
	item   itemPane
	draft  draftPane
	own    ownPane
	reveal reveal

	ask    askDialog
	change changeDialog
	fresh  codeDialog
	bind   bindDialog

	retry kit.Plaque
	first kit.Plaque
}

// New returns the page.
func New() *Page { return &Page{} }

func (*Page) ID() string               { return pages.Kura }
func (*Page) Title() string            { return i18n.T("Kura") }
func (*Page) Icon() *widget.Icon       { return iconPage }
func (*Page) IconFilled() *widget.Icon { return iconPageFilled }

// Route opens a part of the page: a kind's tab ("keys"), an item in it
// ("keys/GITHUB_TOKEN"), the pane that adds one ("keys/new"), or Kura's
// own settings ("itself"). Empty is the shell's Escape: it closes what is
// open on top, a draft or the work pane of a narrow stage.
func (p *Page) Route(sub string) {
	if p.telling {
		return
	}
	p.told = sub
	if sub == "" {
		if p.view == viewDraft || p.working {
			p.leave()
		}
		p.want = ""
		return
	}
	p.want = sub
}

// tell gives the shell the place the page has moved itself to, so the
// shell's Escape comes back as Route("") while something is open on top.
// The shell answers a place with Route, which is not acted on: the page is
// there already.
func (p *Page) tell(sub string) {
	if p.told == sub {
		return
	}
	p.told = sub
	p.telling = true
	p.env.Navigate(pages.Kura, sub)
	p.telling = false
}

// leave closes what is open on top and goes back to the list.
func (p *Page) leave() {
	p.reveal.hide()
	p.working = false
	if p.view == viewDraft {
		p.draft.clear()
		p.view = viewItem
	}
}

// applyRoute follows a waiting route once the lists it needs are read.
func (p *Page) applyRoute() {
	if p.want == "" || !p.d.loaded {
		return
	}
	head, name, _ := strings.Cut(p.want, "/")
	p.want = ""
	if head == "itself" {
		p.showItself()
		return
	}
	tab := slices.Index(slugs[:], head)
	if tab < 0 {
		return
	}
	if name == routeNew {
		p.startDraft(kinds[tab])
		return
	}
	p.openTab(tab)
	if item, ok := p.d.named(kinds[tab], name); ok {
		p.choose(item.ID)
	}
}

// chosen is the selected item of the open tab.
func (p *Page) chosen() string { return p.selected[p.tab] }

// choose selects an item and shows it in the work pane.
func (p *Page) choose(id string) {
	item, ok := p.d.byID(id)
	if !ok {
		return
	}
	if tab := slices.Index(kinds[:], item.Kind); tab >= 0 {
		p.tab = tab
	}
	if p.selected[p.tab] != id || p.view != viewItem {
		p.reveal.hide()
	}
	p.selected[p.tab] = id
	p.view, p.working = viewItem, true
	// only a narrow stage has something to go back from
	if p.narrow {
		p.tell(slugs[p.tab] + "/" + item.Name)
	}
}

func (p *Page) openTab(tab int) {
	if tab == p.tab && p.view == viewItem {
		return
	}
	p.tab = tab
	p.reveal.hide()
	p.query.SetText("")
	if p.view != viewDraft || p.draft.kind != kinds[tab] {
		p.view = viewItem
	}
	p.working = false
}

func (p *Page) showItself() {
	p.reveal.hide()
	if p.view != viewItself {
		p.own.importFirst = false
	}
	p.view, p.working = viewItself, true
	if p.narrow {
		p.tell("itself")
	}
}

// startDraft opens the pane that adds an item.
func (p *Page) startDraft(kind string) {
	if tab := slices.Index(kinds[:], kind); tab >= 0 {
		p.tab = tab
	}
	set := ""
	if item, ok := p.d.byID(p.chosen()); ok && kind == kindVariable {
		set = item.Set
	}
	p.reveal.hide()
	p.draft.begin(kind, set)
	p.view, p.working = viewDraft, true
	p.tell(slugs[p.tab] + "/" + routeNew)
}

func (p *Page) closeDraft() {
	p.view, p.working = viewItem, false
	p.tell("")
}

func (p *Page) backToList() {
	p.leave()
	p.tell("")
}

// removed takes an item out of the lists at once and moves the selection
// to its neighbour.
func (p *Page) removed(item wire.Item) {
	siblings := p.inOrder(item.Kind)
	next := ""
	if i := slices.IndexFunc(siblings, func(other wire.Item) bool { return other.ID == item.ID }); i >= 0 {
		switch {
		case i+1 < len(siblings):
			next = siblings[i+1].ID
		case i > 0:
			next = siblings[i-1].ID
		}
	}
	p.d.items = slices.DeleteFunc(slices.Clone(p.d.items), func(other wire.Item) bool { return other.ID == item.ID })
	p.d.revision++
	if tab := slices.Index(kinds[:], item.Kind); tab >= 0 {
		p.selected[tab] = next
	}
	p.working = false
	p.d.reload(p.env.Conn)
}

// settle keeps each tab's selection on something that still exists.
func (p *Page) settle() {
	if !p.d.loaded {
		return
	}
	for tab, kind := range kinds {
		if _, ok := p.d.byID(p.selected[tab]); ok {
			continue
		}
		p.selected[tab] = ""
		if items := p.inOrder(kind); len(items) > 0 {
			p.selected[tab] = items[0].ID
		}
	}
}

// inOrder returns a kind's items the way the list shows them: variables by
// their sets with those outside a set last, the rest as the keeper sorts
// them.
func (p *Page) inOrder(kind string) []wire.Item {
	items := p.d.of(kind, "")
	if kind != kindVariable {
		return items
	}
	rank := func(item wire.Item) int {
		if item.Set == "" {
			return len(p.d.sets)
		}
		return max(0, slices.IndexFunc(p.d.sets, func(set wire.Set) bool { return set.Name == item.Set }))
	}
	slices.SortStableFunc(items, func(a, b wire.Item) int { return rank(a) - rank(b) })
	return items
}

// Leave is the window saying the page is no longer shown: another page,
// Oni off, the link lost, the window minimised or closed. What was
// revealed and what was read to be sent goes at once: the value on screen,
// the passphrase remembered for the next one-time code, a passphrase
// typed but not sent, and a .env file's text. A recovery code being shown
// stays, since it is shown only once and the reader may be leaving to
// store it.
func (p *Page) Leave() {
	p.reveal.hide()
	p.ask.close()
	p.change.close()
	p.own.drop()
	p.lock.field.SetText("")
	p.item.replace.SetText("")
	p.item.seed.SetText("")
}

// forget drops everything that is or names a secret, for the moment Kura
// stops being open in this window.
func (p *Page) forget() {
	p.reveal.hide()
	p.ask.close()
	p.change.close()
	p.fresh.close()
	p.bind.close()
	p.draft.clear()
	p.own.drop()
	p.item.replace.SetText("")
	p.item.seed.SetText("")
	if p.view == viewDraft {
		p.view = viewItem
	}
}

// Layout draws the page.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	p.env = env
	th := env.Th
	size := gtx.Constraints.Max
	state := env.Snap.Kura
	if p.copy != "" {
		copyText(gtx, p.copy)
		p.copy = ""
	}

	p.guard.follow(env)
	open := state.Exists && !state.Locked && env.Snap.KuraOpen
	if p.d.open && !open {
		p.forget()
	}
	p.d.follow(env, open)
	p.reveal.tick(gtx, p)

	if !state.Exists || p.setup.running() {
		p.lock.away()
		return p.setup.Layout(gtx, p)
	}

	progress := p.seal.progress(gtx, th, open)
	if progress <= 0 && !open && p.d.loaded {
		p.d.drop()
	}
	if progress >= 1 {
		p.lock.away()
		dims := p.layoutOpen(gtx)
		env.Dialog(p.layoutDialogs)
		return dims
	}
	shut, _ := record(gtx, func(gtx layout.Context) layout.Dimensions { return p.lock.Layout(gtx, p) })
	if progress <= 0 {
		shut.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	}
	// between the two, the content lies under the parting halves and takes no input
	p.layoutOpen(gtx.Disabled())
	p.seal.part(gtx, th, seamOf(gtx, size), progress, shut)
	return layout.Dimensions{Size: size}
}

// layoutDialogs draws whichever dialogs are open, over the whole window.
func (p *Page) layoutDialogs(gtx layout.Context) layout.Dimensions {
	p.ask.Layout(gtx, p)
	p.change.Layout(gtx, p)
	p.fresh.Layout(gtx, p)
	p.bind.Layout(gtx, p)
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// layoutOpen is the page while Kura is open in this window: what it holds
// on the left, the chosen thing on the right.
func (p *Page) layoutOpen(gtx layout.Context) layout.Dimensions {
	th := p.env.Th
	size := gtx.Constraints.Max
	p.applyRoute()
	p.settle()
	if p.d.problem != "" && len(p.d.items) == 0 {
		return p.layoutUnread(gtx)
	}
	p.narrow = size.X < gtx.Dp(narrowBelow)
	if p.narrow {
		if p.working {
			return p.layoutWork(gtx, true)
		}
		return p.list.Layout(gtx, p)
	}
	listWidth := min(max(size.X*30/100, gtx.Dp(264)), gtx.Dp(336))
	at(gtx, image.Point{}, image.Pt(listWidth, size.Y), func(gtx layout.Context) layout.Dimensions { return p.list.Layout(gtx, p) })
	rule := th.Planes().PaneStroke
	if rule.A == 0 {
		rule = th.R.Line()
	}
	fill(gtx, image.Rect(listWidth, 0, listWidth+1, size.Y), rule)
	at(gtx, image.Pt(listWidth+1, 0), image.Pt(size.X-listWidth-1, size.Y), func(gtx layout.Context) layout.Dimensions {
		return p.layoutWork(gtx, false)
	})
	return layout.Dimensions{Size: size}
}

// layoutWork is the right-hand pane.
func (p *Page) layoutWork(gtx layout.Context, narrow bool) layout.Dimensions {
	th := p.env.Th
	size := gtx.Constraints.Max
	switch {
	case !p.d.loaded:
		pad := gtx.Dp(th.Sp.S5)
		return at(gtx, image.Pt(pad, pad), image.Pt(max(0, min(size.X-2*pad, gtx.Dp(sheetMax))), size.Y-pad), func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: 5}.Layout(gtx, th)
		})
	case p.view == viewItself:
		return p.own.Layout(gtx, p, narrow)
	case p.view == viewDraft:
		return p.draft.Layout(gtx, p)
	}
	item, ok := p.d.byID(p.chosen())
	if !ok {
		return p.layoutNothing(gtx)
	}
	return p.item.Layout(gtx, p, item, narrow)
}

// layoutNothing stands in the work pane of a tab that holds nothing yet:
// one line, and the way to add the first.
func (p *Page) layoutNothing(gtx layout.Context) layout.Dimensions {
	th := p.env.Th
	kind := kinds[p.tab]
	if p.first.Clicked(gtx) {
		p.startDraft(kind)
	}
	glyph, title, body := iconVariable, i18n.T("No variables yet"), i18n.T("Add one here, or bring a whole .env file in from Kura itself.")
	switch kind {
	case kindKey:
		glyph, title, body = iconKey, i18n.T("No keys yet"), i18n.T("A key in Kura signs requests to its service without a program ever holding it.")
	case kindLogin:
		glyph, title, body = iconLogin, i18n.T("No logins yet"), i18n.T("A login in Kura is typed into the window you bound, after you say so.")
	}
	p.first.Kind, p.first.Icon, p.first.Label = kit.PlaqueGold, iconAdd, i18n.Tf("Add a %s", kindName(kind))
	return widgets.Empty{Icon: glyph, Title: title, Body: body, Action: &p.first}.Layout(gtx, th)
}

// layoutUnread says the lists could not be read, with the way to try again.
func (p *Page) layoutUnread(gtx layout.Context) layout.Dimensions {
	th := p.env.Th
	size := gtx.Constraints.Max
	if p.retry.Clicked(gtx) {
		p.d.problem = ""
		p.d.loaded = false
		p.d.reload(p.env.Conn)
	}
	p.retry.Kind, p.retry.Label = kit.PlaqueTonal, i18n.T("Read it again")
	pad := gtx.Dp(th.Sp.S5)
	at(gtx, image.Pt(pad, pad), image.Pt(max(0, min(size.X-2*pad, gtx.Dp(460))), size.Y-pad), func(gtx layout.Context) layout.Dimensions {
		return stack(gtx,
			kit.Text(th, th.T.Section, th.R.Fg, i18n.T("Kura's contents could not be read")),
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S4}.Layout(gtx, prose(th, th.T.Body, th.R.Jasper, p.d.problem))
			},
			func(gtx layout.Context) layout.Dimensions {
				return row(gtx, func(gtx layout.Context) layout.Dimensions { return p.retry.Layout(gtx, th) })
			},
		)
	})
	return layout.Dimensions{Size: size}
}
