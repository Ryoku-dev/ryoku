package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOniActionUsesLinkedAccount(t *testing.T) {
	startCardAccountTestKeyring(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	const accountID = "ra_abcdefgh12345678"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer account-token" {
			t.Error("wrong account token")
		}
		switch r.URL.Path {
		case "/v1/account":
			_, _ = w.Write([]byte(`{"account":{"id":"` + accountID + `"}}`))
		case "/v1/oni/actions":
			_, _ = w.Write([]byte(`{"result":"Rewritten."}`))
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
	var output bytes.Buffer
	if err := oniActionCommand(strings.NewReader(`{"action":"rewrite","text":"hello"}`), &output); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Result string `json:"result"`
	}
	if json.Unmarshal(output.Bytes(), &reply) != nil || reply.Result != "Rewritten." {
		t.Fatalf("unexpected reply: %s", output.String())
	}
}

func TestOniActionSendsSelectionWithAccountToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/oni/actions" || r.Header.Get("Authorization") != "Bearer account-token" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 3 || body["action"] != "translate" || body["language"] != "French" || body["text"] != "Hello, world." {
			t.Errorf("unexpected payload: %v", body)
		}
		_, _ = w.Write([]byte(`{"result":"Bonjour, le monde."}`))
	}))
	defer server.Close()
	result, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "account-token", oniTextRequest{Action: "translate", Language: "French", Text: "Hello, world."})
	if err != nil || result != "Bonjour, le monde." {
		t.Fatalf("result %q: %v", result, err)
	}
}

func TestOniImageActionUsesAccountAndSendsOnlyImage(t *testing.T) {
	const image = "iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAHElEQVR4nGP4TyJgoKcGBgbsaFQDfTUQB4aDBgDAen2fpitsVAAAAABJRU5ErkJggg=="
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if r.Header.Get("Authorization") != "Bearer account-token" || json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 2 || string(body["action"]) != `"describe_image"` {
			t.Error("unexpected image request")
		}
		_, _ = w.Write([]byte(`{"result":"A test image."}`))
	}))
	defer server.Close()
	result, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "account-token", oniTextRequest{Action: "describe_image", Image: &oniImage{MIME: "image/png", Data: image}})
	if err != nil || result != "A test image." {
		t.Fatalf("image result %q: %v", result, err)
	}
}

func TestOniImageCountSendsObject(t *testing.T) {
	const image = "iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAHElEQVR4nGP4TyJgoKcGBgbsaFQDfTUQB4aDBgDAen2fpitsVAAAAABJRU5ErkJggg=="
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body oniTextRequest
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Mode != "count_objects" || body.Subject != "cars" {
			t.Errorf("unexpected count request: %#v", body)
		}
		_, _ = w.Write([]byte(`{"result":"Two cars."}`))
	}))
	defer server.Close()
	req := oniTextRequest{Action: "describe_image", Mode: "count_objects", Subject: " cars ", Image: &oniImage{MIME: "image/png", Data: image}}
	if got, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", req); err != nil || got != "Two cars." {
		t.Fatalf("count result %q: %v", got, err)
	}
	req.Subject = " "
	if _, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", req); err == nil {
		t.Fatal("empty object name accepted")
	}
}

