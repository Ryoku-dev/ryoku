package knowledge

import (
	"strings"
	"testing"
	"time"
)

// joined is the text the rows of a sheet add up to.
func joined(rows []row) string {
	var out strings.Builder
	for index, set := range rows {
		if set.number > 0 && index > 0 {
			out.WriteByte('\n')
		}
		for _, part := range set.runs {
			out.WriteString(part.text)
		}
	}
	return out.String()
}

func TestSettingATextKeepsEveryCharacterAtAnyMeasure(t *testing.T) {
	text := "---\nname: ryoku-oni\n---\n\n<!-- a comment that is longer than a narrow measure allows -->\n\n# A heading\n\n" +
		"Use `ryoni tool` for local work: `apps open <desktop-id>` and averyveryverylongwordwithoutanyblankinitatall, then stop.\n" +
		"Two  blanks, a `` pair, an `unclosed quote and tr\u00e4iling w\u00f6rds.\n"
	for _, measure := range []int{8, 13, 24, 40, 96, 400} {
		rows := set(text, measure)
		if got, want := joined(rows), strings.TrimRight(text, "\n"); got != want {
			t.Errorf("at a measure of %d the rows read\n%q\nwant\n%q", measure, got, want)
		}
		for _, set := range rows {
			length := 0
			for _, part := range set.runs {
				length += len([]rune(part.text))
			}
			// the blanks that end a row may hang past the measure; its words may not
			if hung := length - len([]rune(strings.TrimRight(joined([]row{set}), " "))); length-hung > measure {
				t.Errorf("at a measure of %d a row holds %d characters: %q", measure, length-hung, joined([]row{set}))
			}
		}
	}
}

func TestSettingATextNumbersItsLinesAndInksItsParts(t *testing.T) {
	rows := set("---\ndescription: what it is for\n---\n\n# Title\nRun `ryoni context` first.\n", 80)
	want := []struct {
		number int
		runs   []run
	}{
		{1, []run{{"---", mark}}},
		{2, []run{{"description:", mark}, {" what it is for", said}}},
		{3, []run{{"---", mark}}},
		{4, nil},
		{5, []run{{"#", mark}, {" Title", title}}},
		{6, []run{{"Run ", said}, {"`", mark}, {"ryoni context", literal}, {"`", mark}, {" first.", said}}},
	}
	if len(rows) != len(want) {
		t.Fatalf("the text was set in %d rows, want %d: %+v", len(rows), len(want), rows)
	}
	for index, w := range want {
		got := rows[index]
		if got.number != w.number || len(got.runs) != len(w.runs) {
			t.Errorf("row %d is %+v, want %+v", index, got, w)
			continue
		}
		for at, part := range w.runs {
			if got.runs[at] != part {
				t.Errorf("row %d, part %d is %+v, want %+v", index, at, got.runs[at], part)
			}
		}
	}
	// a line too long for the measure goes on without a number of its own
	long := set("one two three four five six seven", 12)
	if len(long) < 3 || long[0].number != 1 || long[1].number != 0 || long[2].number != 0 {
		t.Errorf("a wrapped line is numbered %+v", long)
	}
}

func TestAProjectsAgeIsSaidAsAPersonWould(t *testing.T) {
	now := time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)
	for text, want := range map[string]string{
		now.Add(-20 * time.Second).Format(time.RFC3339):        "just now",
		now.Add(-18 * time.Minute).Format(time.RFC3339):        "18 min ago",
		now.Add(-5 * time.Hour).Format(time.RFC3339Nano):       "5 h ago",
		now.Add(-26 * time.Hour).Format("2006-01-02 15:04:05"): "yesterday",
		now.Add(-3 * 24 * time.Hour).Format(time.RFC3339):      "3 days ago",
		now.Add(-90 * 24 * time.Hour).Format(time.RFC3339):     "3 Sep 2026",
		"":                    "not yet",
		"the day before last": "the day before last",
	} {
		var p project
		p.Status.LastIndex = text
		if got := p.age(now); got != want {
			t.Errorf("an index written as %q reads %q, want %q", text, got, want)
		}
	}
}

func TestAnUnreadableProjectSaysWhyInWords(t *testing.T) {
	for reason, want := range map[string]string{
		"chdir /home/ana/Work/old: no such file or directory": "This folder is no longer there.",
		"invalid prowl status":                                "Prowl's answer for it could not be read.",
		"signal: killed":                                      "Prowl took too long to answer for it.",
		"exit status 1":                                       "Prowl could not read it: exit status 1.",
	} {
		if got := unreadable(reason); got != want {
			t.Errorf("the reason %q reads %q, want %q", reason, got, want)
		}
	}
}

func TestPathsUnderHomeAreShownAndTakenTheShortWay(t *testing.T) {
	home := "/home/ana"
	for path, short := range map[string]string{
		"/home/ana/Work/site": "~/Work/site", "/home/ana": "~", "/home/anabel/x": "/home/anabel/x", "/srv/code": "/srv/code",
	} {
		if got := tilde(path, home); got != short {
			t.Errorf("%q is shown as %q, want %q", path, got, short)
		}
		if got := untilde(short, home); got != path {
			t.Errorf("%q typed is taken as %q, want %q", short, got, path)
		}
	}
}
