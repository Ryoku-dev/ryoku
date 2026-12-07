package shell

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// the first card of the demo Inbox is the one that needs the most care
const (
	highRisk    = "Oni wants to run a program."
	mailRequest = "Send a mail to ana.ribeiro@example.org"
)

// bounds of a card's head, the button named by its title
func (s *stage) head(title string) image.Rectangle {
	s.t.Helper()
	for _, node := range s.nodes() {
		if node.Desc.Class == semantic.Button && node.Desc.Label == title {
			return node.Desc.Bounds
		}
	}
	s.t.Fatalf("no card is called %q; on screen: %v", title, s.names())
	return image.Rectangle{}
}

// buttonsIn lists the buttons standing inside bounds, by name
func (s *stage) buttonsIn(bounds image.Rectangle) []string {
	var names []string
	for _, node := range s.nodes() {
		if node.Desc.Class == semantic.Button && node.Desc.Bounds.In(bounds) && node.Desc.Bounds != bounds {
			names = append(names, nodeName(node))
		}
	}
	return names
}

// what needs the most care stands first on the feed, as the cards stand on the screen
func TestTheInboxFeedStandsInTheOrderOfCare(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 3000))
	stage.open("inbox")
	stage.await("the team's cards arrive", func() bool {
		_, ok := stage.named(mailRequest)
		return ok
	})
	var order []string
	for _, title := range []string{highRisk, "Oni wants to read what is on screen in zen.", "Edit settings page", mailRequest, "Breaking alerts"} {
		order = append(order, title)
	}
	y := func(title string) int { return stage.head(title).Min.Y }
	// a risky approval, then approvals, then a team's asks; a harness question sits between them and the team
	for index := 1; index < len(order); index++ {
		if y(order[index-1]) >= y(order[index]) {
			t.Fatalf("%q stands at %d, not above %q at %d", order[index-1], y(order[index-1]), order[index], y(order[index]))
		}
	}
	// the approvals of Oni run out in a minute and a half: the nearest expiry first
	var pending []wire.Approval
	for _, approval := range stage.runtime.oni.Snapshot().Pending {
		if approval.Risk != "high" {
			pending = append(pending, approval)
		}
	}
	if len(pending) < 2 {
		t.Fatalf("the demo has %d approvals of normal risk, the test needs two", len(pending))
	}
	byExpiry := slices.Clone(pending)
	slices.SortStableFunc(byExpiry, func(a, b wire.Approval) int { return int(a.Expires - b.Expires) })
	for index := 1; index < len(byExpiry); index++ {
		if byExpiry[index-1].Title == byExpiry[index].Title {
			continue
		}
		if y(byExpiry[index-1].Title) > y(byExpiry[index].Title) {
			t.Fatalf("%q expires before %q but stands below it", byExpiry[index-1].Title, byExpiry[index].Title)
		}
	}
}

// a risky approval offers no answer on its folded row, and Deny is the filled one once it is open
func TestARiskyApprovalCannotBeAnsweredFromItsFoldedRow(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 3000))
	stage.open("inbox")
	before := len(stage.runtime.oni.Snapshot().Pending)
	if !stage.showsPrefix("Looks risky") {
		t.Fatalf("the first card, the risky one, is not open to its risk; on screen: %v", stage.names())
	}
	stage.click(highRisk)
	if stage.showsPrefix("Looks risky") {
		t.Fatalf("the folded card still shows its risk; on screen: %v", stage.names())
	}
	folded := stage.head(highRisk)
	for _, name := range stage.buttonsIn(folded.Inset(-1)) {
		if name == "Deny" || name == "Allow once" {
			t.Fatalf("the folded risky approval offers %q; on screen: %v", name, stage.names())
		}
	}
	if !slices.Contains(stage.buttonsIn(folded.Inset(-1)), "Review") {
		t.Fatalf("the folded risky approval offers no way to read it; its row holds %v", stage.buttonsIn(folded.Inset(-1)))
	}
	// the keys do not answer it either: the number opens the card to be read
	stage.press("1", key.Modifiers(0))
	if now := len(stage.runtime.oni.Snapshot().Pending); now != before {
		t.Fatalf("a number answered the folded risky approval: %d waiting, %d before", now, before)
	}
	if !stage.showsPrefix("Looks risky") {
		t.Fatalf("the number did not open the card to its risk; on screen: %v", stage.names())
	}
	// open, the way out that is filled is Deny: it is the first answer and the one the number 1 gives
	stage.press("1", key.Modifiers(0))
	stage.await("the daemon hears Deny", func() bool {
		return len(stage.runtime.oni.Snapshot().Pending) == before-1
	})
	for _, approval := range stage.runtime.oni.Snapshot().Pending {
		if approval.Title == highRisk {
			t.Fatal("the risky approval is still waiting after Deny")
		}
	}
}

