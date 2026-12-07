package ledger

import (
	"encoding/json"
	"time"

	"go.etcd.io/bbolt"
)

// ToolsTestKept is how long a tools test's result stands.
const ToolsTestKept = 24 * time.Hour

// ToolsTest is what a one-request tools test found of a model: whether it
// answered a forced dummy tool with a call, and when.
type ToolsTest struct {
	Tools bool      `json:"tools"`
	At    time.Time `json:"at"`
	// Reason says, for a model that called no tool, what it did instead.
	Reason string `json:"reason,omitempty"`
}

// PutToolsTest keeps a model's tools test.
func (d *DB) PutToolsTest(provider, model string, t ToolsTest) error {
	t.At = t.At.UTC()
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return d.db.Update(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketTools).Put(statKey(provider, model), data)
	})
}

// ToolsTests are the tests younger than ToolsTestKept at now, by
// provider/model; older ones are left out.
func (d *DB) ToolsTests(now time.Time) (map[string]ToolsTest, error) {
	tests := make(map[string]ToolsTest)
	err := d.db.View(func(tx *bbolt.Tx) error {
		return tx.Bucket(bucketTools).ForEach(func(key, value []byte) error {
			var t ToolsTest
			if json.Unmarshal(value, &t) != nil || now.Sub(t.At) >= ToolsTestKept {
				return nil
			}
			provider, model, ok := splitKey(key)
			if ok {
				tests[provider+"/"+model] = t
			}
			return nil
		})
	})
	return tests, err
}

func splitKey(key []byte) (string, string, bool) {
	for i, b := range key {
		if b == 0 {
			return string(key[:i]), string(key[i+1:]), true
		}
	}
	return "", "", false
}
