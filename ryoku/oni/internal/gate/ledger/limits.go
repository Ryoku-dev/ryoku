package ledger

import (
	"encoding/json"
	"slices"
	"time"

	"go.etcd.io/bbolt"
)

// Window spans, units and sources.
const (
	SpanMinute = "minute"
	SpanDay    = "day"
	SpanMonth  = "month"

	UnitRequests = "requests"
	UnitTokens   = "tokens"

	// FromHeaders is read from the rate-limit headers of a provider's answer.
	FromHeaders = "headers"
	// FromDocumented is the provider's published free limit.
	FromDocumented = "documented"
	// FromAccount is read from the provider's account endpoint.
	FromAccount = "account"
)

// Window is one allowance: Limit of Unit per Span. Remaining is nil when
// only the limit is known. Seen is when it was read, nil for a documented
// one.
type Window struct {
	Span      string     `json:"span"`
	Unit      string     `json:"unit"`
	Limit     int64      `json:"limit,omitempty"`
	Remaining *int64     `json:"remaining,omitempty"`
	Reset     *time.Time `json:"reset,omitempty"`
	Source    string     `json:"source"`
	Seen      *time.Time `json:"seen,omitempty"`
}

// ObserveLimits keeps the windows a provider's latest answer named, each in
// place of the kept one of the same span and unit; a kept window the answer
// did not name stays.
func (d *DB) ObserveLimits(provider string, fresh []Window) error {
	if len(fresh) == 0 {
		return nil
	}
	return d.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketLimits)
		var kept []Window
		if value := b.Get([]byte(provider)); value != nil {
			if err := json.Unmarshal(value, &kept); err != nil {
				kept = nil
			}
		}
		windows := slices.Clone(fresh)
		for _, old := range kept {
			if !slices.ContainsFunc(windows, func(w Window) bool { return w.Span == old.Span && w.Unit == old.Unit }) {
				windows = append(windows, old)
			}
		}
		SortWindows(windows)
		data, err := json.Marshal(windows)
		if err != nil {
			return err
		}
		return b.Put([]byte(provider), data)
	})
}

// Limits are the windows a provider's answers named, as kept.
func (d *DB) Limits(provider string) ([]Window, error) {
	var windows []Window
	err := d.db.View(func(tx *bbolt.Tx) error {
		if value := tx.Bucket(bucketLimits).Get([]byte(provider)); value != nil {
			return json.Unmarshal(value, &windows)
		}
		return nil
	})
	return windows, err
}

var spanOrder = map[string]int{SpanMinute: 0, SpanDay: 1, SpanMonth: 2}

// SortWindows orders windows minute, day, month, requests before tokens.
func SortWindows(windows []Window) {
	slices.SortStableFunc(windows, func(a, b Window) int {
		if a.Span != b.Span {
			return spanOrder[a.Span] - spanOrder[b.Span]
		}
		switch {
		case a.Unit < b.Unit:
			return -1
		case a.Unit > b.Unit:
			return 1
		}
		return 0
	})
}
