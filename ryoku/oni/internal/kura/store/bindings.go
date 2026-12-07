package store

import (
	"net/textproto"
	"path/filepath"
	"slices"
	"strings"

	"ryoku/oni/internal/hostrule"
)

// BindingKind says where an item may be used without the passphrase.
type BindingKind string

const (
	BindHost    BindingKind = "host"
	BindProgram BindingKind = "program"
	BindWindow  BindingKind = "window"
)

// Mode is what a use inside a binding needs: nothing, or one click.
type Mode string

const (
	ModeAllow Mode = "allow"
	ModeAsk   Mode = "ask"
)

// How a value is attached to a request to a bound host.
const (
	AttachBearer     = "bearer"
	AttachHeader     = "header"
	AttachBasic      = "basic"
	AttachQuery      = "query"
	AttachCloudflare = "cloudflare"
)

// Attach is how a value goes on a request: a header with a name and a
// prefix, or a query parameter with a name; the other ways take neither.
type Attach struct {
	Type   string `json:"type"`
	Name   string `json:"name,omitempty"`
	Prefix string `json:"prefix,omitempty"`
}

// Binding is one place an item may go. Only the fields of its kind are set.
// ID names the binding so an approval can change its mode; the store gives
// one to every binding saved without a well-formed ID.
type Binding struct {
	ID   string      `json:"id"`
	Kind BindingKind `json:"kind"`
	Mode Mode        `json:"mode"`

	Host         string   `json:"host,omitempty"`
	Methods      []string `json:"methods,omitempty"`
	PathPrefix   string   `json:"pathPrefix,omitempty"`
	Attach       *Attach  `json:"attach,omitempty"`
	AllowHTTP    bool     `json:"allowHttp,omitempty"`
	AllowPrivate bool     `json:"allowPrivate,omitempty"`

	// Pinned and SHA256 are the store's own finding. A program binding saved
	// again keeps the pin it has unless Repin asks to hash the file anew, so
	// a program changed behind the user's back is never adopted silently.
	// Repin is input only and never stored.
	Program string `json:"program,omitempty"`
	Pinned  bool   `json:"pinned,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Repin   bool   `json:"-"`

	AppID string `json:"appId,omitempty"`
	Title string `json:"title,omitempty"`
}

// keepPins gives every program binding in next that does not ask to be
// pinned anew the pin a binding of the same program in old already has.
func keepPins(next, old []Binding) []Binding {
	for i, b := range next {
		if b.Kind == BindProgram && !b.Repin {
			for _, was := range old {
				if was.Kind == BindProgram && was.Program == b.Program && was.Pinned {
					next[i].Pinned, next[i].SHA256 = true, was.SHA256
					break
				}
			}
		}
		next[i].Repin = false
	}
	return next
}

// methods a host binding may name. TRACE and CONNECT are never sent.
var bindableMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// headers the request itself owns, which no binding may set.
var ownedHeaders = []string{
	"Host", "Content-Length", "Transfer-Encoding", "Connection", "Keep-Alive",
	"Proxy-Connection", "Te", "Trailer", "Upgrade",
}

// bindingKinds names the bindings each item kind may carry.
var bindingKinds = map[Kind][]BindingKind{
	KindVariable: {BindHost, BindProgram},
	KindKey:      {BindHost, BindProgram},
	KindLogin:    {BindHost, BindWindow},
}

func cloneBindings(bindings []Binding) []Binding {
	out := make([]Binding, len(bindings))
	for i, b := range bindings {
		b.Methods = slices.Clone(b.Methods)
		if b.Attach != nil {
			a := *b.Attach
			b.Attach = &a
		}
		out[i] = b
	}
	return out
}

// checkBindings validates and normalises an item's bindings, pinning the
// programs that live where the user can write. Repeats are dropped.
func checkBindings(kind Kind, bindings []Binding) ([]Binding, error) {
	if len(bindings) > maxBindings {
		return nil, invalid("An item may have at most %d bindings.", maxBindings)
	}
	out := make([]Binding, 0, len(bindings))
	for _, raw := range cloneBindings(bindings) {
		b, err := checkBinding(kind, raw)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, func(seen Binding) bool { return sameBinding(seen, b) }) {
			continue
		}
		if !bindingIDRule.MatchString(b.ID) || slices.ContainsFunc(out, func(seen Binding) bool { return seen.ID == b.ID }) {
			b.ID = newID("b-")
		}
		out = append(out, b)
	}
	return out, nil
}

func checkBinding(kind Kind, b Binding) (Binding, error) {
	if !slices.Contains(bindingKinds[kind], b.Kind) {
		return Binding{}, invalid("A variable or key takes host and program bindings; a login takes host and window bindings.")
	}
	// pins are the store's own finding, and an attach of zero values is how
	// a binding without one arrives from the wire
	b.Pinned, b.SHA256 = false, ""
	if b.Attach != nil && *b.Attach == (Attach{}) {
		b.Attach = nil
	}
	switch b.Kind {
	case BindHost:
		if b.Program != "" || b.AppID != "" || b.Title != "" {
			return Binding{}, invalid("A host binding takes only a host, methods, a path prefix, how to attach and its mode.")
		}
		return checkHostBinding(kind, b)
	case BindProgram:
		if b.Host != "" || len(b.Methods) > 0 || b.PathPrefix != "" || b.Attach != nil || b.AllowHTTP || b.AllowPrivate || b.AppID != "" || b.Title != "" {
			return Binding{}, invalid("A program binding takes only a program path and its mode.")
		}
		return checkProgramBinding(b)
	case BindWindow:
		if b.Host != "" || len(b.Methods) > 0 || b.PathPrefix != "" || b.Attach != nil || b.AllowHTTP || b.AllowPrivate || b.Program != "" {
			return Binding{}, invalid("A window binding takes only an app id and a title.")
		}
		return checkWindowBinding(b)
	}
	return Binding{}, invalid("A binding's kind must be host, program or window.")
}

func checkMode(mode Mode) error {
	if mode != ModeAllow && mode != ModeAsk {
		return invalid("A binding's mode must be allow or ask.")
	}
	return nil
}

func checkHostBinding(kind Kind, b Binding) (Binding, error) {
	if err := checkMode(b.Mode); err != nil {
		return Binding{}, err
	}
	b.Host = strings.ToLower(strings.TrimSpace(b.Host))
	if !hostrule.Valid(b.Host) {
		return Binding{}, invalid("A host must be a name such as api.github.com, with :port when it needs one, or *.example.org.")
	}
	var methods []string
	for _, m := range b.Methods {
		m = strings.ToUpper(strings.TrimSpace(m))
		if !slices.Contains(bindableMethods, m) {
			return Binding{}, invalid("A binding may allow only the methods GET, HEAD, POST, PUT, PATCH, DELETE and OPTIONS.")
		}
		if !slices.Contains(methods, m) {
			methods = append(methods, m)
		}
	}
	b.Methods = methods
	if b.PathPrefix != "" && (!strings.HasPrefix(b.PathPrefix, "/") || len(b.PathPrefix) > maxPathPrefix ||
		strings.ContainsAny(b.PathPrefix, "?#\\ ") || !oneLine(b.PathPrefix, maxPathPrefix) || hasDotSegment(b.PathPrefix)) {
		return Binding{}, invalid("A path prefix must start with / and hold no spaces, ?, #, backslashes or . and .. segments.")
	}
	if b.Attach == nil {
		return Binding{}, invalid("Say how the value goes on the request: bearer, header, basic, query or cloudflare.")
	}
	attach, err := checkAttach(*b.Attach)
	if err != nil {
		return Binding{}, err
	}
	if kind == KindLogin && attach.Type != AttachBasic {
		return Binding{}, invalid("A login goes on a request only as basic authentication.")
	}
	b.Attach = &attach
	return b, nil
}

func checkAttach(a Attach) (Attach, error) {
	switch a.Type {
	case AttachBearer, AttachBasic, AttachCloudflare:
		if a.Name != "" || a.Prefix != "" {
			return Attach{}, invalid("%s takes no name or prefix.", a.Type)
		}
	case AttachHeader:
		if !headerRule.MatchString(a.Name) {
			return Attach{}, invalid("A header name must be 1 to 64 letters, digits and the symbols HTTP allows in a name.")
		}
		a.Name = textproto.CanonicalMIMEHeaderKey(a.Name)
		if slices.Contains(ownedHeaders, a.Name) || strings.HasPrefix(a.Name, "Proxy-") {
			return Attach{}, invalid("Oni sets that header itself, so a binding cannot.")
		}
		if !oneLine(a.Prefix, maxPrefix) {
			return Attach{}, invalid("A header prefix must be one line of at most %d characters.", maxPrefix)
		}
	case AttachQuery:
		if !queryRule.MatchString(a.Name) {
			return Attach{}, invalid("A query parameter name must be 1 to 64 letters, digits, dots, dashes, _ and ~.")
		}
		if a.Prefix != "" {
			return Attach{}, invalid("A query parameter takes no prefix.")
		}
	default:
		return Attach{}, invalid("A value is attached as bearer, header, basic, query or cloudflare.")
	}
	return a, nil
}

func checkProgramBinding(b Binding) (Binding, error) {
	if err := checkMode(b.Mode); err != nil {
		return Binding{}, err
	}
	if !filepath.IsAbs(b.Program) || filepath.Clean(b.Program) != b.Program || !oneLine(b.Program, maxPath) {
		return Binding{}, invalid("A program must be named by its full path, such as /usr/bin/gh.")
	}
	pinned, sum, err := pinProgram(b.Program)
	if err != nil {
		return Binding{}, err
	}
	b.Pinned, b.SHA256 = pinned, sum
	return b, nil
}

func checkWindowBinding(b Binding) (Binding, error) {
	if b.Mode == "" {
		b.Mode = ModeAsk
	}
	if b.Mode != ModeAsk {
		return Binding{}, invalid("Filling a login into a window always asks first.")
	}
	if !appIDRule.MatchString(b.AppID) {
		return Binding{}, invalid("A window app id must be 1 to 255 letters, digits, dots, dashes and _, starting with a letter or digit.")
	}
	if !oneLine(b.Title, maxTitle) {
		return Binding{}, invalid("A window title must be one line of at most %d characters.", maxTitle)
	}
	return b, nil
}

func hasDotSegment(p string) bool {
	for _, segment := range strings.Split(p, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

// sameBinding reports two bindings for the same place and the same use.
func sameBinding(a, b Binding) bool {
	if a.Kind != b.Kind || a.Mode != b.Mode || a.Host != b.Host || !slices.Equal(a.Methods, b.Methods) ||
		a.PathPrefix != b.PathPrefix || a.AllowHTTP != b.AllowHTTP || a.AllowPrivate != b.AllowPrivate ||
		a.Program != b.Program || a.AppID != b.AppID || a.Title != b.Title {
		return false
	}
	if (a.Attach == nil) != (b.Attach == nil) {
		return false
	}
	return a.Attach == nil || *a.Attach == *b.Attach
}
