package savers

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func age(t *testing.T, path string, by time.Duration) {
	t.Helper()
	old := time.Now().Add(-by)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func storeFor(t *testing.T, o *Owned, owner string) Store {
	t.Helper()
	s, err := o.For(owner)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ownerStoreAt(t *testing.T, root, owner string) Store {
	t.Helper()
	return storeFor(t, NewOwned(root, time.Hour), owner)
}

func keep(t *testing.T, s Store, text string) string {
	t.Helper()
	id, err := s.Hold(text)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
	return id
}

// result is tool output of about size bytes that no rule but the cut shrinks:
// neighbouring lines differ in letters, not only in numbers.
func result(tag, size int) string {
	var b strings.Builder
	for i := 0; b.Len() < size; i++ {
		name := string(rune('a'+i%26)) + string(rune('a'+(i/26)%26))
		fmt.Fprintf(&b, "run %d: wrote shard-%s.bin (%d blocks)\n", tag, name, (i*7919)%1013)
	}
	return b.String()
}

// files lists every file under root, folders left out.
func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			out = append(out, path)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return out
}

func (o *Owned) counts() (disk, held int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.diskTotal, o.heldTotal
}

func TestRoundTripAndModes(t *testing.T) {
	root := filepath.Join(t.TempDir(), "saved")
	if err := os.MkdirAll(filepath.Join(root, "c-test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	store := ownerStoreAt(t, root, "c-test")
	id, err := store.Hold("full build log\n")
	if err != nil {
		t.Fatal(err)
	}
	if id != idOf("full build log\n") {
		t.Fatalf("id %s", id)
	}
	if _, err := store.Get(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a held text was readable before Keep: %v", err)
	}
	if err := store.Keep(); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(id); err != nil || got != "full build log\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, dir := range []string{root, filepath.Join(root, "c-test")} {
		if m := mode(t, dir); m != 0o700 {
			t.Fatalf("folder %s mode %o", dir, m)
		}
	}
	if m := mode(t, filepath.Join(root, "c-test", id)); m != 0o600 {
		t.Fatalf("file mode %o", m)
	}
	if again := keep(t, store, "full build log\n"); again != id {
		t.Fatalf("second keep gave %s", again)
	}
	if n := len(files(t, root)); n != 1 {
		t.Fatalf("%d files after keeping one text twice", n)
	}
}

// TestDropWritesNothing is the request no provider answered: its cut results
// leave nothing on disk and give their room back.
func TestDropWritesNothing(t *testing.T) {
	root := t.TempDir()
	// eight full results fit, nine do not, so the second request below
	// proves the first gave its room back
	o := newOwned(root, 24*time.Hour, 7<<20, 8<<20, time.Now)
	s := NewSession(Strong, storeFor(t, o, "c-test"))
	for i := range 8 {
		in := result(i, 800<<10)
		if out := s.ToolResult(in); !markerRe.MatchString(out) {
			t.Fatalf("result %d was not cut", i)
		}
	}
	s.Drop()
	if got := files(t, root); len(got) != 0 {
		t.Fatalf("a dropped request left %v", got)
	}
	if disk, held := o.counts(); disk != 0 || held != 0 {
		t.Fatalf("a dropped request still counts %d kept and %d held bytes", disk, held)
	}
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
	if got := files(t, root); len(got) != 0 {
		t.Fatalf("Keep after Drop wrote %v", got)
	}

	// the room came back: a full-sized result is cut and kept again
	next := NewSession(Strong, storeFor(t, o, "c-test"))
	if out := next.ToolResult(result(0, 800<<10)); !markerRe.MatchString(out) {
		t.Fatal("the room a dropped request held was not given back")
	}
	if err := next.Keep(); err != nil {
		t.Fatal(err)
	}
	if n := len(files(t, root)); n != 1 {
		t.Fatalf("%d files after keeping one result", n)
	}
}

func TestOwnerCap(t *testing.T) {
	root := t.TempDir()
	o := newOwned(root, time.Hour, 100_000, 1<<30, time.Now)
	a := storeFor(t, o, "c-a")
	dir := filepath.Join(root, "c-a")
	first := keep(t, a, result(1, 40_000))
	age(t, filepath.Join(dir, first), time.Minute)
	second := keep(t, a, result(2, 40_000))

	// the third fits once the oldest goes, and only the oldest goes
	third := keep(t, a, result(3, 40_000))
	if exists(filepath.Join(dir, first)) || !exists(filepath.Join(dir, second)) || !exists(filepath.Join(dir, third)) {
		t.Fatal("the owner cap did not remove exactly the oldest text")
	}

	// a text over the cap by itself is refused and removes nothing
	if _, err := a.Hold(result(4, 100_001)); !errors.Is(err, ErrFull) {
		t.Fatalf("a text over the owner cap: %v", err)
	}
	if !exists(filepath.Join(dir, second)) || !exists(filepath.Join(dir, third)) {
		t.Fatal("a refused text removed kept ones")
	}

	// room held by a request under way cannot be freed, so a text that
	// would need it goes whole and nothing kept is removed in vain
	b := storeFor(t, o, "c-b")
	kept := keep(t, b, result(5, 30_000))
	open := storeFor(t, o, "c-b")
	if _, err := open.Hold(result(6, 65_000)); err != nil {
		t.Fatal(err)
	}
	in := result(7, 40_000)
	s := NewSession(Strong, storeFor(t, o, "c-b"))
	if got := s.ToolResult(in); got != in {
		t.Fatal("a result was cut although its owner had no room left")
	}
	if !exists(filepath.Join(root, "c-b", kept)) {
		t.Fatal("a kept text was removed without making room")
	}
	open.Drop()
	s.Drop()
	if _, held := o.counts(); held != 0 {
		t.Fatalf("%d bytes still held after every request ended", held)
	}
}

func TestTotalCap(t *testing.T) {
	root := t.TempDir()
	o := newOwned(root, time.Hour, 100_000, 150_000, time.Now)
	a, b, c := storeFor(t, o, "c-a"), storeFor(t, o, "c-b"), storeFor(t, o, "c-c")
	a1 := keep(t, a, result(1, 40_000))
	a2 := keep(t, a, result(2, 40_000))
	b1 := keep(t, b, result(3, 40_000))
	age(t, filepath.Join(root, "c-a", a1), time.Hour/2)
	age(t, filepath.Join(root, "c-a", a2), time.Hour/2)

	// over the total, an owner makes room from its own texts only
	b2 := keep(t, b, result(4, 40_000))
	if exists(filepath.Join(root, "c-b", b1)) || !exists(filepath.Join(root, "c-b", b2)) {
		t.Fatal("the owner's own older text was not the one removed")
	}
	if !exists(filepath.Join(root, "c-a", a1)) || !exists(filepath.Join(root, "c-a", a2)) {
		t.Fatal("one owner's text pushed out another's")
	}

	// an owner with nothing of its own to remove gets no room, and its
	// result goes whole
	in := result(5, 40_000)
	s := NewSession(Strong, c)
	if got := s.ToolResult(in); got != in {
		t.Fatal("a result was cut although the total cap left no room")
	}
	s.Drop()
	if n := len(files(t, root)); n != 3 {
		t.Fatalf("%d files kept, want 3", n)
	}
	if disk, _ := o.counts(); disk > 150_000 {
		t.Fatalf("%d bytes kept over the total cap", disk)
	}
}

func TestPruneOnOpen(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "c-test")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, idOf("stale"))
	leftover := filepath.Join(dir, tmpPrefix+"123")
	foreign := filepath.Join(dir, "notes.txt")
	fresh := filepath.Join(dir, idOf("fresh"))
	for _, path := range []string{stale, leftover, foreign, fresh} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{stale, leftover, foreign} {
		age(t, path, 2*time.Hour)
	}
	gone := filepath.Join(root, "c-gone")
	if err := os.Mkdir(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	age(t, gone, 2*time.Hour)

	o := NewOwned(root, time.Hour)
	if exists(stale) || exists(leftover) || exists(gone) {
		t.Fatal("opening the store left expired texts or an empty folder")
	}
	if !exists(foreign) || !exists(fresh) {
		t.Fatal("opening the store removed what was not expired or not its own")
	}
	if disk, _ := o.counts(); disk != 1 {
		t.Fatalf("the store counts %d kept bytes, want 1", disk)
	}
}

func TestPruneOnUseOncePerMinute(t *testing.T) {
	root := t.TempDir()
	clock := time.Now()
	o := newOwned(root, 10*time.Second, 1<<20, 1<<20, func() time.Time { return clock })
	s := storeFor(t, o, "c-test")
	old := filepath.Join(root, "c-test", keep(t, s, "old output"))

	clock = clock.Add(30 * time.Second)
	if _, err := s.Get(idOf("old output")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an expired text was read: %v", err)
	}
	keep(t, s, "new output")
	if !exists(old) {
		t.Fatal("the store scanned again within a minute")
	}

	clock = clock.Add(31 * time.Second)
	if _, err := s.Get(idOf("new output")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an expired text was read: %v", err)
	}
	if exists(old) || len(files(t, root)) != 0 {
		t.Fatal("use after a minute did not remove expired texts")
	}
	if disk, _ := o.counts(); disk != 0 {
		t.Fatalf("the store still counts %d bytes of removed texts", disk)
	}
}

// TestRenewedTextGoneBeforeKeep: a text already kept is held without room,
// and is written again when the owner's cap removed it meanwhile.
func TestRenewedTextGoneBeforeKeep(t *testing.T) {
	root := t.TempDir()
	o := newOwned(root, time.Hour, 100_000, 1<<30, time.Now)
	text := result(1, 50_000)
	keep(t, storeFor(t, o, "c-a"), text)
	again := storeFor(t, o, "c-a")
	id, err := again.Hold(text)
	if err != nil {
		t.Fatal(err)
	}
	if _, held := o.counts(); held != 0 {
		t.Fatalf("a text already kept held %d bytes", held)
	}
	age(t, filepath.Join(root, "c-a", id), time.Minute)
	keep(t, storeFor(t, o, "c-a"), result(2, 60_000))
	if err := again.Keep(); err != nil {
		t.Fatal(err)
	}
	if got, err := again.Get(id); err != nil || got != text {
		t.Fatalf("the renewed text reads %.20q, %v", got, err)
	}
}

func TestRefusesBadIDs(t *testing.T) {
	store := ownerStoreAt(t, t.TempDir(), "c-test")
	for _, id := range []string{"../../etc/passwd", "ABCDEF0123456789", "0123", ""} {
		if _, err := store.Get(id); !errors.Is(err, ErrInvalidID) {
			t.Fatalf("Get(%q): %v", id, err)
		}
	}
	if _, err := store.Get("0123456789abcdef"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

// TestHoldComparesContent: a kept file of the same size under the same id
// is not taken for the same text; the newcomer gets a longer id and both
// stay readable.
func TestHoldComparesContent(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "c-test")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	text := "the real tool output\n"
	impostor := strings.Repeat("x", len(text))
	if err := os.WriteFile(filepath.Join(dir, idOf(text)), []byte(impostor), 0o600); err != nil {
		t.Fatal(err)
	}
	store := ownerStoreAt(t, root, "c-test")
	id := keep(t, store, text)
	if id == idOf(text) || !strings.HasPrefix(hashOf(text), id) || len(id) != idLen+1 {
		t.Fatalf("id %s", id)
	}
	if got, err := store.Get(id); err != nil || got != text {
		t.Fatalf("the newcomer reads %q, %v", got, err)
	}
	if got, err := store.Get(idOf(text)); err != nil || got != impostor {
		t.Fatalf("the text kept first reads %q, %v", got, err)
	}
	if again := keep(t, store, text); again != id {
		t.Fatalf("keeping the same text again gave %s", again)
	}
}

// TestOwnersAreKeptApart: two owners keep the same text under the same id,
// and neither store finds what only the other kept.
func TestOwnersAreKeptApart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "saved")
	owned := NewOwned(root, time.Hour)
	a, b := storeFor(t, owned, "c-aaaa"), storeFor(t, owned, "c-bbbb")
	shared := keep(t, a, "both ran this")
	if again := keep(t, b, "both ran this"); again != shared {
		t.Fatalf("the same text has ids %s and %s", shared, again)
	}
	secret := keep(t, a, "only a ran this")
	if _, err := b.Get(secret); !errors.Is(err, ErrNotFound) {
		t.Fatalf("one owner read another's text: %v", err)
	}
	if got, err := a.Get(secret); err != nil || got != "only a ran this" {
		t.Fatalf("the owner reads %q, %v", got, err)
	}
	for _, bad := range []string{"", "../c-aaaa", "C-AAAA", "-x", strings.Repeat("a", 65)} {
		if _, err := owned.For(bad); !errors.Is(err, ErrOwner) {
			t.Fatalf("owner %q was taken: %v", bad, err)
		}
	}
}

