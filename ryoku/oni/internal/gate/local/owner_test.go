package local

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"ryoku/oni/internal/gate/catalog"
)

func TestProcAddressesRead(t *testing.T) {
	for raw, want := range map[string]string{
		"0100007F:2CAA":                         "127.0.0.1:11434",
		"00000000:1F90":                         "0.0.0.0:8080",
		"00000000000000000000000001000000:1F90": "[::1]:8080",
		"0000000000000000FFFF00000100007F:2CAA": "[::ffff:127.0.0.1]:11434",
	} {
		got, ok := parseProcAddr(raw)
		if !ok || got.String() != want {
			t.Errorf("%s read as %v, want %s", raw, got, want)
		}
	}
}

// listening is a stand-in model server that only counts the bytes any
// client sends it.
type listening struct {
	ln    net.Listener
	bytes atomic.Int64
	wg    sync.WaitGroup
}

func listen(t *testing.T, address string) *listening {
	t.Helper()
	ln, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	l := &listening{ln: ln}
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			l.wg.Add(1)
			go func() {
				defer l.wg.Done()
				n, _ := io.Copy(io.Discard, conn)
				l.bytes.Add(n)
				_ = conn.Close()
			}()
		}
	}()
	t.Cleanup(l.close)
	return l
}

// close stops the stand-in and waits until every byte sent to it is counted.
func (l *listening) close() {
	_ = l.ln.Close()
	l.wg.Wait()
}

func seam(t *testing.T, uid func() int, inside func(int) bool) {
	t.Helper()
	oldUID, oldInside := ownUID, insideShield
	t.Cleanup(func() { ownUID, insideShield = oldUID, oldInside })
	if uid != nil {
		ownUID = uid
	}
	if inside != nil {
		insideShield = inside
	}
}

func refusal(address string) string {
	return "Something other than your model server is listening at " + address + ", so Oni will not send it anything."
}

func post(p *Probe, address string) error {
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, address+"/v1/chat/completions", strings.NewReader(`{"messages":[{"role":"user","content":"a secret prompt"}]}`))
	resp, err := p.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	return err
}

// The user's own server, not in a shield, is listed and reached.
func TestOwnServerOutsideAShieldIsUsed(t *testing.T) {
	seam(t, nil, func(int) bool { return false })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":[{"id":"model"}]}`)
	}))
	defer srv.Close()
	p := probeAt(map[string]string{catalog.OllamaLocal: srv.URL + "/v1"}, nil)
	defer p.Close()
	s := server(t, catalog.OllamaLocal, p.Servers(context.Background(), true))
	if !s.Running || s.Refused != "" || len(s.Provider.Models) != 1 {
		t.Fatalf("the user's own server = %+v", s)
	}
	if err := post(p, srv.URL); err != nil {
		t.Fatal(err)
	}
}

// A listener started in a shield, or by another ordinary user, is named in
// the listing and never sent a byte, by the probe or by a request.
func TestAStrangeListenerGetsNothing(t *testing.T) {
	if os.Getuid() < systemUIDs {
		t.Skip("the test runs as a system account, which is trusted")
	}
	for name, setup := range map[string]func(*testing.T){
		"shielded":     func(t *testing.T) { seam(t, nil, func(pid int) bool { return pid == os.Getpid() }) },
		"another user": func(t *testing.T) { seam(t, func() int { return os.Getuid() + 1 }, func(int) bool { return false }) },
	} {
		t.Run(name, func(t *testing.T) {
			setup(t)
			l := listen(t, "127.0.0.1:0")
			address := "http://" + l.ln.Addr().String()
			p := probeAt(map[string]string{catalog.OllamaLocal: address + "/v1"}, nil)
			defer p.Close()
			s := server(t, catalog.OllamaLocal, p.Servers(context.Background(), true))
			if s.Running || s.Refused != refusal(l.ln.Addr().String()) || len(s.Provider.Models) != 0 {
				t.Fatalf("a strange listener = %+v", s)
			}
			err := post(p, address)
			if _, ok := errors.AsType[*RefusedError](err); !ok {
				t.Fatalf("a request to a strange listener ended with %v", err)
			}
			l.close()
			if n := l.bytes.Load(); n != 0 {
				t.Fatalf("a strange listener was sent %d bytes", n)
			}
		})
	}
}

// A server that was the user's when listed and was replaced since is
// checked again before the request is written.
func TestAServerReplacedAfterTheListingIsRefused(t *testing.T) {
	seam(t, nil, func(int) bool { return false })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":[{"id":"model"}]}`)
	}))
	address := srv.Listener.Addr().String()
	p := probeAt(map[string]string{catalog.LlamaCpp: srv.URL}, nil)
	defer p.Close()
	if s := server(t, catalog.LlamaCpp, p.Servers(context.Background(), true)); !s.Running {
		t.Fatalf("the real server = %+v", s)
	}
	srv.Close()
	// the old server's connections died with it; none is reused
	p.Close()
	// what took the port over runs in a shield
	seam(t, nil, func(pid int) bool { return pid == os.Getpid() })
	l := listen(t, address)
	if err := post(p, "http://"+address); !isRefused(err) {
		t.Fatalf("the request to the listener that took the port over ended with %v", err)
	}
	l.close()
	if n := l.bytes.Load(); n != 0 {
		t.Fatalf("the new listener was sent %d bytes", n)
	}
}

// An address on another machine cannot be checked; it is kept because the
// user typed it, and the listing says so.
func TestAnotherMachineIsNoted(t *testing.T) {
	if err := checkListener(netip.MustParseAddrPort("192.168.1.20:11434")); err != nil {
		t.Fatal(err)
	}
	p := probeAt(map[string]string{catalog.OllamaLocal: "http://192.168.1.20:1/v1"}, nil)
	defer p.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if s := server(t, catalog.OllamaLocal, p.Servers(ctx, true)); s.Provider.Note != remoteNote {
		t.Fatalf("a server on another machine = %+v", s)
	}
}

func isRefused(err error) bool {
	_, ok := errors.AsType[*RefusedError](err)
	return ok
}
