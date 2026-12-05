package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The Oni log vault. Every ryoku-oni invocation appends one JSON line recording
// who reached for Oni (the invoking process), what they asked for, what came
// back, and how long it took, so it is easy to see how each harness uses the
// Oni system. The vault prunes itself: entries older than oniLogMaxAge are
// dropped, and the file is capped by lines and bytes.

const (
	oniLogMaxAge   = 7 * 24 * time.Hour
	oniLogMaxBytes = 4 << 20
	oniLogMaxLines = 5000
	oniLogSnippet  = 400
)

type oniLogEntry struct {
	Time     string `json:"time"`
	Command  string `json:"command"`
	Args     string `json:"args,omitempty"`
	Invoker  string `json:"invoker,omitempty"`
	Harness  string `json:"harness,omitempty"`
	Model    string `json:"model,omitempty"`
	Request  string `json:"request,omitempty"`
	Response string `json:"response,omitempty"`
	Millis   int64  `json:"ms"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
}

func oniLogDir() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", errors.New("cannot locate the Oni state directory")
		}
		dir = filepath.Join(home, ".local", "state")
	}
	d := filepath.Join(dir, "ryoku", "oni")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	return d, nil
}

func oniLogPath() string {
	d, err := oniLogDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "requests.jsonl")
}

// cappedTee mirrors a stream to an optional writer while keeping a bounded
// prefix of it, so a request or response can be recorded without holding it all.
type cappedTee struct {
	w   io.Writer
	buf []byte
}

func (c *cappedTee) Write(p []byte) (int, error) {
	if len(c.buf) < oniLogSnippet {
		c.buf = append(c.buf, p...)
		if len(c.buf) > oniLogSnippet {
			c.buf = c.buf[:oniLogSnippet]
		}
	}
	if c.w != nil {
		return c.w.Write(p)
	}
	return len(p), nil
}

func (c *cappedTee) String() string { return strings.ReplaceAll(string(c.buf), "\n", " ") }

func oniLogSnippetOf(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > oniLogSnippet {
		return s[:oniLogSnippet]
	}
	return s
}

// parentComm names the process that invoked ryoku-oni, which is how the vault
// attributes a call to the harness (hermes, omp, pi) or the shell daemon.
func parentComm() string {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(os.Getppid()), "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func appendOniLog(e oniLogEntry) {
	path := oniLogPath()
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	line, err := json.Marshal(e)
	if err == nil {
		_, _ = f.Write(append(line, '\n'))
	}
	_ = f.Close()
	pruneOniLog(path)
}

// pruneOniLog drops expired entries and enforces the size and line caps. It only
// does the full rewrite when the oldest entry has expired or the file is over
// budget, so ordinary appends stay cheap.
func pruneOniLog(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	rd := bufio.NewReader(f)
	first, readErr := rd.ReadString('\n')
	oldestOld := false
	if readErr == nil || len(first) > 0 {
		var probe struct {
			Time string `json:"time"`
		}
		if json.Unmarshal([]byte(first), &probe) == nil {
			if t, perr := time.Parse(time.RFC3339, probe.Time); perr == nil && time.Since(t) > oniLogMaxAge {
				oldestOld = true
			}
		}
	}
	st, statErr := f.Stat()
	_ = f.Close()
	overSize := statErr == nil && st.Size() > oniLogMaxBytes
	if !oldestOld && !overSize {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-oniLogMaxAge)
	raw := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	keep := make([]string, 0, len(raw))
	for _, ln := range raw {
		if ln == "" {
			continue
		}
		var probe struct {
			Time string `json:"time"`
		}
		if json.Unmarshal([]byte(ln), &probe) == nil {
			if t, perr := time.Parse(time.RFC3339, probe.Time); perr == nil && t.Before(cutoff) {
				continue
			}
		}
		keep = append(keep, ln)
	}
	if len(keep) > oniLogMaxLines {
		keep = keep[len(keep)-oniLogMaxLines:]
	}
	for len(keep) > 0 {
		total := 0
		for _, ln := range keep {
			total += len(ln) + 1
		}
		if total <= oniLogMaxBytes {
			break
		}
		keep = keep[1:]
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(keep, "\n")+"\n"), 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// logOniInvocation records one ryoku-oni run in the vault.
func logOniInvocation(args []string, start time.Time, req, resp string, err error) {
	if len(args) == 0 || args[0] == "_serve" || args[0] == "log" {
		return
	}
	e := oniLogEntry{
		Time:     start.UTC().Format(time.RFC3339),
		Command:  args[0],
		Args:     oniLogSnippetOf(strings.Join(args[1:], " ")),
		Invoker:  parentComm(),
		Request:  oniLogSnippetOf(req),
		Response: oniLogSnippetOf(resp),
		Millis:   time.Since(start).Milliseconds(),
		OK:       err == nil,
	}
	if err != nil {
		e.Error = err.Error()
	}
	switch args[0] {
	case "ask", "context", "action":
		if sel, selErr := assistantSelection(); selErr == nil {
			e.Harness = sel.id
		}
		e.Model = assistantModelSettings().Model
	}
	appendOniLog(e)
}

// oniLogCommand prints the most recent vault entries, newest last.
func oniLogCommand(args []string, out io.Writer) error {
	n := 20
	if len(args) > 0 {
		if v, err := strconv.Atoi(args[0]); err == nil && v > 0 {
			n = v
		}
	}
	path := oniLogPath()
	if path == "" {
		return errors.New("cannot locate the Oni log")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return writeJSON(out, map[string]any{"entries": []any{}})
		}
		return err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	entries := make([]json.RawMessage, 0, len(lines))
	for _, ln := range lines {
		if ln == "" {
			continue
		}
		entries = append(entries, json.RawMessage(ln))
	}
	return writeJSON(out, map[string]any{"path": path, "entries": entries})
}
