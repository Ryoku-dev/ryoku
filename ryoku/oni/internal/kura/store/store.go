// Package store is Kura's sealed store: one file holding key slots in a
// readable header and every item, set, grant, option and event in a body
// sealed with XChaCha20-Poly1305 under a random data key. Only the keeper
// process opens it. Stored values leave it only through Secret, Login and
// Reveal; every listing type carries names and shapes, never a value.
package store

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// errWrongSecret is a slot key that does not unwrap the data key; callers
// turn it into the refusal for the secret they asked with.
var errWrongSecret = errors.New("store: wrong secret")

// Exists reports whether a store, or its previous generation, is at path.
func Exists(path string) bool {
	for _, p := range []string{path, backupPath(path)} {
		if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// Sealed is a store whose header has been read and whose body has not: what
// is known before any unlock.
type Sealed struct {
	path       string
	memory     string
	head       header
	fromBackup bool
	changed    string
}

// Open reads the header of the store at path, falling back to the previous
// generation when the main file is missing or unreadable, and compares it
// with the memory file at memory, which remembers the store this machine
// last used. An empty memory remembers nothing.
func Open(path, memory string) (*Sealed, error) {
	img, fromBackup, err := readImage(path)
	if err != nil {
		return nil, err
	}
	return &Sealed{path: path, memory: memory, head: img.head, fromBackup: fromBackup, changed: changed(memory, img.head)}, nil
}

// StoreID names the store, as the login keyring knows it.
func (s *Sealed) StoreID() string { return s.head.Store }

// AutoUnlock reports whether the store has a login keyring slot.
func (s *Sealed) AutoUnlock() bool {
	_, ok := s.head.slot(slotKeyring)
	return ok
}

// HasRecovery reports whether the store has a recovery code slot.
func (s *Sealed) HasRecovery() bool {
	_, ok := s.head.slot(slotRecovery)
	return ok
}

// FromBackup reports that the main file was unreadable and the previous
// generation, kura.db.bak, was read instead.
func (s *Sealed) FromBackup() bool { return s.fromBackup }

// Changed is "" while the file is the store this machine last used, at the
// last save it made or later; ChangedOther for another store; ChangedOlder
// for an earlier save of the same store. While it is not "", UnlockKeyring
// refuses with ErrChanged; an unlock by passphrase or recovery code accepts
// the file and clears it.
func (s *Sealed) Changed() string { return s.changed }

// Unlock opens the store with its passphrase.
func (s *Sealed) Unlock(passphrase []byte) (*Vault, error) {
	return s.unlock(slotPassphrase, func(sl slot, storeID string) ([]byte, error) {
		dataKey, err := openSecretSlot(sl, passphrase, storeID)
		if errors.Is(err, errWrongSecret) {
			return nil, ErrWrongPassphrase
		}
		return dataKey, err
	})
}

// UnlockRecovery opens the store with its recovery code.
func (s *Sealed) UnlockRecovery(code string) (*Vault, error) {
	raw, err := parseRecoveryCode(code)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	return s.unlock(slotRecovery, func(sl slot, storeID string) ([]byte, error) {
		dataKey, err := openSecretSlot(sl, raw, storeID)
		if errors.Is(err, errWrongSecret) {
			return nil, ErrWrongCode
		}
		return dataKey, err
	})
}

// UnlockKeyring opens the store with the slot's private key kept in the
// login keyring, when "unlock when I log in" is on. It refuses with
// ErrChanged a file this machine does not remember as its own latest.
func (s *Sealed) UnlockKeyring(kr Keyring) (*Vault, error) {
	return s.unlock(slotKeyring, func(sl slot, storeID string) ([]byte, error) {
		private, err := kr.Lookup(storeID)
		if err != nil {
			return nil, ErrKeyringMissing
		}
		defer clear(private)
		dataKey, err := openKeyringSlot(sl, private, storeID)
		if errors.Is(err, errWrongSecret) {
			return nil, ErrKeyringMissing
		}
		return dataKey, err
	})
}

// unlock takes the writer lock, reads the store afresh and opens it with the
// data key the slot of kind yields.
func (s *Sealed) unlock(kind slotKind, dataKeyOf func(slot, string) ([]byte, error)) (*Vault, error) {
	lock, err := acquire(s.path)
	if err != nil {
		return nil, err
	}
	v, err := s.unlockHeld(lock, kind, dataKeyOf)
	if err != nil {
		release(lock)
		return nil, err
	}
	return v, nil
}

func (s *Sealed) unlockHeld(lock *os.File, kind slotKind, dataKeyOf func(slot, string) ([]byte, error)) (*Vault, error) {
	img, fromBackup, err := readImage(s.path)
	if err != nil {
		return nil, err
	}
	sl, ok := img.head.slot(kind)
	if !ok {
		if kind == slotKeyring {
			return nil, ErrNoKeyring
		}
		return nil, ErrDamaged
	}
	if kind == slotKeyring && changed(s.memory, img.head) != "" {
		return nil, ErrChanged
	}
	dataKey, err := dataKeyOf(sl, img.head.Store)
	if err != nil {
		return nil, err
	}
	defer clear(dataKey)
	plain, err := openBody(dataKey, img)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	mem, err := newArena(arenaSize(valueAreaSize(plain)))
	if err != nil {
		return nil, err
	}
	key := mem.place(dataKey)
	data, err := decodeBody(plain, mem.place)
	if err != nil {
		mem.destroy()
		return nil, err
	}
	if kind != slotKeyring {
		// the person opened this file by hand, which accepts it as the store
		// this machine uses; a failed write only means asking again next time
		_ = remember(s.memory, img.head)
	}
	return &Vault{path: s.path, memory: s.memory, lock: lock, mem: mem, key: key, head: img.head, last: img.raw, data: data, fromBackup: fromBackup, now: time.Now}, nil
}

// Vault is an unlocked store. It holds the data key and the decoded items
// until Lock, the key and the values in its own arena; every method is safe
// for concurrent use.
type Vault struct {
	path   string
	memory string
	lock   *os.File

	mu         sync.Mutex
	mem        *arena
	key        []byte
	head       header
	last       []byte
	data       *body
	dirty      bool
	fromBackup bool
	now        func() time.Time
}

// Create makes a new store at path sealed under passphrase and returns it
// unlocked with its recovery code, which is shown once and never stored.
// The memory file at memory then remembers it as the store this machine
// uses; an empty memory remembers nothing.
func Create(path, memory string, passphrase []byte) (*Vault, string, error) {
	if err := checkPassphrase(passphrase); err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, "", err
	}
	lock, err := acquire(path)
	if err != nil {
		return nil, "", err
	}
	v, code, err := create(path, memory, lock, passphrase)
	if err != nil {
		release(lock)
		return nil, "", err
	}
	return v, code, nil
}

func create(path, memory string, lock *os.File, passphrase []byte) (*Vault, string, error) {
	if Exists(path) {
		return nil, "", ErrExists
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, "", err
	}
	mem, err := newArena(arenaSize(0))
	if err != nil {
		return nil, "", err
	}
	dataKey := mem.place(make([]byte, keySize))
	if _, err := rand.Read(dataKey); err != nil {
		mem.destroy()
		return nil, "", err
	}
	storeID := hex.EncodeToString(id)
	passSlot, err := secretSlot(passphrase, dataKey, storeID, slotPassphrase)
	if err != nil {
		mem.destroy()
		return nil, "", err
	}
	code, raw, err := newRecoveryCode()
	if err != nil {
		mem.destroy()
		return nil, "", err
	}
	recoverySlot, err := secretSlot(raw, dataKey, storeID, slotRecovery)
	clear(raw)
	if err != nil {
		mem.destroy()
		return nil, "", err
	}
	v := &Vault{
		path: path, memory: memory, lock: lock, mem: mem, key: dataKey, now: time.Now, data: newBody(),
		head: header{Version: formatVersion, Store: storeID, Slots: []slot{passSlot, recoverySlot}},
	}
	if err := v.persistLocked(); err != nil {
		mem.destroy()
		return nil, "", err
	}
	return v, code, nil
}

// StoreID names the store, as the login keyring knows it.
func (v *Vault) StoreID() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.head.Store
}

