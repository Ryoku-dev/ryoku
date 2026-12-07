package store

import (
	"slices"
	"time"
)

// Grant scopes, as listed.
const (
	ScopeSession = "session"
	ScopeAlways  = "always"
)

// Grant is an approval the keeper remembers: one requester may use one item
// in one way (Kind: http, run or fill) for one target without asking again,
// for one session when Session is set, until Expires when that is set. Item
// and Scope are filled in when listed: the item's current name, and session
// or always.
type Grant struct {
	ID        string     `json:"id"`
	ItemID    string     `json:"itemId"`
	Kind      string     `json:"kind"`
	Requester string     `json:"requester"`
	Target    string     `json:"target"`
	Session   string     `json:"session,omitempty"`
	Created   time.Time  `json:"created"`
	Expires   *time.Time `json:"expires,omitempty"`
	Item      string     `json:"-"`
	Scope     string     `json:"-"`
}

// GrantInput is a grant to add.
type GrantInput struct {
	ItemID    string
	Kind      string
	Requester string
	Target    string
	Session   string
	Expires   *time.Time
}

func (g Grant) live(now time.Time) bool { return g.Expires == nil || now.Before(*g.Expires) }

func (g Grant) covers(itemID, kind, requester, target string) bool {
	return g.ItemID == itemID && g.Kind == kind && g.Requester == requester && g.Target == target
}

// listed copies a grant for a caller with its item's name and its scope.
func (b *body) listed(g Grant) Grant {
	if g.Expires != nil {
		g.Expires = new(*g.Expires)
	}
	if r := b.find(g.ItemID); r != nil {
		g.Item = r.Item.Name
	}
	g.Scope = ScopeAlways
	if g.Session != "" {
		g.Scope = ScopeSession
	}
	return g
}

// Grants lists the live grants, of one item when itemID is set, oldest
// first.
func (v *Vault) Grants(itemID string) ([]Grant, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return nil, ErrLocked
	}
	now := v.now()
	grants := []Grant{}
	for _, g := range v.data.Grants {
		if (itemID == "" || g.ItemID == itemID) && g.live(now) {
			grants = append(grants, v.data.listed(g))
		}
	}
	return grants, nil
}

// AddGrant remembers an approval. The same item, kind, requester, target
// and session take the new expiry instead of a second grant.
func (v *Vault) AddGrant(in GrantInput) (Grant, error) {
	for what, text := range map[string]string{"kind": in.Kind, "requester": in.Requester, "target": in.Target, "session": in.Session} {
		if err := checkSubject(text, what); err != nil {
			return Grant{}, err
		}
	}
	if in.Kind == "" || in.Requester == "" || in.Target == "" {
		return Grant{}, invalid("A grant names its kind of use, its requester and its target.")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	var saved Grant
	err := v.commit(func(next *body) error {
		now := v.now().UTC()
		if next.find(in.ItemID) == nil {
			return ErrNotFound
		}
		if in.Expires != nil && !now.Before(*in.Expires) {
			return invalid("A grant's expiry must be in the future.")
		}
		next.Grants = slices.DeleteFunc(next.Grants, func(g Grant) bool { return !g.live(now) })
		g := Grant{ItemID: in.ItemID, Kind: in.Kind, Requester: in.Requester, Target: in.Target, Session: in.Session, Created: now}
		if in.Expires != nil {
			g.Expires = new(in.Expires.UTC())
		}
		i := slices.IndexFunc(next.Grants, func(old Grant) bool {
			return old.covers(g.ItemID, g.Kind, g.Requester, g.Target) && old.Session == g.Session
		})
		if i >= 0 {
			g.ID, g.Created = next.Grants[i].ID, next.Grants[i].Created
			next.Grants[i] = g
		} else {
			g.ID = newID("g-")
			next.Grants = append(next.Grants, g)
		}
		saved = next.listed(g)
		return nil
	})
	return saved, err
}

// FindGrant returns the live grant that covers a use: same item, kind,
// requester and target, and either no session or the same session.
func (v *Vault) FindGrant(itemID, kind, requester, target, session string) (Grant, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return Grant{}, false, ErrLocked
	}
	now := v.now()
	for _, g := range v.data.Grants {
		if g.covers(itemID, kind, requester, target) && (g.Session == "" || g.Session == session) && g.live(now) {
			return v.data.listed(g), true, nil
		}
	}
	return Grant{}, false, nil
}

// RevokeGrant removes one grant.
func (v *Vault) RevokeGrant(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.commit(func(next *body) error {
		i := slices.IndexFunc(next.Grants, func(g Grant) bool { return g.ID == id })
		if i < 0 {
			return notFound("There is no such grant.")
		}
		next.Grants = slices.Delete(next.Grants, i, i+1)
		return nil
	})
}

// EndSession removes every grant made for session.
func (v *Vault) EndSession(session string) error {
	if session == "" {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	if !slices.ContainsFunc(v.data.Grants, func(g Grant) bool { return g.Session == session }) {
		return nil
	}
	return v.commit(func(next *body) error {
		next.Grants = slices.DeleteFunc(next.Grants, func(g Grant) bool { return g.Session == session })
		return nil
	})
}