func TestOniGuideAction(t *testing.T) {
	const image = "iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAHElEQVR4nGP4TyJgoKcGBgbsaFQDfTUQB4aDBgDAen2fpitsVAAAAABJRU5ErkJggg=="
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body oniTextRequest
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Mode != "guide_screen" || len(body.Controls) != 1 || body.Controls[0].Label != "Settings" {
			t.Errorf("unexpected guide request: %#v", body)
		}
		_, _ = w.Write([]byte(`{"result":"{\"instruction\":\"Open settings\",\"target\":\"c1\"}"}`))
	}))
	defer server.Close()
	req := oniTextRequest{Action: "describe_image", Mode: "guide_screen", Subject: "Open settings", Image: &oniImage{MIME: "image/png", Data: image}, Controls: []oniGuideControl{{ID: "c1", Label: "Settings"}}}
	if got, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", req); err != nil || !strings.Contains(got, "Open settings") {
		t.Fatalf("guide result %q: %v", got, err)
	}
	req.Controls = nil
	if _, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", req); err == nil {
		t.Fatal("guide without accessible controls was accepted")
	}
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"reason":"guide_restricted"}}`))
	}))
	defer denied.Close()
	req.Controls = []oniGuideControl{{ID: "c1", Label: "Settings"}}
	if _, err := oniRunTextAction(context.Background(), denied.Client(), denied.URL, "token", req); err == nil || err.Error() != "Oni cannot guide sensitive or destructive actions" {
		t.Fatalf("restricted guide did not explain the refusal: %v", err)
	}
}

func TestOniMachineAction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body oniTextRequest
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Action != "machine" || body.Context != "disk output" {
			t.Errorf("unexpected machine request: %#v", body)
		}
		_, _ = w.Write([]byte(`{"result":"{\"kind\":\"answer\",\"text\":\"Disk is healthy\"}"}`))
	}))
	defer server.Close()
	req := oniTextRequest{Action: "machine", Text: "Check disk", Context: "disk output"}
	if got, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", req); err != nil || !strings.Contains(got, "Disk is healthy") {
		t.Fatalf("machine result %q: %v", got, err)
	}
	req.Context = strings.Repeat("x", 8001)
	if _, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", req); err == nil {
		t.Fatal("accepted oversized machine context")
	}
}

func TestOniImageIsResizedAndValidated(t *testing.T) {
	const small = "iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAHElEQVR4nGP4TyJgoKcGBgbsaFQDfTUQB4aDBgDAen2fpitsVAAAAABJRU5ErkJggg=="
	prepared, err := oniPrepareImage(&oniImage{MIME: "image/png", Data: small})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(prepared.Data)))
	if err != nil || cfg.Width < 280 || cfg.Height < 280 || cfg.Width > 1568 || cfg.Height > 1568 {
		t.Fatalf("image dimensions: %#v, %v", cfg, err)
	}
	if _, err := oniPrepareImage(&oniImage{MIME: "image/png", Data: base64.StdEncoding.EncodeToString([]byte("not an image"))}); err == nil {
		t.Fatal("invalid image accepted")
	}
}

func TestOniActionRejectsInvalidInputBeforeNetwork(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected network request") }))
	defer server.Close()
	for _, req := range []oniTextRequest{{Action: "unknown", Text: "hello"}, {Action: "rewrite", Text: "  "}, {Action: "translate", Text: "hello"}, {Action: "rewrite", Text: strings.Repeat("a", 12001)}, {Action: "describe_image", Image: &oniImage{MIME: "image/png", Data: "invalid"}}} {
		if _, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", req); err == nil {
			t.Errorf("accepted invalid request: %q", req.Action)
		}
	}
}

func TestOniActionTextByteBoundary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":"Done."}`))
	}))
	defer server.Close()
	for _, tc := range []struct {
		text    string
		allowed bool
	}{
		{strings.Repeat("a", 12000), true},
		{strings.Repeat("é", 6000), true},
		{strings.Repeat("a", 12001), false},
		{strings.Repeat("é", 6000) + "a", false},
	} {
		_, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", oniTextRequest{Action: "rewrite", Text: tc.text})
		if tc.allowed && err != nil {
			t.Fatalf("accepted boundary rejected: %v", err)
		}
		if !tc.allowed && (err == nil || err.Error() != "Select some text (up to 12,000 bytes)") {
			t.Fatalf("over-limit error: %v", err)
		}
	}
}

func TestOniActionConsentDenial(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"type":"forbidden","message":"private details","reason":"consent_required"}}`))
	}))
	defer server.Close()
	_, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", oniTextRequest{Action: "rewrite", Text: "sample"})
	if err == nil || err.Error() != "Review and accept the current terms in your Ryoku Account" {
		t.Fatalf("consent denial: %v", err)
	}
}

func TestOniActionHeldAccountDenial(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"type":"forbidden","reason":"account_on_hold"}}`))
	}))
	defer server.Close()
	_, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", oniTextRequest{Action: "rewrite", Text: "sample"})
	if err == nil || err.Error() != "Oni access is on hold; contact Ryoku support" {
		t.Fatalf("held account denial: %v", err)
	}
}

func TestOniActionErrorsDoNotExposeResponse(t *testing.T) {
	for _, tc := range []struct {
		code int
		want string
	}{{403, "does not have Oni access"}, {429, "usage limit reached"}, {400, "HTTP 400"}, {200, "no readable text"}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.code)
			_, _ = w.Write([]byte("private response"))
		}))
		_, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", oniTextRequest{Action: "rewrite", Text: "sample"})
		server.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private response") {
			t.Fatalf("status %d: %v", tc.code, err)
		}
	}
}

func TestOniActionDoesNotFollowRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("token sent to redirect") }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	if _, err := oniRunTextAction(context.Background(), server.Client(), server.URL, "token", oniTextRequest{Action: "rewrite", Text: "hello"}); err == nil {
		t.Fatal("redirect accepted")
	}
}
