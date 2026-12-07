package savers

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Store keeps the originals of cut results so `ryoni saved <id>` can recall
// them. A request holds room for each text it cuts, and keeps them once a
// provider has taken the cut request; a request no provider took drops them,
// so nothing is written for it.
type Store interface {
	// Hold makes room for text and returns the id it will be kept under: the
	// first 16 hex digits of its SHA-256, or more of them when another text
	// kept here starts the same. ErrFull means the caps leave no room.
	Hold(text string) (id string, err error)
	// Keep writes every held text; Drop gives their room back. Whichever
	// comes first ends what Hold started, and the other then does nothing.
	Keep() error
	Drop()
	Get(id string) (string, error)
}

var (
	ErrNotFound  = errors.New("No saved tool result has that id; it may have expired.")
	ErrInvalidID = errors.New("A saved tool result id is 16 to 64 lowercase hexadecimal characters.")
	ErrOwner     = errors.New("A saved tool result owner is lower-case letters, digits and dashes, up to 64.")
	ErrFull      = errors.New("There is no room left to save this tool result.")
)

const (
	idLen     = 16
	maxIDLen  = 2 * sha256.Size
	tmpPrefix = ".put-"

	// The caps bound what one client, and all of them together, can make
	// Oni keep on disk for the time a saved text lives.
	ownerCap = 64 << 20
	totalCap = 512 << 20

	// pruneEvery spaces out the scans that remove expired texts and recount
	// what is kept, so a busy Gate does not walk the folder on every request.
	pruneEvery = time.Minute
)

// Owned keeps each owner's originals in a folder of its own under one root,
// so a text one owner's tool produced is never found by another. It is safe
// for concurrent use.
type Owned struct {
	root               string
	ttl                time.Duration
	ownerCap, totalCap int64
	now                func() time.Time

	mu sync.Mutex
	// disk is what each owner keeps on disk, held what open requests have
	// claimed but not yet written; both count toward the caps
	disk, held           map[string]int64
	diskTotal, heldTotal int64
	pruned               time.Time
}

// NewOwned keeps owners' originals under root for ttl after their last Keep,
// removing what has already expired.
func NewOwned(root string, ttl time.Duration) *Owned {
	return newOwned(root, ttl, ownerCap, totalCap, time.Now)
}

func newOwned(root string, ttl time.Duration, ownerCap, totalCap int64, now func() time.Time) *Owned {
	o := &Owned{
		root: root, ttl: ttl, ownerCap: ownerCap, totalCap: totalCap, now: now,
		disk: map[string]int64{}, held: map[string]int64{},
	}
	o.mu.Lock()
	o.pruneLocked(now())
	o.mu.Unlock()
	return o
}

// Held is the room requests under way have claimed and not yet written or
// given back. Once every request has ended it is zero.
func (o *Owned) Held() int64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.heldTotal
}

// For is the store of one owner for one request.
func (o *Owned) For(owner string) (Store, error) {
	if !validOwner(owner) {
		return nil, ErrOwner
	}
	return &ownerStore{o: o, owner: owner, dir: filepath.Join(o.root, owner)}, nil
}

func validOwner(owner string) bool {
	if owner == "" || len(owner) > 64 || owner[0] == '-' {
		return false
	}
	for i := range len(owner) {
		c := owner[i]
		if !isDigit(c) && (c < 'a' || c > 'z') && c != '-' {
			return false
		}
	}
	return true
}

func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func idOf(text string) string {
	return hashOf(text)[:idLen]
}

