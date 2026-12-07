package activity

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// typingPause is how long the search waits after a key before it asks the
// daemon, so a word is one read and not one per letter.
const typingPause = 220 * time.Millisecond

// head is what narrows the timeline: the kinds as chips and the search.
type head struct {
	chips  kit.Filters
	search kit.Search

	// typed is the search text last seen and due when it is asked for.
	typed string
	due   time.Time
}

// wideFrom is the column width from which the chips and the search share a
// line.
const wideFrom = 860

// layout draws the head and reports the filter and search it now asks for.
func (h *head) layout(gtx layout.Context, th *theme.Theme, filter int, query string) (layout.Dimensions, int, string) {
	width := gtx.Constraints.Max.X
	// Ctrl F goes to the search from anywhere on the page
	for {
		raw, ok := gtx.Event(key.Filter{Name: "F", Required: key.ModShortcut})
		if !ok {
			break
		}
		if pressed, ok := raw.(key.Event); ok && pressed.State == key.Press {
			h.search.Focus(gtx)
		}
	}

	h.chips.Labels, h.chips.Selected = filterLabels(), filter
	h.search.Placeholder = i18n.T("Search what happened")
	if width >= gtx.Dp(wideFrom) {
		h.search.Hint = i18n.T("Ctrl F")
	} else {
		h.search.Hint = ""
	}
	searchWidth := gtx.Dp(300)
	wide := width >= gtx.Dp(wideFrom)
	if !wide {
		searchWidth = width
	}
	field, fieldDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		// the kit names the field for a screen reader without giving the name an area; this one is the field's own
		area := clip.Rect(image.Rect(0, 0, searchWidth, gtx.Dp(tokens.SizeSearchHeight))).Push(gtx.Ops)
		defer area.Pop()
		gtx.Constraints = layout.Exact(image.Pt(searchWidth, gtx.Constraints.Max.Y))
		gtx.Constraints.Min.Y = 0
		return h.search.Layout(gtx, th)
	})
	chips, chipsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return h.chips.Layout(gtx, th)
	})
	if picked, ok := h.chips.Changed(); ok {
		filter = picked
	}

	size := image.Pt(width, max(fieldDims.Size.Y, chipsDims.Size.Y))
	if wide {
		// the search stands first for the keys and last for the eye
		place(gtx, image.Pt(width-searchWidth, 0), field)
		place(gtx, image.Pt(0, (size.Y-chipsDims.Size.Y)/2), chips)
	} else {
		place(gtx, image.Point{}, field)
		place(gtx, image.Pt(0, fieldDims.Size.Y+gtx.Dp(th.Sp.S2)), chips)
		size.Y = fieldDims.Size.Y + gtx.Dp(th.Sp.S2) + chipsDims.Size.Y
	}

	text := strings.ToLower(strings.TrimSpace(h.search.Text()))
	if text != h.typed {
		h.typed, h.due = text, gtx.Now.Add(typingPause)
	}
	if text != query {
		if text == "" || !gtx.Now.Before(h.due) {
			query = text
		} else {
			gtx.Execute(op.InvalidateCmd{At: h.due})
		}
	}
	return layout.Dimensions{Size: size}, filter, query
}

// set puts a search into the field, for a route or a reset.
func (h *head) set(query string) {
	h.search.SetText(query)
	h.typed = strings.ToLower(strings.TrimSpace(query))
}
