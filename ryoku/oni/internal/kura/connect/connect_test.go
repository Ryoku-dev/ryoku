package connect

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// publicIP stands in for example.com; the dial seam sends every checked
// address to the test server.
var publicIP = netip.MustParseAddr("93.184.215.14")

type lab struct {
	srv     *httptest.Server
	client  *Client
	mu      sync.Mutex
	dialed  []string
	lookups int
	answer  func(n int) []netip.Addr
}

func newLab(t *testing.T, handler http.Handler, tlsOn bool) *lab {
	t.Helper()
	l := &lab{answer: func(int) []netip.Addr { return []netip.Addr{publicIP} }}
	if tlsOn {
		l.srv = httptest.NewTLSServer(handler)
	} else {
		l.srv = httptest.NewServer(handler)
	}
	t.Cleanup(l.srv.Close)
	pool := x509.NewCertPool()
	if tlsOn {
		pool.AddCert(l.srv.Certificate())
	}
	l.client = New(Options{RootCAs: pool, Resolve: l.resolve, Dial: l.dial})
	t.Cleanup(func() {
		l.client.strict.CloseIdleConnections()
		l.client.open.CloseIdleConnections()
	})
	return l
}

func (l *lab) resolve(_ context.Context, host string) ([]netip.Addr, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lookups++
	if host != "example.com" {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	return l.answer(l.lookups), nil
}

func (l *lab) dial(ctx context.Context, network, address string) (net.Conn, error) {
	l.mu.Lock()
	l.dialed = append(l.dialed, address)
	l.mu.Unlock()
	var d net.Dialer
	return d.DialContext(ctx, "tcp", l.srv.Listener.Addr().String())
}

func (l *lab) dials() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.dialed...)
}

func (l *lab) lookupCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lookups
}

// url points at the test server under the name example.com, which its
// certificate carries.
func (l *lab) url(path string) string {
	u, _ := url.Parse(l.srv.URL)
	return u.Scheme + "://example.com:" + u.Port() + path
}

