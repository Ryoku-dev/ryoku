package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCardAccountOriginAndScope(t *testing.T) {
	for raw, want := range map[string]string{"https://EXAMPLE.com:443/": "https://example.com", "http://127.0.0.1:8787": "http://127.0.0.1:8787", "https://[::1]:443": "https://[::1]"} {
		got, e := cardAccountOrigin(raw)
		if e != nil || got != want {
			t.Fatalf("origin %q: %q %v", raw, got, e)
		}
	}
	if got := cardAccountScope("http://127.0.0.1:8787"); got != "ryoku-server-b1a61bf29a38ff3642af0dad0785e167" {
		t.Fatal(got)
	}
	for _, raw := range []string{"", "http://example.com", "https://user:secret@example.com", "https://example.com/api", "https://example.com?token=x", "https://example.com#x", "file:///tmp/x", "https://example.com//"} {
		if _, e := cardAccountOrigin(raw); e == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	for _, endpoint := range []string{"https://evil.example/token", "http://issuer.example/token", "https://user@issuer.example/token", "https://issuer.example:444/token", "https://issuer.example/token#x"} {
		if cardAccountEndpoint(endpoint, "https://issuer.example") {
			t.Fatalf("accepted %q", endpoint)
		}
	}
	if !cardAccountEndpoint("https://issuer.example/oauth/token", "https://issuer.example") {
		t.Fatal("same-origin endpoint refused")
	}
}

func TestCardAccountTransportNeverRedirectsSecrets(t *testing.T) {
	var reached atomic.Bool
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached.Store(true) }))
	defer sink.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private-test-token" {
			t.Error("missing authorization")
		}
		http.Redirect(w, r, sink.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	status, e := cardAccountRequest(context.Background(), "GET", source.URL, "private-test-token", "", nil, nil)
	if e == nil || status != 307 || reached.Load() {
		t.Fatalf("redirect leaked authorization: %d %v %v", status, e, reached.Load())
	}
	if strings.Contains(e.Error(), "private-test-token") {
		t.Fatal("credential leaked in error")
	}
}

