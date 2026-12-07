package gate

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strings"
)

// tokenPrefix starts every Oni token, which tells it apart from a
// harness's own credential.
const tokenPrefix = "oni-"

// tokenChars is the length of a token after its prefix: 160 random bits.
const tokenChars = 32

// clientInflight is how many requests one client may have in flight.
const clientInflight = 16

// defaultMapping is how a new client's own model names are routed.
var defaultMapping = map[string]string{"*": "route:auto"}

// newToken is a fresh token.
func newToken() string {
	b := make([]byte, tokenChars*5/8)
	_, _ = rand.Read(b)
	return tokenPrefix + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}

// looksLikeToken says text has the shape of an Oni token, so a harness's
// own credential is never mistaken for one.
func looksLikeToken(text string) bool {
	rest, ok := strings.CutPrefix(text, tokenPrefix)
	if !ok || len(rest) != tokenChars {
		return false
	}
	for _, r := range rest {
		if !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7') {
			return false
		}
	}
	return true
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// newClientID is a short random id.
func newClientID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// session is a client that lives as long as one harness session.
type session struct {
	id       string
	harness  string
	token    string
	created  int64
	lastUsed int64
}

// client is who sent a request, as the Gate knows it.
type client struct {
	id          string
	harness     string
	passthrough bool
	mapping     map[string]string
}

// NewSession makes a client for one harness session and returns its token,
// which dies with EndSession or the daemon.
func (g *Gate) NewSession(harness string) string {
	token := newToken()
	g.mu.Lock()
	g.sessions[token] = &session{id: newClientID("s-"), harness: harness, token: token, created: g.now().UnixMilli()}
	g.mu.Unlock()
	return token
}

// EndSession forgets a session's token.
func (g *Gate) EndSession(token string) {
	g.mu.Lock()
	delete(g.sessions, token)
	g.mu.Unlock()
}

// ClientToken creates the durable client of a harness, or gives the one it
// has a new token, and returns that token. A replaced client keeps its
// name, pass-through switch and mapping.
func (g *Gate) ClientToken(harnessID string) (string, error) {
	harnessID = strings.TrimSpace(harnessID)
	if harnessID == "" {
		return "", errors.New("A Gate client needs the id of its harness.")
	}
	token := newToken()
	g.mu.Lock()
	defer g.mu.Unlock()
	i := slices.IndexFunc(g.cfg.Clients, func(c clientRecord) bool { return c.Harness == harnessID })
	if i < 0 {
		g.cfg.Clients = append(g.cfg.Clients, clientRecord{
			ID: newClientID("c-"), Name: harnessID, Harness: harnessID,
			Mapping: maps.Clone(defaultMapping), Created: g.now().UnixMilli(),
		})
		i = len(g.cfg.Clients) - 1
	}
	g.cfg.Clients[i].TokenHash = hashToken(token)
	if err := g.saveLocked(); err != nil {
		return "", err
	}
	return token, nil
}

// DropClient removes a harness's durable clients, so their tokens stop
// working.
func (g *Gate) DropClient(harnessID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	kept := slices.DeleteFunc(slices.Clone(g.cfg.Clients), func(c clientRecord) bool { return c.Harness == harnessID })
	if len(kept) == len(g.cfg.Clients) {
		return nil
	}
	g.cfg.Clients = kept
	return g.saveLocked()
}

// authenticate finds the client a token belongs to. Every durable hash is
// compared in constant time, so the time taken says nothing of how close
// a guess came.
func (g *Gate) authenticate(token string) (client, bool) {
	if !looksLikeToken(token) {
		return client{}, false
	}
	hash := []byte(hashToken(token))
	now := g.now().UnixMilli()
	g.mu.Lock()
	defer g.mu.Unlock()
	found := -1
	for i := range g.cfg.Clients {
		if subtle.ConstantTimeCompare(hash, []byte(g.cfg.Clients[i].TokenHash)) == 1 {
			found = i
		}
	}
	if found >= 0 {
		rec := &g.cfg.Clients[found]
		rec.LastUsed = now
		return client{id: rec.ID, harness: rec.Harness, passthrough: rec.Passthrough, mapping: maps.Clone(rec.Mapping)}, true
	}
	var s *session
	for key, candidate := range g.sessions {
		if subtle.ConstantTimeCompare([]byte(token), []byte(key)) == 1 {
			s = candidate
		}
	}
	if s == nil {
		return client{}, false
	}
	s.lastUsed = now
	// a session takes the pass-through switch and mapping its harness's
	// durable client has, so a shielded run behaves as the harness does
	c := client{id: s.id, harness: s.harness, mapping: maps.Clone(defaultMapping)}
	if i := slices.IndexFunc(g.cfg.Clients, func(r clientRecord) bool { return r.Harness == s.harness && s.harness != "" }); i >= 0 {
		c.passthrough, c.mapping = g.cfg.Clients[i].Passthrough, maps.Clone(g.cfg.Clients[i].Mapping)
	}
	return c, true
}

// admit counts a request of a client in flight, refusing one past the
// client's limit. done must be called once the request ends.
func (g *Gate) admit(clientID string) (done func(), ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.inflight[clientID] >= clientInflight {
		return nil, false
	}
	g.inflight[clientID]++
	g.busy++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.busy--
		if g.inflight[clientID]--; g.inflight[clientID] == 0 {
			delete(g.inflight, clientID)
		}
	}, true
}

// harnessOf is the harness a client id belongs to, empty when the client is
// gone or never had one.
func (g *Gate) harnessOf(clientID string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.cfg.Clients {
		if c.ID == clientID {
			return c.Harness
		}
	}
	for _, s := range g.sessions {
		if s.id == clientID {
			return s.harness
		}
	}
	return ""
}
