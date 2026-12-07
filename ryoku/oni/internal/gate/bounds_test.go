package gate

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/wire"
)

// llamaServer answers like llama-server with one model, and counts the
// model requests it gets.
func llamaServer(t *testing.T) (*httptest.Server, *upstream) {
	u := newUpstream(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models", "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"object":"list","data":[{"id":"qwen","object":"model"}]}`)
		case "/props":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"default_generation_settings":{"n_ctx":32768}}`)
		case "/v1/chat/completions":
			r.URL.Path = "/chat/completions"
			u.serve(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, u
}

// TestLocalServerIsFoundButOffUntilChosen: a server answering on a local
// port is shown with its models, gets no request and does not count as a
// provider switched on, until the user switches it on.
func TestLocalServerIsFoundButOffUntilChosen(t *testing.T) {
	srv, llama := llamaServer(t)
	e := newEnv(t, func(c *config) {
		c.Custom = nil
		c.LocalServers[0].Address = srv.URL + "/v1"
	})
	token := e.token("generic", false, nil)
	var found wire.Provider
	for _, p := range e.g.Providers(t.Context()) {
		if p.ID == catalog.LlamaCpp {
			found = p
		}
	}
	if found.Kind != wire.ProviderLocal || found.Enabled || found.Health != "found" || found.Models != 1 {
		t.Fatalf("the local server is shown as %+v", found)
	}
	models, err := e.g.Models(t.Context(), wire.GateModelsArgs{IDs: []string{catalog.LlamaCpp + "/qwen"}})
	if err != nil || models.Total != 1 || models.Models[0].Available {
		t.Fatalf("its model is %+v, %v", models, err)
	}
	for _, model := range []string{"oni/local", "oni/auto"} {
		resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, requestBody("chat", model, false, false))
		body := readBody(t, resp)
		if message, _ := errorMessage("chat", body); resp.StatusCode != http.StatusServiceUnavailable || message != nothingOn {
			t.Fatalf("%s while the server is off: %d %s", model, resp.StatusCode, body)
		}
	}
	if n := len(llama.seen()); n != 0 {
		t.Fatalf("the server got %d model requests while off", n)
	}
	found.Enabled = true
	if _, err := e.g.PutProvider(t.Context(), found); err != nil {
		t.Fatal(err)
	}
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, requestBody("chat", "oni/local", false, false))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Provider") != catalog.LlamaCpp {
		t.Fatalf("once on, the server did not answer: %d %v %s", resp.StatusCode, resp.Header, body)
	}
}

