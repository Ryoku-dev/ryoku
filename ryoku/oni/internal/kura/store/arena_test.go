package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// heldValues lists every non-empty value the vault holds.
func heldValues(v *Vault) [][]byte {
	v.mu.Lock()
	defer v.mu.Unlock()
	var held [][]byte
	for _, r := range v.data.Items {
		for _, value := range r.values {
			if len(value) > 0 {
				held = append(held, value)
			}
		}
	}
	return held
}

func assertInArena(t *testing.T, v *Vault) {
	t.Helper()
	v.mu.Lock()
	key, mem := v.key, v.mem
	v.mu.Unlock()
	if !mem.owns(key) {
		t.Fatal("the data key is outside the arena")
	}
	for _, value := range heldValues(v) {
		if !mem.owns(value) {
			t.Fatalf("a %d-byte value is outside the arena", len(value))
		}
	}
}

// mapped asks the kernel whether b's pages are still mapped, without
// touching them: madvise refuses an unmapped range with ENOMEM.
func mapped(b []byte) bool {
	return !errors.Is(unix.Madvise(b, unix.MADV_NORMAL), unix.ENOMEM)
}

func TestKeyAndValuesLiveInTheArena(t *testing.T) {
	path, v, _ := newStore(t)
	assertInArena(t, v)
	putKey(t, v, "API_KEY", "sk-live-in-the-arena")
	mustPut(t, v, ItemInput{Kind: KindVariable, Name: new("DB_URL"), Value: []byte("postgres://x")})
	mustPut(t, v, ItemInput{Kind: KindLogin, Name: new("Site"), Password: []byte("pw-in-arena"), OTP: &OTPInput{Seed: "JBSWY3DPEHPK3PXP"}})
	if len(heldValues(v)) != 4 {
		t.Fatalf("%d values held", len(heldValues(v)))
	}
	assertInArena(t, v)
	handed, err := v.Secret("API_KEY")
	if err != nil {
		t.Fatal(err)
	}
	if v.mem.owns(handed.Value) {
		t.Fatal("a copy handed out lives in the arena, where the vault would overwrite it")
	}
	handed.Wipe()
	_ = v.Lock()
	v = unlock(t, path)
	assertInArena(t, v)
	if got := secretValue(t, v, "API_KEY"); got != "sk-live-in-the-arena" {
		t.Fatalf("value after reopen %q", got)
	}
}

func TestLockUnmapsTheArena(t *testing.T) {
	path, v, _ := newStore(t)
	putKey(t, v, "API_KEY", "a-value-to-unmap")
	old := v.mem.mem
	if !mapped(old) {
		t.Fatal("the live arena reads as unmapped")
	}
	_ = v.Lock()
	if mapped(old) {
		t.Fatal("the arena is still mapped after Lock")
	}
	fresh := unlock(t, path)
	if fresh.mem == nil || !mapped(fresh.mem.mem) {
		t.Fatal("a second unlock has no arena")
	}
	assertInArena(t, fresh)
}

func TestArenaGrowthKeepsEveryValue(t *testing.T) {
	path, v, _ := newStore(t)
	want := map[string]string{}
	moves := 0
	current, mem := v.mem, v.mem.mem
	for i := range 120 {
		name := fmt.Sprintf("KEY_%03d", i)
		value := strings.Repeat(strconv.Itoa(i%10), 700) + name
		putKey(t, v, name, value)
		want[name] = value
		if i%3 == 0 {
			// replacing leaves garbage the next move drops
			value = "replaced-" + value
			mustPut(t, v, ItemInput{ID: findID(t, v, name), Kind: KindKey, Value: []byte(value)})
			want[name] = value
		}
		if v.mem != current {
			// checked at once, before a later mapping can reuse the range
			if mapped(mem) {
				t.Fatal("an arena left behind by a move is still mapped")
			}
			moves++
			current, mem = v.mem, v.mem.mem
		}
	}
	if moves < 2 {
		t.Fatalf("the arena moved %d times; the test wants several moves", moves)
	}
	assertInArena(t, v)
	for name, value := range want {
		if got := secretValue(t, v, name); got != value {
			t.Fatalf("%s lost its value across arena moves", name)
		}
	}
	_ = v.Lock()
	v = unlock(t, path)
	for name, value := range want {
		if got := secretValue(t, v, name); got != value {
			t.Fatalf("%s lost its value after reopen", name)
		}
	}
}

func findID(t *testing.T, v *Vault, name string) string {
	t.Helper()
	s, err := v.Secret(name)
	if err != nil {
		t.Fatal(err)
	}
	s.Wipe()
	return s.Item.ID
}

func TestStoreWorksWhenMlockIsRefused(t *testing.T) {
	saved := mlock
	defer func() { mlock = saved }()
	mlock = func([]byte) error { return unix.EPERM }
	path, v, _ := newStore(t)
	putKey(t, v, "API_KEY", "unlocked-but-working")
	if v.MemoryLocked() {
		t.Fatal("MemoryLocked although mlock was refused")
	}
	_ = v.Lock()
	v = unlock(t, path)
	if v.MemoryLocked() {
		t.Fatal("MemoryLocked after reopen although mlock was refused")
	}
	assertInArena(t, v)
	if got := secretValue(t, v, "API_KEY"); got != "unlocked-but-working" {
		t.Fatalf("value %q", got)
	}
}

func lockedKiB(t *testing.T) int {
	t.Helper()
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(status), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmLck:"); ok {
			n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), "kB")))
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
	}
	t.Fatal("no VmLck line")
	return 0
}

func TestRealMlockPinsTheArena(t *testing.T) {
	before := lockedKiB(t)
	path, v, _ := newStore(t)
	for i := range 100 {
		putKey(t, v, fmt.Sprintf("KEY_%03d", i), fmt.Sprintf("sk-proj-%032d", i))
	}
	_ = v.Lock()
	if lockedKiB(t) != before {
		t.Fatalf("locked memory did not return after Lock: %d kB, was %d kB", lockedKiB(t), before)
	}
	v = unlock(t, path)
	if !v.MemoryLocked() {
		t.Fatal("mlock was refused on this machine")
	}
	size := len(v.mem.mem)
	after := lockedKiB(t)
	if after-before != size/1024 {
		t.Fatalf("VmLck moved %d kB for a %d-byte arena", after-before, size)
	}
	t.Logf("100 items: arena %d bytes, VmLck %d kB to %d kB", size, before, after)
	if !bytes.Equal([]byte(secretValue(t, v, "KEY_042")), fmt.Appendf(nil, "sk-proj-%032d", 42)) {
		t.Fatal("value lost")
	}
	_ = v.Lock()
	if lockedKiB(t) != before {
		t.Fatal("locked memory did not return after the second Lock")
	}
}
