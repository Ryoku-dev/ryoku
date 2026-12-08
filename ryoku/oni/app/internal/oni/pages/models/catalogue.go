package models

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// modelPage is how many models one read of the list brings.
const modelPage = 100

// chip is a filter that is on or off by itself, where the kit's filters
// choose one of several.
type chip struct {
	click       kit.Click
	on          bool
	fill, hover anim.Tween
	focus       anim.Tween
}

func (c *chip) Layout(gtx layout.Context, th *theme.Theme, label string) layout.Dimensions {
	if c.click.Clicked(gtx) {
		c.on = !c.on
	}
	height := gtx.Dp(tokens.SizeFilterHeight)
	cut := gtx.Dp(th.Cut.Small)
	gtx.Constraints.Min = image.Point{}
	dims := c.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(c.on).Add(gtx.Ops)
		c.fill.Duration, c.fill.Ease = th.Motion.Select, anim.EaseChisel
		target := float32(0)
		if c.on {
			target = 1
		}
		c.fill.Set(gtx, target)
		filled := c.fill.Value(gtx)
		ink := palette.Mix(th.R.Fg2, th.R.OnSel, filled)
		text, textDims := rec(gtx, kit.RawText(th, th.T.Label, ink, label))
		size := image.Pt(textDims.Size.X+2*gtx.Dp(tokens.SizeFilterInset), height)
		bounds := image.Rectangle{Max: size}
		if hover := ease(gtx, th, &c.hover, c.click.Hovered() && !c.on); hover > 0 {
			kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Field, hover))
		}
		if filled > 0 {
			kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Sel, filled))
		} else {
			kit.Stroke(gtx, th, bounds, cut, px(gtx), th.R.Line())
		}
		at(gtx, image.Pt((size.X-textDims.Size.X)/2, (size.Y-textDims.Size.Y)/2), text)
		return layout.Dimensions{Size: size}
	})
	c.focus.Duration, c.focus.Ease = th.Motion.FocusIn, anim.EaseChisel
	focused := float32(0)
	if gtx.Focused(&c.click.Clickable) {
		focused = 1
	}
	c.focus.Set(gtx, focused)
	kit.FocusRingAlpha(gtx, th, image.Rectangle{Max: dims.Size}, cut, c.focus.Value(gtx))
	return dims
}

// abilities are the chips of the model list and the word the daemon knows
// each by. The first three are the classes, of which one at most is on.
var abilities = []string{wire.ClassLight, wire.ClassStandard, wire.ClassStrong, "tools", "vision", "local", "free", "favourite"}

// classChips is how many of the chips are classes.
const classChips = 3

func abilityLabels() []string {
	return []string{i18n.T("Light"), i18n.T("Standard"), i18n.T("Strong"), i18n.T("Tools"), i18n.T("Vision"), i18n.T("Local"), i18n.T("Free"), i18n.T("Favourites")}
}

// classWord is a class as the page says it.
func classWord(class string) string {
	switch class {
	case wire.ClassLight:
		return i18n.T("Light")
	case wire.ClassStrong:
		return i18n.T("Strong")
	}
	return i18n.T("Standard")
}

// starState is what one model row keeps: its favourite star, its class
// button and its tools test.
type starState struct {
	plaque  kit.IconPlaque
	pending bool

	class   widgets.Opener
	test    kit.Plaque
	testing bool
	tested  *wire.GateToolsTestResult
	testErr string
}

// catalogueTab is the Models tab: every model the Gate knows, read a page
// at a time as the list is scrolled.
type catalogueTab struct {
	search  kit.Search
	chips   [8]chip
	setting modelDialog
	refresh kit.Plaque
	asking  bool
	lock    lockBanner
	retry   kit.Plaque
	list    widgets.List
	rail    kit.ScrollRail

	// sig names the search the rows on screen answer; want the one typed
	sig, want string
	seen      string
	gen       int
	known     bool
	total     int
	pages     map[int][]wire.Model
	asked     map[int]bool
	err       string

	stars   map[string]*starState
	rowErr  map[string]string
	visible []int
	shown   widgets.Rolling
}