func validID(id string) bool {
	if len(id) < idLen || len(id) > maxIDLen {
		return false
	}
	for i := range len(id) {
		c := id[i]
		if !isDigit(c) && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (o *Owned) expired(info fs.FileInfo, now time.Time) bool {
	return now.Sub(info.ModTime()) > o.ttl
}

func (o *Owned) maybePruneLocked(now time.Time) {
	if now.Sub(o.pruned) >= pruneEvery {
		o.pruneLocked(now)
	}
}

// pruneLocked removes expired texts and leftovers of interrupted writes from
// every owner's folder, removes folders left empty for a whole period, and
// recounts what is kept. It is best effort: what cannot be removed now is
// tried again on the next scan, and Get refuses an expired text anyway.
func (o *Owned) pruneLocked(now time.Time) {
	o.pruned = now
	owners, err := os.ReadDir(o.root)
	if errors.Is(err, fs.ErrNotExist) {
		clear(o.disk)
		o.diskTotal = 0
		return
	}
	if err != nil {
		// the counts stay as they were rather than drop to zero and let the caps pass
		return
	}
	clear(o.disk)
	o.diskTotal = 0
	for _, entry := range owners {
		owner := entry.Name()
		if !entry.IsDir() || !validOwner(owner) {
			continue
		}
		dir := filepath.Join(o.root, owner)
		// read before pruning, which itself touches the folder
		info, infoErr := entry.Info()
		if n := o.pruneDir(dir, now); n > 0 {
			o.disk[owner] = n
			o.diskTotal += n
			continue
		}
		// a folder an open request may be writing into stays; Remove
		// refuses one that still holds anything
		if infoErr == nil && o.held[owner] == 0 && o.expired(info, now) {
			os.Remove(dir)
		}
	}
}

// pruneDir removes what has expired in one owner's folder and returns the
// bytes it still keeps.
func (o *Owned) pruneDir(dir string, now time.Time) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var kept int64
	for _, entry := range entries {
		name := entry.Name()
		text := validID(name)
		if !text && !strings.HasPrefix(name, tmpPrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if o.expired(info, now) {
			os.Remove(filepath.Join(dir, name))
			continue
		}
		if text && info.Mode().IsRegular() {
			kept += info.Size()
		}
	}
	return kept
}

// reserve claims size bytes for owner. When a cap would be passed it removes
// the owner's own oldest texts, but only if that makes enough room: one owner
// never pushes out another's texts, and nothing is removed in vain.
func (o *Owned) reserve(owner string, size int64) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.maybePruneLocked(o.now())
	if size > o.ownerCap || size > o.totalCap {
		return ErrFull
	}
	over := max(o.disk[owner]+o.held[owner]+size-o.ownerCap, o.diskTotal+o.heldTotal+size-o.totalCap)
	if over > 0 && !o.evictLocked(owner, over) {
		return ErrFull
	}
	o.held[owner] += size
	o.heldTotal += size
	return nil
}

type keptFile struct {
	name string
	size int64
	mod  time.Time
}

// evictLocked removes an owner's oldest texts until need bytes are free, and
// reports whether they could be.
func (o *Owned) evictLocked(owner string, need int64) bool {
	dir := filepath.Join(o.root, owner)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	var files []keptFile
	var sum int64
	for _, entry := range entries {
		if !validID(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, keptFile{name: entry.Name(), size: info.Size(), mod: info.ModTime()})
		sum += info.Size()
	}
	// the count may have drifted from what the folder holds; the folder wins
	o.diskTotal += sum - o.disk[owner]
	o.disk[owner] = sum
	if sum < need {
		return false
	}
	slices.SortFunc(files, func(a, b keptFile) int {
		return cmp.Or(a.mod.Compare(b.mod), strings.Compare(a.name, b.name))
	})
	var freed int64
	for _, f := range files {
		if freed >= need {
			break
		}
		if err := os.Remove(filepath.Join(dir, f.name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		freed += f.size
		o.disk[owner] -= f.size
		o.diskTotal -= f.size
	}
	return freed >= need
}

// settle ends a claim of size bytes, adding them to what is kept when they
// were written.
func (o *Owned) settle(owner string, size int64, written bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.held[owner] -= size
	o.heldTotal -= size
	if o.held[owner] <= 0 {
		delete(o.held, owner)
	}
	if written {
		o.disk[owner] += size
		o.diskTotal += size
	}
}

// hold is one text a request cut. A renewal is a text already kept, which
// needs no room unless it is gone by the time the request keeps it.
type hold struct {
	id, text string
	renew    bool
}

// ownerStore is one owner's store for one request. It is not safe for
// concurrent use; the Owned it belongs to is.
type ownerStore struct {
	o          *Owned
	owner, dir string
	holds      []hold
}

func (s *ownerStore) Hold(text string) (string, error) {
	id, kept, err := s.resolve(text)
	if err != nil {
		return "", err
	}
	if !kept {
		if err := s.o.reserve(s.owner, int64(len(text))); err != nil {
			return "", err
		}
	}
	s.holds = append(s.holds, hold{id: id, text: text, renew: kept})
	return id, nil
}

// resolve finds the id text is or would be kept under, and whether it
// already is.
func (s *ownerStore) resolve(text string) (string, bool, error) {
	hash := hashOf(text)
	for n := idLen; n <= maxIDLen; n++ {
		id := hash[:n]
		path := filepath.Join(s.dir, id)
		kept, err := readKept(path, int64(len(text)))
		if errors.Is(err, fs.ErrNotExist) {
			return id, false, nil
		}
		if errors.Is(err, errNotText) {
			continue
		}
		if err != nil {
			return "", false, fmt.Errorf("Oni could not save a tool result: %w", err)
		}
		if kept == text {
			return id, true, nil
		}
		// another text kept here starts with the same digits, so the
		// newcomer takes a longer id and both stay readable
	}
	return "", false, errors.New("Oni could not find a free id for a saved tool result.")
}

func (s *ownerStore) Keep() error {
	holds := s.holds
	s.holds = nil
	var first error
	for _, h := range holds {
		if err := s.keep(h); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (s *ownerStore) Drop() {
	s.release(s.holds)
	s.holds = nil
}

func (s *ownerStore) release(holds []hold) {
	for _, h := range holds {
		if !h.renew {
			s.o.settle(s.owner, int64(len(h.text)), false)
		}
	}
}

func (s *ownerStore) keep(h hold) error {
	size := int64(len(h.text))
	path := filepath.Join(s.dir, h.id)
	now := s.o.now()
	if h.renew {
		// renewing its time keeps a text a full period more
		err := os.Chtimes(path, now, now)
		if err == nil {
			return nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("Oni could not renew a saved tool result: %w", err)
		}
		// it was pruned since the request held it, so it needs room again
		if err := s.o.reserve(s.owner, size); err != nil {
			return err
		}
	}
	if err := s.prepare(); err != nil {
		s.o.settle(s.owner, size, false)
		return err
	}
	if err := writeFile(s.dir, path, h.text, now); err != nil {
		s.o.settle(s.owner, size, false)
		return fmt.Errorf("Oni could not save a tool result: %w", err)
	}
	s.o.settle(s.owner, size, true)
	return nil
}

func (s *ownerStore) prepare() error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("Oni could not create the folder for saved tool results: %w", err)
	}
	for _, dir := range []string{s.o.root, s.dir} {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("Oni could not protect the folder for saved tool results: %w", err)
		}
	}
	return nil
}

func writeFile(dir, path, text string, now time.Time) error {
	f, err := os.CreateTemp(dir, tmpPrefix+"*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// the store's own clock dates the text, so expiry and age agree with it
	if err := os.Chtimes(tmp, now, now); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *ownerStore) Get(id string) (string, error) {
	if !validID(id) {
		return "", ErrInvalidID
	}
	s.o.mu.Lock()
	now := s.o.now()
	s.o.maybePruneLocked(now)
	s.o.mu.Unlock()
	path := filepath.Join(s.dir, id)
	f, info, err := openKept(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotText) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("Oni could not read a saved tool result: %w", err)
	}
	defer f.Close()
	if s.o.expired(info, now) {
		return "", ErrNotFound
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return "", fmt.Errorf("Oni could not read a saved tool result: %w", err)
	}
	return string(data), nil
}

// errNotText says a name in an owner's folder holds no text that could be
// the one looked for: it is not a plain file, or not of the right size.
var errNotText = errors.New("not a saved text")

// openKept opens a kept text once, so its checks and its read are of the
// same file even when eviction removes the name in between. A link is never
// followed, and a named pipe planted there cannot block the open.
func openKept(path string) (*os.File, fs.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ELOOP) {
		return nil, nil, errNotText
	}
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errNotText
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

// readKept reads a kept text that should be size bytes long; a text of
// another size is errNotText, as it cannot be the one looked for.
func readKept(path string, size int64) (string, error) {
	f, info, err := openKept(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info.Size() != size {
		return "", errNotText
	}
	data, err := io.ReadAll(f)
	return string(data), err
}
