// Package logbook keeps Oni's request log and builds the activity timeline.
// The daemon records every op it answers in requests.jsonl, private to the
// user. Each line keeps the facts: the op, who asked, the outcome and its
// error code, the duration, the harness and model, and only the argument
// fields the op's allow list names. While the logText setting is on a line
// also keeps the arguments, the error and, for tool calls, asks and
// contexts, a snippet of the request and answer; every kept text is
// redacted and scrubbed. The timeline merges the log with the Gate's
// request rows and Kura's events.
package logbook

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Limits the log prunes itself to.
const (
	MaxAge   = 7 * 24 * time.Hour
	MaxBytes = 4 << 20
	MaxLines = 5000
)

// Options configures a Log. Every field may be left zero.
type Options struct {
	// Path is the request log; empty means paths.Requests().
	Path string
	// HistoryPath is the ask history; empty means paths.History().
	HistoryPath string
	// LogText reports whether snippets of text may be kept; nil reads the
	// logText setting at each record.
	LogText func() bool
	// Scrub runs after redaction on every kept text, so the control role can
	// take out the values Kura holds.
	Scrub func(string) string
	// GateRows and KuraEvents page the other timeline sources newest first,
	// returning up to limit entries older than before (unix milliseconds;
	// zero means now).
	GateRows   func(limit int, before int64) []wire.RequestRow
	KuraEvents func(limit int, before int64) []wire.KuraEvent
	// Names turns a harness id into the name people know it by.
	Names func(harness string) string
	Now   func() time.Time
}

// Log is the request log. It is safe for concurrent use, and several
// processes may write the same file.
type Log struct {
	path     string
	logText  func() bool
	scrub    func(string) string
	gate     func(int, int64) []wire.RequestRow
	kura     func(int, int64) []wire.KuraEvent
	names    func(string) string
	now      func() time.Time
	maxAge   time.Duration
	maxBytes int64
	maxLines int
	history  *history
}

// Record is one op the daemon answered.
type Record struct {
	Time      time.Time
	Op        string
	Args      any
	Requester wire.Requester
	Harness   string
	Model     string
	Request   string
	Response  string
	Ms        int
	OK        bool
	// Error is the sentence a failed op returned and Code its wire code.
	Error string
	Code  string
}