func do(t *testing.T, l *lab, cred Credential, req Request) *Response {
	t.Helper()
	resp, err := l.client.Do(context.Background(), cred, req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestEveryAttachTypeReachesTheServer(t *testing.T) {
	cases := []struct {
		name   string
		cred   Credential
		path   string
		header string
		want   string
		query  string
		at     string
	}{
		{name: "bearer", cred: Credential{Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}},
			path: "/v1", header: "Authorization", want: "Bearer tok-123456789", at: "/v1"},
		{name: "header", cred: Credential{Value: []byte("tok-123456789"), Attach: Attach{Type: "header", Name: "X-Token", Prefix: "Key "}},
			path: "/v1", header: "X-Token", want: "Key tok-123456789", at: "/v1"},
		{name: "basic", cred: Credential{Value: []byte("someuser:pa55word"), Attach: Attach{Type: "basic"}},
			path: "/v1", header: "Authorization", want: "Basic " + base64.StdEncoding.EncodeToString([]byte("someuser:pa55word")), at: "/v1"},
		{name: "query", cred: Credential{Value: []byte("tok 12345&6789"), Attach: Attach{Type: "query", Name: "key"}},
			path: "/v1?a=1&key=caller&b=2", query: "a=1&b=2&key=tok+12345%266789", at: "/v1"},
		{name: "cloudflare", cred: Credential{Value: []byte("acc0123456789:cf-token-98765"), Attach: Attach{Type: "cloudflare"}},
			path: "/client/v4/accounts/{account_id}/ai/run", header: "Authorization", want: "Bearer cf-token-98765", at: "/client/v4/accounts/acc0123456789/ai/run"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := make(chan *http.Request, 1)
			l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got <- r
			}), true)
			tc.cred.Name = "KEY"
			caller := http.Header{
				"Authorization":       {"Bearer caller-own"},
				"Proxy-Authorization": {"Basic caller"},
				"Cookie":              {"session=caller"},
				"X-Api-Key":           {"caller-key"},
				"X-Token":             {"caller-token"},
				"Connection":          {"X-Private"},
				"X-Private":           {"hop"},
				"Keep-Alive":          {"timeout=5"},
				"X-Kept":              {"yes"},
				"X-Original-URL":      {"/admin"},
				"X-Rewrite-URL":       {"/admin"},
				"X-Original-Method":   {"DELETE"},
			}
			resp := do(t, l, tc.cred, Request{Method: "GET", URL: l.url(tc.path), Header: caller})
			if resp.Status != http.StatusOK {
				t.Fatalf("status %d", resp.Status)
			}
			r := <-got
			if r.URL.Path != tc.at {
				t.Fatalf("path %q, want %q", r.URL.Path, tc.at)
			}
			if tc.query != "" && r.URL.RawQuery != tc.query {
				t.Fatalf("query %q, want %q", r.URL.RawQuery, tc.query)
			}
			if tc.header != "" && r.Header.Get(tc.header) != tc.want {
				t.Fatalf("%s is %q, want %q", tc.header, r.Header.Get(tc.header), tc.want)
			}
			if tc.header != "Authorization" && r.Header.Get("Authorization") != "" {
				t.Fatalf("the caller's Authorization arrived: %q", r.Header.Get("Authorization"))
			}
			if tc.header != "X-Token" && r.Header.Get("X-Token") != "caller-token" {
				t.Fatalf("an unrelated caller header was lost")
			}
			for _, name := range []string{"Proxy-Authorization", "Cookie", "X-Api-Key", "X-Private", "Keep-Alive", "X-Original-URL", "X-Rewrite-URL", "X-Original-Method"} {
				if v := r.Header.Get(name); v != "" {
					t.Fatalf("%s arrived: %q", name, v)
				}
			}
			if r.Header.Get("X-Kept") != "yes" {
				t.Fatal("an ordinary caller header was lost")
			}
		})
	}
}

// A joined value's secret part travels on its own, so it is scrubbed on
// its own; the user name is not secret and stays.
func TestJoinedValueSecretPartIsScrubbed(t *testing.T) {
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		io.WriteString(w, "user="+user+" password="+password)
	}), true)
	resp := do(t, l, Credential{Name: "LOGIN", Value: []byte("someuser:pa55word!!"), Attach: Attach{Type: "basic"}}, Request{URL: l.url("/")})
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "user=someuser password=[LOGIN]" {
		t.Fatalf("answer %q", body)
	}
}

func TestRedirectIsReturnedNotFollowed(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hits.Add(1)
	}))
	defer other.Close()
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/stolen", http.StatusFound)
	}), true)
	resp := do(t, l, Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}}, Request{URL: l.url("/")})
	if resp.Status != http.StatusFound || resp.Header.Get("Location") != other.URL+"/stolen" {
		t.Fatalf("got %d to %q", resp.Status, resp.Header.Get("Location"))
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the redirect target saw %d requests", n)
	}
}

