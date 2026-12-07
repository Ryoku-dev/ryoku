package ledger

import (
	"encoding/json"
	"time"

	"go.etcd.io/bbolt"
)

// Credits is an account's balance as its provider reported it. Currency is
// an ISO code such as USD or CNY, or the provider's own unit such as pollen.
// Limit and Remaining are nil when the provider does not say; Used may then
// be the only figure. FreeTier marks an account that never bought credits.
type Credits struct {
	Limit     *float64  `json:"limit,omitempty"`
	Remaining *float64  `json:"remaining,omitempty"`
	Used      float64   `json:"used"`
	Currency  string    `json:"currency"`
	FreeTier  bool      `json:"freeTier,omitempty"`
	Seen      time.Time `json:"seen"`
}

// balanceRecord is what is kept of a provider's account: its last balance,
// and when its account was last asked, which paces the next ask across
// restarts whether or not that ask was answered.
type balanceRecord struct {
	Credits *Credits  `json:"credits,omitempty"`
	Asked   time.Time `json:"asked,omitempty"`
}

func (d *DB) balance(tx *bbolt.Tx, provider string) balanceRecord {
	var r balanceRecord
	if value := tx.Bucket(bucketCredits).Get([]byte(provider)); value != nil {
		if json.Unmarshal(value, &r) != nil {
			return balanceRecord{}
		}
	}
	return r
}

func (d *DB) updateBalance(provider string, change func(*balanceRecord)) error {
	return d.db.Update(func(tx *bbolt.Tx) error {
		r := d.balance(tx, provider)
		change(&r)
		data, err := json.Marshal(r)
		if err != nil {
			return err
		}
		return tx.Bucket(bucketCredits).Put([]byte(provider), data)
	})
}

// PutCredits keeps a provider's balance.
func (d *DB) PutCredits(provider string, c Credits) error {
	c.Seen = c.Seen.UTC()
	return d.updateBalance(provider, func(r *balanceRecord) { r.Credits = &c })
}

// Credits is a provider's last balance, nil when none was read.
func (d *DB) Credits(provider string) (*Credits, error) {
	var c *Credits
	err := d.db.View(func(tx *bbolt.Tx) error {
		c = d.balance(tx, provider).Credits
		return nil
	})
	return c, err
}

// MarkBalanceAsked records that a provider's account is being asked now.
func (d *DB) MarkBalanceAsked(provider string, at time.Time) error {
	return d.updateBalance(provider, func(r *balanceRecord) { r.Asked = at.UTC() })
}

// BalanceAsked is when a provider's account was last asked, zero when never.
func (d *DB) BalanceAsked(provider string) (time.Time, error) {
	var at time.Time
	err := d.db.View(func(tx *bbolt.Tx) error {
		at = d.balance(tx, provider).Asked
		return nil
	})
	return at, err
}

// ClearCredits forgets a provider's balance and when it was asked, as when
// its key was replaced and the old figures belong to another account.
func (d *DB) ClearCredits(provider string) error {
	return d.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketCredits).Delete([]byte(provider))
	})
}
