package connect

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
)

// credentialHeaders carry a credential of the caller's own; one would go to
// the bound host beside the stored value or in its place.
var credentialHeaders = []string{"Authorization", "Proxy-Authorization", "Cookie", "Cookie2", "X-Api-Key"}

// hopHeaders belong to one connection and are never passed on, in either
// direction.
var hopHeaders = []string{"Connection", "Keep-Alive", "Proxy-Connection", "Proxy-Authenticate", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

// shapingHeaders would change how the answer comes back so the scrubber
// cannot see a value whole: an encoding the transport does not undo, or a
// range that hands the answer over in slices. The method overrides would run
// another method than the one that was checked, and the URL rewrites would
// reach another path than the one the binding allows. Host and
// Content-Length are set by the request itself.
var shapingHeaders = []string{
	"Accept-Encoding", "Range", "If-Range",
	"X-Http-Method-Override", "X-Http-Method", "X-Method-Override", "X-Original-Method",
	"X-Original-Url", "X-Rewrite-Url",
	"Host", "Content-Length",
}

// cleanRequestHeader copies the caller's header without anything that
// carries a credential, frames the connection or reshapes the answer, and
// without the header the credential is attached in. Keys are made canonical
// first: a key written in another case would slip past Del and still be
// sent.
func cleanRequestHeader(in http.Header, attach Attach) http.Header {
	out := http.Header{}
	for name, values := range in {
		key := http.CanonicalHeaderKey(name)
		out[key] = append(out[key], values...)
	}
	for _, field := range out.Values("Connection") {
		for name := range strings.SplitSeq(field, ",") {
			if name = strings.TrimSpace(name); name != "" {
				out.Del(name)
			}
		}
	}
	for _, list := range [][]string{credentialHeaders, hopHeaders, shapingHeaders} {
		for _, name := range list {
			out.Del(name)
		}
	}
	if attach.Type == "header" {
		out.Del(attach.Name)
	}
	return out
}

// cleanResponseHeader removes cookies and connection headers from an answer
// and scrubs every value left, since a Location or a debugging header may
// echo the request. Content-Length goes too: scrubbing changes the length.
func cleanResponseHeader(h http.Header, s *Scrubber) {
	for _, field := range h.Values("Connection") {
		for name := range strings.SplitSeq(field, ",") {
			if name = strings.TrimSpace(name); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range hopHeaders {
		h.Del(name)
	}
	h.Del("Set-Cookie")
	h.Del("Set-Cookie2")
	h.Del("Content-Length")
	for name, values := range h {
		for i, v := range values {
			values[i] = s.Text(v)
		}
		h[name] = values
	}
}

// attachCredential puts the value where the binding says. It checks the
// value can travel in a header before it is placed in one, so no transport
// error ever has to describe it.
func attachCredential(req *http.Request, cred Credential) error {
	a := cred.Attach
	value := cred.Value
	switch a.Type {
	case "bearer":
		if !headerSafe(value) {
			return lineBreakError(cred.Name)
		}
		req.Header.Set("Authorization", "Bearer "+string(value))
	case "header":
		if !validHeaderName(a.Name) {
			return &refusedError{"The header name " + a.Name + " set for " + cred.Name + " is not a valid header name."}
		}
		if !headerSafe(value) || !headerSafe([]byte(a.Prefix)) {
			return lineBreakError(cred.Name)
		}
		req.Header.Set(a.Name, a.Prefix+string(value))
	case "basic":
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString(value))
	case "query":
		if a.Name == "" {
			return &refusedError{"No query parameter name is set for " + cred.Name + "."}
		}
		req.URL.RawQuery = withQuery(req.URL.RawQuery, a.Name, string(value))
	case "cloudflare":
		account, token, ok := bytes.Cut(value, []byte(":"))
		if !ok || len(account) == 0 || len(token) == 0 {
			return &refusedError{"The value of " + cred.Name + " must be the account id and the token joined by a colon."}
		}
		if !headerSafe(token) {
			return lineBreakError(cred.Name)
		}
		placeAccount(req.URL, string(account))
		req.Header.Set("Authorization", "Bearer "+string(token))
	default:
		return &refusedError{"The way " + cred.Name + " is attached (" + a.Type + ") is not one Kura knows."}
	}
	return nil
}

// withQuery adds name=value to a raw query, dropping any parameter the
// caller already gave that name so the server cannot pick the caller's
// instead. The caller's other parameters keep their order and encoding.
func withQuery(raw, name, value string) string {
	var kept []string
	for part := range strings.SplitSeq(raw, "&") {
		if part == "" {
			continue
		}
		key, _, _ := strings.Cut(part, "=")
		if decoded, err := url.QueryUnescape(key); err == nil && decoded == name || key == name {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(append(kept, url.QueryEscape(name)+"="+url.QueryEscape(value)), "&")
}

// placeAccount writes the account id where the path says {account_id},
// whether the caller wrote the braces as they are or percent-encoded.
func placeAccount(u *url.URL, account string) {
	const placeholder = "{account_id}"
	u.Path = strings.ReplaceAll(u.Path, placeholder, account)
	if u.RawPath == "" {
		return
	}
	escaped := url.PathEscape(account)
	for _, form := range []string{placeholder, "%7Baccount_id%7D", "%7baccount_id%7d", "%7Baccount_id%7d", "%7baccount_id%7D"} {
		u.RawPath = strings.ReplaceAll(u.RawPath, form, escaped)
	}
}

func headerSafe(v []byte) bool {
	return !bytes.ContainsAny(v, "\r\n\x00")
}

func lineBreakError(name string) error {
	return &refusedError{"The value of " + name + " cannot be sent in a header because it holds a line break or a zero byte."}
}

// validHeaderName reports whether name is an HTTP token.
func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r >= 0x80 || r <= ' ' || strings.ContainsRune("\"(),/:;<=>?@[\\]{}\x7f", r) {
			return false
		}
	}
	return true
}
