// Package connect sends a request to a host a Kura item is bound to, with
// the item's value attached, and scrubs the value out of what comes back.
// A value leaves the keeper this way only as bytes on a connection to a
// checked address.
package connect

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// Attach says where a value goes in a request: bearer, header (Name and
// Prefix), basic, query (Name) or cloudflare.
type Attach struct{ Type, Name, Prefix string }

// Credential is one value and how it may travel.
type Credential struct {
	// Name is shown in place of the value: [NAME].
	Name string
	// Value is "user:password" for basic and "account_id:token" for
	// cloudflare. The request carries it in Go strings (a header value or
	// the query), which cannot be wiped; nothing here keeps them past the
	// request, and they are garbage once the answer is closed.
	Value                   []byte
	Attach                  Attach
	AllowHTTP, AllowPrivate bool
}

// Request is what the caller asks for, without any credential.
type Request struct {
	Method, URL   string
	Header        http.Header
	Body          io.Reader
	ContentLength int64
}

// Response is what came back. Body is already scrubbed, and so is every
// header value.
type Response struct {
	Status int
	Header http.Header
	Body   io.ReadCloser
}

// Options are the seams tests use and the timeouts. A zero field takes the
// system's or a sensible default.
type Options struct {
	// Resolve looks up a host name. It is called once per connection.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	// Dial opens a connection to an address that was checked.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
	// RootCAs replaces the system's trusted roots.
	RootCAs *x509.CertPool

	DialTimeout           time.Duration
	TLSHandshakeTimeout   time.Duration
	ResponseHeaderTimeout time.Duration
}

// Client sends credentialed requests. It keeps one connection pool for
// credentials that may reach private addresses and one for those that may
// not, so a connection checked under the looser rule never serves the
// stricter one.
type Client struct {
	resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	dial    func(ctx context.Context, network, address string) (net.Conn, error)
	strict  *http.Transport
	open    *http.Transport
}

// New makes a Client.
func New(opts Options) *Client {
	c := &Client{resolve: opts.Resolve, dial: opts.Dial}
	if c.resolve == nil {
		c.resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	if c.dial == nil {
		dialer := &net.Dialer{Timeout: or(opts.DialTimeout, 10*time.Second), KeepAlive: 30 * time.Second}
		c.dial = dialer.DialContext
	}
	c.strict = c.transport(opts, false)
	c.open = c.transport(opts, true)
	return c
}

// transport ignores the proxy settings of the environment, which would send
// the credential through another host, and asks for gzip only, which it
// undoes itself before the scrubber sees the body.
func (c *Client) transport(opts Options, allowPrivate bool) *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           c.dialFunc(allowPrivate),
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: opts.RootCAs},
		TLSHandshakeTimeout:   or(opts.TLSHandshakeTimeout, 10*time.Second),
		ResponseHeaderTimeout: or(opts.ResponseHeaderTimeout, 10*time.Minute),
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          16,
		ForceAttemptHTTP2:     true,
	}
}

func or(d, fallback time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return fallback
}

// CloseIdleConnections closes every pooled connection of both pools. An
// idle connection still holds the strings of the last request it carried,
// and under HTTP/2 the header table, both of which held a value; the
// keeper calls this when Kura locks.
func (c *Client) CloseIdleConnections() {
	c.strict.CloseIdleConnections()
	c.open.CloseIdleConnections()
}

// Do sends req to its URL with cred attached. It never follows a redirect:
// a 3xx comes back with its Location. The body streams through a scrubber
// for cred's value and the secret part of a joined value; closing it ends
// the transfer, and so does ctx.
func (c *Client) Do(ctx context.Context, cred Credential, req Request) (*Response, error) {
	scrubber := NewScrubber(credentialSecrets(cred), ScrubOptions{Quiet: DefaultQuiet})
	out, err := c.prepare(ctx, cred, req, scrubber)
	if err != nil {
		// the transport closes the body of a request it sends; one that is
		// never sent is closed here, so the caller's stream ends either way
		if closer, ok := req.Body.(io.Closer); ok {
			closer.Close()
		}
		return nil, err
	}
	transport := c.strict
	if cred.AllowPrivate {
		transport = c.open
	}
	resp, err := transport.RoundTrip(out)
	if err != nil {
		return nil, requestError(err, out.URL.Host, scrubber)
	}
	if encoding := resp.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		resp.Body.Close()
		return nil, &refusedError{out.URL.Host + " sent its answer encoded as " + scrubber.Text(encoding) + ", which cannot be checked for " + cred.Name + ", so it was not passed on."}
	}
	cleanResponseHeader(resp.Header, scrubber)
	return &Response{
		Status: resp.StatusCode,
		Header: resp.Header,
		Body:   &scrubbedBody{r: scrubber.Reader(endOnCancel{r: resp.Body, ctx: ctx}), body: resp.Body, scrubber: scrubber},
	}, nil
}

