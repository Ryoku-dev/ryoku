// Package ledger is the Gate's record book: hourly usage counters, the most
// recent requests, cooldowns, per-model latency, provider allowances, tools
// tests and the model listing cache, in one bbolt file. It counts and
// times requests; it never holds a prompt, an answer or a key.
package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.etcd.io/bbolt"
)

var (
	bucketUsage     = []byte("usage")
	bucketRecent    = []byte("recent")
	bucketCooldowns = []byte("cooldowns")
	bucketStats     = []byte("stats")
	bucketLimits    = []byte("limits")
	bucketListings  = []byte("listings")
	bucketTools     = []byte("tools")
	// bucketRetired are buckets of an older Oni, dropped when the ledger
	// opens: provider balances read from account endpoints
	bucketRetired = [][]byte{[]byte("credits")}
)

// DB is an open ledger.
type DB struct {
	db *bbolt.DB
}

// Open opens or creates the ledger at path, its directory included.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create the ledger directory: %w", err)
	}
	db, err := bbolt.Open(path, 0o600, &bbolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("open the ledger: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("secure the ledger: %w", err)
	}
	err = db.Update(func(tx *bbolt.Tx) error {
		for _, name := range [][]byte{bucketUsage, bucketRecent, bucketCooldowns, bucketStats, bucketLimits, bucketListings, bucketTools} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return err
			}
		}
		for _, name := range bucketRetired {
			if tx.Bucket(name) != nil {
				if err := tx.DeleteBucket(name); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("prepare the ledger: %w", err)
	}
	d := &DB{db: db}
	if err := d.PruneUsage(time.Now().Add(-UsageKept)); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("prune the ledger: %w", err)
	}
	return d, nil
}

// Close closes the ledger.
func (d *DB) Close() error {
	return d.db.Close()
}
