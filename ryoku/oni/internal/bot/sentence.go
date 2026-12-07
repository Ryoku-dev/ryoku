package bot

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// clockTimesMax is how many times of day a sentence names one by one before
// it says them as a repeat across hours.
const clockTimesMax = 8

// dayRule is which dates a schedule runs on, as a sentence says it: doms nil
// means any day of the month, dows nil any day of the week. Either marks the
// cron day rule's "or" when both day fields are restricted.
type dayRule struct {
	doms, dows []int
	either     bool
}

func (s *cronSchedule) dayRule() dayRule {
	doms, dows := values(s.dom), values(s.dow)
	anyDom, anyDow := len(doms) == 31, len(dows) == 7
	if !s.domStar && !s.dowStar {
		if anyDom || anyDow {
			return dayRule{}
		}
		return dayRule{doms: doms, dows: dows, either: true}
	}
	var rule dayRule
	if !anyDom {
		rule.doms = doms
	}
	if !anyDow {
		rule.dows = dows
	}
	return rule
}

// Sentence says when the schedule runs in plain words: "Every weekday at
// 09:00", "Every week on Mon and Thu at 08:00", "At 09:15 and 17:15 on
// weekdays in March".
func (s *cronSchedule) Sentence() string {
	minutes, hours, months := values(s.minute), values(s.hour), values(s.month)
	rule := s.dayRule()
	explicit := len(hours) < 24 && len(hours)*len(minutes) <= clockTimesMax
	if explicit && len(months) == 12 && !rule.either {
		times := clockList(hours, minutes)
		switch {
		case rule.doms == nil && rule.dows == nil:
			return fmt.Sprintf("Every day at %s", times)
		case rule.doms == nil && isWeekdays(rule.dows):
			return fmt.Sprintf("Every weekday at %s", times)
		case rule.doms == nil && len(rule.dows) == 1:
			return fmt.Sprintf("Every %s at %s", dayName(rule.dows[0]), times)
		case rule.doms == nil:
			return fmt.Sprintf("Every week on %s at %s", dayList(rule.dows), times)
		case rule.dows == nil && len(rule.doms) == 1:
			return fmt.Sprintf("On day %d of every month at %s", rule.doms[0], times)
		case rule.dows == nil:
			return fmt.Sprintf("On days %s of every month at %s", numberList(rule.doms), times)
		}
	}
	times := timesPhrase(hours, minutes, explicit)
	day := dayPhrase(rule, explicit)
	month := ""
	if len(months) < 12 {
		month = monthList(months)
	}
	switch {
	case day == "" && month == "":
		return times
	case month == "":
		return fmt.Sprintf("%s %s", times, day)
	case day == "":
		return fmt.Sprintf("%s in %s", times, month)
	}
	return fmt.Sprintf("%s %s in %s", times, day, month)
}

// timesPhrase says the times of day a schedule runs at. Explicit names
// each time; otherwise the runs repeat through the hours.
func timesPhrase(hours, minutes []int, explicit bool) string {
	every := len(minutes) == 60
	step := minuteStep(minutes)
	if len(hours) == 24 {
		switch {
		case every:
			return ("Every minute")
		case step > 0:
			return fmt.Sprintf("Every %d minutes", step)
		}
		return fmt.Sprintf("Every hour at %s", pastList(minutes))
	}
	if explicit {
		return fmt.Sprintf("At %s", clockList(hours, minutes))
	}
	spans := spanList(hours, minutes[0], minutes[len(minutes)-1])
	switch {
	case every:
		return fmt.Sprintf("Every minute from %s", spans)
	case step > 0:
		return fmt.Sprintf("Every %d minutes from %s", step, spans)
	}
	return fmt.Sprintf("At %s past each hour from %s", pastList(minutes), spans)
}

