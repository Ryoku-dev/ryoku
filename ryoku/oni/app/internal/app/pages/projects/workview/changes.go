package workview

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/diffview"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// Source is what the Changes panel compares the checkout with.
type Source int

const (
	// Uncommitted is the checkout's files against its last commit.
	Uncommitted Source = iota
	// AgainstBase is everything since the checkout left its base branch,
	// committed or not.
	AgainstBase
)

// ChangesOptions shape one frame of the panel.
type ChangesOptions struct {
	// Stacked puts the file list above the diff, for a narrow panel; the
	// list folds away with its header's chevron.
	Stacked bool
	// Bar draws the source picker and refresh above the files; a host that
	// has a bar of its own places SourceControl and RefreshControl there.
	Bar bool
	// Footer closes the file list with the way to commit: a terminal.
	Footer bool
	// Base is the branch AgainstBase compares with, usually the main
	// checkout's; empty offers Uncommitted alone.
	Base string
	// SendComments adds the footer's button that sends the review comments
	// of the checkout to the host's chat, read with TakeSend. A host with no
	// chat leaves it off and shows the comments only.
	SendComments bool
}

// list column width beside the diff, and the height of one file row
const (
	filesWidth = 268
	fileRow    = 30
	barHeight  = 44
	headHeight = 32
)

// Changes is a checkout's changed files and the diff of the one picked. The
// zero value is ready; it reads when its checkout, source or base changes,
// and when Shown says it came into view.
type Changes struct {
	path, base string
	source     Source
	stale      bool
	gen        int

	loading bool
	status  protocol.GitStatusResult
	read    bool
	err     string

	selected    string
	diff        protocol.DiffResult
	diffFor     string
	diffLoading bool
	diffErr     string

	files    look.Scroller
	rows     map[string]*fileRowState
	view     diffview.View
	sourceIn look.Select
	refresh  kit.IconPlaque
	terminal kit.IconPlaque
	openTerm kit.Plaque
	send     kit.Plaque
	sent     bool
	fold     kit.Click
	folded   bool
	opening  anim.Spring
}

type fileRowState struct {
	click kit.Click
	hover look.Hover
}

// Shown asks the panel to read its checkout again, as a host does when it
// comes into view or after an action that changed files.
func (c *Changes) Shown() { c.stale = true }

// SetSource picks what the checkout is compared with.
func (c *Changes) SetSource(source Source) {
	if c.source != source {
		c.source, c.stale = source, true
	}
}

// Source is what the checkout is compared with.
func (c *Changes) Source() Source { return c.source }

// Summary is the files and lines changed, once the checkout was read.
func (c *Changes) Summary() (files, added, removed int, ok bool) {
	for _, file := range c.status.Files {
		added += file.Added
		removed += file.Removed
	}
	return len(c.status.Files), added, removed, c.read
}

// Selected is the file whose diff is shown.
func (c *Changes) Selected() string { return c.selected }

// Select shows a file's diff.
func (c *Changes) Select(file string) { c.selected = file }

// TakeSend says the reader asked to send the review comments of the
// checkout, and gives the checkout and the message; the host sends it and
// calls Sent.
func (c *Changes) TakeSend() (checkout, text string, ok bool) {
	if !c.sent {
		return "", "", false
	}
	c.sent = false
	text = Book.Message(c.path)
	return c.path, text, text != ""
}

// Sent clears the comments of a checkout the host has sent.
func (c *Changes) Sent(checkout string) { Book.Clear(checkout) }

func (c *Changes) sync(e *env.Env, at string, o ChangesOptions) {
	base := o.Base
	if base == "" && c.source == AgainstBase {
		c.source = Uncommitted
	}
	if at != c.path || base != c.base {
		c.path, c.base, c.stale = at, base, true
		c.read, c.status, c.selected, c.err = false, protocol.GitStatusResult{}, "", ""
		c.diff, c.diffFor = protocol.DiffResult{}, ""
	}
	if c.stale && at != "" {
		c.stale = false
		c.load(e)
	}
	if file := c.diffKey(); c.selected != "" && file != c.diffFor && !c.diffLoading {
		c.loadDiff(e)
	}
}

