package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type cityTransport func(*http.Request) (*http.Response, error)

func (f cityTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestIndependentCityForecast(t *testing.T) {
	now := time.Now()
	count := 0
	s := newWxState(nil, nil, make(chan struct{}))
	s.cfg.query = "Original"
	s.now = func() time.Time { return now }
	s.client.Transport = cityTransport(func(r *http.Request) (*http.Response, error) {
		count++
		var body string
		switch r.URL.Host {
		case "geocoding-api.open-meteo.com":
			body = `{"results":[{"latitude":53,"longitude":-2,"name":"Test"}]}`
		case "api.open-meteo.com":
			body = `{"hourly":{"time":["2026-12-12T13:00"],"temperature_2m":[8.2]}}`
		default:
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	run := cityForecast(s)
	if _, err := run([]byte(`{"city":" "}`)); err == nil || count != 0 {
		t.Fatal("empty city used network")
	}
	for _, query := range []string{`{"city":"Test"}`, `{"city":" test "}`} {
		v, err := run([]byte(query))
		if err != nil || v.(wxFrame).City != "Test" || v.(wxFrame).Current.TempC != 8.2 {
			t.Fatalf("unexpected result: %v %v", v, err)
		}
	}
	if count != 2 || s.cfg.query != "Original" || s.loc != nil {
		t.Fatal("cache miss or shared state changed")
	}
	now = now.Add(wxPollInterval)
	if _, err := run([]byte(`{"city":"Test"}`)); err != nil || count != 4 {
		t.Fatal("forecast did not expire")
	}
}