func (t *catalogueTab) action() *kit.Plaque {
	t.refresh.Kind, t.refresh.Small, t.refresh.Icon, t.refresh.Label, t.refresh.Busy = kit.PlaqueTonal, true, iconRefresh, i18n.T("Read the lists again"), t.asking
	return &t.refresh
}

func (t *catalogueTab) args() wire.GateModelsArgs {
	args := wire.GateModelsArgs{Query: strings.TrimSpace(t.search.Text()), Abilities: []string{}, Limit: modelPage}
	for index := range t.chips {
		if t.chips[index].on {
			args.Abilities = append(args.Abilities, abilities[index])
		}
	}
	return args
}

// ask reads one page of the search that is typed now. A page that answers
// a search the reader has since changed is dropped.
func (t *catalogueTab) ask(env *pages.Env, page int, refresh bool) {
	args := t.args()
	args.Offset, args.Refresh = page*modelPage, refresh
	sig := args.Query + "|" + strings.Join(args.Abilities, ",")
	gen := t.gen
	env.Conn.GateModels(args, func(result wire.GateModelsResult, err error) {
		if gen != t.gen {
			return
		}
		t.asking = false
		if err != nil {
			t.err = sentence(err)
			delete(t.asked, page)
			return
		}
		if sig != t.sig {
			// the first page of a new search replaces the rows of the old one in one step
			t.sig, t.pages, t.asked = sig, map[int][]wire.Model{}, map[int]bool{page: true}
			t.list.Position = layout.Position{BeforeEnd: true}
			t.stars, t.rowErr = map[string]*starState{}, map[string]string{}
		}
		t.pages[page], t.total, t.known, t.err = result.Models, result.Total, true, ""
	})
}

func (t *catalogueTab) model(index int) (wire.Model, bool) {
	page := t.pages[index/modelPage]
	if at := index % modelPage; at < len(page) {
		return page[at], true
	}
	return wire.Model{}, false
}

func (t *catalogueTab) star(id string) *starState {
	if t.stars[id] == nil {
		if len(t.stars) > 600 {
			t.stars = map[string]*starState{}
		}
		t.stars[id] = &starState{}
	}
	return t.stars[id]
}

// favour flips a model's favourite mark at once and takes it back if the
// daemon refuses.
func (t *catalogueTab) favour(env *pages.Env, index int) {
	m, ok := t.model(index)
	state := t.star(m.ID)
	if !ok || state.pending {
		return
	}
	set := func(on bool) {
		if page := t.pages[index/modelPage]; index%modelPage < len(page) && page[index%modelPage].ID == m.ID {
			page[index%modelPage].Favourite = on
		}
	}
	on := !m.Favourite
	set(on)
	state.pending = true
	delete(t.rowErr, m.ID)
	gen := t.gen
	env.Conn.GateModelFavourite(m.ID, on, func(err error) {
		state.pending = false
		if err != nil && gen == t.gen {
			set(!on)
			t.rowErr[m.ID] = sentence(err)
		}
	})
}