func (c *Changes) statusBase() string {
	if c.source == AgainstBase {
		return c.base
	}
	return ""
}

func (c *Changes) load(e *env.Env) {
	c.gen++
	gen, at := c.gen, c.path
	c.loading = true
	var result protocol.GitStatusResult
	e.Call(protocol.MGitStatus, protocol.GitStatusParams{Path: at, Base: c.statusBase()}, &result, func(err error) {
		if gen != c.gen {
			return
		}
		c.loading, c.read = false, true
		if err != nil {
			c.err, c.status = err.Error(), protocol.GitStatusResult{}
			return
		}
		c.err, c.status = "", result
		// the diff shown is read again too: the file may have changed since
		c.diffFor = ""
		if !c.hasFile(c.selected) {
			c.selected = ""
			if len(result.Files) > 0 {
				c.selected = result.Files[0].Path
			}
		}
	})
}

func (c *Changes) hasFile(file string) bool {
	for _, change := range c.status.Files {
		if change.Path == file {
			return true
		}
	}
	return false
}

func (c *Changes) diffKey() string {
	return fmt.Sprintf("%s\x00%d\x00%s\x00%s", c.path, c.source, c.base, c.selected)
}

func (c *Changes) loadDiff(e *env.Env) {
	key, gen := c.diffKey(), c.gen
	c.diffLoading = true
	params := protocol.DiffParams{Worktree: c.path, Mode: protocol.DiffWorking, Path: c.selected}
	if c.source == AgainstBase {
		params.Mode, params.From = protocol.DiffBase, c.base
	}
	file := c.selected
	var result protocol.DiffResult
	e.Call(protocol.MGitDiff, params, &result, func(err error) {
		c.diffLoading = false
		if gen != c.gen || key != c.diffKey() {
			return
		}
		c.diffFor = key
		if err != nil {
			c.diffErr, c.diff = err.Error(), protocol.DiffResult{}
			return
		}
		c.diffErr = ""
		c.diff = protocol.DiffResult{Truncated: result.Truncated}
		for _, candidate := range result.Files {
			if candidate.Path == file {
				c.diff.Files = []protocol.FileDiff{candidate}
			}
		}
	})
}

// SourceControl is the source picker, for a host's own bar.
func (c *Changes) SourceControl(gtx layout.Context, e *env.Env, o ChangesOptions) layout.Dimensions {
	labels := []string{i18n.T("Uncommitted")}
	if o.Base != "" {
		labels = append(labels, i18n.Tf("Against %s", o.Base))
	}
	c.sourceIn.Form = look.SelectQuiet
	dimensions := c.sourceIn.Layout(gtx, e.Theme, e.Overlays, labels, int(c.source))
	if index, changed := c.sourceIn.Changed(); changed {
		c.SetSource(Source(index))
	}
	return dimensions
}

// RefreshControl reads the checkout again.
func (c *Changes) RefreshControl(gtx layout.Context, e *env.Env) layout.Dimensions {
	c.refresh.Icon, c.refresh.Kind, c.refresh.Small = IconRefresh, kit.PlaqueQuiet, true
	c.refresh.Description, c.refresh.Busy = i18n.T("Read the changes again"), c.loading
	if c.refresh.Clicked(gtx) {
		c.stale = true
	}
	return c.refresh.Layout(gtx, e.Theme.Theme)
}

