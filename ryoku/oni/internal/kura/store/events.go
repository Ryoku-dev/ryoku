package store

import (
	"bytes"
	"strings"
	"time"
	"unicode/utf8"
)

// keepEvents is how many events the store keeps, newest last.
const keepEvents = 2000

// minScrubbed is the shortest value AppendEvent looks for in an event's
// text; shorter ones would match ordinary words.
const minScrubbed = 6

// Event is one use of Kura, a refusal, an unlock or a change. It never
// holds a value. Times in the ring only grow, so a time is a page boundary.
type Event struct {
	Seq       uint64    `json:"seq"`
	Time      time.Time `json:"time"`
	Item      string    `json:"item"`
	Kind      string    `json:"kind"`
	Target    string    `json:"target"`
	Requester string    `json:"requester"`
	Verdict   string    `json:"verdict"`
	Outcome   string    `json:"outcome"`
	Note      string    `json:"note,omitempty"`
}

// AppendEvent records an event and returns it with its sequence number. A
// stored value found in its text is replaced by the item's name, long text
// is cut, a time not after the last event's moves just past it, and the
// event is written with the next change or Flush.
func (v *Vault) AppendEvent(e Event) (Event, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return Event{}, ErrLocked
	}
	if e.Time.IsZero() {
		e.Time = v.now()
	}
	// whole, strictly increasing milliseconds, so a millisecond on the wire
	// is a page boundary no two events share
	e.Time = e.Time.UTC().Truncate(time.Millisecond)
	if n := len(v.data.Events); n > 0 && !e.Time.After(v.data.Events[n-1].Time) {
		e.Time = v.data.Events[n-1].Time.Add(time.Millisecond)
	}
	for _, field := range []*string{&e.Item, &e.Kind, &e.Target, &e.Requester, &e.Verdict, &e.Outcome, &e.Note} {
		*field = eventText(v.data.scrub(*field))
	}
	v.data.EventSeq++
	e.Seq = v.data.EventSeq
	v.data.Events = append(v.data.Events, e)
	if extra := len(v.data.Events) - keepEvents; extra > 0 {
		v.data.Events = append(v.data.Events[:0:0], v.data.Events[extra:]...)
	}
	v.dirty = true
	return e, nil
}

// Events lists up to limit events from before that time (all when it is
// zero), newest first.
func (v *Vault) Events(limit int, before time.Time) ([]Event, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return nil, ErrLocked
	}
	if limit <= 0 || limit > keepEvents {
		limit = keepEvents
	}
	events := []Event{}
	for i := len(v.data.Events) - 1; i >= 0 && len(events) < limit; i-- {
		if e := v.data.Events[i]; before.IsZero() || e.Time.Before(before) {
			events = append(events, e)
		}
	}
	return events, nil
}

// scrub replaces every stored value of at least minScrubbed bytes in text
// with [NAME], without ever turning a value into a string.
func (b *body) scrub(text string) string {
	if len(text) < minScrubbed {
		return text
	}
	buf := []byte(text)
	changed := false
	for _, r := range b.Items {
		for _, value := range r.values {
			if len(value) < minScrubbed || bytes.Index(buf, value) < 0 {
				continue
			}
			mark := []byte("[" + r.Item.Name + "]")
			var out []byte
			for {
				i := bytes.Index(buf, value)
				if i < 0 {
					break
				}
				out = append(out, buf[:i]...)
				out = append(out, mark...)
				buf = buf[i+len(value):]
			}
			buf = append(out, buf...)
			changed = true
		}
	}
	if !changed {
		return text
	}
	return string(buf)
}

// eventText keeps an event's text on one line and within maxSubject
// characters.
func eventText(text string) string {
	text = strings.ToValidUTF8(text, "?")
	text = strings.Map(func(r rune) rune {
		if controlChars(r) {
			return ' '
		}
		return r
	}, text)
	if utf8.RuneCountInString(text) <= maxSubject {
		return text
	}
	return string([]rune(text)[:maxSubject-1]) + "…"
}
