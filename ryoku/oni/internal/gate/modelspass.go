package gate

import (
	"io"
	"net/http"
	"strings"

	"ryoku/oni/internal/gate/catalog"
)

// modelListBytes bounds a model list relayed from a harness's own host.
const modelListBytes = 8 << 20

// passModels answers Codex's GET {base_url}/models?client_version=... with
// the list its own host gives, for a client with pass-through on whose
// request carries a ChatGPT sign-in: Codex reads only its backend's
// catalogue (codex-rs protocol ModelsResponse: slug, base instructions,
// shell and truncation settings per model), which the Gate cannot make for
// its own models without inventing the prompts Codex would then follow.
// The request goes to the fixed host with the same allowed headers and no
// redirect as a Codex pass-through, and the answer comes back as it is,
// Set-Cookie aside. It reports false, having written nothing, for any
// other request, which then gets the Gate's own list.
func (g *Gate) passModels(w http.ResponseWriter, r *http.Request, c client, in incoming) bool {
	if !c.passthrough || in.credential == "" || in.credentialHeader != "Authorization" || !chatgptSignIn(r.Header) {
		return false
	}
	g.mu.Lock()
	hosts := g.pass
	g.mu.Unlock()
	target := hosts.chatgpt + strings.TrimPrefix(in.path, "/v1")
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	ctx := r.Context()
	if hosts.private {
		ctx = catalog.ContextWithProvider(ctx, catalog.Provider{Custom: true, AllowPrivate: true})
	}
	out, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false
	}
	out.Header = codexHeaders(r.Header)
	resp, err := g.plain.Do(out)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(502)
		_, _ = io.WriteString(w, `{"error":{"message":"The harness's own host could not be reached for its model list."}}`)
		return true
	}
	defer resp.Body.Close()
	header := w.Header()
	for key, values := range resp.Header {
		header[key] = values
	}
	dropHop(header)
	header.Del("Set-Cookie")
	header.Del("Content-Length")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, modelListBytes))
	return true
}