// TestRowsStayBoundedWhateverClientsSend: a 2 MiB model name and a secret
// in it leave a short row, short events and a request list within the wire
// limit.
func TestRowsStayBoundedWhateverClientsSend(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("codex", false, map[string]string{"gpt-6": "route:auto"})
	secret := "sk-ant-api03-" + strings.Repeat("Q", 40)
	name := secret + " " + strings.Repeat("m", 2<<20)
	for _, kind := range []string{"responses", "chat", "anthropic"} {
		body, _ := json.Marshal(map[string]any{"model": name, "input": "hi", "max_tokens": 8, "messages": []map[string]string{{"role": "user", "content": "hi"}}})
		resp := e.post(protocolPath[kind], map[string]string{"Authorization": "Bearer " + token}, string(body))
		if got := readBody(t, resp); resp.StatusCode < 400 {
			t.Fatalf("%s took a 2 MiB model name: %s", kind, got[:min(len(got), 200)])
		}
	}
	rows, err := e.g.ledger.Recent(10, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		raw, _ := json.Marshal(row)
		if len(raw) > 2<<10 || strings.Contains(string(raw), secret) {
			t.Fatalf("a %d byte row: %.300s", len(raw), raw)
		}
	}
	listed, err := e.g.Requests(wire.GateRequestsArgs{Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(listed); len(raw) > wire.MaxMessage/64 {
		t.Fatalf("gate.requests is %d bytes", len(raw))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, n := range e.notified {
		if raw, _ := json.Marshal(n); len(raw) > 2<<10 || strings.Contains(string(raw), secret) {
			t.Fatalf("a %d byte event: %.300s", len(raw), raw)
		}
	}
}

// TestBodyBudgetIsShared: while one client's large body is held, another's
// that would pass the shared budget is refused in its own protocol, and
// goes through once the first is done.
func TestBodyBudgetIsShared(t *testing.T) {
	e := newEnv(t, nil)
	e.g.mu.Lock()
	e.g.limits.body = 1 << 20
	e.g.mu.Unlock()
	big := func(kind string) string {
		body := requestBody(kind, "up-chat/m1", false, false)
		return strings.Replace(body, "Say hello.", "Say hello."+strings.Repeat(" more", 140<<10), 1)
	}
	hold := make(chan struct{})
	e.up.mu.Lock()
	e.up.hold = hold
	e.up.mu.Unlock()
	var once sync.Once
	release := func() { once.Do(func() { close(hold) }) }
	// a failure must not leave the held request, and the test, waiting
	defer release()
	first := e.token("first", false, nil)
	second := e.token("second", false, nil)
	done := make(chan int, 1)
	go func() {
		resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + first}, big("chat"))
		readBody(t, resp)
		done <- resp.StatusCode
	}()
	asked := func() bool {
		for _, s := range e.up.seen() {
			if s.Path == "/chat/completions" {
				return true
			}
		}
		return false
	}
	for deadline := time.Now().Add(5 * time.Second); !asked(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the first request never reached the provider")
		}
	}
	for _, kind := range []string{"chat", "anthropic"} {
		resp := e.post(protocolPath[kind], map[string]string{"Authorization": "Bearer " + second, "Anthropic-Version": "2023-06-01"}, big(kind))
		body := readBody(t, resp)
		if message, ok := errorMessage(kind, body); resp.StatusCode != http.StatusTooManyRequests || !ok || message != "Oni's Gate is busy with large requests. Try again in a moment." {
			t.Fatalf("%s past the budget: %d %s", kind, resp.StatusCode, body)
		}
	}
	release()
	if status := <-done; status != http.StatusOK {
		t.Fatalf("the held request ended %d", status)
	}
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + second}, big("chat"))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("with the budget free again: %d %s", resp.StatusCode, body)
	}
	e.g.mu.Lock()
	held := e.g.bodyHeld
	e.g.mu.Unlock()
	if held != 0 {
		t.Fatalf("%d body bytes are still counted with nothing in flight", held)
	}
}

// TestStalledBodyIsDropped: a client that stops sending its body is
// answered and cut off once it went quiet too long.
func TestStalledBodyIsDropped(t *testing.T) {
	e := newEnv(t, nil)
	e.g.mu.Lock()
	e.g.limits.bodyIdle = 200 * time.Millisecond
	e.g.mu.Unlock()
	token := e.token("generic", false, nil)
	conn, err := net.Dial("tcp", strings.TrimPrefix(e.url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: 127.0.0.1\r\nAuthorization: Bearer %s\r\nContent-Length: 1000\r\n\r\n{\"model\":", pathChat, token)
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	started := time.Now()
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("no answer to a stalled body: %v", err)
	}
	if resp.StatusCode != http.StatusRequestTimeout || time.Since(started) > 3*time.Second {
		t.Fatalf("a stalled body got %d after %v", resp.StatusCode, time.Since(started))
	}
	readBody(t, resp)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("the connection stayed open: %v", err)
	}
}

// openConns is the Gate's count of open connections.
func openConns(g *Gate) int {
	g.conns.mu.Lock()
	defer g.conns.mu.Unlock()
	return g.conns.open
}

// waitConns waits until the Gate counts want open connections.
func waitConns(t *testing.T, g *Gate, want int, why string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); openConns(g) != want; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s: %d connections are counted, want %d", why, openConns(g), want)
		}
	}
}

