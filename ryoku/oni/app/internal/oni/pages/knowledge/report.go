package knowledge

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"ryoku-i18n"
)

// report is the part of Prowl's own report this page reads, in the shape
// onid relays it (prowl.Report in the core module). A newer Prowl may say
// more; what is not named here is ignored.
type report struct {
	Available bool      `json:"available"`
	Binary    string    `json:"binary"`
	Projects  []project `json:"projects"`
	Savings   savings   `json:"savings"`
}

// savings is Prowl's estimate of what answering from the index spared.
type savings struct {
	Queries     int64 `json:"queries"`
	SavedTokens int64 `json:"saved_tokens"`
}

// project is one indexed root. Error is set when Prowl could not read it;
// the root is then listed with nothing else known.
type project struct {
	Root   string `json:"root"`
	Name   string `json:"name"`
	Status struct {
		Counts struct {
			Files   int `json:"files"`
			Symbols int `json:"symbols"`
		} `json:"counts"`
		LastIndex string  `json:"last_index"`
		Savings   savings `json:"savings"`
	} `json:"status"`
	Error string `json:"error"`
}

func parseReport(raw json.RawMessage) (report, bool) {
	var r report
	if json.Unmarshal(raw, &r) != nil {
		return report{}, false
	}
	return r, true
}

// readable counts the projects Prowl could read.
func (r report) readable() int {
	n := 0
	for _, p := range r.Projects {
		if p.Error == "" {
			n++
		}
	}
	return n
}

func (r report) has(root string) bool {
	for _, p := range r.Projects {
		if p.Root == root {
			return true
		}
	}
	return false
}

// indexLayouts are the ways a Prowl release has written the time of its last
// index.
var indexLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05"}

// indexed is when the project was last indexed, if Prowl said so in a form
// this page knows.
func (p project) indexed() (time.Time, bool) {
	text := strings.TrimSpace(p.Status.LastIndex)
	for _, form := range indexLayouts {
		if at, err := time.Parse(form, text); err == nil {
			return at, true
		}
	}
	if seconds, err := strconv.ParseInt(text, 10, 64); err == nil && seconds > 0 {
		return time.Unix(seconds, 0), true
	}
	return time.Time{}, false
}

// age says how long ago the project was indexed, as a person would.
func (p project) age(now time.Time) string {
	at, ok := p.indexed()
	if !ok {
		if text := strings.TrimSpace(p.Status.LastIndex); text != "" {
			return text
		}
		return i18n.T("not yet")
	}
	passed := now.Sub(at)
	switch {
	case passed < time.Minute:
		return i18n.T("just now")
	case passed < time.Hour:
		return i18n.Tf("%d min ago", int(passed/time.Minute))
	case passed < 24*time.Hour:
		return i18n.Tf("%d h ago", int(passed/time.Hour))
	case passed < 48*time.Hour:
		return i18n.T("yesterday")
	case passed < 60*24*time.Hour:
		return i18n.Tf("%d days ago", int(passed/(24*time.Hour)))
	}
	return at.In(now.Location()).Format("2 Jan 2006")
}

// unreadable turns the reason Prowl gave for a project it could not read
// into a sentence. The reasons are an exec error's own words, so the ones a
// person meets are named and the rest are quoted.
func unreadable(reason string) string {
	switch {
	case strings.Contains(reason, "no such file or directory"):
		return i18n.T("This folder is no longer there.")
	case strings.Contains(reason, "invalid prowl status"):
		return i18n.T("Prowl's answer for it could not be read.")
	case strings.Contains(reason, "killed"), strings.Contains(reason, "deadline"):
		return i18n.T("Prowl took too long to answer for it.")
	}
	return i18n.Tf("Prowl could not read it: %s.", strings.TrimRight(reason, "."))
}

// grouped writes an exact count with its thousands set apart: 91,207.
func grouped(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	var out strings.Builder
	out.WriteString(sign)
	lead := len(digits) % 3
	out.WriteString(digits[:lead])
	for at := lead; at < len(digits); at += 3 {
		if at > 0 {
			out.WriteByte(',')
		}
		out.WriteString(digits[at : at+3])
	}
	return out.String()
}

// tilde writes a path under the reader's home the short way.
func tilde(path, home string) string {
	if home == "" || home == "/" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+"/"); ok {
		return "~/" + rest
	}
	return path
}

// untilde is tilde undone, for a path the reader typed.
func untilde(path, home string) string {
	if home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return home + "/" + rest
	}
	return path
}
