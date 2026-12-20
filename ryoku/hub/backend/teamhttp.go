package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The gate answers on two hostnames: team.ryoku.dev for org members' badges and team designs,
// cards.ryoku.dev for everyone's live cards, Creator designs, submissions and card safety
func teamURL() (string, error) {
	return gateURL("RYOKU_TEAM_URL", "https://team.ryoku.dev")
}
func cardsURL() (string, error) {
	return gateURL("RYOKU_CARDS_URL", "https://cards.ryoku.dev")
}
func gateURL(env, fallback string) (string, error) {
	s := os.Getenv(env)
	if s == "" {
		return fallback, nil
	}
	u, e := url.Parse(s)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("invalid %s", env)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost")) {
		return "", fmt.Errorf("%s requires HTTPS or loopback HTTP", env)
	}
	return strings.TrimRight(s, "/"), nil
}
func teamGet(path string, limit int64) ([]byte, int, error) {
	return teamSend(http.MethodGet, path, "", nil, nil, limit)
}
func teamSend(method, path, contentType string, body []byte, header http.Header, limit int64) ([]byte, int, error) {
	reply, e := teamExchange(method, path, contentType, body, header, limit)
	return reply.body, reply.status, e
}
func teamExchange(method, path, contentType string, body []byte, header http.Header, limit int64) (teamReply, error) {
	base, e := teamURL()
	if e != nil {
		return teamReply{}, e
	}
	return gateExchange(base, method, path, contentType, body, header, limit)
}
func cardsGet(path string, limit int64) ([]byte, int, error) {
	reply, e := cardsExchange(http.MethodGet, path, "", nil, nil, limit)
	return reply.body, reply.status, e
}
func cardsExchange(method, path, contentType string, body []byte, header http.Header, limit int64) (teamReply, error) {
	base, e := cardsURL()
	if e != nil {
		return teamReply{}, e
	}
	return gateExchange(base, method, path, contentType, body, header, limit)
}

// teamReply carries the gate's clock with its answer, so a record can be stamped in the
// gate's time when this computer's clock is off
type teamReply struct {
	header http.Header
	body   []byte
	status int
	date   time.Time
}

func gateExchange(base, method, path, contentType string, body []byte, header http.Header, limit int64) (teamReply, error) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return teamReply{}, errors.New("invalid gate path")
	}
	// errors name the hostname that failed, so a reader can tell the card service from the team's
	host := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	req, e := http.NewRequest(method, base+path, bytes.NewReader(body))
	if e != nil {
		return teamReply{}, e
	}
	req.Header = header.Clone()
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return teamReply{}, e
	}
	defer resp.Body.Close()
	reply := teamReply{status: resp.StatusCode, header: resp.Header}
	reply.date, _ = http.ParseTime(resp.Header.Get("Date"))
	// Cloudflare's bot check answers before the gate does, with a page meant for a browser
	if resp.Header.Get("Cf-Mitigated") == "challenge" {
		return reply, fmt.Errorf("%s: %w: try again in a few minutes, and tell the Ryoku team if it keeps happening", host, errGateChallenged)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil {
		return reply, e
	}
	if int64(len(b)) > limit {
		// the gate's own answers are small; a large refusal is a page from in front of it
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return reply, fmt.Errorf("%s could not be reached (HTTP %d): try again later", host, resp.StatusCode)
		}
		return reply, fmt.Errorf("%s response exceeds %d bytes", host, limit)
	}
	reply.body = b
	return reply, nil
}

var errGateChallenged = errors.New("protection held this request back")

// teamRefusal is the gate's reason for refusing a request, or its HTTP status without one
func teamRefusal(reply teamReply) string {
	var answer struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(reply.body, &answer) == nil && answer.Error != "" {
		return cleanCardText(answer.Error)
	}
	return fmt.Sprintf("HTTP %d", reply.status)
}
func teamCacheDir() (string, error) {
	d, e := os.UserCacheDir()
	if e != nil {
		return "", e
	}
	d = filepath.Join(d, "ryoku", "team")
	e = os.MkdirAll(d, 0700)
	return d, e
}
