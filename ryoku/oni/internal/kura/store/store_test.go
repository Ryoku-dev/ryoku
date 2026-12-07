package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testPass = "correct horse battery"

func TestMain(m *testing.M) {
	slotCost = cost{Time: 1, Memory: 64, Threads: 1}
	slotFloor = cost{Time: 1, Memory: 32, Threads: 1}
	os.Exit(m.Run())
}

func newStore(t *testing.T) (string, *Vault, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kura", "kura.db")
	v, code, err := Create(path, memoryOf(path), []byte(testPass))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = v.Lock() })
	return path, v, code
}

func unlock(t *testing.T, path string) *Vault {
	t.Helper()
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	v, err := sealed.Unlock([]byte(testPass))
	if err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	t.Cleanup(func() { _ = v.Lock() })
	return v
}

func mustPut(t *testing.T, v *Vault, in ItemInput) Item {
	t.Helper()
	item, err := v.Put(in)
	if err != nil {
		t.Fatalf("Put %+v: %v", in, err)
	}
	return item
}

func putKey(t *testing.T, v *Vault, name, value string) Item {
	return mustPut(t, v, ItemInput{Kind: KindKey, Name: new(name), Value: []byte(value)})
}

func secretValue(t *testing.T, v *Vault, ref string) string {
	t.Helper()
	s, err := v.Secret(ref)
	if err != nil {
		t.Fatalf("Secret %s: %v", ref, err)
	}
	return string(s.Value)
}

func headerSeq(t *testing.T, path string) uint64 {
	t.Helper()
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return sealed.head.Seq
}

func TestCreateLockUnlockKeepsEverything(t *testing.T) {
	path, v, _ := newStore(t)
	if _, err := v.PutSet(Set{Name: "web"}); err != nil {
		t.Fatal(err)
	}
	putKey(t, v, "GITHUB_TOKEN", "ghp_secretvalue")
	mustPut(t, v, ItemInput{Kind: KindVariable, Name: new("DATABASE_URL"), Set: new("web"), Value: []byte("postgres://u:p@h/db\nsecond line")})
	mustPut(t, v, ItemInput{Kind: KindLogin, Name: new("Forge"), Username: new("ana"), Password: []byte("hunter22")})
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	if !Exists(path) {
		t.Fatal("Exists is false for a created store")
	}
	if _, _, err := Create(path, memoryOf(path), []byte(testPass)); !errors.Is(err, ErrExists) {
		t.Fatalf("Create over a store: %v, want ErrExists", err)
	}
	v = unlock(t, path)
	if got := secretValue(t, v, "GITHUB_TOKEN"); got != "ghp_secretvalue" {
		t.Fatalf("key value %q", got)
	}
	for _, ref := range []string{"web/DATABASE_URL", "oni://set/web/DATABASE_URL"} {
		if got := secretValue(t, v, ref); got != "postgres://u:p@h/db\nsecond line" {
			t.Fatalf("%s value %q", ref, got)
		}
	}
	if _, err := v.Secret("DATABASE_URL"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bare name of a set variable: %v, want ErrNotFound", err)
	}
	login, err := v.Login("Forge")
	if err != nil || string(login.Username) != "ana" || string(login.Password) != "hunter22" {
		t.Fatalf("Login: %+v %v", login, err)
	}
	if v.FromBackup() {
		t.Fatal("a sound store reads as recovered from backup")
	}
}

func TestWrongPassphraseAndCodeFail(t *testing.T) {
	path, v, code := newStore(t)
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sealed.Unlock([]byte("not the passphrase")); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	other, _, _ := newRecoveryCode()
	for _, bad := range []string{other, "", "AAAA-BBBB", code[:len(code)-1] + "Q"} {
		if bad == code {
			continue
		}
		if _, err := sealed.UnlockRecovery(bad); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("recovery code %q: %v, want ErrWrongCode", bad, err)
		}
	}
	typed := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	recovered, err := sealed.UnlockRecovery(typed)
	if err != nil {
		t.Fatalf("recovery code as typed: %v", err)
	}
	_ = recovered.Lock()
}

