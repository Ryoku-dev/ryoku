package catalog

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"ryoku/oni/internal/gate/proto"
)

// LlamaCpp is the id of the first local llama.cpp server, and the prefix
// of every other: no provider the person adds may take one.
const LlamaCpp = "llamacpp"

// LocalID says id belongs to a local llama.cpp server.
func LocalID(id string) bool {
	return id == LlamaCpp || strings.HasPrefix(id, LlamaCpp+"-")
}

// toolDialects are the text dialects the chat codec's tool-call scanner
// writes and reads.
var toolDialects = []string{"xmlfn", "hermes", "pythonic", "glm"}

var customID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,47}$`)

// Bounds on what one provider may carry.
const (
	maxSettings = 256
	maxModelID  = 200
)

// Classes of model, weakest first.
const (
	ClassLight    = "light"
	ClassStandard = "standard"
	ClassStrong   = "strong"
)

// Classes are the classes in order, weakest first.
var Classes = []string{ClassLight, ClassStandard, ClassStrong}

// Build is the table of the providers the person added, each checked and
// given its defaults, and every model given its class.
func Build(custom []Provider) (*Table, error) {
	providers := make([]Provider, 0, len(custom))
	seen := make(map[string]bool, len(custom))
	for _, c := range custom {
		p, err := prepareCustom(c)
		if err != nil {
			return nil, err
		}
		if err := check(&p, seen); err != nil {
			return nil, err
		}
		providers = append(providers, Settle(p))
	}
	return newTable(providers), nil
}

// DefaultTier is the tier a custom provider at base gets when the person
// chose none: free for one on this computer or a private network, which
// bills nobody, paid for any other, so a provider nobody said is free is
// never spent on without being named.
func DefaultTier(base string) string {
	u, err := url.Parse(strings.TrimSpace(base))
	if err == nil && privateHost(u.Hostname()) {
		return TierFree
	}
	return TierPaid
}

// prepareCustom fills a custom provider's defaults and checks what only the
// person can get wrong.
func prepareCustom(p Provider) (Provider, error) {
	p.ID = strings.ToLower(strings.TrimSpace(p.ID))
	p.Name = strings.TrimSpace(p.Name)
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	p.Custom = true
	if !customID.MatchString(p.ID) {
		return Provider{}, fmt.Errorf("%q cannot be a provider id: use lower-case letters, digits, dots, dashes and underscores, up to 48.", p.ID)
	}
	if LocalID(p.ID) {
		return Provider{}, fmt.Errorf("The id %s belongs to a local llama.cpp server; choose another.", p.ID)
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
		p.Tier = DefaultTier(p.BaseURL)
	}
	if p.Listing.Shape == "" && p.Protocol == proto.Anthropic {
		p.Listing.Shape = ShapeAnthropic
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
	if p.ID == "" || p.Name == "" || p.BaseURL == "" {
		return fmt.Errorf("The provider %q is missing its id, name or address.", p.ID)
	}
	if seen[p.ID] {
		return fmt.Errorf("Two providers have the id %s.", p.ID)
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
	if !Tier(p.Tier) {
		return fmt.Errorf("The provider %s has the tier %q: use free, credits or paid.", p.ID, p.Tier)
	}
	if p.Keyless && p.Tier == TierPaid {
		return fmt.Errorf("The provider %s takes no key, so it cannot be paid.", p.ID)
	}
	if !ListingShape(p.Listing.Shape) {
		return fmt.Errorf("The provider %s lists its models as %q, which Oni cannot read: use openai or anthropic.", p.ID, p.Listing.Shape)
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
		if m.Tier != "" && !Tier(m.Tier) {
			return fmt.Errorf("The model %s/%s has the tier %q: use free, credits or paid.", p.ID, m.ID, m.Tier)
		}
		if m.ToolDialect != "" && !slices.Contains(toolDialects, m.ToolDialect) {
			return fmt.Errorf("The model %s/%s writes tool calls as %q, which Oni cannot read.", p.ID, m.ID, m.ToolDialect)
		}
		models[m.ID] = true
	}
	if err := CheckSettings(p.ID, p.Settings); err != nil {
		return err
	}
	seen[p.ID] = true
	return nil
}

// CheckSettings refuses model settings Oni cannot follow.
func CheckSettings(provider string, settings map[string]ModelSetting) error {
	if len(settings) > maxSettings {
		return fmt.Errorf("The provider %s can hold settings for at most %d models.", provider, maxSettings)
	}
	for id, s := range settings {
		if strings.TrimSpace(id) != id || id == "" || len(id) > maxModelID || strings.ContainsFunc(id, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return fmt.Errorf("%q cannot be a model id of %s.", id, provider)
		}
		if s.Class != "" && !slices.Contains(Classes, s.Class) {
			return fmt.Errorf("The class %q of %s/%s is not light, standard or strong.", s.Class, provider, id)
		}
		if s.Tools != "" && s.Tools != ToolsYes && s.Tools != ToolsNo {
			return fmt.Errorf("The tools setting %q of %s/%s is not yes or no.", s.Tools, provider, id)
		}
		if s.Vision != "" && s.Vision != VisionYes && s.Vision != VisionNo {
			return fmt.Errorf("The vision setting %q of %s/%s is not yes or no.", s.Vision, provider, id)
		}
	}
	return nil
}

// Tier says tier is one a provider the person added may have.
func Tier(tier string) bool {
	return tier == TierFree || tier == TierCredits || tier == TierPaid
}

// ListingShape says whether Oni can read a listing of this shape.
func ListingShape(shape string) bool {
	return shape == "" || shape == ShapeOpenAI || shape == ShapeAnthropic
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