// The opt-in integration owns its bus, encrypted keyring and daemon lifetimes.
func TestCardAccountRealSecretServiceIsolation(t *testing.T) {
	if os.Getenv("RYOKU_TEST_SECRET_SERVICE") != "1" {
		t.Skip("requires isolated real Secret Service; set RYOKU_TEST_SECRET_SERVICE=1")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	startCardAccountTestKeyring(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	server := "https://native-account-test.invalid"
	token := "native-account-secret-sentinel-" + time.Now().Format("150405.000000000")
	value := cardAccountRecord{Server: server, Access: token, Refresh: token + "refresh"}
	if e := cardAccountSecret(ctx, server, "store", "regression", value, nil); e != nil {
		t.Fatal(e)
	}
	defer cardAccountSecret(context.Background(), server, "clear", "regression", nil, nil)
	var got cardAccountRecord
	if e := cardAccountSecret(ctx, server, "lookup", "regression", nil, &got); e != nil || got.Access != token {
		t.Fatal("real credential retrieval failed", e)
	}
	if e := cardAccountSecret(ctx, "https://another-native-test.invalid", "lookup", "regression", nil, &got); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("credential crossed server scope", e)
	}
	dir, e := cardAccountDir()
	if e != nil {
		t.Fatal(e)
	}
	if e = filepath.WalkDir(dir, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			data, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			if bytes.Contains(data, []byte(token)) {
				t.Fatalf("credential persisted outside Secret Service: %s", path)
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

// Status is sign-in and Ember only: it asks for no card consent, creator or device link, and makes no key.
func TestCardAccountStatusIsSignInAndEmberOnly(t *testing.T) {
	if os.Getenv("RYOKU_TEST_SECRET_SERVICE") != "1" {
		t.Skip("requires isolated real Secret Service; set RYOKU_TEST_SECRET_SERVICE=1")
	}
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	startCardAccountTestKeyring(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	const accountID = "ra_abcdefghijklmnop"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/account":
			json.NewEncoder(w).Encode(map[string]any{"account": map[string]string{"id": accountID}})
		case "/v1/tools":
			json.NewEncoder(w).Encode(map[string]bool{"entitlement": false, "available": false})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("RYOKU_ACCOUNTS_URL", server.URL)
	record := cardAccountRecord{Server: server.URL, Issuer: "https://issuer.example", Endpoint: "https://issuer.example/oauth/token", ClientID: "private-test-client", AccountID: accountID, Access: "private-test-account-access", Expires: time.Now().Add(time.Hour).Unix()}
	if err := cardAccountSecret(ctx, server.URL, "store", "tokens", record, nil); err != nil {
		t.Fatal(err)
	}
	state, err := cardAccountStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	status := state.(map[string]any)
	if status["state"] != "signed_in" || status["accountID"] != accountID {
		t.Fatal("status lost the sign-in", status)
	}
	for _, gone := range []string{"consent", "cardConsentReady", "creator", "devices", "cardID", "selection", "job"} {
		if _, has := status[gone]; has {
			t.Fatal("status still carries a card field", gone)
		}
	}
	if _, err := os.Lstat(filepath.Join(data, "ryoku", "badge", "device.key")); !os.IsNotExist(err) {
		t.Fatal("Account status created a machine signing key", err)
	}
}

// The Hub's usage bar reads `account ember status` before Ryoni ever asked for a key.
func TestAccountEmberStatusMakesTheComputerKeyOnce(t *testing.T) {
	if os.Getenv("RYOKU_TEST_SECRET_SERVICE") != "1" {
		t.Skip("requires isolated real Secret Service; set RYOKU_TEST_SECRET_SERVICE=1")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	startCardAccountTestKeyring(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var minted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/account":
			json.NewEncoder(w).Encode(map[string]any{"account": map[string]string{"id": "ra_abcdefghijklmnop"}})
		case "POST /v1/ember/device":
			minted.Add(1)
			json.NewEncoder(w).Encode(map[string]string{"key": "emb_private-test-device-key"})
		case "GET /v1/ember":
			if r.Header.Get("Authorization") != "Bearer emb_private-test-device-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"active": true, "model": "ember", "usedPercent": 12.5})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("RYOKU_ACCOUNTS_URL", server.URL)
	before, err := accountEmber(ctx, []string{"status"})
	if err != nil || before.(map[string]any)["connected"] != false {
		t.Fatal("signed out must read as not connected, not fail", before, err)
	}
	record := cardAccountRecord{Server: server.URL, Issuer: "https://issuer.example", Endpoint: "https://issuer.example/oauth/token", ClientID: "private-test-client", AccountID: "ra_abcdefghijklmnop", Access: "private-test-account-access", Expires: time.Now().Add(time.Hour).Unix()}
	if err := cardAccountSecret(ctx, server.URL, "store", "tokens", record, nil); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		state, err := accountEmber(ctx, []string{"status"})
		if err != nil {
			t.Fatal(err)
		}
		if status := state.(map[string]any); status["connected"] != true || status["usedPercent"] != 12.5 {
			t.Fatal("status did not show the month's share", status)
		}
	}
	if minted.Load() != 1 {
		t.Fatal("status made a new key on every read", minted.Load())
	}
}

// xdg-open on niri or Hyprland runs a browser that was not open yet in its own foreground;
// sign-in must not wait on it (it hung until its deadline killed the browser).
func TestCardAccountOpenDoesNotWaitForTheBrowser(t *testing.T) {
	bin := t.TempDir()
	opened := filepath.Join(bin, "opened")
	script := "#!/bin/sh\necho \"$1\" > " + opened + "\nexec sleep 30\n"
	if e := os.WriteFile(filepath.Join(bin, "xdg-open"), []byte(script), 0o755); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := time.Now()
	if e := cardAccountOpen(ctx, "https://accounts.example/device"); e != nil {
		t.Fatal(e)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("waited %v for the browser", took)
	}
	if got, _ := os.ReadFile(opened); strings.TrimSpace(string(got)) != "https://accounts.example/device" {
		t.Fatalf("opened %q", got)
	}
	if e := os.WriteFile(filepath.Join(bin, "xdg-open"), []byte("#!/bin/sh\nexit 3\n"), 0o755); e != nil {
		t.Fatal(e)
	}
	if e := cardAccountOpen(ctx, "https://accounts.example/device"); e == nil {
		t.Fatal("a missing browser was not reported")
	}
}
