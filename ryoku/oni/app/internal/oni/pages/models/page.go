// Package models is the page of the Gate: its switch and endpoint, the
// providers and their keys, every model, the routes, the clients that may
// use it and the token savers.
package models

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

var (
	icon         = kit.Icon(symbols.Neurology)
	iconCopy     = kit.Icon(symbols.ContentCopy)
	iconEdit     = kit.Icon(symbols.Edit)
	iconBack     = kit.Icon(symbols.ArrowBack)
	iconAdd      = kit.Icon(symbols.Add)
	iconClose    = kit.Icon(symbols.Close)
	iconDelete   = kit.Icon(symbols.Delete)
	iconStar     = kit.Icon(symbols.Star)
	iconStarFill = kit.Icon(symbols.StarFill)
	iconDrag     = kit.Icon(symbols.DragIndicator)
	iconKey      = kit.Icon(symbols.Key)
	iconLock     = kit.Icon(symbols.Lock)
	iconRefresh  = kit.Icon(symbols.Refresh)
	iconLink     = kit.Icon(symbols.Link)
	iconRoute    = kit.Icon(symbols.ForkRight)
	iconClient   = kit.Icon(symbols.DeviceHub)
	iconProvider = kit.Icon(symbols.Storage)
	iconComputer = kit.Icon(symbols.Computer)
	iconSignIn   = kit.Icon(symbols.VerifiedUser)
	iconTune     = kit.Icon(symbols.Tune)
	iconVision   = kit.Icon(symbols.Visibility)
	iconTools    = kit.Icon(symbols.Terminal)
	iconCheck    = kit.Icon(symbols.Check)
	iconNext     = kit.Icon(symbols.ChevronRight)
	iconLinkOut  = kit.Icon(symbols.Link)
)

// The tabs, in the order they stand.
const (
	tabProviders = iota
	tabModels
	tabRoutes
	tabClients
	tabSavers
)

// tabIDs are the tabs' names in a route.
var tabIDs = []string{"providers", "models", "routes", "clients", "savers"}

// Page is the models page.
type Page struct {
	tab  int
	tabs kit.Tabs
	rise anim.Rise
	data data
	head head

	providers providersTab
	catalogue catalogueTab
	routes    routesTab
	clients   clientsTab
	savers    saversTab
}

// New makes the page.
func New() *Page { return &Page{} }

func (*Page) ID() string         { return pages.Models }
func (*Page) Title() string      { return i18n.T("Models") }
func (*Page) Icon() *widget.Icon { return icon }

// Route opens a tab and, inside it, a row or a dialog: "routes/fast",
// "providers/add", "providers/anthropic/key", "clients/new". The page
// itself keeps the tab it is on.
func (p *Page) Route(sub string) {
	if sub == "" {
		return
	}
	name, rest, _ := strings.Cut(sub, "/")
	tab := slices.Index(tabIDs, name)
	if tab < 0 {
		return
	}
	p.tab = tab
	switch tab {
	case tabProviders:
		p.providers.open(rest)
	case tabRoutes:
		p.routes.open(rest)
	case tabClients:
		p.clients.open(rest)
	}
}

// Layout draws the head strip, the tabs and the tab that is open.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	p.data.follow(env.Snap)
	p.shortcuts(gtx)

	x, width := widgets.Column(gtx, size.X, 0)
	y := gtx.Dp(th.Sp.S3)
	headGtx := gtx
	headGtx.Constraints = layout.Constraints{Max: image.Pt(width, size.Y)}
	y += offsetBy(headGtx, image.Pt(x, y), func(gtx layout.Context) layout.Dimensions { return p.head.Layout(gtx, env) }).Size.Y
	y += gtx.Dp(th.Sp.S2)

	tabsHeight := gtx.Dp(tokens.SizeTabsHeight)
	hair(gtx, th, image.Rect(x, y+tabsHeight-px(gtx), x+width, y+tabsHeight))
	p.tabs.Labels = []string{i18n.T("Providers"), i18n.T("Models"), i18n.T("Routing"), i18n.T("Clients"), i18n.T("Savers")}
	p.tabs.Selected = p.tab
	tabsGtx := gtx
	tabsGtx.Constraints = layout.Constraints{Max: image.Pt(width, tabsHeight)}
	tabsDims := offsetBy(tabsGtx, image.Pt(x, y), func(gtx layout.Context) layout.Dimensions { return p.tabs.Layout(gtx, th) })
	if tab, ok := p.tabs.Changed(); ok {
		p.tab = tab
		p.rise.Start(gtx)
		// a tab is read again as it is opened: a provider may have started resting, or been
		// refused, without anything in the Gate's summary moving
		p.data.providers.stale, p.data.routes.stale, p.data.clients.stale = true, true, true
	}
	if action := p.action(env); action != nil {
		free := gtx
		free.Constraints = layout.Constraints{Max: image.Pt(max(0, width-tabsDims.Size.X-gtx.Dp(th.Sp.S3)), tabsHeight)}
		call, dims := rec(free, action)
		at(gtx, image.Pt(x+width-dims.Size.X, y+(tabsHeight-px(gtx)-dims.Size.Y)/2), call)
	}
	y += tabsHeight + gtx.Dp(th.Sp.S3)

	body := image.Rect(x, y, x+width, size.Y)
	opacity, shift := p.rise.Value(gtx)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	move := op.Offset(image.Pt(int(shift+.5), 0)).Push(gtx.Ops)
	sized(gtx, body, func(gtx layout.Context) layout.Dimensions {
		switch p.tab {
		case tabModels:
			return p.catalogue.Layout(gtx, env, &p.data)
		case tabRoutes:
			return p.routes.Layout(gtx, env, &p.data)
		case tabClients:
			return p.clients.Layout(gtx, env, &p.data)
		case tabSavers:
			return p.savers.Layout(gtx, env)
		}
		return p.providers.Layout(gtx, env, &p.data)
	})
	move.Pop()
	fade.Pop()
	return layout.Dimensions{Size: size}
}

// action is the one thing the open tab adds, set at the end of the tab row
// beside the list it adds to. The three that open a dialog are drawn as the
// dialog's origin.
func (p *Page) action(env *pages.Env) layout.Widget {
	th := env.Th
	switch p.tab {
	case tabProviders:
		p.providers.action()
		return func(gtx layout.Context) layout.Dimensions { return p.providers.add.Layout(gtx, th) }
	case tabModels:
		action := p.catalogue.action()
		return func(gtx layout.Context) layout.Dimensions { return action.Layout(gtx, th) }
	case tabRoutes:
		p.routes.action()
		return func(gtx layout.Context) layout.Dimensions { return p.routes.add.Layout(gtx, th) }
	case tabClients:
		p.clients.action()
		return func(gtx layout.Context) layout.Dimensions { return p.clients.add.Layout(gtx, th) }
	}
	return nil
}

// shortcuts hears Ctrl F wherever the keyboard is and hands it to the open
// tab's search field.
func (p *Page) shortcuts(gtx layout.Context) {
	for {
		event, ok := gtx.Event(key.Filter{Name: "F", Required: key.ModShortcut})
		if !ok {
			return
		}
		if pressed, ok := event.(key.Event); !ok || pressed.State != key.Press {
			continue
		}
		switch p.tab {
		case tabProviders:
			p.providers.search.Focus(gtx)
		case tabModels:
			p.catalogue.search.Focus(gtx)
		case tabRoutes:
			p.routes.finder.search.Focus(gtx)
		}
	}
}
