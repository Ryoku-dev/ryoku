package teams

import (
	"testing"

	"ryoku/oni/app/internal/app/pages/teamsui"
)

func TestTheDetailNamesOnlyAModelThatCannotRun(t *testing.T) {
	ready := teamsui.Engine{Model: "LFM3 2B"}
	gone := teamsui.Engine{Model: "Claude Sonnet", Missing: true}
	if got := stalledLine([]teamsui.Engine{ready}); got != "" {
		t.Errorf("a team whose model runs says %q on its tile, want nothing", got)
	}
	if got, want := stalledLine([]teamsui.Engine{ready, gone}), "Claude Sonnet cannot run now"; got != want {
		t.Errorf("one stalled model reads %q, want %q", got, want)
	}
}