func TestEveryFlippedByteFails(t *testing.T) {
	path, v, _ := newStore(t)
	putKey(t, v, "API_KEY", "value-of-the-key")
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(backupPath(path)); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range original {
		changed := bytes.Clone(original)
		changed[i] ^= 0x01
		if err := os.WriteFile(path, changed, 0o600); err != nil {
			t.Fatal(err)
		}
		sealed, err := Open(path, memoryOf(path))
		if err != nil {
			continue
		}
		if opened, err := sealed.Unlock([]byte(testPass)); err == nil {
			_ = opened.Lock()
			t.Fatalf("byte %d flipped and the store still unlocked", i)
		}
	}
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	unlock(t, path)
}

func TestSwappedHeaderFails(t *testing.T) {
	pathA, a, _ := newStore(t)
	pathB, b, _ := newStore(t)
	putKey(t, a, "API_KEY", "store-a-value")
	putKey(t, b, "API_KEY", "store-b-value")
	_ = a.Lock()
	_ = b.Lock()
	rawA, _ := os.ReadFile(pathA)
	rawB, _ := os.ReadFile(pathB)
	imgA, err := parseImage(rawA)
	if err != nil {
		t.Fatal(err)
	}
	imgB, err := parseImage(rawB)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]byte{
		"header of B over body of A": append(bytes.Clone(imgB.prefix), imgA.body...),
		"header of A over body of B": append(bytes.Clone(imgA.prefix), imgB.body...),
	}
	for name, raw := range cases {
		path := filepath.Join(t.TempDir(), "kura.db")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		sealed, err := Open(path, memoryOf(path))
		if err != nil {
			continue
		}
		if opened, err := sealed.Unlock([]byte(testPass)); err == nil {
			_ = opened.Lock()
			t.Fatalf("%s unlocked", name)
		}
	}
	// a slot moved into another store must not open it either
	head := imgA.head
	head.Slots = imgB.head.Slots
	prefix, err := encodePrefix(head)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "kura.db")
	if err := os.WriteFile(path, append(prefix, imgA.body...), 0o600); err != nil {
		t.Fatal(err)
	}
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	// the slot is bound to store B, so it opens nothing of store A
	if opened, err := sealed.Unlock([]byte(testPass)); err == nil {
		_ = opened.Lock()
		t.Fatal("a slot moved in from another store opened it")
	}
}

func TestChangedPassphraseAndRenewedCodeRetireOldOnes(t *testing.T) {
	path, v, oldCode := newStore(t)
	next := []byte("a whole new passphrase")
	if err := v.ChangePassphrase(next); err != nil {
		t.Fatal(err)
	}
	newCode, err := v.NewRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if v.Verify([]byte(testPass)) || !v.Verify(next) {
		t.Fatal("Verify does not follow the passphrase change")
	}
	if err := v.ChangePassphrase([]byte("short")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("short passphrase: %v", err)
	}
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sealed.Unlock([]byte(testPass)); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("old passphrase: %v", err)
	}
	if _, err := sealed.UnlockRecovery(oldCode); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("old code: %v", err)
	}
	opened, err := sealed.Unlock(next)
	if err != nil {
		t.Fatalf("new passphrase: %v", err)
	}
	_ = opened.Lock()
	opened, err = sealed.UnlockRecovery(newCode)
	if err != nil {
		t.Fatalf("new code: %v", err)
	}
	_ = opened.Lock()
}

type fakeKeyring struct {
	mu   sync.Mutex
	keys map[string][]byte
}

func newFakeKeyring() *fakeKeyring { return &fakeKeyring{keys: map[string][]byte{}} }

func (f *fakeKeyring) Store(id string, key []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys[id] = bytes.Clone(key)
	return nil
}

func (f *fakeKeyring) Lookup(id string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key, ok := f.keys[id]
	if !ok {
		return nil, ErrKeyringMissing
	}
	return bytes.Clone(key), nil
}

func (f *fakeKeyring) Clear(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.keys, id)
	return nil
}

func TestKeyringSlotUnlocksAndGoesAwayWhenOff(t *testing.T) {
	path, v, _ := newStore(t)
	kr := newFakeKeyring()
	if err := v.SetAutoUnlock(true, kr); err != nil {
		t.Fatal(err)
	}
	id := v.StoreID()
	kept, _ := kr.Lookup(id)
	_ = v.Lock()
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	if !sealed.AutoUnlock() {
		t.Fatal("the header has no keyring slot")
	}
	if _, err := sealed.UnlockKeyring(newFakeKeyring()); !errors.Is(err, ErrKeyringMissing) {
		t.Fatalf("empty keyring: %v", err)
	}
	v, err = sealed.UnlockKeyring(kr)
	if err != nil {
		t.Fatalf("keyring unlock: %v", err)
	}
	if err := v.SetAutoUnlock(false, kr); err != nil {
		t.Fatal(err)
	}
	if _, err := kr.Lookup(id); err == nil {
		t.Fatal("turning auto-unlock off left the key in the keyring")
	}
	_ = v.Lock()
	sealed, err = Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	if sealed.AutoUnlock() {
		t.Fatal("the keyring slot is still in the header")
	}
	stale := newFakeKeyring()
	_ = stale.Store(id, kept)
	if _, err := sealed.UnlockKeyring(stale); !errors.Is(err, ErrNoKeyring) {
		t.Fatalf("old keyring key after turning off: %v, want ErrNoKeyring", err)
	}
}

