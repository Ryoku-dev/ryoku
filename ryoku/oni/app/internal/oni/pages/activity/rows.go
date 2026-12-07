package activity

import (
	"time"

	"ryoku/oni/wire"
)

type rowKind uint8

const (
	// rowDay heads the entries of one day.
	rowDay rowKind = iota
	// rowEntry is one entry.
	rowEntry
	// rowBundle is a run of model requests that went as asked, told as one.
	rowBundle
)

// row is one line of the list.
type row struct {
	kind rowKind
	// key names the row from one build to the next, so what the reader
	// opened stays open while entries arrive around it.
	key string

	// day is the row's day at midnight; count is how many entries a day
	// head stands for, zero while the day may go on past what was read.
	day   time.Time
	count int

	entry wire.Entry
	// bundle is a bundle's requests, newest first.
	bundle []wire.Entry

	// first and last say where the day's rail starts and ends.
	first, last bool
}

// plain reports whether a model request is one of the many that need no
// line of their own: answered, by the first model tried.
func plain(e wire.Entry) bool {
	if e.Kind != kindModel || e.Outcome != "ok" {
		return false
	}
	attempts, ok := number(e.Fields["attempts"])
	return !ok || attempts <= 1
}

// build turns entries, newest first, into the list's rows: a head for each
// day and a row for each entry. With fold on, the plain model requests of
// one hour become one row that stands where the newest of them would. A
// harness at work sends one between every two things it does, so told one
// by one they bury what was asked and done; told by the hour they are a
// figure beside it. more says older entries exist, so the last day's count
// is not yet known.
func build(entries []wire.Entry, zone *time.Location, fold, more bool) []row {
	hour := func(e wire.Entry) string { return time.UnixMilli(e.Time).In(zone).Format("2006-01-02T15") }
	hours := map[string][]wire.Entry{}
	if fold {
		for _, e := range entries {
			if plain(e) {
				hours[hour(e)] = append(hours[hour(e)], e)
			}
		}
	}
	rows := make([]row, 0, len(entries)+8)
	head := -1
	var day time.Time
	endDay := func() {
		if head >= 0 && len(rows) > head+1 {
			rows[len(rows)-1].last = true
		}
	}
	told := map[string]bool{}
	for _, e := range entries {
		var run []wire.Entry
		if fold && plain(e) {
			if run = hours[hour(e)]; len(run) > 1 && told[hour(e)] {
				continue
			}
		}
		when := time.UnixMilli(e.Time).In(zone)
		if head < 0 || !sameDay(when, day) {
			endDay()
			day = time.Date(when.Year(), when.Month(), when.Day(), 0, 0, 0, 0, zone)
			head = len(rows)
			rows = append(rows, row{kind: rowDay, key: "day:" + day.Format("2006-01-02"), day: day})
		}
		r := row{kind: rowEntry, key: e.ID, day: day, entry: e, first: len(rows) == head+1}
		rows[head].count++
		if len(run) > 1 {
			// named by its hour: requests join it as they finish and the row stays itself
			told[hour(e)] = true
			r.kind, r.key, r.bundle = rowBundle, "bundle:"+hour(e), run
			rows[head].count += len(run) - 1
		}
		rows = append(rows, r)
	}
	endDay()
	if more && head >= 0 {
		rows[head].count = 0
	}
	return rows
}
