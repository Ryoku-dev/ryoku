package store

import (
	"errors"
	"sync"
)

// ErrFull is a LockedMemory block with no room left for an allocation.
var ErrFull = errors.New("The locked memory block is full.")

// LockedMemory is a fixed block of the same memory the vault keeps its
// values in (pinned when the kernel allows, kept out of core dumps and
// forked children), owned by its caller, for derived secrets such as a
// scrubber's encoded forms. Unlike the vault's arena it never moves, so the
// slices it hands out stay valid until Close; its caller closes it once
// nothing uses them any more, which only the caller can know.
type LockedMemory struct {
	mu sync.Mutex
	a  *arena
}

// NewLockedMemory maps a block of at least size bytes, rounded up to whole
// pages.
func NewLockedMemory(size int) (*LockedMemory, error) {
	a, err := newArena(size)
	if err != nil {
		return nil, err
	}
	return &LockedMemory{a: a}, nil
}

// Alloc returns n zeroed bytes from the block, or ErrFull. The slice's
// capacity is its length, so an append never runs into the next allocation.
func (m *LockedMemory) Alloc(n int) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.a == nil || n < 0 || n > m.a.free() {
		return nil, ErrFull
	}
	out := m.a.mem[m.a.used : m.a.used+n : m.a.used+n]
	m.a.used += n
	return out, nil
}

// Locked reports whether the block is pinned in memory.
func (m *LockedMemory) Locked() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.a != nil && m.a.locked
}

// Close zeroes, unpins and unmaps the block. Any slice it handed out must
// not be touched afterwards.
func (m *LockedMemory) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.a.destroy()
	m.a = nil
}