func TestRefusedBeforeAnyConnection(t *testing.T) {
	cred := Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}}
	cases := map[string]struct {
		method, url string
		resolveTo   string
	}{
		"trace":                      {method: "TRACE", url: "https://example.com/"},
		"trace lower case":           {method: "trace", url: "https://example.com/"},
		"connect":                    {method: "CONNECT", url: "https://example.com/"},
		"plain http":                 {url: "http://example.com/"},
		"other scheme":               {url: "ftp://example.com/"},
		"user in url":                {url: "https://user:pw@example.com/"},
		"loopback":                   {url: "https://127.0.0.1/"},
		"loopback v6":                {url: "https://[::1]/"},
		"private":                    {url: "https://10.1.2.3/"},
		"private 172":                {url: "https://172.16.0.9/"},
		"private 192":                {url: "https://192.168.1.1/"},
		"link-local":                 {url: "https://169.254.10.10/"},
		"link-local v6":              {url: "https://[fe80::1]/"},
		"metadata":                   {url: "https://169.254.169.254/latest/meta-data/"},
		"azure metadata":             {url: "https://168.63.129.16/"},
		"carrier-grade nat":          {url: "https://100.64.0.1/"},
		"unique-local":               {url: "https://[fd00::1]/"},
		"multicast":                  {url: "https://224.0.0.1/"},
		"multicast v6":               {url: "https://[ff02::1]/"},
		"unspecified":                {url: "https://0.0.0.0/"},
		"unspecified v6":             {url: "https://[::]/"},
		"v4-mapped loopback":         {url: "https://[::ffff:127.0.0.1]/"},
		"v4-mapped private":          {url: "https://[::ffff:a01:203]/"},
		"decimal host":               {url: "https://2130706433/"},
		"hex host":                   {url: "https://0x7f.0.0.1/"},
		"octal host":                 {url: "https://0177.0.0.1/"},
		"name to private":            {url: "https://example.com/", resolveTo: "10.0.0.5"},
		"name to mapped":             {url: "https://example.com/", resolveTo: "::ffff:127.0.0.1"},
		"name to metadata":           {url: "https://example.com/", resolveTo: "169.254.169.254"},
		"name to public and private": {url: "https://example.com/", resolveTo: "93.184.215.14,192.168.0.2"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			l := newLab(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), true)
			if tc.resolveTo != "" {
				l.answer = func(int) []netip.Addr {
					var out []netip.Addr
					for a := range strings.SplitSeq(tc.resolveTo, ",") {
						out = append(out, netip.MustParseAddr(a))
					}
					return out
				}
			}
			resp, err := l.client.Do(context.Background(), cred, Request{Method: tc.method, URL: tc.url})
			if err == nil {
				resp.Body.Close()
				t.Fatal("the request was sent")
			}
			if d := l.dials(); len(d) != 0 {
				t.Fatalf("dialled %v", d)
			}
			if msg := err.Error(); !strings.HasSuffix(msg, ".") || strings.Contains(msg, "tok-123456789") {
				t.Fatalf("error is not a clean sentence: %q", msg)
			}
		})
	}
}

func TestAllowedLooserBindingsConnect(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "fine") })
	cred := Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}}

	plain := newLab(t, handler, false)
	cred.AllowHTTP = true
	if resp := do(t, plain, cred, Request{URL: plain.url("/")}); resp.Status != http.StatusOK {
		t.Fatalf("plain HTTP with allowHTTP: %d", resp.Status)
	}

	private := newLab(t, handler, true)
	cred.AllowHTTP, cred.AllowPrivate = false, true
	u, _ := url.Parse(private.srv.URL)
	resp := do(t, private, cred, Request{URL: "https://127.0.0.1:" + u.Port() + "/"})
	body, _ := io.ReadAll(resp.Body)
	if resp.Status != http.StatusOK || string(body) != "fine" {
		t.Fatalf("loopback with allowPrivate: %d %q", resp.Status, body)
	}
}

func TestDialsTheAddressItChecked(t *testing.T) {
	l := newLab(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), true)
	l.answer = func(n int) []netip.Addr {
		if n == 1 {
			return []netip.Addr{publicIP}
		}
		return []netip.Addr{netip.MustParseAddr("10.0.0.1")}
	}
	cred := Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}}
	do(t, l, cred, Request{URL: l.url("/")})
	u, _ := url.Parse(l.srv.URL)
	want := publicIP.String() + ":" + u.Port()
	if d := l.dials(); len(d) != 1 || d[0] != want {
		t.Fatalf("dialled %v, want only %s", d, want)
	}
	if n := l.lookupCount(); n != 1 {
		t.Fatalf("resolved %d times for one connection", n)
	}

	// the other way round: a private first answer is refused even though a
	// second lookup would have looked public
	l2 := newLab(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), true)
	l2.answer = func(n int) []netip.Addr {
		if n == 1 {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}
		}
		return []netip.Addr{publicIP}
	}
	if _, err := l2.client.Do(context.Background(), cred, Request{URL: l2.url("/")}); err == nil {
		t.Fatal("a name that first resolved to loopback was reached")
	}
	if d := l2.dials(); len(d) != 0 {
		t.Fatalf("dialled %v", d)
	}
}