// Layout draws the files of the checkout at at and the diff of the one
// picked.
func (c *Changes) Layout(gtx layout.Context, e *env.Env, at string, o ChangesOptions) layout.Dimensions {
	if c.rows == nil {
		c.rows = make(map[string]*fileRowState)
	}
	c.sync(e, at, o)
	th := e.Theme
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	top := 0
	if o.Bar {
		top = gtx.Dp(barHeight)
		look.Place(gtx, image.Rect(0, 0, size.X, top), func(gtx layout.Context) layout.Dimensions {
			return c.layoutBar(gtx, e, o)
		})
		look.FillRect(gtx, image.Rect(0, top-max(1, gtx.Dp(1)), size.X, top), th.R.Vein)
	}
	body := image.Rect(0, top, size.X, size.Y)
	if c.read && c.err == "" && len(c.status.Files) == 0 {
		look.Place(gtx, body, func(gtx layout.Context) layout.Dimensions { return c.layoutNone(gtx, e) })
		return layout.Dimensions{Size: size}
	}
	if c.err != "" {
		look.Place(gtx, body, func(gtx layout.Context) layout.Dimensions {
			return kit.Empty{Icon: look.Icon.Warning, Title: i18n.T("The changes could not be read"), Body: c.err}.Layout(gtx, th.Theme)
		})
		return layout.Dimensions{Size: size}
	}
	line := max(1, gtx.Dp(1))
	if o.Stacked {
		c.layoutStacked(gtx, e, body, o, line)
		return layout.Dimensions{Size: size}
	}
	split := min(body.Min.X+gtx.Dp(filesWidth), body.Max.X/2)
	look.Place(gtx, image.Rect(body.Min.X, body.Min.Y, split, body.Max.Y), func(gtx layout.Context) layout.Dimensions {
		return c.layoutFiles(gtx, e, o)
	})
	look.FillRect(gtx, image.Rect(split, body.Min.Y, split+line, body.Max.Y), th.R.Vein)
	look.Place(gtx, image.Rect(split+line, body.Min.Y, body.Max.X, body.Max.Y), func(gtx layout.Context) layout.Dimensions {
		return c.layoutDiff(gtx, e)
	})
	return layout.Dimensions{Size: size}
}

// a narrow panel: the files above, folding away under their head with a
// spring, and the diff below
func (c *Changes) layoutStacked(gtx layout.Context, e *env.Env, body image.Rectangle, o ChangesOptions, line int) {
	th := e.Theme
	if c.fold.Clicked(gtx) {
		c.folded = !c.folded
	}
	c.opening.Omega = 22
	target := float32(1)
	if c.folded {
		target = 0
	}
	c.opening.Set(target)
	open := max(0, min(1, c.opening.Value(gtx)))
	head := gtx.Dp(headHeight)
	rows := len(c.status.Files)
	full := min(rows*gtx.Dp(fileRow)+gtx.Dp(8), body.Dy()*2/5)
	listHeight := int(float32(full)*open + .5)
	look.Place(gtx, image.Rect(body.Min.X, body.Min.Y, body.Max.X, body.Min.Y+head), func(gtx layout.Context) layout.Dimensions {
		return c.fold.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, head)
			look.MiddleLeft(gtx, gtx.Dp(th.Sp.S3), head, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(look.IconWidget(look.Icon.ExpandMore, 16, th.R.Fg3)),
					layout.Rigid(layout.Spacer{Width: 6}.Layout),
					layout.Rigid(c.summaryLine(th)),
				)
			})
			return layout.Dimensions{Size: size}
		})
	})
	listTop := body.Min.Y + head
	if listHeight > 0 {
		area := clip.Rect(image.Rect(body.Min.X, listTop, body.Max.X, listTop+listHeight)).Push(gtx.Ops)
		look.Place(gtx, image.Rect(body.Min.X, listTop, body.Max.X, listTop+full), func(gtx layout.Context) layout.Dimensions {
			return c.layoutFileList(gtx, e)
		})
		area.Pop()
	}
	diffTop := listTop + listHeight
	look.FillRect(gtx, image.Rect(body.Min.X, diffTop, body.Max.X, diffTop+line), th.R.Vein)
	bottom := body.Max.Y
	if o.Footer {
		footGtx := gtx
		footGtx.Constraints.Max.X = body.Dx()
		call, dims := measure(footGtx, func(gtx layout.Context) layout.Dimensions { return c.layoutFooter(gtx, e, o) })
		bottom -= dims.Size.Y
		place(gtx, image.Pt(body.Min.X, bottom), call)
		look.FillRect(gtx, image.Rect(body.Min.X, bottom, body.Max.X, bottom+line), th.R.Vein)
	}
	look.Place(gtx, image.Rect(body.Min.X, diffTop+line, body.Max.X, bottom), func(gtx layout.Context) layout.Dimensions {
		return c.layoutDiff(gtx, e)
	})
}

