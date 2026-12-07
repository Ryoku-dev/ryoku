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
	"sync"
	"time"
)

const dialTimeout = 200 * time.Millisecond

// The liveness probe is a real connection, so resolving the socket per call
// doubled the compositor's accept load and cost a watch stream nine dials to
// start. Keep the result while requests succeed and invalidate it on transport
// errors so a later request can find a restarted compositor.
var (
	socketMemo  string
	socketKey   string
	socketReady bool
	socketMutex sync.Mutex
)

func socketPath() string {
	socketMutex.Lock()
	defer socketMutex.Unlock()
	key := os.Getenv("UMBRIEL_SOCKET") + "\x00" + os.Getenv("XDG_RUNTIME_DIR")
	if socketKey != key {
		socketKey = key
		socketMemo = ""
		socketReady = false
	}
	if !socketReady {
		socketMemo = resolveSocket()
		socketReady = true
	}
	return socketMemo
}

func invalidateSocketPath(path string) {
	key := os.Getenv("UMBRIEL_SOCKET") + "\x00" + os.Getenv("XDG_RUNTIME_DIR")
	socketMutex.Lock()
	defer socketMutex.Unlock()
	if socketKey == key && socketReady && socketMemo == path {
		socketMemo = ""
		socketReady = false
	}
}

// resolveSocket prefers the session's own handle, falls back to the newest live
// socket in the runtime dir, and returns the handle as given when nothing
// answers so the caller's dial reports the real error.
func resolveSocket() string {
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

func instanceHandle() string {
	path := socketPath()
	if !alive(path) {
		invalidateSocketPath(path)
		return ""
	}
	return path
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
		invalidateSocketPath(path)
		return nil, fmt.Errorf("umbriel %s: no socket", body)
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		invalidateSocketPath(path)
		return nil, fmt.Errorf("umbriel %s: %w", body, err)
	}
	defer conn.Close()
	// A compositor that accepts a connection but never answers must not hang a
	// CLI call forever; the Hub has its own timeout, ryoku wm does not.
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write(append(body, '\n')); err != nil {
		invalidateSocketPath(path)
		return nil, fmt.Errorf("umbriel %s: %w", body, err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		invalidateSocketPath(path)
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

// action sends one action as the typed request this build accepts: 0.1.0
// answers a {"cmd":"msg"} envelope with "unknown command: msg" and takes
// {"cmd":"action","action":<name>} with the action's own fields beside it.
// Fields are named per action by Umbriel's action_request, so a caller passes
// the window, output or workspace selector it means rather than a packed
// string.
func action(name string, fields map[string]any) error {
	req := make(map[string]any, len(fields)+2)
	for k, v := range fields {
		req[k] = v
	}
	req["cmd"] = "action"
	req["action"] = name
	_, err := request(req)
	return err
}

func subscribe(events []string) (net.Conn, error) {
	path := socketPath()
	if path == "" {
		invalidateSocketPath(path)
		return nil, fmt.Errorf("umbriel subscribe: no socket")
	}
	body, err := json.Marshal(map[string]any{"cmd": "subscribe", "events": events})
	if err != nil {
		return nil, err
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		invalidateSocketPath(path)
		return nil, err
	}
	if _, err := conn.Write(append(body, '\n')); err != nil {
		invalidateSocketPath(path)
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