// serveAgain stops the Gate and serves it on a fresh listener, once every
// connection of the old server is given back, and returns the address.
func serveAgain(t *testing.T, g *Gate) string {
	t.Helper()
	g.Stop()
	waitConns(t, g, 0, "after Stop")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() {
		defer close(served)
		g.Serve(context.Background(), l)
	}()
	t.Cleanup(func() {
		g.Stop()
		<-served
	})
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, on := g.listening(); on {
			return l.Addr().String()
		}
		if time.Now().After(deadline) {
			t.Fatal("the Gate did not serve again")
		}
	}
}

// getRoot asks GET / on a connection of its own.
func getRoot(address string) error {
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Get("http://" + address + "/")
	if err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	return err
}

// TestConnectionsAreCapped: past the cap a new connection is closed at
// once, and a place that came free is given again.
func TestConnectionsAreCapped(t *testing.T) {
	e := newEnv(t, nil)
	e.g.mu.Lock()
	e.g.limits.conns = 2
	e.g.mu.Unlock()
	address := serveAgain(t, e.g)
	if err := getRoot(address); err != nil {
		t.Fatalf("the Gate did not answer within the cap: %v", err)
	}
	waitConns(t, e.g, 0, "after an answered request")
	var held []net.Conn
	for range 2 {
		c, err := net.Dial("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		held = append(held, c)
	}
	waitConns(t, e.g, 2, "with two connections open")
	extra, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	// a kept connection would wait for a request, so the read times out
	extra.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := extra.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a connection past the cap was kept: %v", err)
	}
	held[0].Close()
	waitConns(t, e.g, 1, "after one connection closed")
	if err := getRoot(address); err != nil {
		t.Fatalf("a place that came free was not given again: %v", err)
	}
}