func (s *stage) showsPrefix(prefix string) bool {
	for _, name := range s.names() {
		if len(name) >= len(prefix) && name[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

// the words a team would send are shown before it is let go, and no number or folded row sends them
func TestATeamsMessageIsReadBeforeItIsSent(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 3000))
	stage.open("inbox")
	var words string
	for _, approval := range stage.runtime.store.Snapshot().Approvals {
		if approval.Title == mailRequest {
			words = approval.Detail
		}
	}
	if words == "" {
		t.Fatal("the demo's mail request carries no words")
	}
	stage.await("the request arrives", func() bool {
		_, ok := stage.named(mailRequest)
		return ok
	})
	folded := stage.head(mailRequest)
	for _, name := range stage.buttonsIn(folded.Inset(-1)) {
		if name == "Approve and send" {
			t.Fatalf("the folded request offers to send; its row holds %v", stage.buttonsIn(folded.Inset(-1)))
		}
	}
	if _, ok := stage.named(words); ok {
		t.Fatal("the words are on screen before the card is opened")
	}
	// a number on a request that sends something opens it instead
	stage.click(mailRequest)
	stage.click(mailRequest)
	stage.press("3", key.Modifiers(0))
	for _, approval := range stage.runtime.store.Snapshot().Approvals {
		if approval.Title == mailRequest && approval.Status != protocol.ApprovalPending {
			t.Fatalf("a number sent the folded request: %+v", approval)
		}
	}
	if _, ok := stage.named(words); !ok {
		t.Fatalf("the opened request does not show what it would send; on screen: %v", stage.names())
	}
	if _, ok := stage.named("Approve and send"); !ok {
		t.Fatalf("the opened request offers no Approve and send; on screen: %v", stage.names())
	}
}

// Always allow leaves a standing grant and a snackbar whose Undo takes it back, with no dialog asked first
func TestAlwaysAllowFromTheInboxOffersUndoInASnackbar(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 3000))
	stage.open("inbox")
	var title string
	for _, approval := range stage.runtime.oni.Snapshot().Pending {
		// a use of a Kura item changes its binding; a tool leaves a grant to take back
		if approval.Kind != "use" && approval.Risk != "high" && slices.Contains(approval.Options, wire.VerdictAlways) {
			title = approval.Title
			break
		}
	}
	if title == "" {
		t.Fatal("the demo has no approval that may be allowed for good")
	}
	grants := func() int {
		done := make(chan int, 1)
		stage.runtime.oni.ApprovalsGrants(func(result wire.ApprovalsGrantsResult, err error) { done <- len(result.Grants) })
		for {
			select {
			case count := <-done:
				return count
			default:
				stage.frame()
			}
		}
	}
	before := grants()
	stage.click(title)
	stage.click("More actions")
	stage.click("Always allow")
	stage.await("the daemon keeps the grant", func() bool { return grants() == before+1 })
	if _, ok := stage.named("Always allowed: " + title); !ok {
		t.Fatalf("no snackbar says what was allowed for good; on screen: %v", stage.names())
	}
	if stage.shell.router.Modal {
		t.Fatal("a dialog stands in the way of the answer")
	}
	undo, ok := stage.named("Undo")
	if !ok {
		t.Fatalf("the snackbar offers no Undo; on screen: %v", stage.names())
	}
	stage.clickAt(centre(undo.Desc.Bounds))
	stage.await("the grant is taken back", func() bool { return grants() == before })
	if _, ok := stage.named("Taken back. It asks again next time."); !ok {
		t.Fatalf("nothing says the grant was taken back; on screen: %v", stage.names())
	}
}
