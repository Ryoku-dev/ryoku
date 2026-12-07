package look

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// the lead under a page's header: the claim in title, its proof one detail line
func Monument(gtx layout.Context, th *Theme, claim, proof string) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(Paragraph(th, th.T.Title, th.R.Fg, claim))}
	if proof != "" {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
			layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg2, proof)),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
