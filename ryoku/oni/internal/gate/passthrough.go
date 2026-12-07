package gate

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// The hosts a pass-through request may go to. They are fixed: no setting,
// request or environment variable of a production build can change them.
const (
	// anthropicHost answers Claude Code's Anthropic Messages requests.
	anthropicHost = "https://api.anthropic.com"
	// chatgptCodexHost answers Codex's Responses requests made with a
	// ChatGPT sign-in (codex-rs CHATGPT_CODEX_BASE_URL).
	chatgptCodexHost = "https://chatgpt.com/backend-api/codex"
	// openaiHost answers Codex's Responses requests made with an OpenAI API
	// key.
	openaiHost = "https://api.openai.com/v1"
)

// Ledger labels of pass-through rows, one per host.
const (
	passAnthropic = "anthropic"
	passChatGPT   = "chatgpt"
	passOpenAI    = "openai"
)

// passHosts are the bases a pass-through request goes to.
type passHosts struct {
	anthropic string
	chatgpt   string
	openai    string
	// private lets the hosts be on this computer, which only a stand-in
	// for the real hosts has: a unit test sets it, and so does the
	// test-only build of passthrough_testhosts.go.
	private bool
}

// passHostsOverride replaces the fixed hosts. It is nil in every build but
// the one tagged onipasshosts_e2e (passthrough_testhosts.go), which the
// end-to-end tests compile for themselves; packaging never sets that tag.
var passHostsOverride func() (passHosts, bool)

// defaultPassHosts are the fixed hosts, or the test build's stand-ins.
func defaultPassHosts() passHosts {
	if passHostsOverride != nil {
		if hosts, ok := passHostsOverride(); ok {
			return hosts
		}
	}
	return passHosts{anthropic: anthropicHost, chatgpt: chatgptCodexHost, openai: openaiHost}
}

// hopHeaders belong to one connection and are never relayed.
var hopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
	"Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

// overloaded says a native host refused for load, which a mapped fallback
// may take instead.
func overloaded(status int) bool {
	return status == http.StatusTooManyRequests || status == 529
}

// passTarget is where one pass-through request goes and what it carries.
type passTarget struct {
	// url is the whole address, query included.
	url string
	// provider labels the ledger row.
	provider string
	// header is what the host is sent.
	header http.Header
	// dropAnswer are answer headers kept from the client.
	dropAnswer []string
}

// passTarget picks the host of a pass-through request by the protocol the
// harness speaks and, for Responses, by the sign-in it carries, and the
// headers that may go there. A protocol with no pass-through host, or a
// credential in the wrong header, is refused with a sentence that says
// what to change.
func (g *Gate) passTarget(r *http.Request, q request, kind proto.Kind) (passTarget, bool, *proto.Problem) {
	g.mu.Lock()
	hosts := g.pass
	g.mu.Unlock()
	var t passTarget
	switch kind {
	case proto.Anthropic:
		t = passTarget{url: hosts.anthropic + q.in.path, provider: passAnthropic, header: forwardHeaders(r.Header)}
	case proto.Responses:
		if q.in.credentialHeader != "Authorization" {
			return t, false, &proto.Problem{Code: proto.CodeInvalid, Message: "An OpenAI Responses request passes through only with the harness's own sign-in in its Authorization header. Sign the harness in again, or turn pass-through off for this client."}
		}
		base, label := hosts.openai, passOpenAI
		if chatgptSignIn(r.Header) {
			base, label = hosts.chatgpt, passChatGPT
		}
		t = passTarget{url: base + strings.TrimPrefix(q.in.path, "/v1"), provider: label, header: codexHeaders(r.Header), dropAnswer: []string{"Set-Cookie"}}
	default:
		return t, false, &proto.Problem{Code: proto.CodeInvalid, Message: "Only Anthropic Messages and OpenAI Responses requests can pass through to a harness's own host. Turn pass-through off for this client, or map this model to a route in Oni."}
	}
	if r.URL.RawQuery != "" {
		t.url += "?" + r.URL.RawQuery
	}
	return t, hosts.private, nil
}

