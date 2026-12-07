package store

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// mlock is the call that pins the arena in memory; tests replace it to see
// the store work when the kernel refuses.
var mlock = unix.Mlock

// arena is memory of the store's own: an anonymous private mapping kept out
// of swap when the kernel allows, out of core dumps and out of forked
// children. The data key and every value the vault keeps between calls live
// in it. The Go heap, which the store can neither lock nor reliably wipe,
// still sees secrets: the decrypted body while it is read and each
// plaintext while it is sealed, input values until they are moved here,
// and the copies Secret, Login and Reveal hand out, all of which the store
// or its caller wipes; and copies made inside the crypto libraries (the
// data key inside each cipher, slot private keys, argon2 work memory),
// which nobody can wipe. Names, usernames, bindings and events are listing
// data and live on the heap. The arena hands out space from the front and
// never frees it; the vault moves the live values into a larger arena when
// it runs out.
type arena struct {
	mem    []byte
	used   int
	locked bool
}

// newArena maps at least size bytes, rounded up to whole pages.
func newArena(size int) (*arena, error) {
	page := os.Getpagesize()
	size = max(page, (size+page-1)/page*page)
	mem, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)
	if err != nil {
		return nil, err
	}
	_ = unix.Madvise(mem, unix.MADV_DONTDUMP)
	// older kernels lack it; the fork rule only adds to the other guards
	_ = unix.Madvise(mem, unix.MADV_WIPEONFORK)
	return &arena{mem: mem, locked: mlock(mem) == nil}, nil
}

func (a *arena) free() int { return len(a.mem) - a.used }

// place copies value into the arena and returns the arena's copy. The
// caller made sure it fits.
func (a *arena) place(value []byte) []byte {
	out := a.mem[a.used : a.used+len(value) : a.used+len(value)]
	copy(out, value)
	a.used += len(value)
	return out
}

// owns reports whether value lies inside the arena. Empty values hold
// nothing and live anywhere.
func (a *arena) owns(value []byte) bool {
	if a == nil || len(value) == 0 {
		return false
	}
	start := uintptr(unsafe.Pointer(unsafe.SliceData(a.mem)))
	at := uintptr(unsafe.Pointer(unsafe.SliceData(value)))
	return at >= start && at < start+uintptr(len(a.mem))
}

// destroy zeroes, unpins and unmaps the arena. Nothing may touch its
// slices afterwards.
func (a *arena) destroy() {
	if a == nil || a.mem == nil {
		return
	}
	clear(a.mem)
	if a.locked {
		_ = unix.Munlock(a.mem)
	}
	_ = unix.Munmap(a.mem)
	a.mem, a.used, a.locked = nil, 0, false
}

// arenaSize leaves room for as much again as live bytes need, so values can
// be added and replaced for a while before the next move.
func arenaSize(live int) int { return 2 * (keySize + live) }

// adopt moves every value of next that is not yet in the arena into it and
// wipes the copy it came from. When the arena is too small, every live
// value of the vault's current contents and of next moves to a larger one.
func (v *Vault) adopt(next *body) error {
	need := 0
	for _, r := range next.Items {
		for _, value := range r.values {
			if !v.mem.owns(value) {
				need += len(value)
			}
		}
	}
	if need > v.mem.free() {
		if err := v.regrow(need, v.data, next); err != nil {
			return err
		}
	}
	for _, r := range next.Items {
		for field, value := range r.values {
			if len(value) > 0 && !v.mem.owns(value) {
				r.values[field] = v.mem.place(value)
				clear(value)
			}
		}
	}
	return nil
}

// regrow moves the data key and the arena's live values, those any of
// bodies still holds, into a new arena with room for need more bytes, and
// points every holder at the new copies.
func (v *Vault) regrow(need int, bodies ...*body) error {
	live := 0
	seen := map[*byte]bool{}
	for _, b := range bodies {
		for _, r := range b.Items {
			for _, value := range r.values {
				if v.mem.owns(value) && !seen[&value[0]] {
					seen[&value[0]] = true
					live += len(value)
				}
			}
		}
	}
	next, err := newArena(arenaSize(live + need))
	if err != nil {
		return err
	}
	moved := map[*byte][]byte{}
	for _, b := range bodies {
		for _, r := range b.Items {
			for field, value := range r.values {
				if !v.mem.owns(value) {
					continue
				}
				copied, ok := moved[&value[0]]
				if !ok {
					copied = next.place(value)
					moved[&value[0]] = copied
				}
				r.values[field] = copied
			}
		}
	}
	v.key = next.place(v.key)
	v.mem.destroy()
	v.mem = next
	return nil
}

// MemoryLocked reports whether the vault's key and values sit in memory the
// kernel keeps out of swap. It is false while the vault is locked and when
// the memory lock limit refused the arena.
func (v *Vault) MemoryLocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.key != nil && v.mem.locked
}
