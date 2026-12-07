package approvals

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

var iconRemove = kit.Icon(symbols.Close)

// hideLimit is the most extra paths the daemon takes.
const hideLimit = 64

// layoutAlways draws the Shield's own list: each group's reason, in the
// daemon's words, over its paths, to read and not to change.
func layoutAlways(gtx layout.Context, th *theme.Theme, groups []wire.ShieldHidden) layout.Dimensions {
	parts := make([]layout.Widget, 0, len(groups))
	for _, group := range groups {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return stack(gtx, gtx.Dp(3),
				func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Detail, th.R.Fg, group.Why) },
				func(gtx layout.Context) layout.Dimensions { return pathFlow(gtx, th, group.Paths) },
			)
		})
	}
	return stack(gtx, gtx.Dp(th.Sp.S3), parts...)
}

// pathFlow sets paths one after another and starts a new line before one
// that would not fit, so that no path is broken in two.
func pathFlow(gtx layout.Context, th *theme.Theme, paths []string) layout.Dimensions {
	width := gtx.Constraints.Max.X
	gapX, gapY := gtx.Dp(th.Sp.S4), gtx.Dp(2)
	x, y, row := 0, 0, 0
	for _, p := range paths {
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return line(gtx, th, mono(th, 10), th.R.Fg2, p)
		})
		if x > 0 && x+dims.Size.X > width {
			x, y, row = 0, y+row+gapY, 0
		}
		place(gtx, image.Pt(x, y), call)
		x += dims.Size.X + gapX
		row = max(row, dims.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(width, y+row)}
}

// cleanHidePath tidies what was typed into the shape the daemon takes: no
// blanks around it and no trailing slash.
func cleanHidePath(typed string) string {
	p := strings.TrimSpace(typed)
	if rest, ok := strings.CutPrefix(p, "~/"); ok && rest != "" {
		return "~/" + filepath.Clean(rest)
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return p
}

// hidePathProblem says why a path cannot be added, or "" when it can. It
// holds the daemon's own rule, so a refusal is said before the op is sent.
func hidePathProblem(p string, have []string) string {
	ok := utf8.ValidString(p) && !strings.ContainsRune(p, 0)
	if rest, home := strings.CutPrefix(p, "~/"); home {
		ok = ok && rest != "" && filepath.Clean(rest) == rest && !strings.HasPrefix(rest, "..")
	} else {
		ok = ok && filepath.IsAbs(p) && p != "/"
	}
	switch {
	case !ok:
		return i18n.T("Give a full path, or one in your home folder that starts with ~/.")
	case slices.Contains(have, p):
		return i18n.T("That path is already hidden.")
	case len(have) >= hideLimit:
		return i18n.Tf("Oni hides at most %d extra paths.", hideLimit)
	}
	return ""
}

type hiddenRow struct {
	remove kit.IconPlaque
	// open is 1 while the path is listed and travels to 0 once it is removed.
	open anim.Tween
	gone bool
}

// hiddenPaths is the reader's own list of paths a shielded session must not
// see, on top of the Shield's.
type hiddenPaths struct {
	paths   []string
	loaded  bool
	problem string
	sending bool
	retry   kit.Plaque

	rows  map[string]*hiddenRow
	order []string
	begun bool

	field kit.TextField
	add   kit.Plaque
	// fieldProblem is why the path typed last was not added.
	fieldProblem string
}

func (h *hiddenPaths) load(env *pages.Env) {
	env.Conn.SettingsGet(func(result wire.SettingsGetResult, err error) {
		if err != nil {
			h.problem = problem(err)
			return
		}
		h.paths, h.loaded, h.problem = result.ShieldHide, true, ""
	})
}

// save sends the whole list, which is how the setting is kept. The list
// shows the change at once and takes it back when the daemon refuses.
func (h *hiddenPaths) save(env *pages.Env, next []string) {
	before := h.paths
	h.paths, h.sending, h.problem = next, true, ""
	env.Conn.SettingsPatch(wire.SettingShieldHide, next, func(err error) {
		h.sending = false
		if err != nil {
			h.paths, h.problem = before, problem(err)
		}
	})
}

// sync matches the rows to the paths; a removed path closes out of the list.
func (h *hiddenPaths) sync(gtx layout.Context, th *theme.Theme) {
	if h.rows == nil {
		h.rows = map[string]*hiddenRow{}
	}
	for _, p := range h.paths {
		row := h.rows[p]
		if row == nil || row.gone {
			row = &hiddenRow{}
			row.open.Duration, row.open.Ease = th.Motion.Move, anim.EaseChisel
			if h.begun {
				row.open.Set(gtx, 0)
			}
			row.open.Set(gtx, 1)
			h.rows[p] = row
			if !slices.Contains(h.order, p) {
				h.order = append(h.order, p)
			}
		}
	}
	kept := h.order[:0]
	for _, p := range h.order {
		row := h.rows[p]
		if !slices.Contains(h.paths, p) && !row.gone {
			row.gone = true
			row.open.Duration, row.open.Ease = th.Motion.Move, anim.EaseChisel
			row.open.Set(gtx, 0)
		}
		if row.gone && row.open.Value(gtx) <= 0 {
			delete(h.rows, p)
			continue
		}
		kept = append(kept, p)
	}
	h.order = kept
	if h.loaded {
		h.begun = true
	}
}

// update takes a removal, and an addition by the plaque or by Enter.
func (h *hiddenPaths) update(gtx layout.Context, env *pages.Env) {
	if h.retry.Clicked(gtx) {
		h.problem = ""
		h.load(env)
	}
	for _, p := range h.order {
		row := h.rows[p]
		if !row.remove.Clicked(gtx) || row.gone || h.sending {
			continue
		}
		next := slices.DeleteFunc(slices.Clone(h.paths), func(have string) bool { return have == p })
		h.save(env, next)
	}
	h.field.Submit = true
	submitted := h.add.Clicked(gtx)
	for {
		event, ok := h.field.Editor.Update(gtx)
		if !ok {
			break
		}
		switch event.(type) {
		case widget.SubmitEvent:
			submitted = true
		case widget.ChangeEvent:
			h.fieldProblem = ""
		}
	}
	if !submitted || h.sending || !h.loaded {
		return
	}
	p := cleanHidePath(h.field.Text())
	if p == "" {
		return
	}
	if h.fieldProblem = hidePathProblem(p, h.paths); h.fieldProblem != "" {
		return
	}
	h.field.SetText("")
	h.save(env, append(slices.Clone(h.paths), p))
}

// layout draws the reader's paths, each with its way out, over the field
// that adds one.
func (h *hiddenPaths) layout(gtx layout.Context, th *theme.Theme, env *pages.Env) layout.Dimensions {
	h.update(gtx, env)
	h.sync(gtx, th)
	if !h.loaded {
		if h.problem == "" {
			return kit.Skeleton{Active: true, Rows: 1}.Layout(gtx, th)
		}
		h.retry.Kind, h.retry.Small, h.retry.Label = kit.PlaqueTonal, true, i18n.T("Read the paths again")
		return stack(gtx, gtx.Dp(th.Sp.S2),
			func(gtx layout.Context) layout.Dimensions {
				return prose(gtx, th, th.T.Detail, th.R.Fg, i18n.Tf("Your hidden paths could not be read. %s", h.problem))
			},
			func(gtx layout.Context) layout.Dimensions { return h.retry.Layout(gtx, th) },
		)
	}
	parts := make([]layout.Widget, 0, len(h.order)+3)
	if len(h.order) == 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return prose(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("You have added none. Add a folder or a file a harness has no business reading."))
		})
	}
	for _, p := range h.order {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return h.layoutRow(gtx, th, p) })
	}
	parts = append(parts, func(gtx layout.Context) layout.Dimensions { return h.layoutAdd(gtx, th) }, refusal(th, h.problem))
	return stack(gtx, gtx.Dp(th.Sp.S1), parts...)
}