// TestGetDuringEviction: an owner's later text may push out an earlier one
// at any moment, so reading the earlier one may find it gone, but must then
// say it is not found, never fail with the store's own error, and never
// return anything but the text kept under that id.
func TestGetDuringEviction(t *testing.T) {
	root := t.TempDir()
	// two texts never fit at once, so every keep pushes out the other
	o := newOwned(root, time.Hour, 1500, 1<<30, time.Now)
	x := result(1, 1000)
	id := keep(t, storeFor(t, o, "c-a"), x)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 1500 {
			for _, text := range []string{result(2+i%2, 1000), x} {
				s := storeFor(t, o, "c-a")
				if _, err := s.Hold(text); err != nil {
					t.Error(err)
					return
				}
				if err := s.Keep(); err != nil {
					t.Error(err)
					return
				}
			}
		}
	}()
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			reader := storeFor(t, o, "c-a")
			for {
				select {
				case <-done:
					return
				default:
				}
				got, err := reader.Get(id)
				if err != nil && !errors.Is(err, ErrNotFound) {
					t.Errorf("reading a text being evicted failed: %v", err)
					return
				}
				if err == nil && got != x {
					t.Errorf("the id read back %d bytes of another text", len(got))
					return
				}
			}
		})
	}
	readers.Wait()
	<-done
}