// FromBackup reports that this unlock read kura.db.bak because the main file
// was unreadable. It stays true until the next write restores the main file.
func (v *Vault) FromBackup() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.fromBackup
}

// AutoUnlock reports whether the store has a login keyring slot.
func (v *Vault) AutoUnlock() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, ok := v.head.slot(slotKeyring)
	return ok
}

// Unlocked reports whether the vault still holds its key.
func (v *Vault) Unlocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.key != nil
}

// Lock writes pending events and counters, then zeroes the data key and
// every value the vault holds, unmaps its arena and gives up the writer
// lock. The vault refuses everything afterwards; unlock again through Open.
func (v *Vault) Lock() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return nil
	}
	var err error
	if v.dirty {
		err = v.persistLocked()
	}
	v.data.wipeExcept(nil)
	clear(v.key)
	v.mem.destroy()
	v.mem, v.key, v.data, v.last = nil, nil, nil, nil
	release(v.lock)
	v.lock = nil
	return err
}

// Flush writes events and use counters recorded since the last write.
// Every other change is written before its method returns.
func (v *Vault) Flush() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	if !v.dirty {
		return nil
	}
	return v.persistLocked()
}

// Verify reports, in constant time, whether passphrase opens this store's
// passphrase slot. The derivation runs outside the vault's lock so uses go
// on meanwhile.
func (v *Vault) Verify(passphrase []byte) bool {
	v.mu.Lock()
	if v.key == nil {
		v.mu.Unlock()
		return false
	}
	sl, ok := v.head.slot(slotPassphrase)
	storeID := v.head.Store
	current := make([]byte, keySize)
	copy(current, v.key)
	v.mu.Unlock()
	defer clear(current)
	if !ok {
		return false
	}
	dataKey, err := openSecretSlot(sl, passphrase, storeID)
	if err != nil {
		return false
	}
	defer clear(dataKey)
	return subtle.ConstantTimeCompare(dataKey, current) == 1
}

