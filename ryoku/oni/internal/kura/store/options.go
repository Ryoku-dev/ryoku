package store

import (
	"bytes"
	"encoding/json"
)

const maxIdleMinutes = 24 * 60

// Options are the store's own settings, sealed with its items: when the
// keeper locks Kura by itself.
type Options struct {
	// LockOnScreen locks Kura when the screen locks.
	LockOnScreen bool `json:"lockOnScreen"`
	// LockOnSuspend locks Kura before the computer sleeps.
	LockOnSuspend bool `json:"lockOnSuspend"`
	// IdleMinutes locks Kura after that long without a use; 0 never does.
	IdleMinutes int `json:"idleMinutes"`
}

func defaultOptions() Options { return Options{LockOnScreen: true, LockOnSuspend: true} }

// UnmarshalJSON starts from the defaults, so a store written before an
// option existed reads with that option's default rather than its zero.
func (o *Options) UnmarshalJSON(raw []byte) error {
	type plain Options
	read := plain(defaultOptions())
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&read); err != nil {
		return err
	}
	*o = Options(read)
	return nil
}

// Options returns the store's settings.
func (v *Vault) Options() (Options, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return Options{}, ErrLocked
	}
	return v.data.Options, nil
}

// SetOptions changes the store's settings.
func (v *Vault) SetOptions(o Options) error {
	if o.IdleMinutes < 0 || o.IdleMinutes > maxIdleMinutes {
		return invalid("Kura can lock itself after 1 to %d idle minutes, or never with 0.", maxIdleMinutes)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.commit(func(next *body) error {
		next.Options = o
		return nil
	})
}