func (t *catalogueTab) Layout(gtx layout.Context, env *pages.Env, d *data) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	d.wantProviders(env.Conn)
	if t.pages == nil {
		t.pages, t.asked, t.stars, t.rowErr = map[int][]wire.Model{}, map[int]bool{}, map[string]*starState{}, map[string]string{}
		t.sig = "unread"
	}
	args := t.args()
	want := args.Query + "|" + strings.Join(args.Abilities, ",")
	pressed := t.refresh.Clicked(gtx)
	if want != t.want || d.seen != t.seen || pressed {
		if want == t.want {
			// the same search read again: its rows may have changed under it
			t.sig = "unread"
		}
		t.want, t.seen = want, d.seen
		t.gen++
		t.asked = map[int]bool{}
		t.asking = pressed
		t.ask(env, 0, pressed)
	}

	// the arrows walk the stars of the rows that were on screen
	for _, index := range t.visible {
		m, ok := t.model(index)
		if !ok {
			continue
		}
		state := t.star(m.ID)
		if state.plaque.Clicked(gtx) {
			t.favour(env, index)
		}
		if state.class.Clicked(gtx) {
			t.setting.open(gtx, m, &state.class.Clickable, state.class.Anchor())
		}
		if state.test.Clicked(gtx) && !state.testing {
			t.testTools(env, m.ID, state)
		}
		for {
			tag := &state.plaque.Clickable
			event, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow})
			if !ok {
				break
			}
			pressed, ok := event.(key.Event)
			if !ok || pressed.State != key.Press {
				continue
			}
			next := index + 1
			if pressed.Name == key.NameUpArrow {
				next = index - 1
			}
			if other, ok := t.model(next); ok && next >= 0 {
				gtx.Execute(key.FocusCmd{Tag: &t.star(other.ID).plaque.Clickable})
				position := &t.list.Position
				if next <= position.First {
					position.First, position.Offset = next, 0
				} else if position.Count > 2 && next >= position.First+position.Count-1 {
					position.First, position.Offset = next-position.Count+2, 0
				}
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}

	if saved, ok := t.setting.saved(); ok {
		t.replace(saved)
	}
	t.setting.Layout(gtx, env)
	y := t.filters(gtx, th)
	if env.Snap.Gate.KuraLocked {
		banner := gtx
		banner.Constraints = layout.Constraints{Max: size}
		y += offsetBy(banner, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			return t.lock.Layout(gtx, env, i18n.T("Kura is locked, so models that need a key cannot answer until it is unlocked."))
		}).Size.Y + gtx.Dp(th.Sp.S2)
	}
	sized(gtx, image.Rect(0, y, size.X, size.Y), func(gtx layout.Context) layout.Dimensions { return t.table(gtx, env, d) })
	return layout.Dimensions{Size: size}
}

