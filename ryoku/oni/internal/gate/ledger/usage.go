package ledger

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"go.etcd.io/bbolt"
)

// Key is what one counter is kept for. Client is empty for Oni's own work.
type Key struct {
	Client   string
	Provider string
	Model    string
}

// Counts are one counter's figures. TTFBSum is in milliseconds over
// TTFBCount answers. Saved is the token savers' estimate of tokens kept out
// of requests.
type Counts struct {
	Requests   int64 `json:"requests,omitempty"`
	Failures   int64 `json:"failures,omitempty"`
	Input      int64 `json:"input,omitempty"`
	Output     int64 `json:"output,omitempty"`
	CacheRead  int64 `json:"cacheRead,omitempty"`
	CacheWrite int64 `json:"cacheWrite,omitempty"`
	Saved      int64 `json:"saved,omitempty"`
	TTFBSum    int64 `json:"ttfbSum,omitempty"`
	TTFBCount  int64 `json:"ttfbCount,omitempty"`
}

// Add adds o to c.
func (c *Counts) Add(o Counts) {
	c.Requests += o.Requests
	c.Failures += o.Failures
	c.Input += o.Input
	c.Output += o.Output
	c.CacheRead += o.CacheRead
	c.CacheWrite += o.CacheWrite
	c.Saved += o.Saved
	c.TTFBSum += o.TTFBSum
	c.TTFBCount += o.TTFBCount
}

// Bucket is the width of one point of a usage series.
type Bucket int

const (
	Hour Bucket = iota
	Day
)

// Group is what usage series are split by.
type Group int

const (
	// None gives one series for everything.
	None Group = iota
	Client
	Provider
	// Model names each series provider/model.
	Model
)

// Series is the counts of one group, one point per bucket of the report.
type Series struct {
	Name   string
	Points []Counts
}

// Report is usage over a span. Every series has one point for each start,
// zero where nothing was counted.
type Report struct {
	Bucket Bucket
	Starts []time.Time
	Series []Series
}

// MaxSeries is how many groups a report shows apart, those with the most
// tokens; the rest are summed as OtherSeries.
const MaxSeries = 50

// OtherSeries names the sum of the groups a report does not show apart.
const OtherSeries = "other"

// UsageKept is how long hourly counters are kept.
const UsageKept = 400 * 24 * time.Hour

// PruneUsage drops the counters of every hour before before.
func (d *DB) PruneUsage(before time.Time) error {
	limit := []byte(before.UTC().Truncate(time.Hour).Format(hourLayout))
	return d.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketUsage)
		var old [][]byte
		c := b.Cursor()
		for key, _ := c.First(); key != nil && bytes.Compare(key, limit) < 0; key, _ = c.Next() {
			old = append(old, bytes.Clone(key))
		}
		for _, key := range old {
			if err := b.Delete(key); err != nil {
				return err
			}
		}
		return nil
	})
}

// maxBuckets bounds one report: over a year of hours.
const maxBuckets = 9000

const hourLayout = "2006010215"

func usageKey(at time.Time, k Key) []byte {
	return []byte(at.UTC().Format(hourLayout) + "\x00" + k.Client + "\x00" + k.Provider + "\x00" + k.Model)
}

// Count adds c to the counter for k in the UTC hour of at.
func (d *DB) Count(at time.Time, k Key, c Counts) error {
	key := usageKey(at, k)
	return d.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketUsage)
		var kept Counts
		if value := b.Get(key); value != nil {
			if err := json.Unmarshal(value, &kept); err != nil {
				return err
			}
		}
		kept.Add(c)
		data, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		return b.Put(key, data)
	})
}

// Usage reports the counters from the bucket holding from up to to, in UTC
// hours or days, split by group.
func (d *DB) Usage(from, to time.Time, bucket Bucket, group Group) (Report, error) {
	report := Report{Bucket: bucket}
	start := floor(from, bucket)
	to = to.UTC()
	for at := start; at.Before(to) && from.Before(to); at = next(at, bucket) {
		if len(report.Starts) == maxBuckets {
			return Report{}, errors.New("That span is too long for one usage report; ask for days instead of hours, or a shorter span.")
		}
		report.Starts = append(report.Starts, at)
	}
	index := make(map[string]int)
	series := func(name string) []Counts {
		i, ok := index[name]
		if !ok {
			i = len(report.Series)
			index[name] = i
			report.Series = append(report.Series, Series{Name: name, Points: make([]Counts, len(report.Starts))})
		}
		return report.Series[i].Points
	}
	if group == None {
		series("")
	}
	if len(report.Starts) == 0 {
		return report, nil
	}
	low := []byte(start.Format(hourLayout))
	// each walks the counters in the span: once to rank the groups by
	// tokens, once to fill the series of the ones kept, so a report holds
	// at most MaxSeries series however many keys were counted
	each := func(visit func(name string, i int, counts Counts)) error {
		return d.db.View(func(tx *bbolt.Tx) error {
			c := tx.Bucket(bucketUsage).Cursor()
			for key, value := c.Seek(low); key != nil; key, value = c.Next() {
				parts := strings.Split(string(key), "\x00")
				if len(parts) != 4 {
					continue
				}
				hour, err := time.Parse(hourLayout, parts[0])
				if err != nil {
					continue
				}
				if !hour.Before(to) {
					break
				}
				i := bucketIndex(start, hour, bucket)
				if i < 0 || i >= len(report.Starts) {
					continue
				}
				var counts Counts
				if err := json.Unmarshal(value, &counts); err != nil {
					return err
				}
				visit(groupName(group, parts[1], parts[2], parts[3]), i, counts)
			}
			return nil
		})
	}
	tokens := make(map[string]int64)
	if err := each(func(name string, _ int, counts Counts) { tokens[name] += counts.Input + counts.Output }); err != nil {
		return Report{}, err
	}
	kept := make(map[string]bool, len(tokens))
	names := make([]string, 0, len(tokens))
	for name := range tokens {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		if tokens[a] != tokens[b] {
			return cmp.Compare(tokens[b], tokens[a])
		}
		return strings.Compare(a, b)
	})
	for i, name := range names {
		kept[name] = i < MaxSeries
	}
	err := each(func(name string, i int, counts Counts) {
		if !kept[name] {
			name = OtherSeries
		}
		series(name)[i].Add(counts)
	})
	if err != nil {
		return Report{}, err
	}
	slices.SortFunc(report.Series, func(a, b Series) int { return strings.Compare(a.Name, b.Name) })
	return report, nil
}

func groupName(group Group, client, provider, model string) string {
	switch group {
	case Client:
		return client
	case Provider:
		return provider
	case Model:
		return provider + "/" + model
	}
	return ""
}

func floor(at time.Time, bucket Bucket) time.Time {
	at = at.UTC()
	if bucket == Day {
		return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	}
	return at.Truncate(time.Hour)
}

func next(at time.Time, bucket Bucket) time.Time {
	if bucket == Day {
		return at.AddDate(0, 0, 1)
	}
	return at.Add(time.Hour)
}

func bucketIndex(start, hour time.Time, bucket Bucket) int {
	if hour.Before(start) {
		return -1
	}
	if bucket == Day {
		return int(floor(hour, Day).Sub(start) / (24 * time.Hour))
	}
	return int(hour.Sub(start) / time.Hour)
}
