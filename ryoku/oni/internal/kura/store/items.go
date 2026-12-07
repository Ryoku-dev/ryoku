package store

import (
	"bytes"
	"slices"
	"strings"
	"time"
)

// Kind is what an item holds.
type Kind string

const (
	KindVariable Kind = "variable"
	KindKey      Kind = "key"
	KindLogin    Kind = "login"
)

// Fields of an item Reveal may return. A login's username is listing data;
// the others are values.
const (
	FieldValue    = "value"
	FieldUsername = "username"
	FieldPassword = "password"
	FieldCode     = "code"
)

// kindFields names the values each kind holds.
var kindFields = map[Kind][]string{
	KindVariable: {FieldValue},
	KindKey:      {FieldValue},
	KindLogin:    {FieldPassword, FieldCode},
}

// Item is one item as listed: names, shapes and use counts, never a value.
// Name is a variable's or key's name, or a login's label. Size is the
// value's length in bytes, the password's for a login.
type Item struct {
	ID       string     `json:"id"`
	Kind     Kind       `json:"kind"`
	Name     string     `json:"name"`
	Set      string     `json:"set,omitempty"`
	Provider string     `json:"provider,omitempty"`
	Note     string     `json:"note,omitempty"`
	Username string     `json:"username,omitempty"`
	HasCode  bool       `json:"hasCode,omitempty"`
	OTP      *OTP       `json:"otp,omitempty"`
	Size     int        `json:"size"`
	Bindings []Binding  `json:"bindings"`
	Created  time.Time  `json:"created"`
	Updated  time.Time  `json:"updated"`
	Uses     int        `json:"uses"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
}

func cloneItem(item Item) Item {
	item.Bindings = cloneBindings(item.Bindings)
	if item.OTP != nil {
		item.OTP = new(*item.OTP)
	}
	if item.LastUsed != nil {
		item.LastUsed = new(*item.LastUsed)
	}
	return item
}

// ItemInput adds an item (empty ID) or changes one. A nil field keeps what
// is stored; an empty Note, Set, Provider or Username clears it. Kind is
// always given and must match a stored item's kind. The store copies every
// value it is given; the caller wipes its own copies.
type ItemInput struct {
	ID       string
	Kind     Kind
	Name     *string
	Set      *string
	Provider *string
	Note     *string
	Username *string
	Value    []byte
	Password []byte
	OTP      *OTPInput
	Bindings *[]Binding
}

// ItemFilter narrows a listing: by kind, by set, and by a piece of the name
// in any case. Zero fields match everything.
type ItemFilter struct {
	Kind  Kind
	Set   string
	Query string
}

// Items lists the items that match filter, by kind and then by name.
func (v *Vault) Items(filter ItemFilter) ([]Item, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return nil, ErrLocked
	}
	query := strings.ToLower(filter.Query)
	items := []Item{}
	for _, r := range v.data.Items {
		item := r.Item
		if (filter.Kind != "" && item.Kind != filter.Kind) || (filter.Set != "" && item.Set != filter.Set) ||
			(query != "" && !strings.Contains(strings.ToLower(item.Name), query)) {
			continue
		}
		items = append(items, cloneItem(item))
	}
	slices.SortFunc(items, func(a, b Item) int {
		return strings.Compare(string(a.Kind)+"\x00"+a.Set+"\x00"+a.Name, string(b.Kind)+"\x00"+b.Set+"\x00"+b.Name)
	})
	return items, nil
}

// Item returns one item's listing by id.
func (v *Vault) Item(id string) (Item, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return Item{}, ErrLocked
	}
	r := v.data.find(id)
	if r == nil {
		return Item{}, ErrNotFound
	}
	return cloneItem(r.Item), nil
}

func (b *body) find(id string) *record {
	for _, r := range b.Items {
		if r.Item.ID == id {
			return r
		}
	}
	return nil
}

// prepared is an input checked before the vault's lock is taken: values
// copied and checked, the seed decoded, bindings normalised and pinned.
type prepared struct {
	in       ItemInput
	values   map[string][]byte
	clears   []string
	otp      *OTP
	bindings []Binding
}

func (p *prepared) wipe() {
	for _, value := range p.values {
		clear(value)
	}
}

func prepare(in ItemInput) (*prepared, error) {
	if _, ok := kindFields[in.Kind]; !ok {
		return nil, invalid("An item's kind must be variable, key or login.")
	}
	p := &prepared{in: in, values: map[string][]byte{}}
	fail := func(err error) (*prepared, error) {
		p.wipe()
		return nil, err
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if in.Kind == KindLogin {
			if err := checkLabel(name); err != nil {
				return fail(err)
			}
		} else if err := CheckName(name); err != nil {
			return fail(err)
		}
		p.in.Name = &name
	}
	if in.Set != nil && *in.Set != "" {
		if in.Kind != KindVariable {
			return fail(invalid("Only a variable belongs to a set."))
		}
		if err := CheckSetName(*in.Set); err != nil {
			return fail(err)
		}
	}
	if in.Provider != nil && *in.Provider != "" {
		if in.Kind != KindKey {
			return fail(invalid("Only a key names a provider."))
		}
		if err := checkProvider(*in.Provider); err != nil {
			return fail(err)
		}
	}
	if in.Note != nil {
		note := strings.TrimSpace(*in.Note)
		if !oneLine(note, maxNote) {
			return fail(invalid("A note must be one line of at most %d characters.", maxNote))
		}
		p.in.Note = &note
	}
	switch in.Kind {
	case KindVariable, KindKey:
		if (in.Username != nil && *in.Username != "") || in.Password != nil || in.OTP != nil {
			return fail(invalid("Only a login has a user name, a password or a one-time code."))
		}
		if in.Value != nil {
			value := in.Value
			var err error
			if in.Kind == KindKey {
				value = pasted(value)
				err = checkSecretText(value, "key", true)
			} else {
				err = checkVariableValue(value)
			}
			if err != nil {
				return fail(err)
			}
			p.values[FieldValue] = bytes.Clone(value)
		}
	case KindLogin:
		if in.Value != nil {
			return fail(invalid("A login has a user name and a password, not a value."))
		}
		if in.Username != nil {
			username := strings.TrimSpace(*in.Username)
			if !oneLine(username, maxSubject) {
				return fail(invalid("A user name must be one line of at most %d characters.", maxSubject))
			}
			p.in.Username = &username
		}
		if in.Password != nil {
			password := pasted(in.Password)
			if err := checkSecretText(password, "password", true); err != nil {
				return fail(err)
			}
			p.values[FieldPassword] = bytes.Clone(password)
		}
		if in.OTP != nil {
			if strings.TrimSpace(in.OTP.Seed) == "" {
				p.clears = append(p.clears, FieldCode)
			} else {
				seed, params, err := parseSeed(*in.OTP)
				if err != nil {
					return fail(err)
				}
				p.values[FieldCode] = seed
				p.otp = &params
			}
		}
	}
	if in.Bindings != nil {
		bindings, err := checkBindings(in.Kind, *in.Bindings)
		if err != nil {
			return fail(err)
		}
		p.bindings = bindings
	}
	return p, nil
}

// Put adds or changes an item and returns its listing. Every change is
// written before it returns.
func (v *Vault) Put(in ItemInput) (Item, error) {
	p, err := prepare(in)
	if err != nil {
		return Item{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	var saved Item
	err = v.commit(func(next *body) error {
		r, err := p.apply(next, v.now().UTC())
		if err != nil {
			return err
		}
		saved = cloneItem(r.Item)
		return nil
	})
	if err != nil {
		p.wipe()
		return Item{}, err
	}
	return saved, nil
}

// apply builds the new record into next. On error next is dropped, so it
// may be left half changed.
func (p *prepared) apply(next *body, now time.Time) (*record, error) {
	in := p.in
	var r *record
	if in.ID == "" {
		if in.Name == nil {
			return nil, invalid("A new item needs a name.")
		}
		r = &record{Item: Item{ID: newID("i-"), Kind: in.Kind, Bindings: []Binding{}, Created: now}, values: map[string][]byte{}}
		next.Items = append(next.Items, r)
	} else {
		r = next.find(in.ID)
		if r == nil {
			return nil, ErrNotFound
		}
		if r.Item.Kind != in.Kind {
			return nil, invalid("An item's kind cannot change.")
		}
	}
	item := &r.Item
	for target, from := range map[*string]*string{&item.Name: in.Name, &item.Set: in.Set, &item.Provider: in.Provider, &item.Note: in.Note, &item.Username: in.Username} {
		if from != nil {
			*target = *from
		}
	}
	for _, field := range p.clears {
		delete(r.values, field)
	}
	for field, value := range p.values {
		r.values[field] = value
	}
	if slices.Contains(p.clears, FieldCode) {
		item.OTP = nil
	}
	if p.otp != nil {
		item.OTP = new(*p.otp)
	}
	if p.bindings != nil {
		item.Bindings = keepPins(p.bindings, item.Bindings)
	}
	_, item.HasCode = r.values[FieldCode]
	item.Updated = now
	required := FieldValue
	if item.Kind == KindLogin {
		required = FieldPassword
	}
	value, ok := r.values[required]
	if !ok {
		if item.Kind == KindLogin {
			return nil, invalid("A login needs a password.")
		}
		return nil, invalid("A new %s needs a value.", item.Kind)
	}
	item.Size = len(value)
	if item.Set != "" && !slices.ContainsFunc(next.Sets, func(s Set) bool { return s.Name == item.Set }) {
		return nil, notFound("There is no set by that name.")
	}
	if err := next.checkUnique(r); err != nil {
		return nil, err
	}
	return r, nil
}

// checkUnique keeps every name findable: keys by name, variables by set and
// name, logins by label, and no key sharing a name with a variable outside
// a set, since both answer to the bare name.
func (b *body) checkUnique(r *record) error {
	for _, other := range b.Items {
		if other == r {
			continue
		}
		a, o := r.Item, other.Item
		if a.Name != o.Name {
			continue
		}
		switch {
		case a.Kind == KindLogin && o.Kind == KindLogin:
			return invalid("Kura already holds a login with that label.")
		case a.Kind == KindKey && o.Kind == KindKey:
			return invalid("Kura already holds a key with that name.")
		case a.Kind == KindVariable && o.Kind == KindVariable && a.Set == o.Set:
			if a.Set == "" {
				return invalid("Kura already holds a variable with that name outside any set.")
			}
			return invalid("That set already holds a variable with that name.")
		case a.Kind != KindLogin && o.Kind != KindLogin && a.Kind != o.Kind && a.Set == "" && o.Set == "":
			return invalid("A key and a variable outside any set cannot share a name, since both would answer to it.")
		}
	}
	return nil
}

// SetBindingMode changes the mode of one binding, as an "always" approval
// does, without checking or pinning the item's other bindings again.
func (v *Vault) SetBindingMode(itemID, bindingID string, mode Mode) (Item, error) {
	if err := checkMode(mode); err != nil {
		return Item{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	var saved Item
	err := v.commit(func(next *body) error {
		r := next.find(itemID)
		if r == nil {
			return ErrNotFound
		}
		i := slices.IndexFunc(r.Item.Bindings, func(b Binding) bool { return b.ID == bindingID })
		if i < 0 {
			return notFound("The item has no such binding.")
		}
		if r.Item.Bindings[i].Kind == BindWindow && mode != ModeAsk {
			return invalid("Filling a login into a window always asks first.")
		}
		r.Item.Bindings = cloneBindings(r.Item.Bindings)
		r.Item.Bindings[i].Mode = mode
		r.Item.Updated = v.now().UTC()
		saved = cloneItem(r.Item)
		return nil
	})
	return saved, err
}

// Remove deletes an item, its values and its grants.
func (v *Vault) Remove(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.commit(func(next *body) error {
		i := slices.IndexFunc(next.Items, func(r *record) bool { return r.Item.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		next.Items = slices.Delete(next.Items, i, i+1)
		next.Grants = slices.DeleteFunc(next.Grants, func(g Grant) bool { return g.ItemID == id })
		return nil
	})
}

// CountUse notes one use of an item. It is written with the next change or
// Flush, so frequent uses cost no write each.
func (v *Vault) CountUse(id string, at time.Time) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	r := v.data.find(id)
	if r == nil {
		return ErrNotFound
	}
	r.Item.Uses++
	r.Item.LastUsed = new(at.UTC())
	v.dirty = true
	return nil
}
