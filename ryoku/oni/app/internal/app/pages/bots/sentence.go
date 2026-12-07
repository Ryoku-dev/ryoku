package bots

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// heard is what a sentence that describes a schedule says: when, as five
// cron fields, and what to do. Cron is empty when the sentence names no
// time it can be sure of; a time is never guessed or moved.
type heard struct {
	Cron  string
	Brief string
	Title string
}

var (
	everyMinutes = regexp.MustCompile(`(?i)\bevery\s+(\d+)\s*(?:min|mins|minutes)\b`)
	everyHours   = regexp.MustCompile(`(?i)\bevery\s+(\d+)\s*(?:h|hours)\b`)
	hourly       = regexp.MustCompile(`(?i)\b(?:every\s+hour|hourly)\b`)
	weekdays     = regexp.MustCompile(`(?i)\b(?:every\s+weekday|on\s+weekdays|weekdays)\b`)
	weekends     = regexp.MustCompile(`(?i)\b(?:every\s+weekend|on\s+weekends|weekends)\b`)
	daily        = regexp.MustCompile(`(?i)\b(?:every\s+day|daily|each\s+day)\b`)
	mornings     = regexp.MustCompile(`(?i)\b(?:every\s+morning|mornings)\b`)
	evenings     = regexp.MustCompile(`(?i)\b(?:every\s+evening|evenings)\b`)
	nightly      = regexp.MustCompile(`(?i)\b(?:every\s+night|nightly|each\s+night)\b`)
	dayNames     = regexp.MustCompile(`(?i)\b(?:every\s+|on\s+)?(mon|tue|wed|thu|fri|sat|sun)(?:day|sday|nesday|rsday|urday)?s?\b`)
	atTime       = regexp.MustCompile(`(?i)\bat\s+(\d{1,2})(?::(\d{2}))?\s*(am|pm)?\b`)
)

var dayNumber = map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}

// hear reads a sentence such as "every weekday at 9, check the mail" into
// a schedule's when and what. It reads only what it is sure of.
func hear(sentence string) heard {
	rest := strings.TrimSpace(sentence)
	cut := func(re *regexp.Regexp) []string {
		m := re.FindStringSubmatch(rest)
		if m != nil {
			rest = strings.Replace(rest, m[0], " ", 1)
		}
		return m
	}
	hour, minute, timed := -1, 0, false
	if m := cut(atTime); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		switch strings.ToLower(m[3]) {
		case "pm":
			if h < 12 {
				h += 12
			}
		case "am":
			if h == 12 {
				h = 0
			}
		}
		if h <= 23 && mi <= 59 {
			hour, minute, timed = h, mi, true
		}
	}
	days := ""
	switch {
	case cut(everyMinutes) != nil:
		m := everyMinutes.FindStringSubmatch(sentence)
		n, _ := strconv.Atoi(m[1])
		if n >= 15 && n < 60 {
			return finish(fmt.Sprintf("*/%d * * * *", n), rest)
		}
		return finish("", rest)
	case cut(everyHours) != nil:
		m := everyHours.FindStringSubmatch(sentence)
		n, _ := strconv.Atoi(m[1])
		if n >= 1 && n < 24 {
			return finish(fmt.Sprintf("%d */%d * * *", minute, n), rest)
		}
		return finish("", rest)
	case cut(hourly) != nil:
		return finish(fmt.Sprintf("%d * * * *", minute), rest)
	case cut(weekdays) != nil:
		days = "1-5"
	case cut(weekends) != nil:
		days = "0,6"
	case cut(mornings) != nil:
		days = "*"
		if !timed {
			hour, timed = 8, true
		}
	case cut(evenings) != nil:
		days = "*"
		if !timed {
			hour, timed = 18, true
		}
	case cut(nightly) != nil:
		days = "*"
		if !timed {
			hour, timed = 3, true
		}
	case cut(daily) != nil:
		days = "*"
	default:
		var list []string
		for {
			m := cut(dayNames)
			if m == nil {
				break
			}
			list = append(list, strconv.Itoa(dayNumber[strings.ToLower(m[1])]))
		}
		days = strings.Join(list, ",")
	}
	if !timed || days == "" {
		return finish("", rest)
	}
	return finish(fmt.Sprintf("%d %d * * %s", minute, hour, days), rest)
}

// finish tidies what is left of the sentence into the brief and a title.
func finish(cron, rest string) heard {
	brief := strings.Join(strings.Fields(rest), " ")
	brief = strings.TrimLeftFunc(brief, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) })
	brief = strings.TrimRightFunc(brief, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	for _, lead := range []string{"and ", "then ", "to "} {
		brief = strings.TrimPrefix(brief, lead)
	}
	if brief != "" {
		brief = strings.ToUpper(brief[:1]) + brief[1:]
	}
	title := brief
	if words := strings.Fields(title); len(words) > 4 {
		title = strings.Join(words[:4], " ")
	}
	title = strings.TrimRightFunc(title, unicode.IsPunct)
	return heard{Cron: cron, Brief: brief, Title: title}
}
