// Package catalog is the Gate's table of model providers: the built-in ones
// shipped with Oni and the user's own, with the models each serves and what
// those models can do. It holds no keys and makes no requests.
package catalog

import (
	"slices"
	"strings"

	"ryoku/oni/internal/gate/proto"
)

// Tiers: what using a provider or model costs. Local is a server on this
// computer or the local network, found rather than listed.
const (
	TierFree    = "free"
	TierCredits = "credits"
	TierPaid    = "paid"
	TierLocal   = "local"
)

// Auth styles: how a provider takes its key. The Gate never attaches a key
// itself; Kura attaches it the way the style says.
const (
	AuthNone       = "none"
	AuthBearer     = "bearer"
	AuthHeader     = "header"
	AuthCloudflare = "cloudflare"
)

// KeyState is what Kura says of a provider's key.
type KeyState string

const (
	// KeyNone is a provider that takes no key.
	KeyNone KeyState = "none"
	// KeyStored is a key Kura holds and can use.
	KeyStored KeyState = "stored"
	// KeyMissing is a provider that needs a key no one has given.
	KeyMissing KeyState = "missing"
	// KeyLocked is a key Kura holds while it is locked.
	KeyLocked KeyState = "locked"
)

// Provider is one model provider.
type Provider struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Tier     string     `json:"tier"`
	Protocol proto.Kind `json:"protocol"`
	// BaseURL is the address the protocol's own paths go under. A
	// Cloudflare address carries {account_id}, which Kura fills in.
	BaseURL string `json:"baseURL"`
	Auth    string `json:"auth"`
	// AuthHeader names the header the key goes in for AuthHeader.
	AuthHeader string `json:"authHeader,omitempty"`
	Keyless    bool   `json:"keyless,omitempty"`
	// PlainSchemas is a provider that refuses some optional JSON Schema
	// keywords in tool parameters, so they are taken out before it is asked.
	PlainSchemas bool              `json:"plainSchemas,omitempty"`
	Signup       string            `json:"signup,omitempty"`
	KeyHint      string            `json:"keyHint,omitempty"`
	ExtraHeaders map[string]string `json:"extraHeaders,omitempty"`
	Note         string            `json:"note,omitempty"`
	Listing      Listing           `json:"listing"`
	// Models are the curated ones; the provider's own listing adds the rest.
	Models []Model `json:"models"`
	// Custom marks a provider the user added.
	Custom bool `json:"custom,omitempty"`
	// AllowPrivate lets a custom provider be reached on this computer or a
	// private network. Off by default: without it a name the user typed
	// could later resolve to a service of theirs that was never meant for
	// prompts or keys.
	AllowPrivate bool `json:"allowPrivate,omitempty"`
}

// Listing says where and how a provider lists its models.
type Listing struct {
	// Shape is how the listing reads: openai (the default), anthropic,
	// cloudflare, cohere or github.
	Shape string `json:"shape,omitempty"`
	// URL replaces {BaseURL}/models.
	URL string `json:"url,omitempty"`
	// Public is a listing anyone may read, without a key.
	Public bool `json:"public,omitempty"`
	// Mixed is a provider that sells some models and gives others away: a
	// model it lists is free only when the listing says so.
	Mixed bool `json:"mixed,omitempty"`
}

// Listing shapes.
const (
	ShapeOpenAI     = "openai"
	ShapeAnthropic  = "anthropic"
	ShapeCloudflare = "cloudflare"
	ShapeCohere     = "cohere"
	ShapeGitHub     = "github"
)

// Model is one model a provider serves.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Tier is the model's own when it differs from its provider's: a free
	// provider may also serve models its key's owner pays for.
	Tier        string `json:"tier,omitempty"`
	Context     int    `json:"context,omitempty"`
	Tools       bool   `json:"tools,omitempty"`
	Reasoning   bool   `json:"reasoning,omitempty"`
	Vision      bool   `json:"vision,omitempty"`
	QualityRank int    `json:"qualityRank,omitempty"`
	SpeedRank   int    `json:"speedRank,omitempty"`
	// Params is the parameter count, 0 when unknown; local routing sorts on
	// it and light work takes the smallest.
	Params int64 `json:"params,omitempty"`
	// Light marks a model small enough for Oni's own light work.
	Light bool `json:"light,omitempty"`
	// ToolDialect is the text dialect of a model that writes its tool calls
	// as text and takes its tools in the prompt; empty is native.
	ToolDialect string `json:"toolDialect,omitempty"`
	// ReplayReasoning sends an assistant's reasoning back to models that
	// lose their thread without it.
	ReplayReasoning bool `json:"replayReasoning,omitempty"`

	// Listed is a model only the provider's own listing names.
	Listed bool `json:"-"`
	// ToolsUnknown is a listed model whose listing does not say whether it
	// takes tools: automatic routing passes it by, a request naming it
	// reaches it.
	ToolsUnknown bool `json:"-"`
}

// LightParams is the largest parameter count a model may have and still be
// light.
const LightParams int64 = 4_500_000_000

// TierOf is the tier m is routed and listed by.
func (p *Provider) TierOf(m *Model) string {
	if m.Tier != "" {
		return m.Tier
	}
	return p.Tier
}

// FindModel finds one of p's models by id.
func (p *Provider) FindModel(id string) (*Model, bool) {
	for i := range p.Models {
		if p.Models[i].ID == id {
			return &p.Models[i], true
		}
	}
	return nil, false
}

// Local says p runs on this computer or the local network.
func (p *Provider) Local() bool { return p.Tier == TierLocal }

// Table is a loaded provider table. It is never changed once built, so a
// router may hold one while a new one is merged.
type Table struct {
	providers []Provider
	byID      map[string]int
}

// Providers are the table's providers, sorted by name. The slice is the
// table's own and must not be changed.
func (t *Table) Providers() []Provider {
	if t == nil {
		return nil
	}
	return t.providers
}

// Find finds a provider by id.
func (t *Table) Find(id string) (Provider, bool) {
	if t == nil {
		return Provider{}, false
	}
	i, ok := t.byID[strings.ToLower(strings.TrimSpace(id))]
	if !ok {
		return Provider{}, false
	}
	return t.providers[i], true
}

// IDs are the table's provider ids in table order.
func (t *Table) IDs() []string {
	ids := make([]string, 0, len(t.Providers()))
	for i := range t.Providers() {
		ids = append(ids, t.providers[i].ID)
	}
	return ids
}

func newTable(providers []Provider) *Table {
	slices.SortStableFunc(providers, func(a, b Provider) int { return strings.Compare(a.Name, b.Name) })
	t := &Table{providers: providers, byID: make(map[string]int, len(providers))}
	for i := range providers {
		t.byID[providers[i].ID] = i
	}
	return t
}