// filters draws the search field and the chips, on one line when the pane
// is wide enough for both, and returns the height they took.
func (t *catalogueTab) filters(gtx layout.Context, th *theme.Theme) int {
	width := gtx.Constraints.Max.X
	t.search.Placeholder, t.search.Hint = i18n.T("Find a model by name or id"), "Ctrl F"
	labels := abilityLabels()
	before := [classChips]bool{}
	for index := range classChips {
		before[index] = t.chips[index].on
	}
	defer func() {
		// a second class turned on takes the place of the first
		for index := range classChips {
			if t.chips[index].on && !before[index] {
				for other := range classChips {
					t.chips[other].on = other == index
				}
			}
		}
	}()
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
	chips, chipsDims := rec(free, func(gtx layout.Context) layout.Dimensions {
		x := 0
		height := 0
		for index := range t.chips {
			dims := offsetBy(gtx, image.Pt(x, 0), func(gtx layout.Context) layout.Dimensions { return t.chips[index].Layout(gtx, th, labels[index]) })
			x += dims.Size.X + gtx.Dp(tokens.SizeFilterGap)
			height = max(height, dims.Size.Y)
		}
		return layout.Dimensions{Size: image.Pt(max(0, x-gtx.Dp(tokens.SizeFilterGap)), height)}
	})
	gap := gtx.Dp(th.Sp.S3)
	searchHeight := gtx.Dp(tokens.SizeSearchHeight)
	if room := width - chipsDims.Size.X - gap; room >= gtx.Dp(240) {
		sized(gtx, image.Rect(0, 0, min(room, gtx.Dp(400)), searchHeight), func(gtx layout.Context) layout.Dimensions { return t.search.Layout(gtx, th) })
		at(gtx, image.Pt(width-chipsDims.Size.X, (searchHeight-chipsDims.Size.Y)/2), chips)
		return searchHeight + gtx.Dp(th.Sp.S2)
	}
	sized(gtx, image.Rect(0, 0, width, searchHeight), func(gtx layout.Context) layout.Dimensions { return t.search.Layout(gtx, th) })
	top := searchHeight + gtx.Dp(th.Sp.S2)
	area := gtx
	area.Constraints = layout.Constraints{Max: image.Pt(width, chipsDims.Size.Y)}
	// too many chips for a narrow pane are cut at its edge, never drawn over it
	sized(area, image.Rect(0, top, width, top+chipsDims.Size.Y), func(gtx layout.Context) layout.Dimensions {
		chips.Add(gtx.Ops)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	return top + chipsDims.Size.Y + gtx.Dp(th.Sp.S2)
}

// columns are where a model row sets its figures, from the right edge in.
type columns struct {
	wide                                   bool
	name, context, class, tools, tier, end int
	// toolsEnd is where the tools cell, its Test button last, ends
	toolsEnd int
}

func modelColumns(gtx layout.Context, width int) columns {
	pad := gtx.Dp(13)
	c := columns{wide: width >= gtx.Dp(760), name: gtx.Dp(44), end: width - pad}
	c.toolsEnd = c.end
	if !c.wide {
		c.tools = c.end - gtx.Dp(230)
		c.class = c.tools - gtx.Dp(96)
		return c
	}
	c.tier = c.end - gtx.Dp(52)
	c.toolsEnd = c.tier - gtx.Dp(16)
	c.tools = c.toolsEnd - gtx.Dp(250)
	c.class = c.tools - gtx.Dp(100)
	c.context = c.class - gtx.Dp(76)
	return c
}

func (t *catalogueTab) table(gtx layout.Context, env *pages.Env, d *data) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	cols := modelColumns(gtx, size.X)
	head := gtx.Dp(28)
	label := func(x int, text string) {
		call, dims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, text) })
		at(gtx, image.Pt(x, (head-dims.Size.Y)/2), call)
	}
	// the first column's head is the count itself: how many models, or how many match
	if t.known {
		t.shown.Value, t.shown.Style, t.shown.Ink, t.shown.Format = float64(t.total), th.T.MonoSm, th.R.Fg2, func(v float64) string { return count(int64(v + .5)) }
		words := i18n.T("Models")
		if strings.TrimSuffix(t.sig, "|") != "" {
			words = i18n.T("Match")
		}
		number, numberDims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return t.shown.Layout(gtx, th) })
		at(gtx, image.Pt(cols.name, (head-numberDims.Size.Y)/2), number)
		label(cols.name+numberDims.Size.X+gtx.Dp(6), words)
		named(gtx, image.Rect(0, 0, size.X, head), i18n.T("Models shown"), count(int64(t.total)))
	} else {
		label(cols.name, i18n.T("Models"))
	}
	label(cols.class, i18n.T("Class"))
	label(cols.tools, i18n.T("Tools"))
	if cols.wide {
		label(cols.context, i18n.T("Context"))
		label(cols.tier, i18n.T("Tier"))
	}
	hair(gtx, th, image.Rect(0, head-px(gtx), size.X, head))

	body := image.Rect(0, head, size.X, size.Y)
	switch {
	case !t.known && t.err != "":
		return sized(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return offsetBy(gtx, image.Pt(0, gtx.Dp(th.Sp.S3)), func(gtx layout.Context) layout.Dimensions {
				return loadingPane(gtx, th, t.err, &t.retry, func() { t.err, t.want = "", "again" })
			})
		})
	case !t.known:
		return sized(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return kit.Skeleton{Active: true, Rows: max(1, min(8, gtx.Constraints.Max.Y/gtx.Dp(60)))}.Layout(gtx, th)
		})
	case t.total == 0:
		return sized(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return widgets.Empty{Icon: icon, Title: i18n.T("No model matches"), Body: i18n.T("Clear a filter or shorten the search. Models of a provider that is off are listed too.")}.Layout(gtx, th)
		})
	}
	lockedKey := map[string]bool{}
	if env.Snap.Gate.KuraLocked {
		for _, p := range d.providers.items {
			lockedKey[p.ID] = p.KeyState == keyLocked
		}
	}
	t.visible = t.visible[:0]
	t.list.Axis = layout.Vertical
	sized(gtx, body, func(gtx layout.Context) layout.Dimensions {
		t.list.Layout(gtx, t.total, func(gtx layout.Context, index int) layout.Dimensions {
			m, ok := t.model(index)
			if !ok {
				if page := index / modelPage; !t.asked[page] {
					t.asked[page] = true
					t.ask(env, page, false)
				}
				return placeholderRow(gtx, th)
			}
			t.visible = append(t.visible, index)
			// the banner over the list already says why a locked key keeps a model from answering
			reason := m.Reason
			if lockedKey[m.Provider] {
				reason = ""
			}
			return t.row(gtx, th, env.Now(), cols, m, reason)
		})
		t.rail.Layout(gtx, th, &t.list.List, t.total)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	return layout.Dimensions{Size: size}
}

func placeholderRow(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	height := gtx.Dp(48)
	width := gtx.Constraints.Max.X
	bar := gtx.Dp(tokens.SizeSkeletonBarHeight)
	kit.Fill(gtx, th, image.Rect(gtx.Dp(44), (height-bar)/2, gtx.Dp(44)+width/4, (height+bar)/2), 0, th.R.Stone3)
	hair(gtx, th, image.Rect(0, height-px(gtx), width, height))
	return layout.Dimensions{Size: image.Pt(width, height)}
}

func contextWords(n int) string {
	if n <= 0 {
		return ""
	}
	return widgets.Compact(float64(n))
}

func (t *catalogueTab) row(gtx layout.Context, th *theme.Theme, now time.Time, cols columns, m wire.Model, reason string) layout.Dimensions {
	width := gtx.Constraints.Max.X
	state := t.star(m.ID)
	nameInk, quiet := th.R.Fg, th.R.Fg2
	if !m.Available {
		nameInk = th.R.Fg2
	}
	end := cols.context
	if !cols.wide {
		end = cols.class
	}
	room := gtx
	room.Constraints = layout.Constraints{Max: image.Pt(max(0, end-cols.name-gtx.Dp(13)), gtx.Constraints.Max.Y)}
	block, blockDims := rec(room, func(gtx layout.Context) layout.Dimensions {
		return column(gtx, 2,
			func(gtx layout.Context) layout.Dimensions {
				name, nameDims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, nameInk, m.Name) })
				at(gtx, image.Point{}, name)
				if m.Params != "" {
					params := gtx
					params.Constraints.Max.X = max(0, gtx.Constraints.Max.X-nameDims.Size.X-gtx.Dp(8))
					call, dims := rec(params, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, quiet, m.Params) })
					at(gtx, image.Pt(nameDims.Size.X+gtx.Dp(8), nameDims.Size.Y-dims.Size.Y), call)
				}
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, nameDims.Size.Y)}
			},
			func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, quiet, modelFacts(m)) },
			func(gtx layout.Context) layout.Dimensions {
				if reason == "" {
					return layout.Dimensions{}
				}
				return wrap(gtx, th, th.T.Caption, quiet, reason)
			},
			func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, t.rowErr[m.ID]) },
		)
	})
	pad := gtx.Dp(8)
	height := max(gtx.Dp(48), blockDims.Size.Y+2*pad)
	at(gtx, image.Pt(cols.name, pad), block)
	first := gtx.Dp(48)

	state.plaque.Kind, state.plaque.Small, state.plaque.Icon = kit.PlaqueQuiet, true, iconStar
	state.plaque.Description = i18n.Tf("Make %s a favourite", m.Name)
	if m.Favourite {
		state.plaque.Icon, state.plaque.Description = iconStarFill, i18n.Tf("Take %s off the favourites", m.Name)
	}
	free := gtx
	free.Constraints.Min = image.Point{}
	star, starDims := rec(free, func(gtx layout.Context) layout.Dimensions { return state.plaque.Layout(gtx, th) })
	at(gtx, image.Pt(gtx.Dp(4), (first-starDims.Size.Y)/2), star)

	figure := func(x int, text string) {
		if text == "" {
			return
		}
		call, dims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, quiet, text) })
		at(gtx, image.Pt(x, (first-dims.Size.Y)/2), call)
	}
	if cols.wide {
		figure(cols.context, contextWords(m.Context))
		figure(cols.tier, m.Tier)
	}
	state.class.Kind, state.class.Small, state.class.Label = kit.PlaqueTonal, true, classWord(m.Class)
	classCall, classDims := rec(free, func(gtx layout.Context) layout.Dimensions { return state.class.Layout(gtx, th) })
	at(gtx, image.Pt(cols.class, (first-classDims.Size.Y)/2), classCall)

	state.test.Kind, state.test.Small, state.test.Label, state.test.Busy = kit.PlaqueQuiet, true, i18n.T("Test"), state.testing
	testCall, testDims := rec(free, func(gtx layout.Context) layout.Dimensions { return state.test.Layout(gtx, th) })
	toolsRoom := gtx
	toolsRoom.Constraints = layout.Constraints{Max: image.Pt(max(0, cols.toolsEnd-cols.tools-testDims.Size.X-gtx.Dp(8)), gtx.Constraints.Max.Y)}
	words, ink := toolsWords(m, state, now), quiet
	if state.testErr != "" {
		ink = th.R.Stone(palette.Attention)
	}
	toolsCall, toolsDims := rec(toolsRoom, func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Caption, ink, words) })
	at(gtx, image.Pt(cols.tools, (first-toolsDims.Size.Y)/2), toolsCall)
	named(gtx, image.Rect(cols.tools, 0, cols.tools+toolsDims.Size.X, first), i18n.Tf("Tools of %s", m.Name), words)
	at(gtx, image.Pt(cols.toolsEnd-testDims.Size.X, (first-testDims.Size.Y)/2), testCall)
	hair(gtx, th, image.Rect(0, height-px(gtx), width, height))
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// modelFacts is a model's id and what it can do beside tools.
func modelFacts(m wire.Model) string {
	facts := m.ID
	if m.Vision {
		facts += " · " + i18n.T("vision")
	}
	if m.Reasoning {
		facts += " · " + i18n.T("reasoning")
	}
	return facts
}

