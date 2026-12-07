package responses

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var update = flag.Bool("update", false, "rewrite the golden files from the current output")

// golden compares got with testdata/golden/name.
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden file %s is missing: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from its golden file.\n got: %s\nwant: %s", name, clip(got), clip(want))
	}
}

func clip(b []byte) string {
	if len(b) > 4000 {
		return string(b[:4000]) + "..."
	}
	return string(b)
}

// stableIDs makes ids and timestamps deterministic for the test.
func stableIDs(t *testing.T) {
	t.Helper()
	oldID, oldNow := newID, now
	counts := map[string]int{}
	newID = func(prefix string) string {
		counts[prefix]++
		return fmt.Sprintf("%s%04d", prefix, counts[prefix])
	}
	now = func() int64 { return 1767225600 }
	t.Cleanup(func() { newID, now = oldID, oldNow })
}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decodeFixture(t *testing.T, name string) *proto.Inbound {
	t.Helper()
	in, p := New().Decode(http.Header{"Authorization": {"Bearer oni-test"}}, fixture(t, name))
	if p != nil {
		t.Fatalf("decoding %s: %s", name, p.Message)
	}
	return in
}

func indentJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// sseResponse wraps a recorded provider stream as an HTTP response.
func sseResponse(body []byte) *http.Response {
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		Body:       io.NopCloser(bytes.NewReader(body)),
	}
}

// drain reads a stream to its end.
func drain(t *testing.T, s llm.Stream) ([]llm.Delta, llm.Final, error) {
	t.Helper()
	defer s.Close()
	var deltas []llm.Delta
	for {
		d, err := s.Next()
		if err == io.EOF {
			return deltas, s.Final(), nil
		}
		if err != nil {
			return deltas, s.Final(), err
		}
		deltas = append(deltas, d)
	}
}

// event is one parsed event of a Responder's stream.
type event struct {
	name string
	data map[string]any
}

func parseEvents(t *testing.T, body string) []event {
	t.Helper()
	var events []event
	for _, block := range strings.Split(strings.TrimSpace(body), "\n\n") {
		var e event
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				e.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &e.data); err != nil {
					t.Fatalf("event data is not JSON: %s", line)
				}
			}
		}
		events = append(events, e)
	}
	return events
}
