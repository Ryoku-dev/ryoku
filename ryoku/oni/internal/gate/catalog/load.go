package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"ryoku/oni/internal/gate/proto"
)

//go:embed catalog.json
var builtinJSON []byte

// Ids of the local providers. They are found on this computer, never listed
// in the table, and no custom provider may take them.
const (
	LlamaCpp    = "llamacpp"
	OllamaLocal = "ollama-local"
)

// toolDialects are the text dialects the chat codec's tool-call scanner
// writes and reads.
var toolDialects = []string{"xmlfn", "hermes", "pythonic", "glm"}

var customID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,47}$`)

// Builtin is the table Oni ships, with no custom providers.
func Builtin() (*Table, error) {
	return Merge(nil)
}

// Merge is the built-in table with the user's custom providers added. A
// custom provider is checked as strictly as a built-in one and may not take
// a built-in or local provider's id.
func Merge(custom []Provider) (*Table, error) {
	var providers []Provider
	if err := json.Unmarshal(builtinJSON, &providers); err != nil {
		return nil, fmt.Errorf("decode the built-in provider table: %w", err)
	}
	seen := make(map[string]bool, len(providers)+len(custom))
	for i := range providers {
		if err := check(&providers[i], seen); err != nil {
			return nil, err
		}
	}
	for _, c := range custom {
		p, err := prepareCustom(c)
		if err != nil {
			return nil, err
		}
		if err := check(&p, seen); err != nil {
			return nil, err
		}
		providers = append(providers, p)
	}
	return newTable(providers), nil
}

// prepareCustom fills a custom provider's defaults and checks what only the
// user can get wrong.
func prepareCustom(p Provider) (Provider, error) {
	p.ID = strings.ToLower(strings.TrimSpace(p.ID))
	p.Name = strings.TrimSpace(p.Name)
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	p.Custom = true
	if !customID.MatchString(p.ID) {
		return Provider{}, fmt.Errorf("%q cannot be a provider id: use lower-case letters, digits, dots, dashes and underscores, up to 48.", p.ID)
	}
	if p.ID == LlamaCpp || p.ID == OllamaLocal {
		return Provider{}, fmt.Errorf("The id %s belongs to a local provider; choose another.", p.ID)
	}
	if p.Name == "" {
		p.Name = p.ID
	}
	if p.Protocol == "" {
		p.Protocol = proto.Chat
	}
	if p.Auth == "" {
		p.Auth = AuthBearer
	}
	if p.Auth == AuthNone {
		p.Keyless = true
	}
	if p.Tier == "" {
		// a provider nobody said is free is never spent on without being named
		p.Tier = TierPaid
	}
	u, err := url.Parse(p.BaseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return Provider{}, fmt.Errorf("The address of %s must be an http or https address with a host.", p.Name)
	}
	if forbiddenHost(u.Hostname()) {
		return Provider{}, fmt.Errorf("The address of %s is a link-local or cloud metadata address, which no model provider uses.", p.Name)
	}
	if privateHost(u.Hostname()) && !p.AllowPrivate {
		return Provider{}, fmt.Errorf("The address of %s is on this computer or a private network; save it with allowPrivate set to reach it there.", p.Name)
	}
	if p.Listing.URL != "" {
		listing, err := url.Parse(p.Listing.URL)
		if err != nil || listing.Scheme != u.Scheme || origin(listing) != origin(u) || listing.User != nil {
			return Provider{}, fmt.Errorf("The model listing of %s must be on the same host and port as its address.", p.Name)
		}
	}
	if err := checkHeaders(p.Name, p.ExtraHeaders); err != nil {
		return Provider{}, err
	}
	return p, nil
}

// check validates one provider and records its id in seen.
func check(p *Provider, seen map[string]bool) error {
	p.ID = strings.ToLower(strings.TrimSpace(p.ID))
	if p.ID == "" || p.Name == "" || p.BaseURL == "" {
		return fmt.Errorf("The provider %q is missing its id, name or address.", p.ID)
	}
	if seen[p.ID] {
		return fmt.Errorf("The provider table names %s twice.", p.ID)
	}
	if p.Protocol != proto.Chat && p.Protocol != proto.Anthropic && p.Protocol != proto.Responses {
		return fmt.Errorf("The provider %s speaks %q, which Oni does not know: use chat, anthropic or responses.", p.ID, p.Protocol)
	}
	switch p.Auth {
	case AuthNone, AuthBearer, AuthCloudflare:
	case AuthHeader:
		if !headerName(p.AuthHeader) {
			return fmt.Errorf("The provider %s takes its key in a header but names no valid header.", p.ID)
		}
	default:
		return fmt.Errorf("The provider %s takes its key as %q, which Oni does not know: use none, bearer, header or cloudflare.", p.ID, p.Auth)
	}
	if p.Keyless != (p.Auth == AuthNone) {
		return fmt.Errorf("The provider %s must be keyless exactly when it takes no key.", p.ID)
	}
	if !catalogueTier(p.Tier) {
		return fmt.Errorf("The provider %s has the tier %q: use free, credits or paid.", p.ID, p.Tier)
	}
	if p.Keyless && p.Tier == TierPaid {
		return fmt.Errorf("The provider %s takes no key, so it cannot be paid.", p.ID)
	}
	if p.AllowPrivate && !p.Custom {
		return fmt.Errorf("The provider %s is built in, so it cannot be reached on a private network.", p.ID)
	}
	if !ListingShape(p.Listing.Shape) {
		return fmt.Errorf("The provider %s lists its models as %q, which Oni cannot read.", p.ID, p.Listing.Shape)
	}
	models := make(map[string]bool, len(p.Models))
	for i := range p.Models {
		m := &p.Models[i]
		if m.ID == "" || m.Name == "" {
			return fmt.Errorf("The provider %s has a model without an id or name.", p.ID)
		}
		if models[m.ID] {
			return fmt.Errorf("The provider %s names the model %s twice.", p.ID, m.ID)
		}
		if m.Tier != "" && !catalogueTier(m.Tier) {
			return fmt.Errorf("The model %s/%s has the tier %q: use free, credits or paid.", p.ID, m.ID, m.Tier)
		}
		if m.ToolDialect != "" && !slices.Contains(toolDialects, m.ToolDialect) {
			return fmt.Errorf("The model %s/%s writes tool calls as %q, which Oni cannot read.", p.ID, m.ID, m.ToolDialect)
		}
		if p.ID == "openrouter" && !p.Custom && !strings.HasSuffix(m.ID, ":free") {
			return fmt.Errorf("The OpenRouter model %s in the built-in table is not a free one.", m.ID)
		}
		models[m.ID] = true
	}
	seen[p.ID] = true
	return nil
}

func catalogueTier(tier string) bool {
	return tier == TierFree || tier == TierCredits || tier == TierPaid
}

// ListingShape says whether Oni can read a listing of this shape.
func ListingShape(shape string) bool {
	switch shape {
	case "", ShapeOpenAI, ShapeAnthropic, ShapeCloudflare, ShapeCohere, ShapeGitHub:
		return true
	}
	return false
}

func headerName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r > 0x7e || r <= ' ' || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r) {
			return false
		}
	}
	return true
}
