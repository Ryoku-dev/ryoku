package dreams

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// a phase row lies 32 high
const phaseRow unit.Dp = 32

// the phases as a quiet ordered list: the ones passed in fg2, the one the dream is in in full ink with
// its numeral in the accent and how far through it is, the ones ahead faint
func phaseList(th *look.Theme, snapshot state.Snapshot, dream protocol.Team) layout.Widget {
	phases := protocol.DreamPhases
	current, _ := phasePlace(snapshot, dream)
	_, caption := progress(snapshot, dream)
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(phases))
		for index, phase := range phases {
			numeral, word, fact := th.R.Fg3, th.R.Fg3, ""
			switch {
			case index == current && !finished(dream):
				numeral, word = th.R.Sel, th.R.Fg
				// the place is the row itself, so the caption keeps only what follows the phase's name
				if _, rest, ok := strings.Cut(caption, ", "); ok && phase == protocol.DreamBuilding {
					fact = rest
				}
			case index < current || finished(dream):
				word, fact = th.R.Fg2, i18n.T("Done")
			}
			children[index] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(phaseRow)))
				return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(kit.Text(th.Theme, th.T.MonoSm, numeral, kit.Pad2(index+1))),
						layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Body, Color: word, MaxLines: 1}.Layout(gtx, th.Theme, phaseWord(phase))
						}),
						layout.Rigid(teamsui.Fact(th, fact)),
					)
				})
			})
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// the step the dream stands on and how far through it, which only building measures: by its pieces finished
func phasePlace(snapshot state.Snapshot, dream protocol.Team) (index int, within float64) {
	phase := dream.Dream.Phase
	if finished(dream) {
		phase = protocol.DreamDone
	}
	index = max(0, slices.Index(protocol.DreamPhases, phase))
	if phase != protocol.DreamBuilding {
		return index, 0
	}
	pieces := roundPieces(snapshot, dream)
	if len(pieces) == 0 {
		return index, 0
	}
	done := 0
	for _, piece := range pieces {
		if piece.Status == protocol.TaskDone {
			done++
		}
	}
	return index, float64(done) / float64(len(pieces))
}

// what the manager is doing or held on, as the header's one line of state
func heldSentence(now time.Time, snapshot state.Snapshot, dream protocol.Team) string {
	task, _ := standingTask(snapshot, dream)
	switch {
	case dream.Dream.Done != nil:
		return i18n.Tf("You accepted it %s", look.Ago(now, *dream.Dream.Done))
	case finished(dream), dream.Paused:
		return ""
	case stalled(snapshot, dream) && managerMissing(snapshot, dream):
		return i18n.T("The manager's model cannot run now")
	case stalled(snapshot, dream):
		return i18n.T("The manager is not running")
	case dream.Dream.Phase == protocol.DreamPresenting:
		return i18n.T("The manager waits for your answer to its presentation")
	case task.Waiting == protocol.WaitingOnYou || task.Status == protocol.TaskNeedsYou:
		return i18n.T("The manager waits for your answer")
	case task.Waiting == protocol.WaitingOnMembers:
		return i18n.Tf("The manager waits on its team, %s", working(snapshot, dream))
	case task.Status == protocol.TaskWorking:
		return i18n.T("The manager is at work")
	}
	return i18n.T("The manager starts when there is room")
}

// nothing can run the model the manager is on: its provider is off, has no key, or its server is down
func managerMissing(snapshot state.Snapshot, dream protocol.Team) bool {
	lead, at := teamsui.Lead(dream.Members)
	return at >= 0 && teamsui.MemberEngine(snapshot, lead).Missing
}

// how many of the hires are at work, said whole
func working(snapshot state.Snapshot, dream protocol.Team) string {
	count := 0
	for _, task := range snapshot.TeamTasks {
		if task.Team == dream.ID && task.ID != dream.Dream.Task && task.Status == protocol.TaskWorking {
			count++
		}
	}
	switch count {
	case 0:
		return i18n.T("nobody is at work yet")
	case 1:
		return i18n.T("one hire at work")
	}
	return i18n.Tf("%s hires at work", look.Count(count))
}
