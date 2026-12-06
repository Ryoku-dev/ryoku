package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const dialTimeout = 200 * time.Millisecond

func socketPath() string {
	if p := os.Getenv("UMBRIEL_SOCKET"); p != "" && alive(p) {
		return p
	}
	if p := liveSocket(); p != "" {
		return p
	}
	return os.Getenv("UMBRIEL_SOCKET")
}

func liveSocket() string {
	rt := os.Getenv("XDG_RUNTIME_DIR")
	if rt == "" {
		return ""
	}
	entries, err := os.ReadDir(rt)
	if err != nil {
		return ""
	}
	var candidates []string
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, "umbriel-") && strings.HasSuffix(n, ".sock") {
			candidates = append(candidates, filepath.Join(rt, n))
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, _ := os.Stat(candidates[i])
		b, _ := os.Stat(candidates[j])
		if a == nil || b == nil {
			return false
		}
		return a.ModTime().After(b.ModTime())
	})
	for _, p := range candidates {
		if alive(p) {
			return p
		}
	}
	return ""
}

func alive(path string) bool {
	if path == "" {
		return false
	}
	c, err := net.DialTimeout("unix", path, dialTimeout)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func live() bool { return alive(socketPath()) }

func instanceHandle() string {
	if !live() {
		return ""
	}
	return socketPath()
}

type reply struct {
	Ok  json.RawMessage `json:"ok"`
	Err string          `json:"err"`
}

var request = sendRequest

func sendRequest(req any) (json.RawMessage, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	path := socketPath()
	if path == "" {
		return nil, fmt.Errorf("umbriel %s: no socket", body)
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		return nil, fmt.Errorf("umbriel %s: %w", body, err)
	}
	defer conn.Close()
	// A compositor that accepts a connection but never answers must not hang a
	// CLI call forever; the Hub has its own timeout, ryoku wm does not.
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write(append(body, '\n')); err != nil {
		return nil, fmt.Errorf("umbriel %s: %w", body, err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("umbriel %s: %w", body, err)
	}
	var r reply
	if err := json.Unmarshal(line, &r); err != nil {
		return nil, fmt.Errorf("umbriel %s: bad reply %q", body, strings.TrimSpace(string(line)))
	}
	if r.Err != "" {
		return nil, fmt.Errorf("umbriel %s: %s", body, r.Err)
	}
	return r.Ok, nil
}

func query(cmd string) (json.RawMessage, error) {
	return request(map[string]any{"cmd": cmd})
}

// actionArgFields names the typed field that carries each action's value.
// Umbriel 0.1.0's action request names its arguments, and rejects the older
// {"cmd":"msg","arg":"<action>:<value>"} form as "unknown command: msg".
var actionArgFields = map[string]string{
	"window-focus":             "window",
	"window-close":             "window",
	"window-toggle-fullscreen": "window",
	"window-toggle-floating":   "window",
	"workspace-switch":         "workspace",
	"output-enable":            "output",
	"output-disable":           "output",
	"window-move-to-workspace": "workspace",
	"dpms-on":                  "output",
	"dpms-off":                 "output",
}

// action sends the typed request this Umbriel build accepts:
// {"cmd":"action","action":"<name>",<field>:<value>}. `umbriel msg` translates
// its positional arguments onto the same per-action fields.
func action(name, value string) error {
	req := map[string]any{"cmd": "action", "action": name}
	switch {
	case value == "":
	case name == "session-quit" && value == "skip-confirmation":
		req["skip_confirmation"] = true
	default:
		field, ok := actionArgFields[name]
		if !ok {
			return fmt.Errorf("action %s: no request field for %q", name, value)
		}
		req[field] = value
	}
	_, err := request(req)
	return err
}

func subscribe(events []string) (net.Conn, error) {
	path := socketPath()
	if path == "" {
		return nil, fmt.Errorf("umbriel subscribe: no socket")
	}
	body, err := json.Marshal(map[string]any{"cmd": "subscribe", "events": events})
	if err != nil {
		return nil, err
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(append(body, '\n')); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func processEnvironmentValue(data []byte, key string) string {
	prefix := key + "="
	for _, field := range strings.Split(string(data), "\x00") {
		if strings.HasPrefix(field, prefix) {
			return strings.TrimPrefix(field, prefix)
		}
	}
	return ""
}
