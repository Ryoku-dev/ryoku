package main

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

// A city tile never changes the shared location, sun schedule or system units.
func cityForecast(s *wxState) callFunc {
	type record struct {
		frame wxFrame
		until time.Time
		err   error
	}
	var mu sync.Mutex
	cache := make(map[string]record)
	return func(raw json.RawMessage) (any, error) {
		var req struct {
			City string `json:"city"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		name := strings.Join(strings.Fields(req.City), " ")
		if name == "" || len(name) > 128 {
			return nil, errors.New("invalid city")
		}
		key := strings.ToLower(name)
		mu.Lock()
		defer mu.Unlock()
		now := s.now()
		for k, v := range cache {
			if !now.Before(v.until) {
				delete(cache, k)
			}
		}
		if hit, ok := cache[key]; ok {
			return hit.frame, hit.err
		}
		if len(cache) >= 16 {
			return nil, errors.New("city limit reached")
		}
		r := record{until: now.Add(time.Minute), err: errors.New("city unavailable")}
		loc, _, err := s.geocode(name)
		if err == nil {
			data, _, err := s.fetchForecast(loc.lat, loc.lon)
			if err == nil && len(data.Hourly.Time) > 0 && len(data.Hourly.Temperature2m) == len(data.Hourly.Time) {
				r = record{frame: buildFrame(data, nil, *loc, "celsius", true), until: now.Add(wxPollInterval)}
			}
		}
		cache[key] = r
		return r.frame, r.err
	}
}