func (h *hiddenPaths) layoutRow(gtx layout.Context, th *theme.Theme, p string) layout.Dimensions {
	row := h.rows[p]
	width := gtx.Constraints.Max.X
	open := row.open.Value(gtx)
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		height := gtx.Dp(36)
		row.remove.Kind, row.remove.Small, row.remove.Icon = kit.PlaqueQuiet, true, iconRemove
		row.remove.Description = i18n.Tf("Stop hiding %s", p)
		control := gtx
		if row.gone || h.sending {
			control = gtx.Disabled()
		}
		button, buttonDims := record(control, func(gtx layout.Context) layout.Dimensions { return row.remove.Layout(gtx, th) })
		text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-buttonDims.Size.X-gtx.Dp(th.Sp.S3))
			return line(gtx, th, mono(th, 12), th.R.Fg, p)
		})
		place(gtx, image.Pt(0, (height-textDims.Size.Y)/2), text)
		place(gtx, image.Pt(width-buttonDims.Size.X, (height-buttonDims.Size.Y)/2), button)
		return layout.Dimensions{Size: image.Pt(width, height)}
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

// layoutAdd draws the field a path is typed into and the plaque that adds it.
func (h *hiddenPaths) layoutAdd(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	width := gtx.Constraints.Max.X
	top := gtx.Dp(th.Sp.S2)
	h.add.Kind, h.add.Label, h.add.Busy = kit.PlaqueTonal, i18n.T("Hide this path"), h.sending
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return h.add.Layout(gtx, th) })
	h.field.Label, h.field.Mono, h.field.Placeholder, h.field.Error = i18n.T("Another path to hide"), true, "~/Documents/Private", h.fieldProblem
	fieldDims := put(gtx, image.Pt(0, top), func(gtx layout.Context) layout.Dimensions {
		fieldWidth := max(0, min(width-buttonDims.Size.X-gtx.Dp(th.Sp.S2), gtx.Dp(420)))
		gtx.Constraints = layout.Constraints{Min: image.Pt(fieldWidth, 0), Max: image.Pt(fieldWidth, gtx.Constraints.Max.Y)}
		return h.field.Layout(gtx, th)
	})
	// the plaque stands beside the field itself, which begins under its label
	fieldTop := top + gtx.Sp(th.T.Detail.Line) + gtx.Dp(tokens.SizeTextFieldLabelGap)
	fieldHeight := gtx.Dp(tokens.SizeTextFieldHeight)
	place(gtx, image.Pt(fieldDims.Size.X+gtx.Dp(th.Sp.S2), fieldTop+(fieldHeight-buttonDims.Size.Y)/2), button)
	return layout.Dimensions{Size: image.Pt(width, top+max(fieldDims.Size.Y, fieldTop-top+fieldHeight))}
}