// ChangePassphrase replaces the passphrase slot and moves the store to a new
// data key, so neither the old passphrase nor a copy of the store taken
// before opens what is written from now on. The recovery code and the
// keyring slot stay valid. The keeper confirms the current passphrase first.
func (v *Vault) ChangePassphrase(next []byte) error {
	if err := checkPassphrase(next); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.rekey(slotPassphrase, func(dataKey []byte) (slot, error) {
		return secretSlot(next, dataKey, v.head.Store, slotPassphrase)
	})
}

// NewRecovery replaces the recovery slot, moves the store to a new data key
// and returns the new code, shown once. The old code opens nothing written
// from now on.
func (v *Vault) NewRecovery() (string, error) {
	code, raw, err := newRecoveryCode()
	if err != nil {
		return "", err
	}
	defer clear(raw)
	v.mu.Lock()
	defer v.mu.Unlock()
	err = v.rekey(slotRecovery, func(dataKey []byte) (slot, error) {
		return secretSlot(raw, dataKey, v.head.Store, slotRecovery)
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

// SetAutoUnlock adds or removes the login keyring slot and moves the store
// to a new data key either way. Turning it on keeps a fresh private key in
// kr; turning it off removes the slot from the store and the key from kr.
func (v *Vault) SetAutoUnlock(on bool, kr Keyring) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	storeID := v.head.Store
	if !on {
		if _, ok := v.head.slot(slotKeyring); ok {
			if err := v.rekey(slotKeyring, nil); err != nil {
				return err
			}
		}
		return kr.Clear(storeID)
	}
	stored := false
	err := v.rekey(slotKeyring, func(dataKey []byte) (slot, error) {
		s, private, err := keyringSlot(dataKey, storeID)
		if err != nil {
			return slot{}, err
		}
		defer clear(private)
		if err := kr.Store(storeID, private); err != nil {
			return slot{}, err
		}
		stored = true
		return s, nil
	})
	if err != nil && stored {
		_ = kr.Clear(storeID)
	}
	return err
}

// rekey moves the store to a fresh data key: the slot of kind is replaced by
// what replacement makes for the new key, or removed when replacement is
// nil, and every other slot is wrapped again for the new key through its
// public key. Both kura.db and kura.db.bak are written from the new
// generation, so no file the store writes keeps the old slot or the old key.
// The vault keeps its old key and slots when any step fails.
func (v *Vault) rekey(kind slotKind, replacement func(dataKey []byte) (slot, error)) error {
	if v.key == nil {
		return ErrLocked
	}
	if v.mem.free() < keySize {
		if err := v.regrow(keySize, v.data); err != nil {
			return err
		}
	}
	fresh := make([]byte, keySize)
	if _, err := rand.Read(fresh); err != nil {
		return err
	}
	newKey := v.mem.place(fresh)
	clear(fresh)
	slots, err := v.slotsFor(newKey, kind, replacement)
	if err != nil {
		clear(newKey)
		return err
	}
	oldKey, oldSlots := v.key, v.head.Slots
	v.key, v.head.Slots = newKey, slots
	if err := v.persist(true); err != nil {
		v.key, v.head.Slots = oldKey, oldSlots
		clear(newKey)
		return err
	}
	clear(oldKey)
	return nil
}

func (v *Vault) slotsFor(newKey []byte, kind slotKind, replacement func([]byte) (slot, error)) ([]slot, error) {
	var slots []slot
	for _, s := range v.head.Slots {
		if s.Kind == kind {
			continue
		}
		again, err := s.rewrap(newKey, v.head.Store)
		if err != nil {
			return nil, err
		}
		slots = append(slots, again)
	}
	if replacement != nil {
		s, err := replacement(newKey)
		if err != nil {
			return nil, err
		}
		slots = append(slots, s)
	}
	return slots, nil
}

// commit applies change to a copy of the contents, moves the values it
// added into the arena and writes it; the vault keeps its old contents when
// any step fails. Values the change replaced are wiped once the write has
// landed.
func (v *Vault) commit(change func(next *body) error) error {
	if v.key == nil {
		return ErrLocked
	}
	next := v.data.clone()
	if err := change(next); err != nil {
		next.wipeExcept(v.data.held())
		return err
	}
	if err := v.adopt(next); err != nil {
		next.wipeExcept(v.data.held())
		return err
	}
	previous := v.data
	v.data = next
	if err := v.persistLocked(); err != nil {
		v.data = previous
		next.wipeExcept(previous.held())
		return err
	}
	previous.wipeExcept(next.held())
	return nil
}

// persistLocked seals the contents under a new sequence number and writes
// them, after keeping the generation on disk as kura.db.bak.
func (v *Vault) persistLocked() error { return v.persist(false) }

// persist writes a new generation. A rekeyed generation also replaces the
// backup, written first so a failed write leaves kura.db, the file that is
// read, as it was.
func (v *Vault) persist(rekeyed bool) error {
	plain, err := v.data.encode()
	if err != nil {
		return err
	}
	defer clear(plain)
	head := v.head
	head.Seq++
	head.Size = len(plain) + sealedOverhead
	prefix, err := encodePrefix(head)
	if err != nil {
		return err
	}
	sealed, err := sealBody(v.key, plain, prefix)
	if err != nil {
		return err
	}
	file := append(prefix, sealed...)
	backup := v.last
	if rekeyed {
		backup = file
	}
	if backup != nil {
		if err := writeAtomic(backupPath(v.path), backup); err != nil {
			return err
		}
	}
	if err := writeAtomic(v.path, file); err != nil {
		return err
	}
	v.head, v.last, v.dirty, v.fromBackup = head, file, false, false
	// the save has landed; a failed memory write leaves the memory one save
	// behind until the next save or unlock by hand, which is all it costs
	_ = remember(v.memory, head)
	return nil
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