// classByWords says what decided a model's class.
func classByWords(by string) string {
	switch by {
	case "setting":
		return i18n.T("set by you")
	case "size":
		return i18n.T("by its size")
	case "listing":
		return i18n.T("by its listing")
	case "name":
		return i18n.T("by its name")
	}
	return i18n.T("standard as nothing said otherwise")
}

// toolsWords says whether a model calls tools and who said so, or how the
// test the reader ran came out.
func toolsWords(m wire.Model, state *starState, now time.Time) string {
	switch r := state.tested; {
	case state.testErr != "":
		return state.testErr
	case r != nil && r.Error != "":
		return r.Error
	case r != nil && r.Tools:
		return i18n.Tf("Called the tool in %s ms", count(int64(r.Ms)))
	case r != nil:
		return i18n.Tf("Did not call the tool (%s ms)", count(int64(r.Ms)))
	case !m.ToolsKnown:
		return i18n.T("Not known yet")
	}
	by := map[string]string{
		"setting": i18n.T("set by you"), "listing": i18n.T("its listing says"), "server": i18n.T("its server says"),
		"test": i18n.Tf("tested %s", clock(m.ToolsTested, now)),
	}[m.ToolsBy]
	if m.Tools {
		return i18n.Tf("Calls tools, %s", by)
	}
	return i18n.Tf("No tools, %s", by)
}

