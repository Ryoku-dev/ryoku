package kit

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

// dp is a length of a style file in pixels.
func dp(gtx layout.Context, length float32) int { return gtx.Dp(unit.Dp(length)) }
