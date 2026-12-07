package logbook

import (
	"errors"
	"os"
	"strings"
	"sync"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// History limits: how many prompts are kept and how long each may be.
const (
	HistoryLen   = 20
	HistoryBytes = 2000
)

// history is history.json: a JSON array of the prompts asked from the
// desktop, newest first.
type history struct {
	mu   sync.Mutex
	path string
}

func (h *history) readLocked() []string {
	var list []string
	if err := settings.ReadFile(h.path, &list); err != nil {
		return []string{}
	}
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s != "" && len(out) < HistoryLen {
			out = append(out, s)
		}
	}
	return out
}

// History returns the prompts asked from the desktop, newest first.
func (l *Log) History() []string {
	l.history.mu.Lock()
	defer l.history.mu.Unlock()
	return l.history.readLocked()
}

// Remember puts prompt at the top of the ask history, moving it there when
// it was asked before and dropping the oldest past HistoryLen.
func (l *Log) Remember(prompt string) error {
	prompt = cut(strings.ToValidUTF8(strings.TrimSpace(prompt), ""), HistoryBytes)
	if prompt == "" {
		return nil
	}
	h := l.history
	h.mu.Lock()
	defer h.mu.Unlock()
	list := []string{prompt}
	for _, s := range h.readLocked() {
		if s != prompt && len(list) < HistoryLen {
			list = append(list, s)
		}
	}
	return settings.WriteFile(h.path, list)
}

// ClearHistory forgets every prompt.
func (l *Log) ClearHistory() error {
	h := l.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := os.Remove(h.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return wire.NewError(wire.CodeInternal, "Oni could not clear the ask history.")
	}
	return nil
}
