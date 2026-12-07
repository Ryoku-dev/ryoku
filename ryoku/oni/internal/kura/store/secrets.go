package store

import (
	"bytes"
	"strings"
)

// The three functions here are the only ones that hand out a stored value.
// Each returns a copy the caller owns and wipes; the vault's own copy stays
// until Lock.

// Secret is a variable's or key's value with its listing, for the keeper to
// attach, place in an environment or scrub.
type Secret struct {
	Item  Item
	Value []byte
}

// Wipe zeroes the value.
func (s *Secret) Wipe() { clear(s.Value) }

// LoginSecret is a login's values with its listing, for the keeper to type.
type LoginSecret struct {
	Item     Item
	Username []byte
	Password []byte
	Seed     []byte
}

// Wipe zeroes every value.
func (l *LoginSecret) Wipe() {
	clear(l.Username)
	clear(l.Password)
	clear(l.Seed)
}

// Secret returns the variable or key ref names: NAME for a key or a variable
// outside any set, set/NAME or oni://set/<set>/NAME for a variable in a set.
func (v *Vault) Secret(ref string) (Secret, error) {
	set, name := splitRef(ref)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return Secret{}, ErrLocked
	}
	for _, r := range v.data.Items {
		item := r.Item
		if item.Kind == KindLogin || item.Name != name || item.Set != set {
			continue
		}
		return Secret{Item: cloneItem(item), Value: bytes.Clone(r.values[FieldValue])}, nil
	}
	return Secret{}, notFound("Kura holds no variable or key by that name.")
}

func splitRef(ref string) (set, name string) {
	ref = strings.TrimPrefix(ref, "oni://set/")
	if i := strings.LastIndexByte(ref, '/'); i >= 0 {
		return ref[:i], ref[i+1:]
	}
	return "", ref
}

// Login returns the login labelled label.
func (v *Vault) Login(label string) (LoginSecret, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return LoginSecret{}, ErrLocked
	}
	for _, r := range v.data.Items {
		if r.Item.Kind != KindLogin || r.Item.Name != label {
			continue
		}
		return LoginSecret{
			Item:     cloneItem(r.Item),
			Username: []byte(r.Item.Username),
			Password: bytes.Clone(r.values[FieldPassword]),
			Seed:     bytes.Clone(r.values[FieldCode]),
		}, nil
	}
	return LoginSecret{}, notFound("Kura holds no login with that label.")
}

// Reveal returns one field of an item for the app to show, after the keeper
// has checked the passphrase that came with the request. The code field is
// the one-time code seed as base32 text, the way it is typed into an
// authenticator.
func (v *Vault) Reveal(id, field string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return nil, ErrLocked
	}
	r := v.data.find(id)
	if r == nil {
		return nil, ErrNotFound
	}
	if field == FieldUsername && r.Item.Kind == KindLogin && r.Item.Username != "" {
		return []byte(r.Item.Username), nil
	}
	value, ok := r.values[field]
	if !ok {
		return nil, notFound("The item has no such field, or it is empty.")
	}
	if field == FieldCode {
		return encodeBase32Seed(value), nil
	}
	return bytes.Clone(value), nil
}
