package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOniRouteUsesLinkedAccount(t *testing.T) {
	startCardAccountTestKeyring(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	const accountID = "ra_abcdefgh12345678"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer account-token" {
			t.Error("wrong account token")
		}
		switch r.URL.Path {
		case "/v1/account":
			_, _ = io.WriteString(w, `{"account":{"id":"`+accountID+`"}}`)
		case "/v1/oni/route":
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				t.Error("unexpected request method or content type")
			}
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 1 || body["text"] != "Open browser" {
				t.Error("unexpected request body")
			}
			_, _ = io.WriteString(w, `{"area":"browser","intent":"open"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	previous := cardAccountHTTP
	cardAccountHTTP = server.Client()
	t.Cleanup(func() { cardAccountHTTP = previous })
	t.Setenv("RYOKU_ACCOUNTS_URL", server.URL)
	record := cardAccountRecord{Server: server.URL, Issuer: server.URL, Endpoint: server.URL + "/oauth/token", AccountID: accountID, Access: "account-token", Expires: time.Now().Add(time.Hour).Unix()}
	if err := cardAccountSecret(context.Background(), server.URL, "store", "tokens", record, nil); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := oniSetupCommand([]string{"route"}, strings.NewReader(`{"text":"Open browser"}`), &out); err != nil {
		t.Fatal(err)
	}
	var result oniRouteResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Area != "browser" || result.Intent != "open" {
		t.Fatalf("unexpected result: %s", out.String())
	}
}

func TestOniRouteRejectsCrossAccount(t *testing.T) {
	startCardAccountTestKeyring(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	routed := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/account" {
			_, _ = io.WriteString(w, `{"account":{"id":"ra_otheraccount1234"}}`)
			return
		}
		routed = true
	}))
	defer server.Close()
	previous := cardAccountHTTP
	cardAccountHTTP = server.Client()
	t.Cleanup(func() { cardAccountHTTP = previous })
	t.Setenv("RYOKU_ACCOUNTS_URL", server.URL)
	record := cardAccountRecord{Server: server.URL, Issuer: server.URL, Endpoint: server.URL + "/oauth/token", AccountID: "ra_abcdefgh12345678", Access: "account-token", Expires: time.Now().Add(time.Hour).Unix()}
	if err := cardAccountSecret(context.Background(), server.URL, "store", "tokens", record, nil); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := oniRouteCommand(strings.NewReader(`{"text":"hello"}`), &out); err == nil || routed || out.Len() != 0 {
		t.Fatalf("cross-account request accepted: err=%v routed=%v", err, routed)
	}
}

func TestOniRouteRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{`{}`, `{"text":""}`, `{"text":" "}`, `{"text":null}`, `{"text":"x","model":"other"}`, `{"text":"x","text":"y"}`, `{"text":"x"} {}`, `[]`, `{"text":"` + strings.Repeat("x", oniRouteTextLimit+1) + `"}`, string([]byte{'{', '"', 't', 'e', 'x', 't', '"', ':', '"', 0xff, '"', '}'})} {
		var out bytes.Buffer
		if err := oniRouteCommand(strings.NewReader(input), &out); err == nil || out.Len() != 0 {
			t.Error("invalid input accepted")
		}
	}
}

func TestOniRouteRejectsUnavailableOrInvalidResponses(t *testing.T) {
	for _, response := range []string{`{}`, `{"area":"browser","intent":"unknown"}`, `{"area":"unknown","intent":"open"}`, `{"area":"browser","intent":"open","extra":"secret"}`, `{"area":"browser","area":"system","intent":"open"}`, `{"area":"browser","intent":"open"} {}`, strings.Repeat("x", 4097)} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, response) }))
		_, err := oniRoute(context.Background(), server.Client(), oniAccount{origin: server.URL, token: "account-token"}, "hello", "")
		server.Close()
		if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "account-token") {
			t.Fatalf("invalid response accepted or leaked: %v", err)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "account-token secret", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	_, err := oniRoute(context.Background(), server.Client(), oniAccount{origin: server.URL, token: "account-token"}, "hello", "")
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "account-token") {
		t.Fatalf("unavailable response leaked: %v", err)
	}
}

func TestOniRouteSemanticResponse(t *testing.T) {
	vector := "[" + strings.Repeat("0.1,", 255) + "0.1]"
	valid := `{"area":"ryoku","intent":"query","embedding":{"model":"ryoku-oni-v1","values":` + vector + `}}`
	for _, tc := range []struct {
		name string
		body string
		ok   bool
	}{
		{"valid", valid, true},
		{"unknown model", strings.Replace(valid, "ryoku-oni-v1", "wrong", 1), false},
		{"short vector", strings.Replace(valid, vector, "[0.1]", 1), false},
		{"zero vector", strings.Replace(valid, vector, "["+strings.Repeat("0,", 255)+"0]", 1), false},
		{"duplicate field", strings.Replace(valid, `"values":`, `"model":"ryoku-oni-v1","values":`, 1), false},
		{"extra field", strings.Replace(valid, `"values":`, `"extra":"secret","values":`, 1), false},
		{"overflow", strings.Replace(valid, "0.1", "1e999", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			got, err := oniRoute(context.Background(), server.Client(), oniAccount{origin: server.URL, token: "account-token"}, "How do I update?", "")
			if tc.ok {
				if err != nil || got.Embedding == nil || len(got.Embedding.Values) != 256 || got.Embedding.Model != "ryoku-oni-v1" {
					t.Fatalf("semantic response lost: %#v, %v", got, err)
				}
			} else if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("invalid semantic response accepted or leaked: %v", err)
			}
		})
	}
}

func TestOniRouteCorpusRequest(t *testing.T) {
	called := false
	vector := "[" + strings.Repeat("0.1,", 255) + "0.1]"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 2 ||
			body["text"] != "public documentation" || body["purpose"] != "corpus" {
			t.Errorf("unexpected corpus request: %#v, %v", body, err)
		}
		_, _ = io.WriteString(w, `{"area":"ryoku","intent":"query","embedding":{"model":"ryoku-oni-v1","values":`+vector+`}}`)
	}))
	defer server.Close()
	account := oniAccount{origin: server.URL, token: "account-token"}
	got, err := oniRoute(context.Background(), server.Client(), account, "public documentation", "corpus")
	if err != nil || !called || got.Embedding == nil || len(got.Embedding.Values) != 256 {
		t.Fatalf("corpus route failed: %#v, %v", got, err)
	}
	called = false
	if _, err := oniRoute(context.Background(), server.Client(), account, "public documentation", "other"); err == nil || called {
		t.Fatal("invalid purpose reached service")
	}
}

func TestOniRouteDoesNotFollowRedirect(t *testing.T) {
	called := false
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer destination.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	_, err := oniRoute(context.Background(), server.Client(), oniAccount{origin: server.URL, token: "account-token"}, "hello", "")
	if err == nil || called {
		t.Fatal("redirect was followed")
	}
}

func TestOniRouteCancellationWhileReadingInput(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- oniRouteCommandContext(ctx, reader, io.Discard)
	}()
	if _, err := writer.Write([]byte(`{"text":"unfinished`)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("route did not return while input remained open")
	}
}

func TestOniRouteCancellation(t *testing.T) {
	started := make(chan error, 1)
	upstreamCancelled := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(5 * time.Second))
		_, err := io.Copy(io.Discard, r.Body)
		started <- err
		if err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			upstreamCancelled <- struct{}{}
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := server.Client()
	client.Timeout = 5 * time.Second
	done := make(chan error, 1)
	go func() {
		_, err := oniRoute(ctx, client, oniAccount{origin: server.URL, token: "account-token"}, "hello", "")
		done <- err
	}()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case err := <-started:
		if err != nil {
			t.Fatalf("reading upstream request: %v", err)
		}
	case <-timer.C:
		t.Fatal("upstream request did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "account-token") {
			t.Fatalf("expected cancellation without secret, got %v", err)
		}
	case <-timer.C:
		t.Fatal("route did not return after cancellation")
	}
	select {
	case <-upstreamCancelled:
	case <-timer.C:
		t.Fatal("upstream request was not cancelled")
	}
}