func TestAnswerHeadersAreCleaned(t *testing.T) {
	value := "tok-123456789"
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "session=abc")
		w.Header().Add("Set-Cookie2", "old=abc")
		w.Header().Set("X-Echo", r.Header.Get("Authorization"))
		w.Header().Set("Location", "https://example.com/next?key="+value)
		w.WriteHeader(http.StatusOK)
	}), true)
	resp := do(t, l, Credential{Name: "KEY", Value: []byte(value), Attach: Attach{Type: "bearer"}}, Request{URL: l.url("/")})
	if resp.Header.Get("Set-Cookie") != "" || resp.Header.Get("Set-Cookie2") != "" {
		t.Fatalf("cookies came through: %v", resp.Header)
	}
	if resp.Header.Get("X-Echo") != "Bearer [KEY]" || resp.Header.Get("Location") != "https://example.com/next?key=[KEY]" {
		t.Fatalf("header values not scrubbed: %v", resp.Header)
	}
}

func TestEncodedAnswerIsNotPassedOn(t *testing.T) {
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "br")
		w.Write([]byte{0x1b, 0x02, 0x00})
	}), true)
	if _, err := l.client.Do(context.Background(), Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}}, Request{URL: l.url("/")}); err == nil {
		t.Fatal("an answer the scrubber cannot read was passed on")
	}
}

func TestLargeAnswerStreamsIntact(t *testing.T) {
	const size = 5 << 20
	payload := make([]byte, size)
	rand.NewChaCha8([32]byte{7}).Read(payload)
	want := sha256.Sum256(payload)
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for off := 0; off < size; off += 32 << 10 {
			w.Write(payload[off:min(off+32<<10, size)])
			w.(http.Flusher).Flush()
		}
	}), true)
	cred := Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	resp := do(t, l, cred, Request{URL: l.url("/")})
	h := sha256.New()
	n, err := io.Copy(h, resp.Body)
	runtime.ReadMemStats(&after)
	if err != nil || n != size {
		t.Fatalf("read %d bytes: %v", n, err)
	}
	if !bytes.Equal(h.Sum(nil), want[:]) {
		t.Fatal("the answer changed on the way")
	}
	// holding the whole answer costs at least its size; the transport's and
	// the race detector's own buffers stay well under it
	if grew := after.TotalAlloc - before.TotalAlloc; grew >= size {
		t.Fatalf("a %d byte answer allocated %d bytes on the way; it is being held, not streamed", size, grew)
	}
}

func TestEchoedValueNeverComesBack(t *testing.T) {
	forms := listedForms(secret)
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		write := func(s string) {
			for i := range len(s) {
				w.Write([]byte{s[i]})
				w.(http.Flusher).Flush()
			}
		}
		write("auth=" + r.Header.Get("Authorization") + "\nquery=" + r.URL.RawQuery + "\nkey=" + r.URL.Query().Get("key") + "\n")
		for _, form := range forms {
			write("form=" + form + "\n")
		}
	}), true)
	for _, attach := range []Attach{{Type: "bearer"}, {Type: "query", Name: "key"}, {Type: "basic"}} {
		resp := do(t, l, Credential{Name: "KEY", Value: []byte(secret), Attach: attach}, Request{URL: l.url("/")})
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		for label, form := range forms {
			if bytes.Contains(body, []byte(form)) {
				t.Fatalf("%s: the %s form came back:\n%s", attach.Type, label, body)
			}
		}
		if bytes.Count(body, []byte("[KEY]")) < len(forms)+1 {
			t.Fatalf("%s: expected every echo replaced:\n%s", attach.Type, body)
		}
	}
}

