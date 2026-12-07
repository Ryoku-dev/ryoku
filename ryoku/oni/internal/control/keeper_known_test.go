package control

import (
	"os"
	"path/filepath"
	"testing"

	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// sealedStore makes a store at path, locks it and returns the file's bytes.
func sealedStore(t *testing.T, path, memory string) []byte {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	v, _, err := store.Create(path, memory, []byte("a passphrase for the test"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The app reads Kura's state at login, before anything has started the
// keeper, so a stopped keeper must tell from the files alone whether the
// store is this machine's own, and must not repeat what a keeper that has
// since ended said about a file that is no longer there.
func TestAStoppedKeeperReportsTheFileItFinds(t *testing.T) {
	harnesstest.Home(t)
	if _, err := paths.EnsureState(); err != nil {
		t.Fatal(err)
	}
	k := &keeper{}

	if st := k.known(); st.Exists || !st.Locked || st.Changed != "" || st.FromBackup {
		t.Fatalf("with no store the state is %+v", st)
	}

	sealedStore(t, paths.KuraDB(), paths.KuraMemory())
	if st := k.known(); !st.Exists || !st.Locked || st.Changed != "" || st.FromBackup {
		t.Fatalf("with this machine's own store the state is %+v", st)
	}

	another := sealedStore(t, filepath.Join(t.TempDir(), "kura.db"), "")
	if err := os.WriteFile(paths.KuraDB(), another, 0o600); err != nil {
		t.Fatal(err)
	}
	if st := k.known(); !st.Exists || st.Changed != wire.KuraChangedOther {
		t.Fatalf("with another store in its place the state is %+v", st)
	}

	k.last = &wire.KuraState{Exists: true, AutoUnlock: true, FromBackup: true, Changed: wire.KuraChangedOlder, IdleMinutes: 30}
	for _, p := range []string{paths.KuraDB(), paths.KuraBackup()} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	st := k.known()
	if st.Exists || st.AutoUnlock || st.FromBackup || st.Changed != "" {
		t.Fatalf("after the store was removed the state still says %+v", st)
	}
	if st.IdleMinutes != 30 {
		t.Fatalf("the last known options were dropped: %+v", st)
	}
}