// TestConcurrentRequestsStayUnderCaps: many requests of several owners cut,
// keep and drop at once. What is kept never passes a cap and every claim
// ends. A kept text may be pushed out by a later text of the same owner, so
// reading it back may say not found; it may never fail otherwise.
func TestConcurrentRequestsStayUnderCaps(t *testing.T) {
	root := t.TempDir()
	const perOwner, total = 200_000, 500_000
	o := newOwned(root, time.Hour, perOwner, total, time.Now)
	var wg sync.WaitGroup
	for w := range 24 {
		wg.Go(func() {
			owner := fmt.Sprintf("c-%d", w%4)
			for i := range 6 {
				st, err := o.For(owner)
				if err != nil {
					t.Error(err)
					return
				}
				s := NewSession(Strong, st)
				s.ToolResult(result(w*100+i, 30_000))
				s.ToolResult(result(w*100+i+50, 30_000))
				if (w+i)%3 == 0 {
					s.Drop()
				} else if err := s.Keep(); err != nil {
					t.Error(err)
				}
				if _, err := st.Get(idOf(result(w*100+i, 30_000))); err != nil && !errors.Is(err, ErrNotFound) {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if _, held := o.counts(); held != 0 {
		t.Fatalf("%d bytes still held after every request ended", held)
	}
	var sum int64
	for _, path := range files(t, root) {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		sum += info.Size()
	}
	if sum > total {
		t.Fatalf("%d bytes kept over the total cap of %d", sum, total)
	}
	for w := range 4 {
		var own int64
		for _, path := range files(t, filepath.Join(root, fmt.Sprintf("c-%d", w))) {
			info, _ := os.Stat(path)
			own += info.Size()
		}
		if own > perOwner {
			t.Fatalf("owner %d keeps %d bytes over its cap", w, own)
		}
	}
}
