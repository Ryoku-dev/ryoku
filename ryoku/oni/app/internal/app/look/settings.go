package look

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

const (
	SettingsColumn  unit.Dp = 760
	SettingsControl unit.Dp = 320
)

// Setting is one row of a settings card, drawn by kit.SettingRow. A page
// builds its rows every frame and keeps no state for them.
type Setting struct {
	Title, Detail string
	Control       layout.Widget
	// puts the control under the text, for one too wide to stand beside it
	Below bool
	// the value differs from its default: the row says so and offers Reset
	Changed bool
	Reset   func()
	// why it cannot be set here; said in the detail's place, and the control is disabled
	Unavailable string
	// makes the whole row a button
	Activate func()
	// 0 to 1, the glow of a row a search landed on
	Highlight float32
}

const settingsPageKey = "rashin.settingsPage"

// SettingsPageContext gives preference groups their edge-to-edge rows without
// changing settings-style cards used in the rest of the workspace.
func SettingsPageContext(gtx layout.Context) layout.Context {
	values := make(map[string]any, len(gtx.Values)+1)
	for k, v := range gtx.Values {
		values[k] = v
	}
	values[settingsPageKey] = true
	gtx.Values = values
	return gtx
}

func SettingsSection(gtx layout.Context, th *Theme, head Head, rows []Setting) layout.Dimensions {
	return Section(gtx, th, head, func(gtx layout.Context) layout.Dimensions {
		return settingsSlab(gtx, th, head.Title, rows)
	})
}

func SettingsSlab(gtx layout.Context, th *Theme, rows []Setting) layout.Dimensions {
	if gtx.Values[settingsPageKey] != nil {
		return settingsPageGroup(gtx, th, "", rows, nil)
	}
	return settingsSlab(gtx, th, "", rows)
}

// SettingsGroupFooter puts a disclosure or secondary action after a group's settings.
func SettingsGroupFooter(gtx layout.Context, th *Theme, title string, rows []Setting, footer layout.Widget) layout.Dimensions {
	return settingsPageGroup(gtx, th, title, rows, footer)
}

func settingsPageGroup(gtx layout.Context, th *Theme, title string, rows []Setting, footer layout.Widget) layout.Dimensions {
	width, y := gtx.Constraints.Max.X, 0
	record := op.Record(gtx.Ops)
	for index, setting := range rows {
		if index > 0 {
			y += settingsDivider(gtx, th, width, y)
		}
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		rowGTX := gtx
		rowGTX.Constraints.Min = image.Pt(width, 0)
		if setting.Control != nil && width < gtx.Dp(512) && setting.Detail != "" {
			setting.Below = true
		}
		state := settingFor(gtx, title, setting.Title)
		dims := layout.Inset{Left: th.Sp.S4, Right: th.Sp.S4, Top: th.Sp.S2, Bottom: th.Sp.S2}.Layout(rowGTX, func(gtx layout.Context) layout.Dimensions {
			return layoutSetting(gtx, th, state, setting, true)
		})
		offset.Pop()
		y += dims.Size.Y
	}
	if footer != nil {
		if len(rows) > 0 {
			y += settingsDivider(gtx, th, width, y)
		}
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		gtx.Constraints.Min = image.Pt(width, 0)
		y += footer(gtx).Size.Y
		offset.Pop()
	}
	call := record.Stop()
	size := image.Pt(width, y)
	bounds := image.Rectangle{Max: size}
	cut := gtx.Dp(th.Cut.Mid)
	planes := th.Planes()
	fill := planes.Card
	if fill == th.R.Slab {
		fill = th.R.Stone3
	}
	kit.Fill(gtx, th.Theme, bounds, cut, fill)
	groupClip := clip.Outline{Path: kit.Shape(gtx, th.Theme, bounds, cut, cut, cut, cut)}.Op().Push(gtx.Ops)
	call.Add(gtx.Ops)
	groupClip.Pop()
	kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), palette.WithAlpha(th.R.Vein, .8))
	return layout.Dimensions{Size: size}
}

func settingsDivider(gtx layout.Context, th *Theme, width, y int) int {
	hairline := max(1, gtx.Dp(1))
	FillRect(gtx, image.Rect(0, y, width, y+hairline), palette.WithAlpha(th.R.Vein, .65))
	return hairline
}

func settingsSlab(gtx layout.Context, th *Theme, head string, rows []Setting) layout.Dimensions {
	return kit.SlabContent(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := make([]layout.FlexChild, len(rows))
		for index, row := range rows {
			state := settingFor(gtx, head, row.Title)
			children[index] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSetting(gtx, th, state, row, index == 0)
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func layoutSetting(gtx layout.Context, th *Theme, row *kit.SettingRow, setting Setting, first bool) layout.Dimensions {
	row.Title, row.Detail = setting.Title, setting.Detail
	row.Changed, row.Unavailable = setting.Changed, setting.Unavailable
	row.NoReset = setting.Reset == nil
	row.Highlight, row.Stacked, row.First = setting.Highlight, setting.Below, first
	row.Activatable = setting.Activate != nil
	if row.Reset.Clicked(gtx) && setting.Reset != nil {
		setting.Reset()
	}
	if row.Activatable && row.Row.Clicked(gtx) {
		setting.Activate()
	}
	return row.Layout(gtx, th.Theme, setting.Control)
}

// rows are rebuilt every frame, so the kit row each one draws with (its hover, press and reset) is kept here by name
type settingKey struct {
	head, title string
	nth         int
}

type settingState struct {
	row  kit.SettingRow
	used time.Time
}

const (
	settingsRepeats = 16
	settingsKept    = 512
	settingsStale   = 30 * time.Second
)

var settings struct {
	rows map[settingKey]*settingState
	seen map[settingKey]int
	ops  *op.Ops
	now  time.Time
}

// the same head and title twice in one frame are two rows: each takes its own state in the order they are laid out
func settingFor(gtx layout.Context, head, title string) *kit.SettingRow {
	if settings.rows == nil {
		settings.rows = make(map[settingKey]*settingState)
		settings.seen = make(map[settingKey]int)
	}
	if gtx.Ops != settings.ops || !gtx.Now.Equal(settings.now) {
		settings.ops, settings.now = gtx.Ops, gtx.Now
		clear(settings.seen)
	}
	key := settingKey{head: head, title: title}
	key.nth = min(settings.seen[key], settingsRepeats-1)
	settings.seen[settingKey{head: head, title: title}]++
	state := settings.rows[key]
	if state == nil {
		if len(settings.rows) >= settingsKept {
			for old, kept := range settings.rows {
				if gtx.Now.Sub(kept.used) > settingsStale {
					delete(settings.rows, old)
				}
			}
		}
		state = &settingState{}
		settings.rows[key] = state
	}
	state.used = gtx.Now
	return &state.row
}

// a frame has ended: the next layout starts counting rows anew even when its clock and ops are the same
func endSettingsFrame() { settings.ops = nil }