func TestOniRouteCancellationDuringRefreshPersistsRotation(t *testing.T) {
	startCardAccountTestKeyring(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	started := make(chan struct{})
	release := make(chan struct{})
	var routes atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			close(started)
			<-release
			_, _ = io.WriteString(w, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600}`)
		case "/v1/oni/route":
			routes.Add(1)
			_, _ = io.WriteString(w, `{"area":"browser","intent":"open"}`)
		case "/v1/account":
			_, _ = io.WriteString(w, `{"account":{"id":"ra_abcdefgh12345678"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	previous := cardAccountHTTP
	cardAccountHTTP = server.Client()
	t.Cleanup(func() { cardAccountHTTP = previous })
	t.Setenv("RYOKU_ACCOUNTS_URL", server.URL)
	record := cardAccountRecord{Server: server.URL, Issuer: server.URL, Endpoint: server.URL + "/oauth/token", AccountID: "ra_abcdefgh12345678", Access: "old-access", Refresh: "old-refresh"}
	if err := cardAccountSecret(context.Background(), server.URL, "store", "tokens", record, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- oniRouteCommandContext(ctx, strings.NewReader(`{"text":"Open browser"}`), io.Discard)
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("refresh did not start")
	}
	cancel()
	select {
	case err := <-done:
		close(release)
		t.Fatalf("command returned before refresh completed: %v", err)
	default:
	}
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("command did not finish after refresh")
	}
	var saved cardAccountRecord
	if err := cardAccountSecret(context.Background(), server.URL, "lookup", "tokens", nil, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Access != "new-access" || saved.Refresh != "new-refresh" {
		t.Fatal("rotated credentials were not persisted")
	}
	if routes.Load() != 0 {
		t.Fatal("classification was sent after cancellation")
	}
}

type oniRouteRoundTripFunc func(*http.Request) (*http.Response, error)

func (f oniRouteRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestOniRouteClassificationDeadlineExceedsWorkerDeadline(t *testing.T) {
	client := &http.Client{
		Timeout: 20 * time.Second,
		Transport: oniRouteRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			deadline, ok := r.Context().Deadline()
			if !ok || time.Until(deadline) <= 30*time.Second {
				t.Error("classification deadline does not allow the worker's 30 seconds")
			}
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"area":"browser","intent":"open"}`)), Request: r}, nil
		}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := oniRoute(ctx, client, oniAccount{origin: "https://example.invalid", token: "token"}, "Open browser", ""); err != nil {
		t.Fatal(err)
	}
}