func TestCancelStopsTheTransfer(t *testing.T) {
	serverGone := make(chan struct{})
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte("."), 1024))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(serverGone)
	}), true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, err := l.client.Do(ctx, Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}}, Request{URL: l.url("/")})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := io.ReadFull(resp.Body, make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(resp.Body)
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the read ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the transfer went on after cancel")
	}
	select {
	case <-serverGone:
	case <-time.After(5 * time.Second):
		t.Fatal("the server never saw the transfer end")
	}
}

// slowCloseConn closes the way a TLS connection does when the transport
// drops it on a cancel: the server hears the close first (here a half
// close, there the close notice) and the socket goes only after, so the
// server's proper end of the answer can still be read.
type slowCloseConn struct {
	*net.TCPConn
	ended   <-chan struct{}
	readEnd chan struct{}
	once    sync.Once
}

func (c *slowCloseConn) Read(p []byte) (int, error) {
	n, err := c.TCPConn.Read(p)
	select {
	case <-c.ended:
		if n > 0 {
			c.once.Do(func() { close(c.readEnd) })
		}
	default:
	}
	return n, err
}

func (c *slowCloseConn) Close() error {
	c.CloseWrite()
	select {
	case <-c.readEnd:
	case <-time.After(5 * time.Second):
	}
	return c.TCPConn.Close()
}

// A server that ends its answer properly once it sees the client go must
// not make a cancelled transfer read as complete.
func TestACancelledTransferNeverReadsAsComplete(t *testing.T) {
	ended := make(chan struct{})
	l := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte("."), 1024))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(ended)
	}), false)
	l.client = New(Options{Resolve: l.resolve, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := l.dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &slowCloseConn{TCPConn: conn.(*net.TCPConn), ended: ended, readEnd: make(chan struct{})}, nil
	}})
	t.Cleanup(l.client.CloseIdleConnections)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, err := l.client.Do(ctx, Credential{Name: "KEY", Value: []byte("tok-123456789"), Attach: Attach{Type: "bearer"}, AllowHTTP: true}, Request{URL: l.url("/")})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := io.ReadFull(resp.Body, make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(resp.Body)
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the cancelled transfer read as %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the transfer went on after cancel")
	}
}

func TestErrorsNeverCarryTheValue(t *testing.T) {
	value := "qv-SECRET-123456"
	cred := Credential{Name: "KEY", Value: []byte(value), Attach: Attach{Type: "query", Name: "key"}}
	check := func(label string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: no error", label)
		}
		for _, form := range listedForms(value) {
			if strings.Contains(err.Error(), form) {
				t.Fatalf("%s: error shows the value: %q", label, err)
			}
		}
	}

	failing := newLab(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), true)
	failing.client.dial = func(_ context.Context, _, address string) (net.Conn, error) {
		return nil, errors.New("dial " + address + "?key=" + value + ": connection refused")
	}
	_, err := failing.client.Do(context.Background(), cred, Request{URL: failing.url("/")})
	check("dial failure", err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l := newLab(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), true)
	_, err = l.client.Do(ctx, cred, Request{URL: l.url("/")})
	check("cancelled", err)

	hangup := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}), true)
	_, err = hangup.client.Do(context.Background(), cred, Request{URL: hangup.url("/")})
	check("hang-up", err)

	cut := newLab(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100000")
		w.Write([]byte("started " + r.URL.RawQuery))
		w.(http.Flusher).Flush()
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}), true)
	resp, err := cut.client.Do(context.Background(), cred, Request{URL: cut.url("/")})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	check("cut body", err)
	if bytes.Contains(body, []byte(value)) {
		t.Fatalf("the cut body shows the value: %q", body)
	}
}
