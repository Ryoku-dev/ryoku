package dreams

import (
	"gioui.org/layout"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

// List leaves the sidebar's list empty: the dreams stand as rows in the page itself, beside the one selected.
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions {
	return look.ListDimensions{}
}