// line is one log line on disk. The field names are those the log has
// always used, so lines written before this revision still read.
type line struct {
	Time    string `json:"time"`
	Command string `json:"command"`
	Args    string `json:"args,omitempty"`
	// Invoker is who the line was work for, in one word: the session's
	// harness, else the harness the caller ran under, else its program.
	Invoker   string            `json:"invoker,omitempty"`
	Requester *wire.Requester   `json:"requester,omitempty"`
	Facts     map[string]string `json:"facts,omitempty"`
	// Harness is the session's harness, which Oni started and vouches for;
	// Via is the harness the caller ran under by its parents' names, a
	// label only, kept apart so the two are never taken for each other.
	Harness  string `json:"harness,omitempty"`
	Via      string `json:"via,omitempty"`
	Model    string `json:"model,omitempty"`
	Request  string `json:"request,omitempty"`
	Response string `json:"response,omitempty"`
	Ms       int    `json:"ms"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
	Code     string `json:"code,omitempty"`
}

// Open prepares the log: its directory becomes 0700 and an existing log
// 0600, whatever an older Oni left them as.
func Open(o Options) (*Log, error) {
	l := &Log{
		path:     o.Path,
		logText:  o.LogText,
		scrub:    o.Scrub,
		gate:     o.GateRows,
		kura:     o.KuraEvents,
		names:    o.Names,
		now:      o.Now,
		maxAge:   MaxAge,
		maxBytes: MaxBytes,
		maxLines: MaxLines,
	}
	if l.path == "" {
		l.path = paths.Requests()
	}
	historyPath := o.HistoryPath
	if historyPath == "" {
		historyPath = paths.History()
	}
	l.history = &history{path: historyPath}
	if l.logText == nil {
		l.logText = func() bool {
			oni, _ := settings.Read()
			return oni.LogText
		}
	}
	if l.now == nil {
		l.now = time.Now
	}
	if err := private(filepath.Dir(l.path)); err != nil {
		return nil, err
	}
	for _, p := range []string{l.path, l.lockPath()} {
		if err := chmodNoFollow(p, 0o600, 0); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("could not make %s private: %w", p, err)
		}
	}
	return l, nil
}

// private makes dir a 0700 directory, creating its parents 0755.
func private(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", filepath.Dir(dir), err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	if err := chmodNoFollow(dir, 0o700, syscall.O_DIRECTORY); err != nil {
		return fmt.Errorf("could not make %s private: %w", dir, err)
	}
	return nil
}

// chmodNoFollow changes the mode of path through a descriptor opened
// without following a symbolic link, so a link planted in its place makes
// the change fail instead of reaching another file.
func chmodNoFollow(path string, mode os.FileMode, flags int) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK|flags, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Chmod(mode)
}

// Path is the file the log writes.
func (l *Log) Path() string { return l.path }

func (l *Log) lockPath() string { return l.path + ".lock" }

// unlogged are ops that only read the log or follow changes: recording
// them would fill the log with its own readers.
var unlogged = map[string]bool{
	wire.OpActivityList: true,
	wire.OpLogTail:      true,
	wire.OpSubscribe:    true,
}

// Record appends e under the logging policy. A log that cannot be written
// loses the line: the op it describes has already happened.
func (l *Log) Record(e Record) {
	if unlogged[e.Op] {
		return
	}
	if e.Time.IsZero() {
		e.Time = l.now()
	}
	data, err := json.Marshal(l.lineOf(e, l.logText()))
	if err != nil {
		return
	}
	_ = l.locked(func() error {
		f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(append(data, '\n'))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		return l.pruneLocked()
	})
}

// locked runs fn holding the exclusive lock every writer of this log takes.
// The lock lives in its own file because pruning renames a new log into
// place, and a lock on the log itself would stay with the old one.
func (l *Log) locked(fn func() error) error {
	f, err := os.OpenFile(l.lockPath(), os.O_CREATE|os.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}

// pruneLocked drops expired lines and enforces the line and byte caps. It
// rewrites the file only when the oldest line has expired or the file is
// over its byte cap, so an ordinary append stays cheap.
func (l *Log) pruneLocked() error {
	f, err := os.Open(l.path)
	if err != nil {
		return err
	}
	first, _ := bufio.NewReader(f).ReadString('\n')
	info, statErr := f.Stat()
	_ = f.Close()
	cutoff := l.now().Add(-l.maxAge)
	expired := false
	if t, ok := lineTime(first); ok && t.Before(cutoff) {
		expired = true
	}
	if !expired && (statErr != nil || info.Size() <= l.maxBytes) {
		return nil
	}
	data, err := os.ReadFile(l.path)
	if err != nil {
		return err
	}
	keep := make([]string, 0, 256)
	for _, ln := range strings.Split(string(data), "\n") {
		if ln == "" {
			continue
		}
		if t, ok := lineTime(ln); ok && t.Before(cutoff) {
			continue
		}
		keep = append(keep, ln)
	}
	if len(keep) > l.maxLines {
		keep = keep[len(keep)-l.maxLines:]
	}
	total := int64(0)
	for _, ln := range keep {
		total += int64(len(ln)) + 1
	}
	for len(keep) > 0 && total > l.maxBytes {
		total -= int64(len(keep[0])) + 1
		keep = keep[1:]
	}
	var out strings.Builder
	for _, ln := range keep {
		out.WriteString(ln)
		out.WriteByte('\n')
	}
	return replace(l.path, []byte(out.String()))
}

// replace writes data to a new 0600 file with a random name beside path
// and renames it over path. The name is created exclusively and never
// through a link, so nothing planted beside the log receives its lines.
func replace(path string, data []byte) error {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"."+hex.EncodeToString(suffix[:])+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0o600)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func lineTime(raw string) (time.Time, bool) {
	var probe struct {
		Time string `json:"time"`
	}
	if json.Unmarshal([]byte(raw), &probe) != nil {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, probe.Time)
	return t, err == nil
}

// lines returns every parsed line, oldest first. A line that does not parse
// is skipped rather than failing the whole log.
func (l *Log) lines() []line {
	data, err := os.ReadFile(l.path)
	if err != nil {
		return nil
	}
	out := make([]line, 0, 256)
	for _, raw := range strings.Split(string(data), "\n") {
		if raw == "" {
			continue
		}
		var ln line
		if json.Unmarshal([]byte(raw), &ln) != nil {
			continue
		}
		out = append(out, ln)
	}
	return out
}
