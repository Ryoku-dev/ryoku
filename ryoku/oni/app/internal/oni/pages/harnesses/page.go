// Package harnesses is the page of the coding agents Oni can run and wire:
// the registered ones in a list, and for the one shown its connection, its
// model, its shield, its Gate wiring and a way to prove it answers.
package harnesses

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

var (
	icon       = kit.Icon(symbols.SmartToy)
	iconFilled = kit.Icon(symbols.SmartToyFill)
)

// stale is how long the page may go undrawn before it reads the list
// again: what is installed and connected changes outside Oni without a word.
const stale = 5 * time.Second

// Page is the harnesses page.
type Page struct {
	reg registry
	// current is the harness the work pane shows.
	current string
	// detail is true when a narrow window shows the work pane in the
	// list's place.
	detail bool
	// wide is true while the list and the work pane are side by side.
	wide bool
	// wanted is a route that waits for the list it names a harness of.
	wanted *route

	drawn time.Time
	// chats is how many chats each harness holds, nil while unknown.
	chats        map[string]int
	chatsReading bool

	pane listPane
	work workPane
	// showBrowser puts Browser use in the work pane in place of a harness.
	showBrowser bool
	browser     browserView
	add         addDialog
	picker      picker

	empty kit.Plaque
	// reveal opens the folder of a file in the desktop's file manager; a
	// test stands in for it.
	reveal func(path string) error
}

// route is a place inside the page: a harness, and a section or the model
// picker in it.
type route struct {
	harness string
	part    string
}

// New makes the page.
func New() *Page { return &Page{reveal: revealInFiles} }

func (*Page) ID() string               { return pages.Harnesses }
func (*Page) Title() string            { return i18n.T("Harnesses") }
func (*Page) Icon() *widget.Icon       { return icon }
func (*Page) IconFilled() *widget.Icon { return iconFilled }

// Leave closes the dialogs the page had open, so coming back to it does
// not start in the middle of something begun before.
func (p *Page) Leave() {
	p.add.dialog.Open, p.picker.dialog.Open = false, false
}

// Route opens a harness by its id, optionally at a section
// ("omp/gate") or with its model picker open ("omp/models"); "add" opens
// the dialog that registers one. The empty route closes what is open.
func (p *Page) Route(sub string) {
	p.wanted = nil
	if sub == "" {
		p.add.dialog.Open, p.picker.dialog.Open = false, false
		p.detail = false
		return
	}
	if sub == "browser" {
		p.showBrowser, p.detail = true, true
		return
	}
	if sub == "add" {
		p.add.show(nil)
		widgets.Rise(&p.add.dialog)
		return
	}
	id, part, _ := strings.Cut(sub, "/")
	p.wanted = &route{harness: id, part: part}
}

// detailVisible is whether the harness in the work pane is on screen: beside
// the list, or in its place after a row was opened.
func (p *Page) detailVisible() bool { return p.wide || p.detail }

// show puts a harness in the work pane.
func (p *Page) show(id string) {
	p.showBrowser = false
	if id == p.current {
		return
	}
	p.current = id
	p.work.arrive = true
}

// settle keeps the work pane on a harness that exists and applies a route
// once the list can answer it.
func (p *Page) settle(env *pages.Env) {
	if w := p.wanted; w != nil && len(p.reg.list) > 0 {
		p.wanted = nil
		if p.reg.index(w.harness) >= 0 {
			p.current, p.detail = w.harness, true
			switch w.part {
			case "":
			case "models":
				p.picker.show(w.harness, nil)
				widgets.Rise(&p.picker.dialog)
			default:
				p.work.goTo = w.part
			}
		}
	}
	if p.reg.index(p.current) >= 0 {
		return
	}
	p.current = ""
	if p.reg.index(p.reg.chosen) >= 0 {
		p.current = p.reg.chosen
	} else if len(p.reg.list) > 0 {
		p.current = p.reg.list[0].ID
	}
}

// Layout draws the list and the work pane side by side, or one of them in
// a window too narrow for both.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	p.reg.sync(env.Snap)
	if p.drawn.IsZero() || gtx.Now.Sub(p.drawn) > stale {
		p.reload(env.Conn)
	}
	p.drawn = gtx.Now
	p.settle(env)
	// browser use is read only while its pane is on screen
	if p.showBrowser && p.detailVisible() && (!p.browser.loaded && !p.browser.reading || gtx.Now.Sub(p.browser.read) > stale) {
		p.browser.read = gtx.Now
		p.readBrowser(env.Conn)
	}

	size := gtx.Constraints.Max
	left, width := widgets.Column(gtx, size.X, 0)
	env.Dialog(func(gtx layout.Context) layout.Dimensions { return p.layoutAdd(gtx, env) })
	env.Dialog(func(gtx layout.Context) layout.Dimensions { return p.layoutPicker(gtx, env) })

	if len(p.reg.list) == 0 {
		return p.layoutEmpty(gtx, env)
	}
	listWidth := gtx.Dp(300)
	between := gtx.Dp(th.Sp.S5)
	p.wide = width >= listWidth+between+gtx.Dp(440)
	if !p.wide {
		// one pane at a time: the work pane takes the list's place and offers the way back
		if p.detail {
			return at(gtx, image.Pt(left, 0), image.Pt(width, size.Y), func(gtx layout.Context) layout.Dimensions {
				return p.layoutWork(gtx, env, true)
			})
		}
		return at(gtx, image.Pt(left, 0), image.Pt(width, size.Y), func(gtx layout.Context) layout.Dimensions {
			return p.layoutList(gtx, env)
		})
	}
	at(gtx, image.Pt(left, 0), image.Pt(listWidth, size.Y), func(gtx layout.Context) layout.Dimensions {
		return p.layoutList(gtx, env)
	})
	rule := left + listWidth + between/2
	fill(gtx, image.Rect(rule, gtx.Dp(th.Sp.S4), rule+max(1, gtx.Dp(1)), size.Y-gtx.Dp(th.Sp.S4)), th.R.Line())
	workLeft := left + listWidth + between
	at(gtx, image.Pt(workLeft, 0), image.Pt(left+width-workLeft, size.Y), func(gtx layout.Context) layout.Dimensions {
		return p.layoutWork(gtx, env, false)
	})
	return layout.Dimensions{Size: size}
}

// layoutEmpty is the page with nothing registered: what a harness is for
// and the one thing to do.
func (p *Page) layoutEmpty(gtx layout.Context, env *pages.Env) layout.Dimensions {
	if p.empty.Clicked(gtx) {
		p.add.show(&p.empty.Clickable)
		widgets.Rise(&p.add.dialog)
	}
	p.empty.Kind, p.empty.Icon, p.empty.Label = kit.PlaqueGold, iconAdd, i18n.T("Add a harness")
	return kit.Empty{
		Icon: icon, Title: i18n.T("No harness is registered"),
		Body:    i18n.T("A harness is the coding agent that answers Oni's asks. Add the one you use and connect it."),
		Actions: []*kit.Plaque{&p.empty},
	}.Layout(gtx, env.Th)
}
