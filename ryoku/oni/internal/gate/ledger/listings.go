package ledger

import (
	"bytes"

	"go.etcd.io/bbolt"
)

// Listings are the kept provider model listings, by provider id, as the
// discovery package encoded them.
func (d *DB) Listings() (map[string][]byte, error) {
	listings := make(map[string][]byte)
	err := d.db.View(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketListings).ForEach(func(key, value []byte) error {
			listings[string(key)] = bytes.Clone(value)
			return nil
		})
	})
	return listings, err
}

// PutListing keeps a provider's model listing.
func (d *DB) PutListing(provider string, data []byte) error {
	return d.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketListings).Put([]byte(provider), data)
	})
}
