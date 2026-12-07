package ledger

import (
	"encoding/binary"
	"encoding/json"
	"time"

	"go.etcd.io/bbolt"
)

// RecentCap is how many request rows the ledger keeps.
const RecentCap = 1000

// Row is one request as the Gate answered it: who asked, in which protocol,
// for what, who answered and how it went. It never holds the request's or
// the answer's text.
type Row struct {
	Time time.Time `json:"time"`
	// Client is the client id; empty for Oni's own work.
	Client string `json:"client,omitempty"`
	// Protocol is the protocol the client spoke.
	Protocol string `json:"protocol,omitempty"`
	// Requested is the model name the client sent.
	Requested string `json:"requested,omitempty"`
	Provider  string `json:"provider,omitempty"`
	// Model is the answering model's id at its provider.
	Model      string        `json:"model,omitempty"`
	Attempts   int           `json:"attempts,omitempty"`
	Input      int64         `json:"input,omitempty"`
	Output     int64         `json:"output,omitempty"`
	CacheRead  int64         `json:"cacheRead,omitempty"`
	CacheWrite int64         `json:"cacheWrite,omitempty"`
	Duration   time.Duration `json:"duration,omitempty"`
	// Status is how the request ended, such as ok, failed or cancelled.
	Status string `json:"status"`
	// Reason is why the answering model answered, or why none did.
	Reason string `json:"reason,omitempty"`
	// Stream says the client asked for its answer streamed.
	Stream bool `json:"stream,omitempty"`
	// Saved is the bytes the token savers took out of the request.
	Saved int64 `json:"saved,omitempty"`
	// TTFB is how long the first byte of the answer took to leave.
	TTFB time.Duration `json:"ttfb,omitempty"`
	// Passthrough marks a request sent to the harness's own host with the
	// harness's own sign-in.
	Passthrough bool `json:"passthrough,omitempty"`
}

// Append keeps row as the newest, dropping the oldest past RecentCap.
func (d *DB) Append(row Row) error {
	data, err := json.Marshal(row)
	if err != nil {
		return err
	}
	return d.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketRecent)
		seq, err := b.NextSequence()
		if err != nil {
			return err
		}
		if err := b.Put(seqKey(seq), data); err != nil {
			return err
		}
		if seq <= RecentCap {
			return nil
		}
		return b.Delete(seqKey(seq - RecentCap))
	})
}

// Recent returns up to limit rows, newest first, of those answered before
// before; a zero before means now.
func (d *DB) Recent(limit int, before time.Time) ([]Row, error) {
	if limit <= 0 || limit > RecentCap {
		limit = RecentCap
	}
	var rows []Row
	err := d.db.View(func(tx *bbolt.Tx) error {
		c := tx.Bucket(bucketRecent).Cursor()
		for key, value := c.Last(); key != nil && len(rows) < limit; key, value = c.Prev() {
			var row Row
			if err := json.Unmarshal(value, &row); err != nil {
				continue
			}
			if !before.IsZero() && !row.Time.Before(before) {
				continue
			}
			rows = append(rows, row)
		}
		return nil
	})
	return rows, err
}

func seqKey(seq uint64) []byte {
	key := make([]byte, 8)
	binary.BigEndian.PutUint64(key, seq)
	return key
}
