package store

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

type slotKind string

const (
	slotPassphrase slotKind = "passphrase"
	slotRecovery   slotKind = "recovery"
	slotKeyring    slotKind = "keyring"
)

const (
	keySize        = 32
	saltSize       = 16
	recoveryBytes  = 20
	recoveryGroups = 8
	minPassphrase  = 8
	maxPassphrase  = 1024
)

// cost is an argon2id cost: passes, memory in KiB and lanes.
type cost struct {
	Time    uint32
	Memory  uint32
	Threads uint8
}

// slotCost is what new slots use and slotFloor the weakest a slot may ask
// for. Tests lower both so each derivation takes microseconds; nothing else
// changes them.
var (
	slotCost  = cost{Time: 3, Memory: 128 << 10, Threads: 4}
	slotFloor = cost{Time: 2, Memory: 64 << 10, Threads: 1}
)

// slotCeiling bounds what a header may ask for, so a changed header cannot
// make an unlock attempt take minutes or gigabytes.
var slotCeiling = cost{Time: 16, Memory: 4 << 20, Threads: 64}

// kdf is a slot's key derivation, stored with the slot so a later change of
// the defaults leaves existing stores readable.
type kdf struct {
	Alg     string `json:"alg"`
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"`
	Threads uint8  `json:"threads"`
	Salt    []byte `json:"salt"`
}

// slot wraps the data key for one way in. Every slot is an X25519 key pair:
// the header keeps the public key, and the private key is derived from the
// passphrase or the recovery code through KDF, or is what the login keyring
// holds. Wrapping needs only the public key, so the store can move to a new
// data key and wrap it for every remaining slot without any secret at hand.
// Each wrapping is an exchange with a fresh ephemeral key, through
// HKDF-SHA256, to an XChaCha20-Poly1305 seal of the data key.
type slot struct {
	Kind      slotKind `json:"kind"`
	KDF       *kdf     `json:"kdf,omitempty"`
	Public    []byte   `json:"public"`
	Ephemeral []byte   `json:"ephemeral"`
	Nonce     []byte   `json:"nonce"`
	Wrapped   []byte   `json:"wrapped"`
}

func (s slot) wellFormed() bool {
	if len(s.Public) != keySize || len(s.Ephemeral) != keySize || len(s.Nonce) != chacha20poly1305.NonceSizeX ||
		len(s.Wrapped) != keySize+chacha20poly1305.Overhead {
		return false
	}
	switch s.Kind {
	case slotPassphrase, slotRecovery:
		return s.KDF != nil && s.KDF.Alg == "argon2id" && len(s.KDF.Salt) == saltSize && s.KDF.Threads >= 1
	case slotKeyring:
		return s.KDF == nil
	}
	return false
}

// acceptable refuses a derivation below the floors and treats one above the
// ceiling as damage.
func (k *kdf) acceptable() error {
	if k.Time > slotCeiling.Time || k.Memory > slotCeiling.Memory || k.Threads > slotCeiling.Threads {
		return ErrDamaged
	}
	if k.Time < slotFloor.Time || k.Memory < slotFloor.Memory || k.Threads < slotFloor.Threads {
		return ErrWeakSlot
	}
	return nil
}

// private derives the slot's private key from a passphrase or a recovery
// code.
func (k *kdf) private(secret []byte) (*ecdh.PrivateKey, error) {
	scalar := argon2.IDKey(secret, k.Salt, k.Time, k.Memory, k.Threads, keySize)
	defer clear(scalar)
	return ecdh.X25519().NewPrivateKey(scalar)
}

func newKDF() (*kdf, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return &kdf{Alg: "argon2id", Time: slotCost.Time, Memory: slotCost.Memory, Threads: slotCost.Threads, Salt: salt}, nil
}

// slotAAD binds a wrapped key to its store and slot kind, so a slot copied
// into another store or relabelled no longer opens.
func slotAAD(storeID string, kind slotKind) []byte {
	return []byte("ryoku-kura slot v2\x00" + storeID + "\x00" + string(kind))
}

// wrapKey derives the key that seals the data key from the exchange's shared
// secret, bound to both public keys, the store and the slot kind.
func wrapKey(shared, ephemeral, public []byte, storeID string, kind slotKind) ([]byte, error) {
	salt := make([]byte, 0, 2*keySize)
	salt = append(append(salt, ephemeral...), public...)
	return hkdf.Key(sha256.New, shared, salt, string(slotAAD(storeID, kind)), keySize)
}

// wrapFor seals dataKey for the slot whose public key is public, reusing the
// slot's derivation parameters.
func wrapFor(public []byte, params *kdf, dataKey []byte, storeID string, kind slotKind) (slot, error) {
	peer, err := ecdh.X25519().NewPublicKey(public)
	if err != nil {
		return slot{}, ErrDamaged
	}
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return slot{}, err
	}
	shared, err := ephemeral.ECDH(peer)
	if err != nil {
		return slot{}, ErrDamaged
	}
	defer clear(shared)
	eph := ephemeral.PublicKey().Bytes()
	key, err := wrapKey(shared, eph, public, storeID, kind)
	if err != nil {
		return slot{}, err
	}
	defer clear(key)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return slot{}, err
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return slot{}, err
	}
	return slot{
		Kind: kind, KDF: params, Public: append([]byte(nil), public...), Ephemeral: eph,
		Nonce: nonce, Wrapped: aead.Seal(nil, nonce, dataKey, slotAAD(storeID, kind)),
	}, nil
}

