// Package catalog is the Gate's table of model providers: the
// OpenAI-compatible (or Anthropic or Responses) endpoints the person added,
// with the models each serves, what those models can do and which class
// each belongs to. The local llama.cpp servers are found rather than
// listed, by package local, and take the same Provider shape. The package
// holds no keys and makes no requests.
package catalog

import (
	"maps"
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
	// KeyUnbound is a key Kura holds that is not bound to the provider's
	// host, so the Gate may not send it there until the person binds it.
	KeyUnbound KeyState = "unbound"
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
	AuthHeader   string            `json:"authHeader,omitempty"`
	Keyless      bool              `json:"keyless,omitempty"`
	ExtraHeaders map[string]string `json:"extraHeaders,omitempty"`
	// Note is a sentence the app shows beside the provider, such as that a
	// local server is on another machine.
	Note    string  `json:"note,omitempty"`
	Listing Listing `json:"listing"`
	// Models are the ones the provider was saved with; its own listing adds
	// the rest.
	Models []Model `json:"models"`
	// Settings are the person's choices for single models, by model id: a
	// class, or whether the model calls tools. A setting for a model the
	// listing does not name adds that model.
	Settings map[string]ModelSetting `json:"settings,omitempty"`
	// Custom marks a provider the person added, as opposed to a local
	// server that was found.
	Custom bool `json:"custom,omitempty"`
	// AllowPrivate lets a custom provider be reached on this computer or a
	// private network. Off by default: without it a name the person typed
	// could later resolve to a service of theirs that was never meant for
	// prompts or keys.
	AllowPrivate bool `json:"allowPrivate,omitempty"`
}

// ModelSetting is what the person chose for one model.
type ModelSetting struct {
	// Class is light, standard or strong; empty leaves it to what Oni
	// learns of the model.
	Class string `json:"class,omitempty"`
	// Tools is yes or no; empty leaves it to the listing or a tools test.
	Tools string `json:"tools,omitempty"`
	// Vision is yes or no; empty leaves it to the listing, the server or
	// the name table.
	Vision string `json:"vision,omitempty"`
}

// Tools settings.
const (
	ToolsYes = "yes"
	ToolsNo  = "no"
)

// ProtocolACP is the protocol of a harness sign-in: Oni runs the harness
// over the Agent Client Protocol and it answers with its own login.
const ProtocolACP proto.Kind = "acp"

// Listing says where and how a provider lists its models.
type Listing struct {
	// Shape is how the listing reads: openai (the default) or anthropic.
	Shape string `json:"shape,omitempty"`
	// URL replaces {BaseURL}/models.
	URL string `json:"url,omitempty"`
}

// Listing shapes.
const (
	ShapeOpenAI    = "openai"
	ShapeAnthropic = "anthropic"
)

// Model is one model a provider serves.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Tier is the model's own when it differs from its provider's: a free
	// provider may also serve models its key's owner pays for.
	Tier      string `json:"tier,omitempty"`
	Context   int    `json:"context,omitempty"`
	Tools     bool   `json:"tools,omitempty"`
	Reasoning bool   `json:"reasoning,omitempty"`
	Vision    bool   `json:"vision,omitempty"`
	// Params is the parameter count, 0 when unknown; local routing sorts on
	// it and its class may come from it.
	Params int64 `json:"params,omitempty"`
	// Class is light, standard or strong, as Settle resolved it; ClassBy
	// says what decided it.
	Class   string `json:"class,omitempty"`
	ClassBy string `json:"-"`
	// ToolDialect is the text dialect of a model that writes its tool calls
	// as text and takes its tools in the prompt; empty is native.
	ToolDialect string `json:"toolDialect,omitempty"`
	// ReplayReasoning sends an assistant's reasoning back to models that
	// lose their thread without it.
	ReplayReasoning bool `json:"replayReasoning,omitempty"`

	// Named is a model only the person's setting names: neither the
	// provider's saved models nor its listing do.
	Named bool `json:"-"`
	// Listed is a model only the provider's own listing names.
	Listed bool `json:"-"`
	// ToolsUnknown is a model nobody said calls tools or not: automatic
	// routing passes it by for a request with tools until a tools test or
	// the person's setting says, a request naming it reaches it.
	ToolsUnknown bool `json:"-"`
	// ToolsBy says what decided Tools: the person's setting, a tools test,
	// the listing or the server, empty while unknown.
	ToolsBy string `json:"-"`
	// VisionBy says what decided Vision: the person's setting, the
	// listing, the server or the name table, empty while nobody said.
	VisionBy string `json:"-"`
}

// What decided a model's tool support.
const (
	ToolsBySetting = "setting"
	ToolsByTest    = "test"
	ToolsByListing = "listing"
	ToolsByServer  = "server"
)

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

// SameSettings says two providers carry the same model settings.
func SameSettings(a, b *Provider) bool {
	return maps.Equal(a.Settings, b.Settings)
}

// Table is a loaded provider table. It is never changed once built, so a
// router may hold one while a new one is built.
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
