package ledger

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"

	"go.etcd.io/bbolt"
)

// Cooldown rests a provider, or one of its models, until a time. Model is
// empty for the whole provider.
type Cooldown struct {
	Provider string    `json:"provider"`
	Model    string    `json:"model,omitempty"`
	Until    time.Time `json:"until"`
	Reason   string    `json:"reason"`
}

func cooldownKey(provider, model string) []byte {
	return []byte(provider + "\x00" + model)
}

// SetCooldown rests c.Provider or c.Model until c.Until.
func (d *DB) SetCooldown(c Cooldown) error {
	c.Until = c.Until.UTC()
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return d.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketCooldowns).Put(cooldownKey(c.Provider, c.Model), data)
	})
}

// ProviderCooldown is the whole provider's rest at now, if any.
func (d *DB) ProviderCooldown(provider string, now time.Time) (Cooldown, bool, error) {
	var c Cooldown
	found := false
	err := d.db.View(func(tx *bbolt.Tx) error {
		value := tx.Bucket(bucketCooldowns).Get(cooldownKey(provider, ""))
		if value == nil {
			return nil
		}
		found = true
		return json.Unmarshal(value, &c)
	})
	if err != nil || !found || !c.Until.After(now) {
		return Cooldown{}, false, err
	}
	return c, true, nil
}

// ModelCooldowns are the provider's models resting at now, by model id, read
// in one pass: a provider may list hundreds of models.
func (d *DB) ModelCooldowns(provider string, now time.Time) (map[string]Cooldown, error) {
	cooling := make(map[string]Cooldown)
	prefix := cooldownKey(provider, "")
	err := d.db.View(func(tx *bbolt.Tx) error {
		c := tx.Bucket(bucketCooldowns).Cursor()
		for key, value := c.Seek(prefix); key != nil && bytes.HasPrefix(key, prefix); key, value = c.Next() {
			if len(key) == len(prefix) {
				continue
			}
			var rest Cooldown
			if err := json.Unmarshal(value, &rest); err != nil {
				return err
			}
			if rest.Until.After(now) {
				cooling[rest.Model] = rest
			}
		}
		return nil
	})
	return cooling, err
}

// Cooldowns are every rest at now.
func (d *DB) Cooldowns(now time.Time) ([]Cooldown, error) {
	var all []Cooldown
	err := d.db.View(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketCooldowns).ForEach(func(_, value []byte) error {
			var rest Cooldown
			if err := json.Unmarshal(value, &rest); err != nil {
				return err
			}
			if rest.Until.After(now) {
				all = append(all, rest)
			}
			return nil
		})
	})
	return all, err
}

// ClearCooldowns ends every rest of a provider and its models, as when its
// key was replaced.
func (d *DB) ClearCooldowns(provider string) error {
	prefix := cooldownKey(provider, "")
	return d.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCooldowns)
		var keys [][]byte
		c := b.Cursor()
		for key, _ := c.Seek(prefix); key != nil && bytes.HasPrefix(key, prefix); key, _ = c.Next() {
			keys = append(keys, bytes.Clone(key))
		}
		for _, key := range keys {
			if err := b.Delete(key); err != nil {
				return err
			}
		}
		return nil
	})
}

// EndRests ends every rest, of a provider or one of its models, whose
// reason is reason, and returns the providers that had one, as when the
// keys behind a "bad key" rest may have been replaced.
func (d *DB) EndRests(reason string) ([]string, error) {
	var providers []string
	err := d.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(bucketCooldowns)
		var keys [][]byte
		err := b.ForEach(func(key, value []byte) error {
			var rest Cooldown
			if err := json.Unmarshal(value, &rest); err != nil {
				return err
			}
			if rest.Reason == reason {
				keys = append(keys, bytes.Clone(key))
				if !slices.Contains(providers, rest.Provider) {
					providers = append(providers, rest.Provider)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		for _, key := range keys {
			if err := b.Delete(key); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(providers)
	return providers, nil
}
