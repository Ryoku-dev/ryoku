package agentdesktop

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// Near words on one line join; a wide gap, a new line, a guess and a lone
// mark do not.
func TestScreenLinesGroupsWhatCanBeClicked(t *testing.T) {
	row := func(block, line, x, y, w, h, conf, text string) string {
		return strings.Join([]string{"5", "1", block, "1", line, "1", x, y, w, h, conf, text}, "\t")
	}
	tsv := strings.Join([]string{
		"level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext",
		"4\t1\t1\t1\t1\t0\t10\t10\t300\t20\t-1\t",
		row("1", "1", "10", "10", "40", "20", "96", "Now"),
		row("1", "1", "58", "12", "60", "18", "91", "Playing"),
		row("1", "1", "300", "10", "50", "20", "95", "Pause"),
		row("1", "2", "10", "50", "40", "20", "30", "Ghost"),
		row("1", "2", "60", "50", "10", "20", "90", "|"),
		row("2", "1", "10", "90", "70", "20", "88", "Library"),
	}, "\n")
	got := screenLines([]byte(tsv))
	want := []screenLine{
		{"Now Playing", []int{10, 10, 108, 20}},
		{"Pause", []int{300, 10, 50, 20}},
		{"Library", []int{10, 90, 70, 20}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

// Text read from the screen has no accessibility object, so only a click
// can reach it.
func TestScreenTextOnlyClicks(t *testing.T) {
	_, err := clickScreenText(context.Background(), "set", "e3", uiRef{Box: []int{1, 2, 3, 4}})
	if err == nil || !strings.Contains(err.Error(), "only be clicked") {
		t.Fatalf("set on screen text: %v", err)
	}
}
