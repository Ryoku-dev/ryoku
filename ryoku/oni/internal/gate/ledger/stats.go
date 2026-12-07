package ledger

import (
	"bytes"
	"encoding/json"
	"time"

	"go.etcd.io/bbolt"
)

// Stat is a model's last successful answer: how long the whole answer took
// and how long until its first piece.
type Stat struct {
	Latency time.Duration `json:"latency"`
	TTFB    time.Duration `json:"ttfb"`
	At      time.Time     `json:"at"`
}

func statKey(provider, model string) []byte {
	return []byte(provider + "\x00" + model)
}

// RecordSuccess keeps s as the model's last answer.
func (d *DB) RecordSuccess(provider, model string, s Stat) error {
	s.At = s.At.UTC()
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return d.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketStats).Put(statKey(provider, model), data)
	})
}

// Stats are the provider's models' last answers, by model id.
func (d *DB) Stats(provider string) (map[string]Stat, error) {
	stats := make(map[string]Stat)
	prefix := statKey(provider, "")
	err := d.db.View(func(tx *bbolt.Tx) error {
		c := tx.Bucket(bucketStats).Cursor()
		for key, value := c.Seek(prefix); key != nil && bytes.HasPrefix(key, prefix); key, value = c.Next() {
			var s Stat
			if err := json.Unmarshal(value, &s); err != nil {
				return err
			}
			stats[string(key[len(prefix):])] = s
		}
		return nil
	})
	return stats, err
}