// testTools sends one request with a dummy tool to the model.
func (t *catalogueTab) testTools(env *pages.Env, id string, state *starState) {
	state.testing, state.tested, state.testErr = true, nil, ""
	gen := t.gen
	env.Conn.GateModelTestTools(id, func(result wire.GateToolsTestResult, err error) {
		state.testing = false
		if err != nil {
			state.testErr = sentence(err)
			return
		}
		state.tested = &result
		if gen == t.gen && result.Tested {
			// the list is read again so the model shows what it now says of tools
			t.want = "again"
		}
	})
}

// replace puts a model the daemon answered with in place of its row.
func (t *catalogueTab) replace(m wire.Model) {
	for _, page := range t.pages {
		for index := range page {
			if page[index].ID == m.ID {
				favourite := page[index].Favourite
				page[index] = m
				page[index].Favourite = favourite
			}
		}
	}
}

// modelDialog sets a model's class and whether it calls tools.
type modelDialog struct {
	dialog kit.Dialog
	model  wire.Model
	class  kit.Segmented
	tools  kit.Segmented
	cancel kit.Plaque
	save   kit.Plaque
	busy   bool
	err    string
	done   *wire.Model
}

var (
	classSettings = []string{"", wire.ClassLight, wire.ClassStandard, wire.ClassStrong}
	toolsSettings = []string{"", "yes", "no"}
)