func TestLockLeavesNoUsableHandle(t *testing.T) {
	path, v, _ := newStore(t)
	item := putKey(t, v, "API_KEY", "value-to-be-wiped")
	mustPut(t, v, ItemInput{Kind: KindLogin, Name: new("Site"), Username: new("ana"), Password: []byte("pass-to-be-wiped")})
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	if v.mem != nil || v.key != nil || v.data != nil {
		t.Fatal("the vault kept a reference to its key, values or arena")
	}
	if v.MemoryLocked() {
		t.Fatal("MemoryLocked after Lock")
	}
	calls := map[string]error{}
	_, calls["Items"] = v.Items(ItemFilter{})
	_, calls["Item"] = v.Item(item.ID)
	_, calls["Put"] = v.Put(ItemInput{Kind: KindKey, Name: new("OTHER_KEY"), Value: []byte("x-value")})
	calls["Remove"] = v.Remove(item.ID)
	_, calls["Secret"] = v.Secret("API_KEY")
	_, calls["Login"] = v.Login("Site")
	_, calls["Reveal"] = v.Reveal(item.ID, FieldValue)
	_, calls["Sets"] = v.Sets()
	_, calls["PutSet"] = v.PutSet(Set{Name: "web"})
	_, calls["Grants"] = v.Grants("")
	_, calls["AddGrant"] = v.AddGrant(GrantInput{ItemID: item.ID, Kind: "http", Requester: "r", Target: "t"})
	_, calls["Events"] = v.Events(10, time.Time{})
	_, calls["AppendEvent"] = v.AppendEvent(Event{Item: "API_KEY"})
	calls["CountUse"] = v.CountUse(item.ID, time.Now())
	calls["Flush"] = v.Flush()
	_, calls["Options"] = v.Options()
	calls["ChangePassphrase"] = v.ChangePassphrase([]byte("another passphrase"))
	_, calls["NewRecovery"] = v.NewRecovery()
	calls["SetAutoUnlock"] = v.SetAutoUnlock(true, newFakeKeyring())
	for name, err := range calls {
		if !errors.Is(err, ErrLocked) {
			t.Errorf("%s after Lock: %v, want ErrLocked", name, err)
		}
	}
	if v.Verify([]byte(testPass)) {
		t.Error("Verify succeeded after Lock")
	}
	// the writer lock is free again
	unlock(t, path)
}

func TestSecondWriterIsRefused(t *testing.T) {
	path, _, _ := newStore(t)
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sealed.Unlock([]byte(testPass)); !errors.Is(err, ErrBusy) {
		t.Fatalf("second unlock: %v, want ErrBusy", err)
	}
}

