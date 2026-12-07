package workview

import (
	"fmt"
	"strings"

	"ryoku-i18n"

	"ryoku/oni/app/internal/protocol"
)

// Note is a review comment pinned to a line of a checkout's diff. It lives
// in the window, not in the daemon: it is a thought on the way to the chat
// that will act on it, sent once and then gone.
type Note struct {
	ID   string
	File string
	Line int
	// Side is "new" for a line the change has, "old" for one it removed.
	Side string
	Text string
}

// Notes are the review comments of every checkout, shared by every place
// that shows its Changes: a comment made in a chat's panel is in Work's
// Changes tab, and the other way round. Only the window's goroutine uses it.
type Notes struct {
	byCheckout map[string][]Note
	next       int
}

// Book is the window's review comments.
var Book Notes

// Add pins a comment to a line of a checkout.
func (n *Notes) Add(checkout, file string, line int, side, text string) {
	text = strings.TrimSpace(text)
	if checkout == "" || file == "" || line <= 0 || text == "" {
		return
	}
	if n.byCheckout == nil {
		n.byCheckout = make(map[string][]Note)
	}
	n.next++
	n.byCheckout[checkout] = append(n.byCheckout[checkout], Note{
		ID: fmt.Sprintf("note-%d", n.next), File: file, Line: line, Side: side, Text: text,
	})
}

// Remove takes a comment away before it was sent.
func (n *Notes) Remove(checkout, id string) {
	kept := n.byCheckout[checkout][:0:0]
	for _, note := range n.byCheckout[checkout] {
		if note.ID != id {
			kept = append(kept, note)
		}
	}
	if len(kept) == 0 {
		delete(n.byCheckout, checkout)
		return
	}
	n.byCheckout[checkout] = kept
}

// Clear drops every comment of a checkout, once they were sent.
func (n *Notes) Clear(checkout string) { delete(n.byCheckout, checkout) }

// Count is how many comments a checkout holds.
func (n *Notes) Count(checkout string) int { return len(n.byCheckout[checkout]) }

// Of is a checkout's comments, in the order they were made.
func (n *Notes) Of(checkout string) []Note { return n.byCheckout[checkout] }

// pins is the diff's view of a checkout's comments.
func (n *Notes) pins(checkout string) []protocol.ReviewComment {
	notes := n.byCheckout[checkout]
	if len(notes) == 0 {
		return nil
	}
	pins := make([]protocol.ReviewComment, len(notes))
	for index, note := range notes {
		pins[index] = protocol.ReviewComment{ID: note.ID, Worktree: checkout, Path: note.File, Line: note.Line, Side: note.Side, Text: note.Text}
	}
	return pins
}

// Message is every comment of a checkout as the one message a chat gets:
// each as file:line and what was said, so the agent can go to the place.
func (n *Notes) Message(checkout string) string {
	notes := n.byCheckout[checkout]
	if len(notes) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString(i18n.T("Review comments on the changes in this checkout. Please go through each one:"))
	out.WriteString("\n")
	for _, note := range notes {
		where := fmt.Sprintf("%s:%d", note.File, note.Line)
		if note.Side == "old" {
			where += " " + i18n.T("(a removed line)")
		}
		out.WriteString("\n- ")
		out.WriteString(where)
		out.WriteString("\n  ")
		out.WriteString(strings.ReplaceAll(note.Text, "\n", "\n  "))
	}
	return out.String()
}

// commentsWords is how many comments wait to be sent.
func commentsWords(n int) string {
	if n == 1 {
		return i18n.T("Send 1 comment")
	}
	return i18n.Tf("Send %d comments", n)
}
