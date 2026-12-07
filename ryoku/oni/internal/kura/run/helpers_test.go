package run

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"
)

// watch is a writer a test can wait on for some text to appear.
type watch struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	changed chan struct{}
}

func newWatch() *watch { return &watch{changed: make(chan struct{}, 1)} }

func (w *watch) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	select {
	case w.changed <- struct{}{}:
	default:
	}
	return len(p), nil
}

func (w *watch) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func (w *watch) waitFor(t *testing.T, text string) string {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		if s := w.String(); strings.Contains(s, text) {
			return s
		}
		select {
		case <-w.changed:
		case <-deadline:
			t.Fatalf("output never contained %q; got %q", text, w.String())
		}
	}
}
