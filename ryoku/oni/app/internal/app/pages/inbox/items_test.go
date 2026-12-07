package inbox

import (
	"testing"
	"time"

	"gioui.org/layout"
)

func TestTheFeedIsOrderedByCareThenByExpiry(t *testing.T) {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	items := []item{
		{key: "bot-old", kind: kindBot, asked: at.Add(-3 * time.Hour)},
		{key: "question", kind: kindQuestion, asked: at.Add(-time.Hour)},
		{key: "bot-new", kind: kindBot, asked: at.Add(-time.Minute)},
		{key: "later", kind: kindApproval, asked: at, expires: at.Add(80 * time.Second)},
		{key: "high-later", kind: kindApproval, high: true, asked: at, expires: at.Add(90 * time.Second)},
		{key: "sooner", kind: kindApproval, asked: at.Add(time.Second), expires: at.Add(30 * time.Second)},
		{key: "high-sooner", kind: kindApproval, high: true, asked: at, expires: at.Add(20 * time.Second)},
		{key: "no-expiry", kind: kindApproval, asked: at.Add(-time.Hour)},
	}
	sortItems(items)
	var got []string
	for _, it := range items {
		got = append(got, it.key)
	}
	want := []string{"high-sooner", "high-later", "sooner", "later", "no-expiry", "question", "bot-old", "bot-new"}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("the feed stands %v, want %v", got, want)
		}
	}
}

func TestOnlyALowRiskApprovalOrAQuestionAnswersFromItsFoldedRow(t *testing.T) {
	for name, check := range map[string]struct {
		it    item
		quick bool
	}{
		"low risk":     {item{kind: kindApproval}, true},
		"high risk":    {item{kind: kindApproval, high: true}, false},
		"question":     {item{kind: kindQuestion}, true},
		"bot question": {item{kind: kindBot}, true},
		"bot sends":    {item{kind: kindBot, exact: "Hi Ana"}, false},
	} {
		if check.it.quick() != check.quick {
			t.Errorf("%s: quick is %v, want %v", name, check.it.quick(), check.quick)
		}
	}
	if !(item{kind: kindBot, exact: "Hi Ana"}).sendsWords() {
		t.Error("a bot's question that carries what would go out does not have its words read first")
	}
}

func TestDenyIsTheFilledAnswerOfAHighRiskApproval(t *testing.T) {
	p, c := New(), &card{}
	for _, high := range []bool{true, false} {
		answers := p.answersOf(nil, c, item{kind: kindApproval, high: high}, false)
		if len(answers) != 2 || answers[0].label != "Deny" || answers[1].label != "Allow once" {
			t.Fatalf("high %v: the answers are %+v, want Deny then Allow once", high, answers)
		}
		if answers[0].gold != high || answers[1].gold == high {
			t.Fatalf("high %v: Deny filled %v, Allow once filled %v", high, answers[0].gold, answers[1].gold)
		}
	}
}

func TestAFoldedHighRiskRowOffersOnlyReview(t *testing.T) {
	p, c := New(), &card{}
	answers := p.quickAnswers(layout.Context{}, nil, c, item{kind: kindApproval, high: true})
	if len(answers) != 1 || answers[0].label != "Review" || answers[0].gold {
		t.Fatalf("the folded risky row offers %+v", answers)
	}
	answers = p.quickAnswers(layout.Context{}, nil, c, item{kind: kindApproval})
	if len(answers) != 2 {
		t.Fatalf("the folded low-risk row offers %d answers, want Deny and Allow once", len(answers))
	}
	// what a bot would send reads first, whatever it asks
	sends := item{kind: kindBot, exact: "Hi Ana"}
	if answers := p.quickAnswers(layout.Context{}, nil, c, sends); len(answers) != 1 || answers[0].label != "Review" {
		t.Fatalf("the folded bot request that sends offers %+v", answers)
	}
}