func (c *Changes) layoutBar(gtx layout.Context, e *env.Env, o ChangesOptions) layout.Dimensions {
	th := e.Theme
	height := gtx.Dp(barHeight)
	look.MiddleLeft(gtx, gtx.Dp(th.Sp.S2), height, func(gtx layout.Context) layout.Dimensions {
		return c.SourceControl(gtx, e, o)
	})
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return c.RefreshControl(gtx, e) })
	place(gtx, image.Pt(gtx.Constraints.Max.X-gtx.Dp(th.Sp.S2)-dims.Size.X, (height-dims.Size.Y)/2), call)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

func (c *Changes) summaryLine(th *look.Theme) layout.Widget {
	files, added, removed, _ := c.Summary()
	return func(gtx layout.Context) layout.Dimensions {
		word := i18n.Tf("%d files", files)
		if files == 1 {
			word = i18n.T("1 file")
		}
		if !c.read {
			word = i18n.T("Reading the changes")
		}
		children := []layout.FlexChild{layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, word))}
		if c.read {
			children = append(children,
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, "  ·  ")),
				layout.Rigid(look.DiffCount(th, added, removed, false)),
			)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (c *Changes) layoutFiles(gtx layout.Context, e *env.Env, o ChangesOptions) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	head := gtx.Dp(headHeight)
	look.MiddleLeft(gtx, gtx.Dp(th.Sp.S3), head, c.summaryLine(th))
	bottom := size.Y
	if o.Footer {
		call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return c.layoutFooter(gtx, e, o) })
		bottom -= dims.Size.Y
		place(gtx, image.Pt(0, bottom), call)
	}
	look.Place(gtx, image.Rect(0, head, size.X, bottom), func(gtx layout.Context) layout.Dimensions {
		return c.layoutFileList(gtx, e)
	})
	return layout.Dimensions{Size: size}
}

// the foot of the files: the way to commit, which is a terminal for now, and
// in a chat the button that sends the review comments to it
func (c *Changes) layoutFooter(gtx layout.Context, e *env.Env, o ChangesOptions) layout.Dimensions {
	th := e.Theme
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	count := Book.Count(c.path)
	if c.openTerm.Clicked(gtx) || c.terminal.Clicked(gtx) {
		e.OpenTerminal(c.path)
	}
	if c.send.Clicked(gtx) && count > 0 {
		c.sent = true
	}
	// the labelled button where the foot has room for it, the icon alone where it has not
	labelled := o.SendComments && width >= gtx.Dp(330)
	terminal := func(gtx layout.Context) layout.Dimensions {
		if labelled {
			c.openTerm.Icon, c.openTerm.Kind, c.openTerm.Small = look.Icon.Terminal, kit.PlaqueQuiet, true
			c.openTerm.Label = i18n.T("Open in terminal")
			return c.openTerm.Layout(gtx, th.Theme)
		}
		c.terminal.Icon, c.terminal.Kind, c.terminal.Small = look.Icon.Terminal, kit.PlaqueQuiet, true
		c.terminal.Description = i18n.T("Open in terminal")
		return c.terminal.Layout(gtx, th.Theme)
	}
	buttonCall, buttonDims := measure(gtx, terminal)
	rest := max(0, width-pad-buttonDims.Size.X-gtx.Dp(th.Sp.S2)-gtx.Dp(th.Sp.S1))
	var lead layout.Widget
	switch {
	case o.SendComments && count > 0:
		lead = func(gtx layout.Context) layout.Dimensions {
			c.send.Kind, c.send.Small, c.send.Icon, c.send.Label = kit.PlaqueGold, true, look.Icon.Send, commentsWords(count)
			return c.send.Layout(gtx, th.Theme)
		}
	case o.SendComments:
		lead = caption(th, i18n.T("Click a line of the diff to comment on it."))
	case count > 0:
		lead = caption(th, commentsHeld(count))
	default:
		lead = caption(th, i18n.T("Commit and push stay in the terminal for now."))
	}
	leadCall, leadDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = rest
		return lead(gtx)
	})
	height := max(gtx.Dp(headHeight), max(leadDims.Size.Y, buttonDims.Size.Y)+2*gtx.Dp(th.Sp.S2))
	place(gtx, image.Pt(pad, (height-leadDims.Size.Y)/2), leadCall)
	place(gtx, image.Pt(width-buttonDims.Size.X-gtx.Dp(th.Sp.S1), (height-buttonDims.Size.Y)/2), buttonCall)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