func TestBackupFallback(t *testing.T) {
	t.Run("leftover temp file is ignored", func(t *testing.T) {
		path, v, _ := newStore(t)
		putKey(t, v, "API_KEY", "current-value")
		_ = v.Lock()
		if err := os.WriteFile(path+".tmp", []byte("half written"), 0o600); err != nil {
			t.Fatal(err)
		}
		sealed, err := Open(path, memoryOf(path))
		if err != nil || sealed.FromBackup() {
			t.Fatalf("Open: %v, from backup %v", err, sealed != nil && sealed.FromBackup())
		}
		v = unlock(t, path)
		if secretValue(t, v, "API_KEY") != "current-value" {
			t.Fatal("wrong generation")
		}
	})
	t.Run("truncated main falls back and says so", func(t *testing.T) {
		path, v, _ := newStore(t)
		putKey(t, v, "FIRST_KEY", "first-value")
		putKey(t, v, "SECOND_KEY", "second-value")
		_ = v.Lock()
		raw, _ := os.ReadFile(path)
		if err := os.WriteFile(path, raw[:len(raw)-7], 0o600); err != nil {
			t.Fatal(err)
		}
		sealed, err := Open(path, memoryOf(path))
		if err != nil || !sealed.FromBackup() {
			t.Fatalf("Open: %v, want a fallback", err)
		}
		v = unlock(t, path)
		if !v.FromBackup() {
			t.Fatal("the vault does not say it read the backup")
		}
		if secretValue(t, v, "FIRST_KEY") != "first-value" {
			t.Fatal("the backup lost the first key")
		}
		if _, err := v.Secret("SECOND_KEY"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("the previous generation holds the newer key: %v", err)
		}
		putKey(t, v, "THIRD_KEY", "third-value")
		if v.FromBackup() {
			t.Fatal("still marked as from backup after a write")
		}
		_ = v.Lock()
		sealed, err = Open(path, memoryOf(path))
		if err != nil || sealed.FromBackup() {
			t.Fatalf("the main file was not restored: %v", err)
		}
	})
	t.Run("tampered main does not fall back", func(t *testing.T) {
		path, v, _ := newStore(t)
		putKey(t, v, "FIRST_KEY", "first-value")
		putKey(t, v, "SECOND_KEY", "second-value")
		_ = v.Lock()
		raw, _ := os.ReadFile(path)
		raw[len(raw)-3] ^= 0x40
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		sealed, err := Open(path, memoryOf(path))
		if err != nil || sealed.FromBackup() {
			t.Fatalf("Open: %v", err)
		}
		if _, err := sealed.Unlock([]byte(testPass)); !errors.Is(err, ErrDamaged) {
			t.Fatalf("tampered unlock: %v, want ErrDamaged", err)
		}
	})
	t.Run("nothing there", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "kura.db")
		if _, err := Open(path, memoryOf(path)); !errors.Is(err, ErrMissing) {
			t.Fatalf("Open of nothing: %v", err)
		}
		if Exists(path) {
			t.Fatal("Exists of nothing")
		}
	})
}

func TestWeakSlotIsRefused(t *testing.T) {
	saved := slotCost
	defer func() { slotCost = saved }()
	for name, weak := range map[string]cost{
		"memory": {Time: 1, Memory: 16, Threads: 1},
	} {
		slotCost = weak
		path := filepath.Join(t.TempDir(), "kura.db")
		v, _, err := Create(path, memoryOf(path), []byte(testPass))
		if err != nil {
			t.Fatal(err)
		}
		_ = v.Lock()
		sealed, err := Open(path, memoryOf(path))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sealed.Unlock([]byte(testPass)); !errors.Is(err, ErrWeakSlot) {
			t.Fatalf("%s below the floor: %v, want ErrWeakSlot", name, err)
		}
	}
	slotCost = saved
	floor := slotFloor
	defer func() { slotFloor = floor }()
	path := filepath.Join(t.TempDir(), "kura.db")
	v, _, err := Create(path, memoryOf(path), []byte(testPass))
	if err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	slotFloor.Time = 2
	sealed, _ := Open(path, memoryOf(path))
	if _, err := sealed.Unlock([]byte(testPass)); !errors.Is(err, ErrWeakSlot) {
		t.Fatalf("time below the floor: %v, want ErrWeakSlot", err)
	}
}

