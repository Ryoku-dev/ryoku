package e2e

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secretValue is a fresh value no file or output could hold by chance.
func secretValue(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// encodings are the forms a value is searched for: raw, base64 in both
// alphabets with and without padding, and hex in both cases.
func encodings(value string) map[string]string {
	b := []byte(value)
	return map[string]string{
		"raw":        value,
		"base64":     base64.StdEncoding.EncodeToString(b),
		"base64-raw": base64.RawStdEncoding.EncodeToString(b),
		"base64-url": base64.RawURLEncoding.EncodeToString(b),
		"hex":        hex.EncodeToString(b),
		"HEX":        strings.ToUpper(hex.EncodeToString(b)),
	}
}

// sweep fails the test for every file under the scenario's root and every
// captured output that holds one of values in any of its encodings.
func (h *home) sweep(t *testing.T, values ...string) {
	t.Helper()
	type place struct{ name, text string }
	var places []place
	err := filepath.WalkDir(h.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("could not sweep %s: %v", path, err)
			return nil
		}
		places = append(places, place{path, string(data)})
		return nil
	})
	must(t, err)
	h.mu.Lock()
	for _, o := range h.outputs {
		places = append(places, place{"output of " + o.label, o.text})
	}
	h.mu.Unlock()
	places = append(places, place{"onid and keeper output", h.daemonLog.String()})
	files := 0
	for _, p := range places {
		if !strings.HasPrefix(p.name, "output") && p.name != "onid and keeper output" {
			files++
		}
		for _, v := range values {
			for form, enc := range encodings(v) {
				if strings.Contains(p.text, enc) {
					t.Errorf("a stored value (%s form) is in %s", form, p.name)
				}
			}
		}
	}
	t.Logf("swept %d files and %d outputs for %d values", files, len(places)-files, len(values))
}