// passUnavailable is the answer to a request whose model is mapped to the
// harness's own host when it cannot pass through, for the case where no
// provider in Oni carries the native provider's id either: the switch is
// off for the client, or the request carries no sign-in of the harness's
// own. The harness's credential is never used without the switch. It is an
// invalid request, not an outage: a harness retries a 5xx or 529, and only
// the person can change what is missing.
func passUnavailable(c client, in incoming, kind proto.Kind) *proto.Problem {
	who := c.harness
	if who == "" {
		who = "the harness"
	}
	switch {
	case kind == proto.Chat:
		return &proto.Problem{Code: proto.CodeInvalid, Message: "Only Anthropic Messages and OpenAI Responses requests can pass through to a harness's own host, and no provider in Oni answers this model. Map it to a route in Oni."}
	case !c.passthrough:
		return &proto.Problem{Code: proto.CodeInvalid, Message: fmt.Sprintf("Pass-through is off for this client, so %s's own sign-in is not used, and no provider in Oni answers this model. Turn pass-through on for this client in Oni, or map this model to a route.", who)}
	case in.credential == "":
		return &proto.Problem{Code: proto.CodeInvalid, Message: fmt.Sprintf("The request carries no sign-in of %s's own, so it cannot pass through to its host. Sign %s in, or map this model to a route in Oni.", who, who)}
	}
	return &proto.Problem{Code: proto.CodeInvalid, Message: "No provider in Oni answers this model. Map it to a route in Oni."}
}

// passThrough forwards a request with the harness's own credential to the
// host passTarget picks, untouched but for the headers that host is not
// sent and, when the savers are on, tool results, and relays the answer
// byte for byte. It returns answered false with no problem when the host
// refused for load before any byte reached the client and canFallBack
// says a fallback is mapped. The credential is never kept or logged: it
// lives only in the forwarded request.
func (g *Gate) passThrough(w http.ResponseWriter, r *http.Request, q request, in *proto.Inbound, acct *account, canFallBack bool) (bool, *proto.Problem) {
	target, private, p := g.passTarget(r, q, in.Kind)
	if p != nil {
		return false, p
	}
	body := in.Raw
	acct.saved = 0
	sess := g.saverSession(q.client.id)
	if sess != nil {
		// kept only once the harness's host took the request; a fallback
		// cuts again in a session of its own
		defer sess.Drop()
		if raw, err := q.codec.Rewrite(in.Raw, in.Model, sess.ToolResult); err == nil && sess.SavedBytes() > 0 {
			body, acct.saved = raw, sess.SavedBytes()
		}
	}
	ctx := r.Context()
	if private {
		ctx = catalog.ContextWithProvider(ctx, catalog.Provider{Custom: true, AllowPrivate: true})
	}
	out, err := http.NewRequestWithContext(ctx, r.Method, target.url, bytes.NewReader(body))
	if err != nil {
		return false, &proto.Problem{Code: proto.CodeInternal, Message: "The Gate could not build the request for the harness's own host."}
	}
	out.Header = target.header
	resp, err := g.plain.Do(out)
	if err != nil {
		if r.Context().Err() != nil {
			acct.passed(target.provider, 0, llm.Final{}, true)
			return true, nil
		}
		return false, &proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: "The harness's own host could not be reached: " + transportReason(err) + "."}
	}
	defer resp.Body.Close()
	if overloaded(resp.StatusCode) && canFallBack {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return false, nil
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		g.keep(sess)
	}
	header := w.Header()
	for key, values := range resp.Header {
		header[key] = values
	}
	dropHop(header)
	for _, name := range target.dropAnswer {
		header.Del(name)
	}
	w.WriteHeader(resp.StatusCode)
	watch := q.codec.Observe(in.Stream)
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32<<10)
	closed := false
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if acct.ttfb == 0 {
				acct.ttfb = g.now().Sub(acct.started)
			}
			_, _ = watch.Write(buf[:n])
			if _, werr := w.Write(buf[:n]); werr != nil {
				closed = true
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			closed = !errors.Is(rerr, io.EOF) && r.Context().Err() != nil
			break
		}
	}
	acct.passed(target.provider, resp.StatusCode, watch.Final(), closed)
	return true, nil
}

// forwardHeaders are the client's headers without the hop-by-hop ones,
// what the transport sets itself, and any header that carries an Oni
// token: the token may have come in the path while a header repeats it.
func forwardHeaders(in http.Header) http.Header {
	out := in.Clone()
	dropHop(out)
	out.Del("Host")
	out.Del("Content-Length")
	if value := out.Get("Authorization"); len(value) > 7 && strings.EqualFold(value[:7], "Bearer ") && looksLikeToken(strings.TrimSpace(value[7:])) {
		out.Del("Authorization")
	}
	if looksLikeToken(strings.TrimSpace(out.Get("X-Api-Key"))) {
		out.Del("X-Api-Key")
	}
	return out
}

// dropHop removes hop-by-hop headers, and the ones Connection names.
func dropHop(h http.Header) {
	for _, value := range h.Values("Connection") {
		for name := range strings.SplitSeq(value, ",") {
			if name = textproto.TrimString(name); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range hopHeaders {
		h.Del(name)
	}
}

// transportReason is a transport failure in plain words, without the
// address the request went to.
func transportReason(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		err = opErr.Err
	}
	return strings.TrimRight(err.Error(), ".")
}
