package gate

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTokenFromEachPlace(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	session := e.g.NewSession("codex")
	cases := []struct {
		name   string
		path   string
		header map[string]string
	}{
		{"path", "/s/" + token + pathChat, nil},
		{"bearer", pathChat, map[string]string{"Authorization": "Bearer " + token}},
		{"x-api-key", pathChat, map[string]string{"X-Api-Key": token}},
		{"session path", "/s/" + session + pathChat, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := e.post(tc.path, tc.header, requestBody("chat", "up-chat/m1", false, false))
			if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d: %s", resp.StatusCode, body)
			}
		})
	}
	e.g.EndSession(session)
	resp := e.post("/s/"+session+pathChat, nil, requestBody("chat", "up-chat/m1", false, false))
	if body := readBody(t, resp); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("an ended session still works: %d %s", resp.StatusCode, body)
	}
}

// rawRequest sends one request as written, for what an HTTP client will
// not send: a lying Host or a body larger than it holds.
func rawRequest(t *testing.T, address, request string) (*http.Response, string) {
	t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(address, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	return resp, readBody(t, resp)
}

func TestRefusalsSpeakTheCallersProtocol(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	for _, kind := range []string{"chat", "anthropic", "responses"} {
		path := protocolPath[kind]
		body := requestBody(kind, "up-chat/m1", false, false)
		cases := []struct {
			name   string
			status int
			send   func() (*http.Response, string)
		}{
			{"missing token", http.StatusUnauthorized, func() (*http.Response, string) {
				resp := e.post(path, nil, body)
				return resp, readBody(t, resp)
			}},
			{"wrong token", http.StatusUnauthorized, func() (*http.Response, string) {
				resp := e.post(path, map[string]string{"Authorization": "Bearer " + newToken()}, body)
				return resp, readBody(t, resp)
			}},
			{"foreign credential only", http.StatusUnauthorized, func() (*http.Response, string) {
				resp := e.post(path, map[string]string{"X-Api-Key": "sk-ant-harness"}, body)
				return resp, readBody(t, resp)
			}},
			{"web page origin", http.StatusForbidden, func() (*http.Response, string) {
				resp := e.post(path, map[string]string{"Authorization": "Bearer " + token, "Origin": "https://evil.example"}, body)
				return resp, readBody(t, resp)
			}},
			{"cross-site fetch", http.StatusForbidden, func() (*http.Response, string) {
				resp := e.post(path, map[string]string{"Authorization": "Bearer " + token, "Sec-Fetch-Site": "cross-site"}, body)
				return resp, readBody(t, resp)
			}},
			{"host not loopback", http.StatusForbidden, func() (*http.Response, string) {
				return rawRequest(t, e.url, fmt.Sprintf("POST %s HTTP/1.1\r\nHost: gate.evil.example\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", path, token, len(body), body))
			}},
			{"body over 64 MiB", http.StatusRequestEntityTooLarge, func() (*http.Response, string) {
				return rawRequest(t, e.url, fmt.Sprintf("POST %s HTTP/1.1\r\nHost: 127.0.0.1\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n{", path, token, maxBody+1))
			}},
			{"unknown path", http.StatusNotFound, func() (*http.Response, string) {
				resp := e.post(path+"/elsewhere", map[string]string{"Authorization": "Bearer " + token}, body)
				return resp, readBody(t, resp)
			}},
		}
		for _, tc := range cases {
			t.Run(kind+" "+tc.name, func(t *testing.T) {
				resp, got := tc.send()
				if resp.StatusCode != tc.status {
					t.Fatalf("status %d, want %d: %s", resp.StatusCode, tc.status, got)
				}
				if message, ok := errorMessage(kind, got); !ok || !strings.HasSuffix(message, ".") {
					t.Fatalf("not a %s error with a sentence: %s", kind, got)
				}
			})
		}
	}
	if len(e.up.seen()) != 0 {
		for _, s := range e.up.seen() {
			if s.Path != "/models" {
				t.Fatalf("a refused request reached a provider: %s", s.Path)
			}
		}
	}
	if rows := e.rows(0); len(rows) != 0 {
		t.Fatalf("refusals before authentication were booked: %+v", rows)
	}
}

func TestRootSaysOnlyWhatItIs(t *testing.T) {
	e := newEnv(t, nil)
	resp, err := http.Get(e.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || body != `{"oni":"gate"}` {
		t.Fatalf("root answered %d %q", resp.StatusCode, body)
	}
}

func TestClientInflightLimit(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	hold := make(chan struct{})
	e.up.mu.Lock()
	e.up.hold = hold
	e.up.mu.Unlock()
	results := make(chan int, clientInflight)
	for range clientInflight {
		go func() {
			resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, requestBody("chat", "up-chat/m1", false, false))
			readBody(t, resp)
			results <- resp.StatusCode
		}()
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		n := 0
		for _, s := range e.up.seen() {
			if s.Path == "/chat/completions" {
				n++
			}
		}
		if n == clientInflight {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d requests reached the upstream", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !e.g.Busy() {
		t.Fatal("the Gate is not busy with requests in flight")
	}
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, requestBody("chat", "up-chat/m1", false, false))
	body := readBody(t, resp)
	if message, ok := errorMessage("chat", body); resp.StatusCode != http.StatusTooManyRequests || !ok || !strings.Contains(message, "16") {
		t.Fatalf("a seventeenth request was answered %d %s", resp.StatusCode, body)
	}
	other := e.token("other", false, nil)
	go func() {
		resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + other}, requestBody("chat", "up-chat/m1", false, false))
		readBody(t, resp)
		results <- resp.StatusCode
	}()
	close(hold)
	for range clientInflight + 1 {
		if status := <-results; status != http.StatusOK {
			t.Fatalf("a request within the limits ended %d", status)
		}
	}
	if e.g.Busy() {
		t.Fatal("the Gate stays busy with nothing in flight")
	}
}

// TestServeStopsAndServesAgain: switching the Gate off closes its sockets,
// and it serves again on the new ones it is handed.
func TestServeStopsAndServesAgain(t *testing.T) {
	e := newEnv(t, nil)
	if url, on := e.g.Endpoint(); !on || url != e.url {
		t.Fatalf("endpoint %s %v", url, on)
	}
	e.g.Stop()
	if _, err := net.DialTimeout("tcp", strings.TrimPrefix(e.url, "http://"), time.Second); err == nil {
		t.Fatal("the old socket still accepts after Stop")
	}
	if url, on := e.g.Endpoint(); on || url != "http://127.0.0.1:4102" {
		t.Fatalf("a stopped Gate says it serves at %s %v", url, on)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- e.g.Serve(context.Background(), l) }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, on := e.g.listening(); on {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the Gate did not serve again")
		}
	}
	resp, err := http.Get("http://" + l.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); body != `{"oni":"gate"}` {
		t.Fatalf("the new socket answered %q", body)
	}
	if err := e.g.Serve(context.Background(), l); err == nil {
		t.Fatal("a second Serve while serving was accepted")
	}
	e.g.Stop()
	if err := <-served; err != nil {
		t.Fatalf("Serve ended with %v", err)
	}
}
