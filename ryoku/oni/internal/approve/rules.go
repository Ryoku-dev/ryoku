package approve

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// ruleFile is rules.json: a mode per tool class and the lasting grants.
type ruleFile struct {
	Tools  map[string]string `json:"tools"`
	Grants []grant           `json:"grants"`
}

// grant lets a tool request with the same class and key go ahead.
type grant struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Class   string `json:"class"`
	Subject string `json:"subject"`
	Created int64  `json:"created"`
}

func defaultRules() ruleFile {
	tools := make(map[string]string, len(Classes))
	for _, c := range Classes {
		tools[c] = wire.ModeAsk
	}
	return ruleFile{Tools: tools, Grants: []grant{}}
}

// loadRules reads path, keeping only known classes, known modes and grants
// with a key. Anything it cannot use asks.
func loadRules(path string) (ruleFile, error) {
	out := defaultRules()
	var file ruleFile
	if err := settings.ReadFile(path, &file); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return out, nil
		}
		return out, fmt.Errorf("Oni could not read its approval rules, so every tool asks first: %w", err)
	}
	for class, mode := range file.Tools {
		if slices.Contains(Classes, class) && (mode == wire.ModeAllow || mode == wire.ModeAsk) {
			out.Tools[class] = mode
		}
	}
	for _, g := range file.Grants {
		if g.ID != "" && g.Key != "" && slices.Contains(Classes, g.Class) {
			out.Grants = append(out.Grants, g)
		}
	}
	return out, nil
}

// saveLocked writes next and makes it the broker's rules only once it is on
// disk, so a failed write changes nothing.
func (b *Broker) saveLocked(next ruleFile) error {
	if err := settings.WriteFile(b.rulesPath, next); err != nil {
		return wire.NewError(wire.CodeInternal, "Oni could not save its approval rules: "+err.Error())
	}
	b.rules = next
	return nil
}

func (b *Broker) cloneRulesLocked() ruleFile {
	tools := make(map[string]string, len(b.rules.Tools))
	for k, v := range b.rules.Tools {
		tools[k] = v
	}
	return ruleFile{Tools: tools, Grants: slices.Clone(b.rules.Grants)}
}

// rememberLocked leaves the grant a "session" or "always" answer gives. A
// request without a key, or a session answer without a session, has nothing
// to be remembered by and counts as once.
func (b *Broker) rememberLocked(p *pending, verdict string) error {
	if p.approval.Kind != KindTool || p.key == "" || p.explicit {
		return nil
	}
	if verdict != wire.VerdictSession && verdict != wire.VerdictAlways {
		return nil
	}
	id, err := randomID()
	if err != nil {
		return err
	}
	g := grant{ID: id, Key: p.key, Class: p.class, Subject: p.approval.Subject, Created: b.now().UnixMilli()}
	if verdict == wire.VerdictAlways {
		next := b.cloneRulesLocked()
		next.Grants = append(next.Grants, g)
		return b.saveLocked(next)
	}
	session := p.approval.Requester.Session
	if session != "" {
		b.session[session] = append(b.session[session], g)
	}
	return nil
}

// Grants returns every grant earlier answers left, oldest first.
func (b *Broker) Grants() []wire.Grant {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]wire.Grant, 0, len(b.rules.Grants))
	for _, g := range b.rules.Grants {
		out = append(out, wireGrant(g, wire.VerdictAlways))
	}
	for _, list := range b.session {
		for _, g := range list {
			out = append(out, wireGrant(g, wire.VerdictSession))
		}
	}
	slices.SortFunc(out, func(x, y wire.Grant) int {
		return cmp.Or(cmp.Compare(x.Created, y.Created), cmp.Compare(x.ID, y.ID))
	})
	return out
}

func wireGrant(g grant, scope string) wire.Grant {
	return wire.Grant{ID: g.ID, Kind: g.Class, Subject: g.Subject, Scope: scope, Created: g.Created}
}

// Revoke takes back grant id.
func (b *Broker) Revoke(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := slices.IndexFunc(b.rules.Grants, func(g grant) bool { return g.ID == id }); i >= 0 {
		next := b.cloneRulesLocked()
		next.Grants = slices.Delete(next.Grants, i, i+1)
		return b.saveLocked(next)
	}
	for session, list := range b.session {
		if i := slices.IndexFunc(list, func(g grant) bool { return g.ID == id }); i >= 0 {
			list = slices.Delete(list, i, i+1)
			if len(list) == 0 {
				delete(b.session, session)
			} else {
				b.session[session] = list
			}
			return nil
		}
	}
	return wire.NewError(wire.CodeNotFound, "There is no such permission to take back.")
}

// EndSession forgets every grant a "session" answer gave session.
func (b *Broker) EndSession(session string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.session, session)
}

// Rules returns the mode of every tool class.
func (b *Broker) Rules() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]string, len(Classes))
	for _, c := range Classes {
		out[c] = b.rules.Tools[c]
	}
	return out
}

// SetRule makes tool class ask first or be allowed, and saves it.
func (b *Broker) SetRule(class, mode string) error {
	if !slices.Contains(Classes, class) {
		return wire.NewError(wire.CodeInvalid, "Oni does not know that tool class.")
	}
	if mode != wire.ModeAsk && mode != wire.ModeAllow {
		return wire.NewError(wire.CodeInvalid, "A tool class can only ask first or be allowed.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	next := b.cloneRulesLocked()
	next.Tools[class] = mode
	return b.saveLocked(next)
}