// rewrap seals a new data key for the same slot, without its secret.
func (s slot) rewrap(dataKey []byte, storeID string) (slot, error) {
	return wrapFor(s.Public, s.KDF, dataKey, storeID, s.Kind)
}

// unwrap opens the slot with its private key and returns the data key.
func (s slot) unwrap(private *ecdh.PrivateKey, storeID string) ([]byte, error) {
	if subtle.ConstantTimeCompare(private.PublicKey().Bytes(), s.Public) != 1 {
		return nil, errWrongSecret
	}
	peer, err := ecdh.X25519().NewPublicKey(s.Ephemeral)
	if err != nil {
		return nil, ErrDamaged
	}
	shared, err := private.ECDH(peer)
	if err != nil {
		return nil, ErrDamaged
	}
	defer clear(shared)
	key, err := wrapKey(shared, s.Ephemeral, s.Public, storeID, s.Kind)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	dataKey, err := aead.Open(nil, s.Nonce, s.Wrapped, slotAAD(storeID, s.Kind))
	if err != nil {
		return nil, ErrDamaged
	}
	return dataKey, nil
}

// secretSlot makes a slot whose private key comes from a passphrase or a
// recovery code and wraps dataKey for it.
func secretSlot(secret, dataKey []byte, storeID string, kind slotKind) (slot, error) {
	params, err := newKDF()
	if err != nil {
		return slot{}, err
	}
	private, err := params.private(secret)
	if err != nil {
		return slot{}, err
	}
	return wrapFor(private.PublicKey().Bytes(), params, dataKey, storeID, kind)
}

// keyringSlot makes a slot with a random private key, returned for the
// login keyring to keep.
func keyringSlot(dataKey []byte, storeID string) (slot, []byte, error) {
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return slot{}, nil, err
	}
	s, err := wrapFor(private.PublicKey().Bytes(), nil, dataKey, storeID, slotKeyring)
	if err != nil {
		return slot{}, nil, err
	}
	return s, private.Bytes(), nil
}

// openSecretSlot derives the slot's private key from secret and unwraps the
// data key.
func openSecretSlot(s slot, secret []byte, storeID string) ([]byte, error) {
	if err := s.KDF.acceptable(); err != nil {
		return nil, err
	}
	private, err := s.KDF.private(secret)
	if err != nil {
		return nil, err
	}
	return s.unwrap(private, storeID)
}

// openKeyringSlot unwraps the data key with the private key the login
// keyring kept.
func openKeyringSlot(s slot, privateKey []byte, storeID string) ([]byte, error) {
	private, err := ecdh.X25519().NewPrivateKey(privateKey)
	if err != nil {
		return nil, errWrongSecret
	}
	return s.unwrap(private, storeID)
}

func (h header) slot(kind slotKind) (slot, bool) {
	for _, s := range h.Slots {
		if s.Kind == kind {
			return s, true
		}
	}
	return slot{}, false
}

// withSlot returns the slots with kind replaced by s, or removed when s is
// the zero slot.
func (h header) withSlot(kind slotKind, s slot) []slot {
	var slots []slot
	for _, current := range h.Slots {
		if current.Kind != kind {
			slots = append(slots, current)
		}
	}
	if s.Kind != "" {
		slots = append(slots, s)
	}
	return slots
}

func checkPassphrase(passphrase []byte) error {
	if !utf8.Valid(passphrase) || len(passphrase) > maxPassphrase {
		return invalid("The passphrase must be text of at most %d bytes.", maxPassphrase)
	}
	if utf8.RuneCount(passphrase) < minPassphrase {
		return invalid("The passphrase must be at least %d characters long.", minPassphrase)
	}
	for _, r := range string(passphrase) {
		if r < 0x20 || r == 0x7f {
			return invalid("The passphrase cannot hold a line break or another control character.")
		}
	}
	return nil
}

// newRecoveryCode makes a 160-bit code written as eight groups of four
// base32 characters.
func newRecoveryCode() (code string, raw []byte, err error) {
	raw = make([]byte, recoveryBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	text := base32.StdEncoding.EncodeToString(raw)
	groups := make([]string, 0, recoveryGroups)
	for i := 0; i < len(text); i += 4 {
		groups = append(groups, text[i:i+4])
	}
	return strings.Join(groups, "-"), raw, nil
}

// parseRecoveryCode reads a code as people type it: any case, with or
// without the dashes and spaces between groups.
func parseRecoveryCode(code string) ([]byte, error) {
	text := strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(code))
	raw, err := base32.StdEncoding.DecodeString(text)
	if err != nil || len(raw) != recoveryBytes {
		return nil, ErrWrongCode
	}
	return raw, nil
}
