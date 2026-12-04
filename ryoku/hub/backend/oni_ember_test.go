package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOniStatusAccountAccess(t *testing.T) {
	for _, tc := range []struct{ response, state string }{
		{`{"active":true,"source":"paid","usedPercent":42.5,"periodEndsAt":1700000000000,"requests":2,"reason":null}`, "ready"},
		{`{"active":true,"source":"paid","usedPercent":100,"periodEndsAt":1700000000000,"requests":2,"reason":"limit_reached"}`, "limit"},
		{`{"active":true,"source":"paid","usedPercent":20,"periodEndsAt":1700000000000,"requests":2,"reason":"consent_required"}`, "consent_required"},
		{`{"active":true,"source":"paid","usedPercent":20,"periodEndsAt":1700000000000,"requests":2,"reason":"account_on_hold"}`, "account_on_hold"},
		{`{"active":true,"source":"paid","usedPercent":20,"periodEndsAt":1700000000000,"requests":2,"reason":"service_unavailable"}`, "unavailable"},
		{`{"active":false,"source":null,"usedPercent":null,"periodEndsAt":null,"requests":0,"reason":"not_entitled"}`, "not_entitled"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/oni" || r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer account-token" {
				t.Error("incorrect status request")
			}
			_, _ = w.Write([]byte(tc.response))
		}))
		status, err := oniFetchStatus(context.Background(), server.Client(), oniAccount{origin: server.URL, token: "account-token"})
		server.Close()
		if err != nil || status.State != tc.state {
			t.Fatalf("status %q: %v", status.State, err)
		}
	}
}

func TestOniStatusDoesNotInventUsage(t *testing.T) {
	for _, response := range []string{`{}`, `{"active":true,"requests":0,"reason":null}`, `{"active":true,"requests":0,"usedPercent":101,"reason":null}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(response)) }))
		_, err := oniFetchStatus(context.Background(), server.Client(), oniAccount{origin: server.URL, token: "account-token"})
		server.Close()
		if err == nil {
			t.Fatalf("accepted incomplete status %s", response)
		}
	}
}