// dayPhrase says the dates a schedule runs on; empty when it runs every day
// and the times already say so.
func dayPhrase(rule dayRule, explicit bool) string {
	switch {
	case rule.either:
		return fmt.Sprintf("on day %s of the month or on %s", numberList(rule.doms), dayList(rule.dows))
	case rule.doms != nil && rule.dows != nil:
		return fmt.Sprintf("on day %s of the month when it falls on %s", numberList(rule.doms), dayList(rule.dows))
	case rule.doms != nil:
		return fmt.Sprintf("on day %s of the month", numberList(rule.doms))
	case isWeekdays(rule.dows):
		return ("on weekdays")
	case slices.Equal(rule.dows, []int{0, 6}):
		return ("on weekends")
	case rule.dows != nil:
		return fmt.Sprintf("on %s", dayList(rule.dows))
	case explicit:
		return ("every day")
	}
	return ""
}

// minuteStep is S when the minutes are exactly 0, S, 2S and so on through
// the hour, else 0.
func minuteStep(minutes []int) int {
	if len(minutes) < 2 || minutes[0] != 0 {
		return 0
	}
	step := minutes[1]
	if step == 1 || 60%step != 0 || len(minutes) != 60/step {
		return 0
	}
	for i, m := range minutes {
		if m != i*step {
			return 0
		}
	}
	return step
}

func isWeekdays(dows []int) bool { return slices.Equal(dows, []int{1, 2, 3, 4, 5}) }

func clock(hour, minute int) string { return fmt.Sprintf("%02d:%02d", hour, minute) }

func clockList(hours, minutes []int) string {
	var items []string
	for _, h := range hours {
		for _, m := range minutes {
			items = append(items, clock(h, m))
		}
	}
	return join(items)
}

func pastList(minutes []int) string {
	items := make([]string, len(minutes))
	for i, m := range minutes {
		items[i] = fmt.Sprintf(":%02d", m)
	}
	return join(items)
}

// spanList says runs of consecutive hours as "09:00 to 17:30", from the
// first run in the run's first hour to the last in its last hour.
func spanList(hours []int, first, last int) string {
	var items []string
	for i := 0; i < len(hours); {
		j := i
		for j+1 < len(hours) && hours[j+1] == hours[j]+1 {
			j++
		}
		items = append(items, fmt.Sprintf("%s to %s", clock(hours[i], first), clock(hours[j], last)))
		i = j + 1
	}
	return join(items)
}

func numberList(numbers []int) string {
	items := make([]string, len(numbers))
	for i, n := range numbers {
		items[i] = strconv.Itoa(n)
	}
	return join(items)
}

// dayList names days of the week in short, Monday first.
func dayList(dows []int) string {
	ordered := slices.Clone(dows)
	slices.SortFunc(ordered, func(a, b int) int { return (a+6)%7 - (b+6)%7 })
	items := make([]string, len(ordered))
	for i, d := range ordered {
		items[i] = dayShort(d)
	}
	return join(items)
}

func monthList(months []int) string {
	items := make([]string, len(months))
	for i, m := range months {
		items[i] = monthName(m)
	}
	return join(items)
}

// join lists items as "a, b and c".
func join(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return fmt.Sprintf("%s and %s", strings.Join(items[:len(items)-1], ", "), items[len(items)-1])
}

func dayName(d int) string {
	switch d {
	case 1:
		return ("Monday")
	case 2:
		return ("Tuesday")
	case 3:
		return ("Wednesday")
	case 4:
		return ("Thursday")
	case 5:
		return ("Friday")
	case 6:
		return ("Saturday")
	}
	return ("Sunday")
}

func dayShort(d int) string {
	switch d {
	case 1:
		return ("Mon")
	case 2:
		return ("Tue")
	case 3:
		return ("Wed")
	case 4:
		return ("Thu")
	case 5:
		return ("Fri")
	case 6:
		return ("Sat")
	}
	return ("Sun")
}

func monthName(m int) string {
	switch m {
	case 1:
		return ("January")
	case 2:
		return ("February")
	case 3:
		return ("March")
	case 4:
		return ("April")
	case 5:
		return ("May")
	case 6:
		return ("June")
	case 7:
		return ("July")
	case 8:
		return ("August")
	case 9:
		return ("September")
	case 10:
		return ("October")
	case 11:
		return ("November")
	}
	return ("December")
}