func TestEventsAndCountersAreBatched(t *testing.T) {
	path, v, _ := newStore(t)
	item := putKey(t, v, "API_KEY", "value-in-events")
	seq := headerSeq(t, path)
	if _, err := v.AppendEvent(Event{Item: "API_KEY", Kind: "http", Target: "POST https://api.example.com/?k=value-in-events", Outcome: "used"}); err != nil {
		t.Fatal(err)
	}
	if err := v.CountUse(item.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if headerSeq(t, path) != seq {
		t.Fatal("an event was written before Flush")
	}
	if err := v.Flush(); err != nil {
		t.Fatal(err)
	}
	if headerSeq(t, path) != seq+1 {
		t.Fatal("Flush did not write")
	}
	if err := v.Flush(); err != nil || headerSeq(t, path) != seq+1 {
		t.Fatal("an idle Flush wrote again")
	}
	putKey(t, v, "OTHER_KEY", "other-value")
	if headerSeq(t, path) != seq+2 {
		t.Fatal("Put was not written before it returned")
	}
	for i := range keepEvents + 5 {
		if _, err := v.AppendEvent(Event{Item: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	_ = v.Lock()
	v = unlock(t, path)
	all, err := v.Events(0, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != keepEvents {
		t.Fatalf("%d events kept, want %d", len(all), keepEvents)
	}
	if all[0].Seq != keepEvents+6 || all[len(all)-1].Seq != 7 {
		t.Fatalf("ring holds seq %d to %d", all[len(all)-1].Seq, all[0].Seq)
	}
	page, _ := v.Events(3, all[1].Time)
	if len(page) != 3 || page[0].Seq != all[2].Seq {
		t.Fatalf("paging before %d gave %+v", all[1].Seq, page)
	}
	listed, _ := v.Item(item.ID)
	if listed.Uses != 1 || listed.LastUsed == nil {
		t.Fatalf("use counter lost: %+v", listed)
	}
}

func TestEventTimesPageByMillisecond(t *testing.T) {
	_, v, _ := newStore(t)
	at := time.Date(2026, 12, 6, 10, 0, 0, 123_456_789, time.UTC)
	// one burst in one millisecond, then a clock that steps back
	stamps := []time.Time{at, at, at.Add(300 * time.Microsecond), at.Add(-time.Second), at.Add(5 * time.Millisecond)}
	var got []int64
	for _, stamp := range stamps {
		e, err := v.AppendEvent(Event{Item: "API_KEY", Time: stamp})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, e.Time.UnixMilli())
		if e.Time.Nanosecond()%int(time.Millisecond) != 0 {
			t.Fatalf("event time %v is not a whole millisecond", e.Time)
		}
	}
	base := at.UnixMilli()
	want := []int64{base, base + 1, base + 2, base + 3, base + 5}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event times %v, want %v", got, want)
		}
	}
	var seen []int64
	before := time.Time{}
	for {
		page, err := v.Events(2, before)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for _, e := range page {
			seen = append(seen, e.Time.UnixMilli())
		}
		before = time.UnixMilli(page[len(page)-1].Time.UnixMilli())
	}
	if len(seen) != len(want) {
		t.Fatalf("paging by millisecond saw %v, want every one of %v", seen, want)
	}
	for i, ms := range seen {
		if ms != want[len(want)-1-i] {
			t.Fatalf("paging by millisecond saw %v", seen)
		}
	}
}

func TestEventTextNeverHoldsAValue(t *testing.T) {
	_, v, _ := newStore(t)
	putKey(t, v, "API_KEY", "sk-live-0123456789")
	e, err := v.AppendEvent(Event{Item: "API_KEY", Target: "GET https://x.example/?key=sk-live-0123456789&again=sk-live-0123456789", Requester: "line\nbreak"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.Target, "sk-live") || e.Target != "GET https://x.example/?key=[API_KEY]&again=[API_KEY]" {
		t.Fatalf("target %q", e.Target)
	}
	if strings.ContainsAny(e.Requester, "\n") {
		t.Fatalf("requester kept a line break: %q", e.Requester)
	}
}

func TestConcurrentUseIsSafe(t *testing.T) {
	_, v, _ := newStore(t)
	base := putKey(t, v, "BASE_KEY", "base-value")
	var wg sync.WaitGroup
	errs := make(chan error, 256)
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprintf("KEY_%d", g)
			if _, err := v.Put(ItemInput{Kind: KindKey, Name: &name, Value: []byte(fmt.Sprintf("value-%d", g))}); err != nil {
				errs <- err
				return
			}
			for range 10 {
				s, err := v.Secret(name)
				if err != nil || string(s.Value) != fmt.Sprintf("value-%d", g) {
					errs <- fmt.Errorf("secret %s: %q %v", name, s.Value, err)
					return
				}
				s.Wipe()
				if _, err := v.Items(ItemFilter{}); err != nil {
					errs <- err
				}
				if _, err := v.AppendEvent(Event{Item: name}); err != nil {
					errs <- err
				}
				if err := v.CountUse(base.ID, time.Now()); err != nil {
					errs <- err
				}
			}
			if err := v.Flush(); err != nil {
				errs <- err
			}
			if g%4 == 0 && !v.Verify([]byte(testPass)) {
				errs <- errors.New("Verify failed under load")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	items, _ := v.Items(ItemFilter{Kind: KindKey})
	listed, _ := v.Item(base.ID)
	if len(items) != 17 || listed.Uses != 160 {
		t.Fatalf("%d keys, %d uses", len(items), listed.Uses)
	}
}
