package widgets

import (
	"image"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

func TestAFactValueTooLongForOneLineTakesASecondAndItsRowGrows(t *testing.T) {
	var height int
	b := newBench(t, false, func(gtx layout.Context, th *theme.Theme) layout.Dimensions {
		dims := Facts(th, []Fact{{Label: "Command", Value: strings.Repeat("a long command line ", 12)}})(gtx)
		height = dims.Size.Y
		return dims
	})
	b.size = image.Pt(420, 400)
	b.frame()
	var short int
	b = newBench(t, false, func(gtx layout.Context, th *theme.Theme) layout.Dimensions {
		dims := Facts(th, []Fact{{Label: "Command", Value: "omp"}})(gtx)
		short = dims.Size.Y
		return dims
	})
	b.frame()
	if height <= short {
		t.Fatalf("a value of several lines left its row %d high, as high as a one-line row (%d): it was cut", height, short)
	}
}
