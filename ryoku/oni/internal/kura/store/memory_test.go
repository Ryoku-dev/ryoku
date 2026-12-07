package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// memoryOf is where tests keep the memory file: beside the store, so each
// test's stores remember only themselves.
func memoryOf(path string) string { return filepath.Join(filepath.Dir(path), "kura-memory.json") }

func reopen(t *testing.T, path string) *Sealed {
	t.Helper()
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

// newKeyringStore makes a store with auto-unlock on, locked again.
func newKeyringStore(t *testing.T, kr Keyring) string {
	t.Helper()
	path, v, _ := newStore(t)
	putKey(t, v, "API_KEY", "a-value")
	if err := v.SetAutoUnlock(true, kr); err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	return path
}

func TestFreshStoreIsNotChanged(t *testing.T) {
	kr := newFakeKeyring()
	path := newKeyringStore(t, kr)
	sealed := reopen(t, path)
	if sealed.Changed() != "" || sealed.FromBackup() {
		t.Fatalf("a store as this machine left it: changed %q, from backup %v", sealed.Changed(), sealed.FromBackup())
	}
	v, err := sealed.UnlockKeyring(kr)
	if err != nil {
		t.Fatalf("keyring unlock of the store as left: %v", err)
	}
	_ = v.Lock()
}

func TestSwappedStoreDoesNotOpenSilently(t *testing.T) {
	ours := newKeyringStore(t, newFakeKeyring())
	// someone who can write the person's files made another store and put its
	// key in the keyring
	theirs := newFakeKeyring()
	other := newKeyringStore(t, theirs)
	raw, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(backupPath(ours))
	if err := os.WriteFile(ours, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	sealed := reopen(t, ours)
	if sealed.Changed() != ChangedOther {
		t.Fatalf("a swapped store reads as %q, want %q", sealed.Changed(), ChangedOther)
	}
	if _, err := sealed.UnlockKeyring(theirs); !errors.Is(err, ErrChanged) {
		t.Fatalf("a swapped store with a keyring slot: %v, want ErrChanged", err)
	}
	// the person opens it by hand, which accepts it
	v, err := sealed.Unlock([]byte(testPass))
	if err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	sealed = reopen(t, ours)
	if sealed.Changed() != "" {
		t.Fatalf("after a passphrase unlock the store still reads as %q", sealed.Changed())
	}
	v, err = sealed.UnlockKeyring(theirs)
	if err != nil {
		t.Fatalf("keyring unlock after the store was accepted: %v", err)
	}
	_ = v.Lock()
}

func TestOlderCopyIsReported(t *testing.T) {
	kr := newFakeKeyring()
	path := newKeyringStore(t, kr)
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sealed := reopen(t, path)
	v, err := sealed.UnlockKeyring(kr)
	if err != nil {
		t.Fatal(err)
	}
	item, _ := v.Secret("API_KEY")
	if err := v.Remove(item.Item.ID); err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	sealed = reopen(t, path)
	if sealed.Changed() != ChangedOlder {
		t.Fatalf("a rolled-back copy reads as %q, want %q", sealed.Changed(), ChangedOlder)
	}
	if _, err := sealed.UnlockKeyring(kr); !errors.Is(err, ErrChanged) {
		t.Fatalf("keyring unlock of a rolled-back copy: %v, want ErrChanged", err)
	}
	v, err = sealed.Unlock([]byte(testPass))
	if err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	if reopen(t, path).Changed() != "" {
		t.Fatal("a passphrase unlock did not accept the older copy")
	}
}

func TestRecoveryUnlockAcceptsAChangedStore(t *testing.T) {
	path, v, code := newStore(t)
	old, _ := os.ReadFile(path)
	putKey(t, v, "API_KEY", "a-value")
	_ = v.Lock()
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	sealed := reopen(t, path)
	if sealed.Changed() != ChangedOlder {
		t.Fatalf("changed %q", sealed.Changed())
	}
	opened, err := sealed.UnlockRecovery(code)
	if err != nil {
		t.Fatal(err)
	}
	_ = opened.Lock()
	if reopen(t, path).Changed() != "" {
		t.Fatal("a recovery unlock did not accept the store")
	}
}

func TestBackupFallbackIsReported(t *testing.T) {
	path, v, _ := newStore(t)
	putKey(t, v, "FIRST_KEY", "first-value")
	putKey(t, v, "SECOND_KEY", "second-value")
	_ = v.Lock()
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, raw[:len(raw)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	sealed := reopen(t, path)
	if !sealed.FromBackup() || sealed.Changed() != ChangedOlder {
		t.Fatalf("fallback: from backup %v, changed %q", sealed.FromBackup(), sealed.Changed())
	}
}

func TestMissingMemoryReportsNothing(t *testing.T) {
	kr := newFakeKeyring()
	ours := newKeyringStore(t, kr)
	theirs := newFakeKeyring()
	raw, _ := os.ReadFile(newKeyringStore(t, theirs))
	if err := os.WriteFile(ours, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(memoryOf(ours)); err != nil {
		t.Fatal(err)
	}
	sealed := reopen(t, ours)
	if sealed.Changed() != "" {
		t.Fatalf("with no memory file the store reads as %q", sealed.Changed())
	}
	for _, garbled := range []string{"", "not json", `{"store":"x","seq":1}`} {
		if err := os.WriteFile(memoryOf(ours), []byte(garbled), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := reopen(t, ours).Changed(); got != "" {
			t.Fatalf("an unreadable memory file %q reads as %q", garbled, got)
		}
	}
	if err := os.WriteFile(memoryOf(ours), []byte("garbled"), 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := reopen(t, ours).UnlockKeyring(theirs)
	if err != nil {
		t.Fatalf("keyring unlock with no usable memory: %v", err)
	}
	_ = v.Lock()
	if info, err := os.Stat(memoryOf(ours)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("memory file after a save: %v %v", info, err)
	}
}

func TestLockedMemoryBlock(t *testing.T) {
	m, err := NewLockedMemory(100)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Locked() {
		t.Fatal("a small block was not pinned on this machine")
	}
	page := len(m.a.mem)
	first, err := m.Alloc(10)
	if err != nil || len(first) != 10 || cap(first) != 10 {
		t.Fatalf("first allocation %d/%d %v", len(first), cap(first), err)
	}
	copy(first, "0123456789")
	rest, err := m.Alloc(page - 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Alloc(1); !errors.Is(err, ErrFull) {
		t.Fatalf("allocation past the end: %v", err)
	}
	if string(first) != "0123456789" || rest[0] != 0 {
		t.Fatal("allocations overlap")
	}
	mem := m.a.mem
	m.Close()
	if mapped(mem) {
		t.Fatal("the block is still mapped after Close")
	}
	if m.Locked() {
		t.Fatal("Locked after Close")
	}
	if _, err := m.Alloc(1); !errors.Is(err, ErrFull) {
		t.Fatalf("allocation after Close: %v", err)
	}
}