func (c *Changes) layoutFileList(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	files := c.status.Files
	if !c.read {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	count := len(files)
	if c.status.Truncated {
		count++
	}
	return c.files.Layout(gtx, th, count, func(gtx layout.Context, index int) layout.Dimensions {
		if index >= len(files) {
			return layout.Inset{Top: 6, Bottom: 6, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx,
				kit.Text(th.Theme, th.T.Caption, th.R.Amber, i18n.Tf("Only the first %d changed files are listed.", len(files))))
		}
		return c.layoutFileRow(gtx, e, files[index])
	})
}

func (c *Changes) layoutFileRow(gtx layout.Context, e *env.Env, file protocol.FileChange) layout.Dimensions {
	th := e.Theme
	row := c.rows[file.Path]
	if row == nil {
		row = new(fileRowState)
		c.rows[file.Path] = row
	}
	if row.click.Clicked(gtx) {
		c.selected = file.Path
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(fileRow))
	selected := file.Path == c.selected
	bounds := image.Rect(gtx.Dp(6), 1, size.X-gtx.Dp(6), size.Y-1)
	_, hover := row.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
	})
	look.RowWash(gtx, th, bounds, hover, 0, selected)
	title, quiet := look.RowInk(th, selected)
	sign, ink := diffview.StatusMark(th, file.Status)
	if selected {
		ink = title
	}
	pad := gtx.Dp(th.Sp.S3)
	look.MiddleLeft(gtx, pad, size.Y, kit.RawText(th.Theme, th.T.MonoSm, ink, sign))
	countsCall, countsDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		if file.Binary {
			return kit.RawText(th.Theme, th.T.Caption, quiet, i18n.T("binary"))(gtx)
		}
		return look.DiffCount(th, file.Added, file.Removed, selected)(gtx)
	})
	right := size.X - pad - countsDims.Size.X
	place(gtx, image.Pt(right, (size.Y-countsDims.Size.Y)/2), countsCall)
	textX := pad + gtx.Dp(18)
	look.MiddleLeft(gtx, textX, size.Y, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, right-textX-gtx.Dp(th.Sp.S2))
		return pathLabel(gtx, th, file.Path, title, quiet, file.Status == protocol.ChangeDeleted)
	})
	return layout.Dimensions{Size: size}
}

