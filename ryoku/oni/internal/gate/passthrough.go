package gate

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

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

// passThrough forwards a request with the harness's own credential to the
// protocol's native host, untouched but for hop-by-hop headers, the Oni
// token and, when the savers are on, tool results, and relays the answer
// byte for byte. It returns answered false with no problem when the host
// refused for load before any byte reached the client and canFallBack
// says a fallback is mapped. The credential is never kept: it lives only
// in the forwarded request.
func (g *Gate) passThrough(w http.ResponseWriter, r *http.Request, q request, in *proto.Inbound, acct *account, canFallBack bool) (bool, *proto.Problem) {
	g.mu.Lock()
	host, private := g.native[in.Kind], g.nativePrivate
	g.mu.Unlock()
	if host == "" {
		return false, &proto.Problem{Code: proto.CodeInvalid, Message: "Only Anthropic Messages requests can pass through to a harness's own host. Turn pass-through off for this client, or map this model to a route in Oni."}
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
	target := host + q.in.path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	ctx := r.Context()
	if private {
		ctx = catalog.ContextWithProvider(ctx, catalog.Provider{Custom: true, AllowPrivate: true})
	}
	out, err := http.NewRequestWithContext(ctx, r.Method, target, bytes.NewReader(body))
	if err != nil {
		return false, &proto.Problem{Code: proto.CodeInternal, Message: "The Gate could not build the request for the harness's own host."}
	}
	out.Header = forwardHeaders(r.Header)
	resp, err := g.plain.Do(out)
	if err != nil {
		if r.Context().Err() != nil {
			acct.passed(nativeProvider[in.Kind], 0, llm.Final{}, true)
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
	acct.passed(nativeProvider[in.Kind], resp.StatusCode, watch.Final(), closed)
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
	return strings.TrimRight(err.Error(), ".")
}
