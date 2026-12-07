package chats

import "testing"

// the widest words give way first, and words that already fit are left alone
func TestShareWidthsCutsTheWidestFirst(t *testing.T) {
	got := shareWidths(200, []int{80, 60, 120})
	if got[0] != 70 || got[1] != 60 || got[2] != 70 {
		t.Fatalf("shared widths = %v, want [70 60 70]", got)
	}
	if got := shareWidths(400, []int{80, 60, 120}); got[0] != 80 || got[1] != 60 || got[2] != 120 {
		t.Fatalf("words that fit were cut: %v", got)
	}
	for _, width := range shareWidths(10, []int{80, 60, 120}) {
		if width < 40 {
			t.Fatalf("a label was cut to %d, below a few letters", width)
		}
	}
}
