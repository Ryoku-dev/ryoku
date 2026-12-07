package workview

import (
	"strings"
	"testing"
)

// what the chat is told: every comment as file:line and its words, in the order they were written
func TestTheMessageListsEachCommentWhereItWasMade(t *testing.T) {
	var book Notes
	book.Add("/w/a", "account/package.json", 3, "old", "Keep npm\nfor the CI job.")
	book.Add("/w/a", "package.json", 12, "new", "  Why this version?  ")
	book.Add("/w/a", "ignored.go", 0, "new", "no line")
	book.Add("/w/a", "blank.go", 4, "new", "   ")
	book.Add("/w/b", "other.go", 1, "new", "another checkout")

	message := book.Message("/w/a")
	for _, want := range []string{
		"account/package.json:3 (a removed line)\n  Keep npm\n  for the CI job.",
		"package.json:12\n  Why this version?",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("the message lacks %q:\n%s", want, message)
		}
	}
	if strings.Contains(message, "ignored.go") || strings.Contains(message, "blank.go") || strings.Contains(message, "other.go") {
		t.Fatalf("the message holds a comment that is not one of this checkout's:\n%s", message)
	}
	if first, second := strings.Index(message, "account/package.json"), strings.Index(message, "package.json:12"); first > second {
		t.Fatalf("the comments are out of the order they were written:\n%s", message)
	}
}

// a comment taken away before sending is not sent, and sending ends the others
func TestRemovedAndSentCommentsAreGone(t *testing.T) {
	var book Notes
	book.Add("/w", "a.go", 1, "new", "first")
	book.Add("/w", "b.go", 2, "new", "second")
	book.Remove("/w", book.Of("/w")[0].ID)
	if message := book.Message("/w"); strings.Contains(message, "first") || !strings.Contains(message, "b.go:2") {
		t.Fatalf("the removed comment was kept or the other one lost:\n%s", message)
	}
	book.Remove("/w", book.Of("/w")[0].ID)
	if book.Count("/w") != 0 || book.Message("/w") != "" {
		t.Fatal("a checkout with no comments still has a message")
	}
	book.Add("/w", "c.go", 3, "new", "third")
	book.Clear("/w")
	if book.Count("/w") != 0 {
		t.Fatal("sent comments were kept")
	}
}
