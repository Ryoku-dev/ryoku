package gate

import (
	"io"
	"net"
	"net/http"
	"strings"

	"ryoku/oni/internal/gate/proto"
)

// maxBody caps a request body: pictures ride inline, so it is large but
// never endless.
const maxBody = 64 << 20

// Paths the Gate answers, under its root or under /s/<token>.
const (
	pathModels    = "/v1/models"
	pathChat      = "/v1/chat/completions"
	pathResponses = "/v1/responses"
	pathMessages  = "/v1/messages"
	pathCount     = "/v1/messages/count_tokens"
	sessionPrefix = "/s/"
)

// incoming is one request after the Gate read its path and credentials.
type incoming struct {
	// path is the request's path with any /s/<token> prefix removed.
	path string
	// token is the Oni token the request carried, and tokenHeader the
	// header it came in, empty for the path.
	token       string
	tokenHeader string
	// credential is the harness's own credential when the request carried
	// one besides its Oni token; credentialHeader names it.
	credential       string
	credentialHeader string
}

// handler is every route behind the Gate's hardening.
func (g *Gate) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		in := readIncoming(r)
		codec := g.codecFor(in.path, r.Header)
		if !loopbackHost(r.Host) {
			// a web page that made its own name resolve here still sends that name
			codec.WriteProblem(w, proto.Problem{Status: http.StatusForbidden, Code: proto.CodeAuth, Message: "The Gate answers only to requests addressed to localhost."})
			return
		}
		if r.Header.Get("Origin") != "" || strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
			codec.WriteProblem(w, proto.Problem{Status: http.StatusForbidden, Code: proto.CodeAuth, Message: "The Gate does not answer requests from web pages."})
			return
		}
		if r.ContentLength > maxBody {
			codec.WriteProblem(w, tooLarge())
			return
		}
		kind, ok := g.routeOf(r.Method, in.path)
		if !ok {
			codec.WriteProblem(w, proto.Problem{Status: http.StatusNotFound, Code: proto.CodeNotFound, Message: "The Gate serves /v1/models, /v1/chat/completions, /v1/responses, /v1/messages and /v1/messages/count_tokens."})
			return
		}
		if kind == routeRoot {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"oni":"gate"}`)
			return
		}
		if in.token == "" {
			codec.WriteProblem(w, proto.Problem{Code: proto.CodeAuth, Message: "The request carries no Oni token. Connect the program to the Gate in Oni."})
			return
		}
		c, ok := g.authenticate(in.token)
		if !ok {
			codec.WriteProblem(w, proto.Problem{Code: proto.CodeAuth, Message: "The Oni token is wrong or was revoked. Connect the program to the Gate again in Oni."})
			return
		}
		done, ok := g.admit(c.id)
		if !ok {
			codec.WriteProblem(w, proto.Problem{Code: proto.CodeRateLimit, Message: "This client already has 16 requests in flight; wait for one to finish.", RetryAfter: 1})
			return
		}
		defer done()
		if kind == routeModels {
			if g.passModels(w, r, c, in) {
				return
			}
			g.serveModels(w, r, codec)
			return
		}
		body, held, p := g.readBody(w, r)
		defer g.release(held)
		if p != nil {
			codec.WriteProblem(w, *p)
			return
		}
		g.serveModel(w, r, request{codec: codec, client: c, in: in, body: body, count: kind == routeCount})
	})
}

func tooLarge() proto.Problem {
	return proto.Problem{Code: proto.CodeTooLarge, Message: "The request is larger than 64 MiB."}
}

// Kinds of route.
const (
	routeRoot = iota
	routeModels
	routeModel
	routeCount
)

// routeOf is the kind of route a method and path reach.
func (g *Gate) routeOf(method, path string) (int, bool) {
	switch {
	case path == "/" && method == http.MethodGet:
		return routeRoot, true
	case path == pathModels && method == http.MethodGet:
		return routeModels, true
	case path == pathCount && method == http.MethodPost:
		return routeCount, true
	case (path == pathChat || path == pathResponses || path == pathMessages) && method == http.MethodPost:
		return routeModel, true
	}
	return 0, false
}

// codecFor is the protocol a request speaks, from its path, or for a path
// every protocol shares, from whether it carries Anthropic's version
// header.
func (g *Gate) codecFor(path string, header http.Header) proto.Codec {
	switch {
	case strings.HasPrefix(path, pathMessages):
		return g.codecs[proto.Anthropic]
	case strings.HasPrefix(path, pathResponses):
		return g.codecs[proto.Responses]
	case strings.HasPrefix(path, "/v1/chat/"):
		return g.codecs[proto.Chat]
	case header.Get("Anthropic-Version") != "":
		return g.codecs[proto.Anthropic]
	}
	return g.codecs[proto.Chat]
}

// readIncoming takes the token from a /s/<token> path prefix, a bearer
// header or x-api-key, in that order, and keeps whichever of those headers
// is not the token as the harness's own credential.
func readIncoming(r *http.Request) incoming {
	in := incoming{path: r.URL.Path}
	if rest, ok := strings.CutPrefix(in.path, sessionPrefix); ok {
		token, tail, _ := strings.Cut(rest, "/")
		in.token, in.path = token, "/"+tail
	}
	bearer := ""
	if header := r.Header.Get("Authorization"); len(header) > 7 && strings.EqualFold(header[:7], "Bearer ") {
		bearer = strings.TrimSpace(header[7:])
	}
	apiKey := strings.TrimSpace(r.Header.Get("X-Api-Key"))
	if in.token == "" {
		switch {
		case looksLikeToken(bearer):
			in.token, in.tokenHeader = bearer, "Authorization"
		case looksLikeToken(apiKey):
			in.token, in.tokenHeader = apiKey, "X-Api-Key"
		case bearer != "":
			in.token, in.tokenHeader = bearer, "Authorization"
		case apiKey != "":
			in.token, in.tokenHeader = apiKey, "X-Api-Key"
		}
	}
	switch {
	case in.tokenHeader != "Authorization" && r.Header.Get("Authorization") != "" && !looksLikeToken(bearer):
		in.credential, in.credentialHeader = r.Header.Get("Authorization"), "Authorization"
	case in.tokenHeader != "X-Api-Key" && apiKey != "" && !looksLikeToken(apiKey):
		in.credential, in.credentialHeader = apiKey, "X-Api-Key"
	}
	return in
}

// loopbackHost says a Host header names this computer's loopback.
func loopbackHost(host string) bool {
	name := host
	if split, _, err := net.SplitHostPort(host); err == nil {
		name = split
	}
	name = strings.Trim(name, "[]")
	if strings.EqualFold(name, "localhost") {
		return true
	}
	address := net.ParseIP(name)
	return address != nil && address.IsLoopback()
}
