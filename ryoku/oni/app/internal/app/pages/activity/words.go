package activity

import (
	"time"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// the header's one sentence: today's entries in view, and how many failed
func stateSentence(now time.Time, entries []protocol.Activity) string {
	today, failed := 0, 0
	for _, entry := range entries {
		if local, at := now.Local(), entry.Time.Local(); local.Year() != at.Year() || local.YearDay() != at.YearDay() {
			continue
		}
		today++
		if !entry.OK {
			failed++
		}
	}
	switch {
	case today == 0:
		return i18n.T("Nothing new today.")
	case today == 1 && failed == 1:
		return i18n.T("One entry today, and it failed.")
	case today == 1:
		return i18n.T("One entry today.")
	case failed > 0:
		return i18n.Tf("%s entries today, %d failed.", look.CountStart(today), failed)
	}
	return i18n.Tf("%s entries today.", look.CountStart(today))
}

// the day an entry belongs to, as its group is titled
func dayTitle(now, at time.Time) string {
	local, today := at.Local(), now.Local()
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local) }
	switch int(day(today).Sub(day(local)).Hours() / 24) {
	case 0:
		return i18n.T("Today")
	case 1:
		return i18n.T("Yesterday")
	}
	if local.Year() != today.Year() {
		return i18n.Tf("%s %s", i18n.T(local.Weekday().String()), local.Format("2 Jan 2006"))
	}
	return i18n.Tf("%s %s", i18n.T(local.Weekday().String()), local.Format("2 Jan"))
}