// a file's folder is quiet and its name stands out; a long path loses its folder first
func pathLabel(gtx layout.Context, th *look.Theme, file string, titleInk, quietInk color.NRGBA, gone bool) layout.Dimensions {
	dir, name := path.Split(file)
	if gone {
		titleInk = th.R.Fg2
	}
	nameCall, nameDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: th.T.Label, Color: titleInk, MaxLines: 1}.Layout(gtx, th.Theme, name)
	})
	room := gtx.Constraints.Max.X - nameDims.Size.X
	if dir == "" || room < gtx.Dp(64) {
		place(gtx, image.Point{}, nameCall)
		return nameDims
	}
	dirGtx := gtx
	dirGtx.Constraints.Max.X = room
	dirCall, dirDims := measure(dirGtx, func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: th.T.Label, Color: quietInk, MaxLines: 1}.Layout(gtx, th.Theme, shortDir(dir))
	})
	height := max(nameDims.Size.Y, dirDims.Size.Y)
	place(gtx, image.Pt(0, (height-dirDims.Size.Y)/2), dirCall)
	place(gtx, image.Pt(dirDims.Size.X, (height-nameDims.Size.Y)/2), nameCall)
	return layout.Dimensions{Size: image.Pt(dirDims.Size.X+nameDims.Size.X, height)}
}

// the last two folders of a path say where a file is; the rest is noise in a list
func shortDir(dir string) string {
	parts := strings.Split(strings.TrimSuffix(dir, "/"), "/")
	if len(parts) <= 2 {
		return dir
	}
	return "…/" + strings.Join(parts[len(parts)-2:], "/") + "/"
}

func (c *Changes) layoutDiff(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	if c.selected == "" {
		return layout.Dimensions{Size: size}
	}
	head := gtx.Dp(headHeight)
	look.MiddleLeft(gtx, gtx.Dp(th.Sp.S3), head, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, size.X-gtx.Dp(th.Sp.S5))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(look.IconWidget(IconFile, 16, th.R.Fg3)),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.MonoSm, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, c.selected)
			}),
		)
	})
	look.FillRect(gtx, image.Rect(0, head-max(1, gtx.Dp(1)), size.X, head), th.R.Vein)
	look.Place(gtx, image.Rect(0, head, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		switch {
		case c.diffErr != "" && c.diffFor == c.diffKey():
			return layout.UniformInset(th.Sp.S4).Layout(gtx, kit.Text(th.Theme, th.T.Body, th.R.Fg2, c.diffErr))
		case len(c.diff.Files) == 0:
			return layout.Dimensions{Size: gtx.Constraints.Max}
		case c.diff.Files[0].Binary:
			return layout.UniformInset(th.Sp.S4).Layout(gtx, kit.Text(th.Theme, th.T.Body, th.R.Fg2, i18n.T("A binary file; its lines are not shown.")))
		}
		dims := c.view.Layout(gtx, th, c.diff, diffview.Options{
			Headless: true, Overlays: e.Overlays,
			Comments: Book.pins(c.path), Commentable: true, KeepOnly: true,
		})
		c.takeComments(gtx)
		return dims
	})
	return layout.Dimensions{Size: size}
}

func (c *Changes) layoutNone(gtx layout.Context, e *env.Env) layout.Dimensions {
	body := i18n.T("Nothing changed since the last commit.")
	if c.source == AgainstBase {
		body = i18n.Tf("This checkout has nothing %s lacks.", c.base)
	}
	return kit.Empty{Icon: look.Icon.Diff, Title: i18n.T("No changes"), Body: body}.Layout(gtx, e.Theme.Theme)
}

// takeComments keeps the comments the reader wrote on the diff this frame
// and drops the ones they took away.
func (c *Changes) takeComments(gtx layout.Context) {
	actions := c.view.Actions()
	for _, action := range actions {
		switch action.Kind {
		case diffview.ActComment:
			Book.Add(c.path, action.Path, action.Line, action.Side, action.Text)
		case diffview.ActDelete:
			Book.Remove(c.path, action.ID)
		}
	}
	if len(actions) > 0 {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func commentsHeld(n int) string {
	if n == 1 {
		return i18n.T("1 comment on these changes, kept for the chat.")
	}
	return i18n.Tf("%d comments on these changes, kept for the chat.", n)
}

func caption(th *look.Theme, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 2}.Layout(gtx, th.Theme, value)
	}
}
