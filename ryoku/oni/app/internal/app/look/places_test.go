package look

import "testing"

func TestCrumbsLeaveOutEmptyParts(t *testing.T) {
	if got := Crumb("Projects", "", "hyperion", "Graph"); got != "Projects › hyperion › Graph" {
		t.Errorf("crumb = %q", got)
	}
	if got := Crumb("", "Projects", ""); got != "Projects" {
		t.Errorf("crumb of one part = %q", got)
	}
}
