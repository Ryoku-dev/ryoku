package chat

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// testCodec has a fixed clock and id, so answers compare byte for byte.
func testCodec() *Codec {
	return &Codec{now: func() time.Time { return time.Unix(1765000000, 0) }, newID: func() string { return "test" }}
}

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
		t.Fatalf("%v (run with -update to write it)", err)
	}
	if !bytes.Equal(want, got) {
		t.Fatalf("%s differs from the golden file:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func response(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
}

func sse(frames ...string) string {
	var b strings.Builder
	for _, frame := range frames {
		b.WriteString("data: " + frame + "\n\n")
	}
	return b.String()
}

func collect(t *testing.T, stream llm.Stream) ([]llm.Delta, error) {
	t.Helper()
	defer stream.Close()
	var deltas []llm.Delta
	for {
		delta, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return deltas, nil
		}
		if err != nil {
			return deltas, err
		}
		deltas = append(deltas, delta)
	}
}

func indent(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(data, '\n')
}

func decodeOK(t *testing.T, header http.Header, body string) *proto.Inbound {
	t.Helper()
	if header == nil {
		header = http.Header{}
	}
	in, p := testCodec().Decode(header, []byte(body))
	if p != nil {
		t.Fatalf("decode refused: %s", p.Message)
	}
	return in
}