// TestConnectionCountReturnsToZero: every way a connection ends gives its
// place back, so stopping and serving again, refusals and client errors
// never leave the Gate refusing everyone.
func TestConnectionCountReturnsToZero(t *testing.T) {
	e := newEnv(t, nil)
	e.g.mu.Lock()
	e.g.limits.conns = 3
	e.g.mu.Unlock()
	token := e.token("generic", false, nil)
	address := serveAgain(t, e.g)

	// kept alive and closed by the client
	client := &http.Client{Transport: &http.Transport{}}
	if resp, err := client.Get("http://" + address + "/"); err != nil {
		t.Fatal(err)
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	client.CloseIdleConnections()
	// closed by the server after its answer
	if err := getRoot(address); err != nil {
		t.Fatal(err)
	}
	// refused for broken headers, and a client gone before it sent anything
	for _, raw := range []string{"NOT HTTP\r\n\r\n", ""} {
		c, err := net.Dial("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(c, raw)
		c.Close()
	}
	waitConns(t, e.g, 0, "after connections ended on both sides")

	// past the cap, closed at accept and never counted
	var held []net.Conn
	for range 3 {
		c, err := net.Dial("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
	}
	waitConns(t, e.g, 3, "with the cap reached")
	over, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	over.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, _ = over.Read(make([]byte, 1))
	over.Close()
	for _, c := range held {
		c.Close()
	}
	waitConns(t, e.g, 0, "after the connections at the cap closed")

	// open when the Gate stops: one that sent nothing, one idle after an
	// answer, one waiting on a provider
	address = serveAgain(t, e.g)
	silent, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	idle := &http.Client{Transport: &http.Transport{}}
	if resp, err := idle.Get("http://" + address + "/"); err != nil {
		t.Fatal(err)
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	hold := make(chan struct{})
	e.up.mu.Lock()
	e.up.hold = hold
	e.up.mu.Unlock()
	defer close(hold)
	waiting := make(chan struct{})
	go func() {
		defer close(waiting)
		req, _ := http.NewRequest(http.MethodPost, "http://"+address+pathChat, strings.NewReader(requestBody("chat", "up-chat/m1", false, false)))
		req.Header.Set("Authorization", "Bearer "+token)
		if resp, err := (&http.Client{Transport: &http.Transport{}}).Do(req); err == nil {
			resp.Body.Close()
		}
	}()
	waitConns(t, e.g, 3, "with three connections open as the Gate stops")
	serveAgain(t, e.g)
	<-waiting
	idle.CloseIdleConnections()
	waitConns(t, e.g, 0, "after serving again")
}

// TestStaleServeStopsOnlyItsOwnServer: a Serve that ends after a newer one
// started, as when it was stopped and the Gate switched on again before it
// returned, leaves the newer one serving.
func TestStaleServeStopsOnlyItsOwnServer(t *testing.T) {
	e := newEnv(t, nil)
	e.g.serving.mu.Lock()
	stale := e.g.serving.srv
	e.g.serving.mu.Unlock()
	address := serveAgain(t, e.g)
	e.g.stopServer(stale)
	if _, on := e.g.listening(); !on {
		t.Fatal("ending a stale Serve stopped the newer one")
	}
	if err := getRoot(address); err != nil {
		t.Fatalf("the newer server does not answer: %v", err)
	}
}

// TestHugeHeadersAreRefused: headers past the bound are refused, either
// with 431 or by closing the connection before the client finished, and
// headers within it pass.
func TestHugeHeadersAreRefused(t *testing.T) {
	e := newEnv(t, nil)
	get := func(size int) (int, error) {
		req, _ := http.NewRequest(http.MethodGet, e.url+"/", nil)
		req.Header.Set("X-Filler", strings.Repeat("a", size))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err
		}
		// a refusing server may reset the connection under the body
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode, nil
	}
	if status, err := get(maxHeaderBytes / 2); err != nil || status != http.StatusOK {
		t.Fatalf("headers within the bound got %d, %v", status, err)
	}
	if status, err := get(2 * maxHeaderBytes); err == nil && status != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("headers past the bound got %d", status)
	}
}

// TestPassThroughUsageKeysAreBounded: the reviewer's 40 made-up model names
// sent through pass-through count under one key, not 40, while each row
// names the model its request carried, cut to the row's bound.
func TestPassThroughUsageKeysAreBounded(t *testing.T) {
	e := newEnv(t, nil)
	newNativeHost(t, e)
	token := e.token("claude", true, map[string]string{"*": mapNative})
	for i := range 40 {
		m := fmt.Sprintf("claude-%s-%d", strings.Repeat("z", 200), i)
		resp := e.post("/s/"+token+pathMessages, map[string]string{"Authorization": "Bearer " + harnessCredential, "Anthropic-Version": "2023-06-01"}, requestBody("anthropic", m, true, false))
		readBody(t, resp)
	}
	rows := e.rows(40)
	report, err := e.g.ledger.Usage(time.Now().Add(-time.Hour), time.Now().Add(time.Hour), ledger.Hour, ledger.Model)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 40 || len(report.Series) != 1 || report.Series[0].Name != "anthropic/"+ledger.OtherSeries ||
		rows[0].Model != clip(fmt.Sprintf("claude-%s-%d", strings.Repeat("z", 200), 39), maxName) || rows[39].Model != clip(fmt.Sprintf("claude-%s-%d", strings.Repeat("z", 200), 0), maxName) {
		t.Fatalf("%d rows, series %d (%s), row model %q", len(rows), len(report.Series), report.Series[0].Name, rows[0].Model)
	}
}

func TestModelsByID(t *testing.T) {
	e := newEnv(t, nil)
	ops := registrar{}
	Register(ops, e.g, Deps{})
	got, err := ops.call(t, wire.OpGateModels, wire.GateModelsArgs{IDs: []string{"up-resp/r1", "nowhere/x", "up-chat/m1", "up-resp/r1"}, Query: "nothing matches this", Abilities: []string{"vision"}})
	if err != nil {
		t.Fatal(err)
	}
	result := got.(wire.GateModelsResult)
	if result.Total != 2 || len(result.Models) != 2 || result.Models[0].ID != "up-resp/r1" || result.Models[1].ID != "up-chat/m1" {
		t.Fatalf("by id: %+v", result)
	}
	ids := make([]string, maxIDs+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("up-chat/m%d", i)
	}
	if _, err := ops.call(t, wire.OpGateModels, wire.GateModelsArgs{IDs: ids}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("%d ids were taken: %v", len(ids), err)
	}
}
