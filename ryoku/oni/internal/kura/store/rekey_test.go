package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// files reads kura.db and kura.db.bak as they are now.
func files(t *testing.T, path string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, p := range []string{path, backupPath(path)} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Base(p), err)
		}
		out[filepath.Base(p)] = raw
	}
	return out
}

// unlockCopy opens raw as a store of its own, the way someone holding a
// copy of the file would.
func unlockCopy(t *testing.T, raw []byte, open func(*Sealed) (*Vault, error)) error {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kura.db")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		return err
	}
	v, err := open(sealed)
	if err == nil {
		_ = v.Lock()
	}
	return err
}

func withPassphrase(pass string) func(*Sealed) (*Vault, error) {
	return func(s *Sealed) (*Vault, error) { return s.Unlock([]byte(pass)) }
}

func withCode(code string) func(*Sealed) (*Vault, error) {
	return func(s *Sealed) (*Vault, error) { return s.UnlockRecovery(code) }
}

func TestPassphraseChangeLocksOutEveryOldCopy(t *testing.T) {
	path, v, code := newStore(t)
	putKey(t, v, "FIRST_KEY", "first-value")
	putKey(t, v, "SECOND_KEY", "second-value")
	before := files(t, path)
	oldKey, err := OpenDataKey(before["kura.db"], []byte(testPass))
	if err != nil {
		t.Fatalf("the old passphrase does not open the copy taken before: %v", err)
	}
	next := "a whole new passphrase"
	if err := v.ChangePassphrase([]byte(next)); err != nil {
		t.Fatal(err)
	}
	after := files(t, path)
	for name, raw := range after {
		if _, err := OpenDataKey(raw, []byte(testPass)); err == nil {
			t.Errorf("the old passphrase still opens %s", name)
		}
		if OpensBody(raw, oldKey) {
			t.Errorf("the data key from a copy taken before the change decrypts %s", name)
		}
		if err := unlockCopy(t, raw, withPassphrase(testPass)); !errors.Is(err, ErrWrongPassphrase) {
			t.Errorf("old passphrase on %s: %v, want ErrWrongPassphrase", name, err)
		}
		if err := unlockCopy(t, raw, withPassphrase(next)); err != nil {
			t.Errorf("new passphrase on %s: %v", name, err)
		}
		if err := unlockCopy(t, raw, withCode(code)); err != nil {
			t.Errorf("the recovery code stopped working on %s after a passphrase change: %v", name, err)
		}
	}
	if got := secretValue(t, v, "SECOND_KEY"); got != "second-value" {
		t.Fatalf("value after the change %q", got)
	}
	// later ordinary writes keep a backup of the new generation only
	putKey(t, v, "THIRD_KEY", "third-value")
	for name, raw := range files(t, path) {
		if OpensBody(raw, oldKey) {
			t.Errorf("the old data key decrypts %s after a later write", name)
		}
	}
}

func TestRecoveryCodeSurvivesAutoUnlockOnAndOff(t *testing.T) {
	path, v, code := newStore(t)
	putKey(t, v, "API_KEY", "a-value")
	kr := newFakeKeyring()
	if err := v.SetAutoUnlock(true, kr); err != nil {
		t.Fatal(err)
	}
	for name, raw := range files(t, path) {
		if err := unlockCopy(t, raw, withCode(code)); err != nil {
			t.Errorf("recovery code with auto-unlock on, %s: %v", name, err)
		}
	}
	id := v.StoreID()
	keptPrivate, _ := kr.Lookup(id)
	if err := v.SetAutoUnlock(false, kr); err != nil {
		t.Fatal(err)
	}
	for name, raw := range files(t, path) {
		if err := unlockCopy(t, raw, withCode(code)); err != nil {
			t.Errorf("recovery code with auto-unlock off, %s: %v", name, err)
		}
		if err := unlockCopy(t, raw, withPassphrase(testPass)); err != nil {
			t.Errorf("passphrase with auto-unlock off, %s: %v", name, err)
		}
		stale := newFakeKeyring()
		_ = stale.Store(id, keptPrivate)
		if err := unlockCopy(t, raw, func(s *Sealed) (*Vault, error) { return s.UnlockKeyring(stale) }); err == nil {
			t.Errorf("the keyring key from before still opens %s", name)
		}
	}
}

func TestNewRecoveryRetiresTheOldCodeEverywhere(t *testing.T) {
	path, v, oldCode := newStore(t)
	putKey(t, v, "FIRST_KEY", "first-value")
	putKey(t, v, "SECOND_KEY", "second-value")
	before := files(t, path)["kura.db"]
	if err := unlockCopy(t, before, withCode(oldCode)); err != nil {
		t.Fatalf("the old code does not open the copy taken before: %v", err)
	}
	oldKey, err := OpenDataKey(before, []byte(testPass))
	if err != nil {
		t.Fatal(err)
	}
	newCode, err := v.NewRecovery()
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range files(t, path) {
		if err := unlockCopy(t, raw, withCode(oldCode)); !errors.Is(err, ErrWrongCode) {
			t.Errorf("old code on %s: %v, want ErrWrongCode", name, err)
		}
		if OpensBody(raw, oldKey) {
			t.Errorf("the data key from before decrypts %s", name)
		}
		if err := unlockCopy(t, raw, withCode(newCode)); err != nil {
			t.Errorf("new code on %s: %v", name, err)
		}
		if err := unlockCopy(t, raw, withPassphrase(testPass)); err != nil {
			t.Errorf("the passphrase stopped working on %s after a new code: %v", name, err)
		}
	}
}