func (m *modelDialog) open(gtx layout.Context, model wire.Model, opener any, from *widgets.Anchor) {
	m.model, m.err, m.busy = model, "", false
	m.class.Selected, m.tools.Selected = 0, 0
	if model.ClassBy == "setting" {
		m.class.Selected = max(0, slices.Index(classSettings, model.Class))
	}
	if model.ToolsBy == "setting" {
		m.tools.Selected = 2
		if model.Tools {
			m.tools.Selected = 1
		}
	}
	m.dialog.Open, m.dialog.Opener = true, opener
	widgets.Grow(gtx, &m.dialog, from)
	gtx.Execute(layoutAgain)
}

// saved reports once the model a save answered with.
func (m *modelDialog) saved() (wire.Model, bool) {
	if m.done == nil {
		return wire.Model{}, false
	}
	done := *m.done
	m.done = nil
	return done, true
}

func (m *modelDialog) Layout(gtx layout.Context, env *pages.Env) {
	th := env.Th
	if m.cancel.Clicked(gtx) {
		m.dialog.Dismiss(gtx)
	}
	if m.save.Clicked(gtx) && m.dialog.Open && !m.busy {
		m.busy, m.err = true, ""
		args := wire.GateModelSetArgs{ID: m.model.ID, Class: classSettings[m.class.Selected], Tools: toolsSettings[m.tools.Selected]}
		conn.Call(env.Conn, wire.OpGateModelSet, args, func(saved wire.Model, err error) {
			m.busy = false
			if err != nil {
				m.err = sentence(err)
				return
			}
			m.done, m.dialog.Open = &saved, false
		})
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		m.class.Labels = []string{i18n.T("Automatic"), i18n.T("Light"), i18n.T("Standard"), i18n.T("Strong")}
		m.tools.Labels = []string{i18n.T("Automatic"), i18n.T("Yes"), i18n.T("No")}
		m.cancel.Kind, m.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		m.save.Kind, m.save.Label, m.save.Busy = kit.PlaqueGold, i18n.T("Save"), m.busy
		automatic := i18n.Tf("Automatic is %s, %s.", strings.ToLower(classWord(m.model.Class)), classByWords(m.model.ClassBy))
		if m.model.ClassBy == "setting" {
			automatic = i18n.T("Automatic lets Oni judge the class by the model's size, listing or name.")
		}
		return m.dialog.Layout(gtx, th, m.model.Name,
			func(gtx layout.Context) layout.Dimensions {
				return dialogBody(gtx, th,
					func(gtx layout.Context) layout.Dimensions {
						return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Routing sends a request to a model of the class it needs: light for small chores, strong for hard work."))
					},
					func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, i18n.T("Class")) },
					func(gtx layout.Context) layout.Dimensions { return m.class.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Caption, th.R.Fg2, automatic) },
					func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, i18n.T("Calls tools")) },
					func(gtx layout.Context) layout.Dimensions { return m.tools.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, m.err) },
				)
			},
			func(gtx layout.Context) layout.Dimensions { return m.cancel.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &m.save) },
		)
	})
}