// endOnCancel turns an end of body that comes after ctx ended into ctx's
// error. A server that stops streaming once it sees the client go may
// still close its answer properly, and over a connection the transport is
// still closing (a TLS close notice reaches the server before the socket
// closes) that proper ending can arrive and read as a clean end. The body
// was cut by the cancel all the same, and a caller must never take it as
// whole.
type endOnCancel struct {
	r   io.Reader
	ctx context.Context
}

func (e endOnCancel) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err == io.EOF && e.ctx.Err() != nil {
		return n, context.Cause(e.ctx)
	}
	return n, err
}

// credentialSecrets are what the answer is scrubbed of: the value, and for
// a joined value the part that is secret, since it travels on its own (the
// password in a form, the token in a header). The user name and account id
// are not secret.
func credentialSecrets(cred Credential) []Secret {
	secrets := []Secret{{Name: cred.Name, Value: cred.Value}}
	if cred.Attach.Type == "basic" || cred.Attach.Type == "cloudflare" {
		if _, secret, ok := bytes.Cut(cred.Value, []byte(":")); ok {
			secrets = append(secrets, Secret{Name: cred.Name, Value: secret})
		}
	}
	return secrets
}

// prepare builds the request that goes out: the URL and method checked,
// the caller's header cleaned and the value attached.
func (c *Client) prepare(ctx context.Context, cred Credential, req Request, scrubber *Scrubber) (*http.Request, error) {
	u, err := c.checkURL(cred, req.URL)
	if err != nil {
		return nil, err
	}
	method := strings.ToUpper(req.Method)
	if method == "" {
		method = http.MethodGet
	}
	if method == http.MethodTrace || method == http.MethodConnect {
		return nil, &refusedError{method + " requests cannot carry " + cred.Name + "."}
	}
	out, err := http.NewRequestWithContext(ctx, method, u.String(), req.Body)
	if err != nil {
		return nil, &refusedError{"The request for " + cred.Name + " could not be made: " + scrubber.Text(err.Error()) + "."}
	}
	if req.Body != nil && req.ContentLength != 0 {
		out.ContentLength = req.ContentLength
	}
	out.Header = cleanRequestHeader(req.Header, cred.Attach)
	if err := attachCredential(out, cred); err != nil {
		return nil, err
	}
	return out, nil
}

// checkURL refuses a URL a credential may not go to by how it is written:
// another scheme, plain HTTP without allowHTTP, a user name or password in
// it, no host, or a host made of numbers that is not a plain address.
func (c *Client) checkURL(cred Credential, raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, &refusedError{"The address given for " + cred.Name + " is not a URL."}
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !cred.AllowHTTP {
			return nil, &refusedError{cred.Name + " may only be sent over HTTPS."}
		}
	default:
		return nil, &refusedError{cred.Name + " may only be sent over HTTPS."}
	}
	if u.User != nil {
		return nil, &refusedError{"A URL that carries a user name or password cannot be used with " + cred.Name + "."}
	}
	host := u.Hostname()
	if host == "" {
		return nil, &refusedError{"The address given for " + cred.Name + " has no host."}
	}
	if _, err := netip.ParseAddr(host); err != nil && numericHost(host) {
		return nil, &refusedError{host + " is written as a number but is not a plain address, so " + cred.Name + " cannot be sent there."}
	}
	u.Fragment, u.RawFragment = "", ""
	return u, nil
}

// requestError turns a transport failure into a sentence that names the host
// and never the value: a refusal is told as it is, anything else is
// scrubbed, and the URL a transport error carries is left out.
func requestError(err error, host string, s *Scrubber) error {
	var refused *refusedError
	if errors.As(err, &refused) {
		return refused
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &failedError{message: "The request to " + host + " was stopped before it was answered.", err: err}
	}
	return &failedError{message: "The request to " + host + " failed: " + s.Text(err.Error()) + ".", err: err}
}

// failedError is a failed transfer told as a sentence. It unwraps to the
// cause so a caller can tell a cancel or a timeout apart.
type failedError struct {
	message string
	err     error
}

func (e *failedError) Error() string { return e.message }
func (e *failedError) Unwrap() error { return e.err }

// scrubbedBody reads through the scrubber and closes the answer underneath.
// A read error is scrubbed like any other.
type scrubbedBody struct {
	r        io.ReadCloser
	body     io.Closer
	scrubber *Scrubber
}

func (b *scrubbedBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err != nil && err != io.EOF {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return n, &failedError{message: "The answer was stopped before it ended.", err: err}
		}
		return n, &failedError{message: "The answer could not be read to its end: " + b.scrubber.Text(err.Error()) + ".", err: err}
	}
	return n, err
}

func (b *scrubbedBody) Close() error {
	b.r.Close()
	return b.body.Close()
}
