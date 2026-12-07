package connect

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

// secret holds characters that every form writes differently: a quote and
// angle brackets for JSON, reserved characters for percent-encoding, and
// bytes that base64 turns into + and / or - and _.
const secret = `s3cr"t<V4lue>?~~/+&=`

// listedForms are the forms a value must never survive in, built here from
// the encoders directly rather than from the code under test.
func listedForms(v string) map[string]string {
	raw := []byte(v)
	return map[string]string{
		"raw":       v,
		"std":       base64.StdEncoding.EncodeToString(raw),
		"std raw":   base64.RawStdEncoding.EncodeToString(raw),
		"url":       base64.URLEncoding.EncodeToString(raw),
		"url raw":   base64.RawURLEncoding.EncodeToString(raw),
		"query":     url.QueryEscape(v),
		"path":      url.PathEscape(v),
		"json html": jsonEscaped(v, true),
		"json":      jsonEscaped(v, false),
		"hex lower": hex.EncodeToString(raw),
		"hex upper": strings.ToUpper(hex.EncodeToString(raw)),
	}
}

func jsonEscaped(v string, html bool) string {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(html)
	encoder.Encode(v)
	quoted := strings.TrimSpace(b.String())
	return quoted[1 : len(quoted)-1]
}

// oneValue is a scrubber for one value that releases its tail only at the
// end, so what it releases depends on nothing but the bytes written.
func oneValue(name, value string) *Scrubber {
	return NewScrubber([]Secret{{Name: name, Value: []byte(value)}}, ScrubOptions{})
}

// pieces is a reader that hands over exactly the pieces it was given.
type pieces [][]byte

func (p *pieces) Read(b []byte) (int, error) {
	for len(*p) > 0 && len((*p)[0]) == 0 {
		*p = (*p)[1:]
	}
	if len(*p) == 0 {
		return 0, io.EOF
	}
	n := copy(b, (*p)[0])
	(*p)[0] = (*p)[0][n:]
	return n, nil
}

// fakeTimers stands in for time.AfterFunc: a timer fires only when the test
// says so.
type fakeTimers struct {
	mu    sync.Mutex
	list  []*fakeTimer
	armed chan struct{}
}

type fakeTimer struct {
	f       func()
	stopped atomic.Bool
}

func (t *fakeTimer) Stop() bool { return !t.stopped.Swap(true) }

func newFakeTimers() *fakeTimers { return &fakeTimers{armed: make(chan struct{}, 1024)} }

func (ft *fakeTimers) after(_ time.Duration, f func()) Stopper {
	t := &fakeTimer{f: f}
	ft.mu.Lock()
	ft.list = append(ft.list, t)
	ft.mu.Unlock()
	ft.armed <- struct{}{}
	return t
}

func (ft *fakeTimers) timer(i int) *fakeTimer {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	if i < 0 {
		i += len(ft.list)
	}
	return ft.list[i]
}

func quietScrubber(ft *fakeTimers, value string) *Scrubber {
	return NewScrubber([]Secret{{Name: "KEY", Value: []byte(value)}}, ScrubOptions{Quiet: DefaultQuiet, AfterFunc: ft.after})
}

func TestScrubberReplacesEveryFormAtEverySplit(t *testing.T) {
	s := oneValue("KEY", secret)
	for label, form := range listedForms(secret) {
		text := "before " + form + " after"
		want := "before [KEY] after"
		if got := s.Text(text); got != want {
			t.Fatalf("%s: Text gave %q, want %q", label, got, want)
		}
		for k := 0; k <= len(text); k++ {
			var out bytes.Buffer
			w := s.Writer(&out)
			io.WriteString(w, text[:k])
			io.WriteString(w, text[k:])
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if out.String() != want {
				t.Fatalf("%s split at %d: writer gave %q, want %q", label, k, out.String(), want)
			}
			got, err := io.ReadAll(s.Reader(&pieces{[]byte(text[:k]), []byte(text[k:])}))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Fatalf("%s split at %d: reader gave %q, want %q", label, k, got, want)
			}
		}
	}
}

func TestScrubberOneByteAtATime(t *testing.T) {
	s := oneValue("KEY", secret)
	var parts []string
	for _, form := range listedForms(secret) {
		parts = append(parts, "x "+form+" y")
	}
	text := strings.Join(parts, "\n")
	got, err := io.ReadAll(s.Reader(iotest.OneByteReader(strings.NewReader(text))))
	if err != nil {
		t.Fatal(err)
	}
	for label, form := range listedForms(secret) {
		if bytes.Contains(got, []byte(form)) {
			t.Fatalf("%s form survived: %q", label, got)
		}
	}
	if string(got) != s.Text(text) {
		t.Fatalf("streamed %q differs from whole %q", got, s.Text(text))
	}
}

// A value inside a longer binary text is encoded together with its
// neighbours; the characters only the value decides must still go, wherever
// in a 3-byte group it starts.
func TestScrubberBase64InsideLongerText(t *testing.T) {
	value := "tok_\xfb\xff\xfe_9QzR2wX7vLm"
	s := oneValue("KEY", value)
	encodings := map[string]*base64.Encoding{
		"std": base64.StdEncoding, "std raw": base64.RawStdEncoding,
		"url": base64.URLEncoding, "url raw": base64.RawURLEncoding,
	}
	for before := range 3 {
		for after := range 3 {
			blob := append(append(bytes.Repeat([]byte{0xfb}, before), value...), bytes.Repeat([]byte{0xff}, after)...)
			skip := (3 - before) % 3
			n := (len(value) - skip) / 3 * 3
			for label, enc := range encodings {
				middle := enc.WithPadding(base64.NoPadding).EncodeToString([]byte(value)[skip : skip+n])
				got := s.Text("data:" + enc.EncodeToString(blob) + ";")
				if strings.Contains(got, middle) || !strings.Contains(got, "[KEY]") {
					t.Fatalf("%s, %d bytes before, %d after: %q still shows %q", label, before, after, got, middle)
				}
			}
		}
	}
}

func TestScrubberLeavesShortValuesAndOtherTextAlone(t *testing.T) {
	text := "abc12 is a word here, and so is abc123x"
	if got := oneValue("KEY", "abc12").Text(text); got != text {
		t.Fatalf("a five-byte value changed the text: %q", got)
	}
	if got := oneValue("KEY", secret).Text(text); got != text {
		t.Fatalf("text without the value changed: %q", got)
	}
}

// releasedAfterEachWrite writes input one byte at a time and records how
// many bytes had come out after each write, and after Close.
func releasedAfterEachWrite(s *Scrubber, input []byte) []int {
	var out bytes.Buffer
	w := s.Writer(&out)
	counts := make([]int, 0, len(input)+1)
	for i := range input {
		w.Write(input[i : i+1])
		counts = append(counts, out.Len())
	}
	w.Close()
	return append(counts, out.Len())
}

// Someone who controls part of an output, such as an endpoint that echoes
// what it is sent, must learn nothing from when bytes come out: typing the
// start of the value has to look exactly like typing anything else.
func TestReleasedBytesDoNotDependOnTheValue(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
	random := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[rng.IntN(len(alphabet))]
		}
		return b
	}
	for range 200 {
		value := random(minScrubbed + rng.IntN(40))
		s := NewScrubber([]Secret{{Name: "KEY", Value: value}}, ScrubOptions{})
		preamble := random(rng.IntN(24))
		for k := 1; k < len(value); k++ {
			guess := append(slices.Clone(preamble), value[:k]...)
			other := append(slices.Clone(preamble), random(k)...)
			a, b := releasedAfterEachWrite(s, guess), releasedAfterEachWrite(s, other)
			if !slices.Equal(a, b) {
				t.Fatalf("value %q: writing its first %d bytes released %v, other bytes released %v", value, k, a, b)
			}
		}
	}
}

func TestNoPartialValueIsReplacedAtTheEnd(t *testing.T) {
	input := "hello " + secret[:len(secret)-1]
	var out bytes.Buffer
	w := oneValue("KEY", secret).Writer(&out)
	io.WriteString(w, input)
	w.Close()
	if out.String() != input {
		t.Fatalf("the end of the stream came out as %q, want it as written", out.String())
	}
	if got := oneValue("KEY", secret).Text(input); got != input {
		t.Fatalf("Text changed a partial value: %q", got)
	}
}

func TestValueHoldingAnotherIsReplacedWhole(t *testing.T) {
	s := NewScrubber([]Secret{
		{Name: "DB_PASSWORD", Value: []byte("s3cretpw99")},
		{Name: "DB_URL", Value: []byte("postgres://user:s3cretpw99@host")},
	}, ScrubOptions{})
	text := "url=postgres://user:s3cretpw99@host pw=s3cretpw99"
	want := "url=[DB_URL] pw=[DB_PASSWORD]"
	if got := s.Text(text); got != want {
		t.Fatalf("Text gave %q, want %q", got, want)
	}
	got, err := io.ReadAll(s.Reader(iotest.OneByteReader(strings.NewReader(text))))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("streamed %q, want %q", got, want)
	}
}

func TestQuietReleasesTheHeldTail(t *testing.T) {
	ft := newFakeTimers()
	var out bytes.Buffer
	w := quietScrubber(ft, secret).Writer(&out)
	io.WriteString(w, "prompt> ")
	if out.Len() != 0 {
		t.Fatalf("released %q before the quiet time", out.String())
	}
	ft.timer(-1).f()
	if out.String() != "prompt> " {
		t.Fatalf("after the quiet time the output is %q", out.String())
	}
	io.WriteString(w, "ls")
	ft.timer(0).f()
	if out.String() != "prompt> " {
		t.Fatalf("a stale timer released %q", out.String())
	}
	ft.timer(-1).f()
	if out.String() != "prompt> ls" {
		t.Fatalf("after the second quiet time the output is %q", out.String())
	}
	w.Close()
}

func TestValueSplitInsideTheQuietTimeIsReplaced(t *testing.T) {
	for k := 1; k < len(secret); k++ {
		ft := newFakeTimers()
		var out bytes.Buffer
		w := quietScrubber(ft, secret).Writer(&out)
		io.WriteString(w, "x "+secret[:k])
		io.WriteString(w, secret[k:]+" end")
		w.Close()
		if out.String() != "x [KEY] end" {
			t.Fatalf("split at %d came out as %q", k, out.String())
		}
	}
}

// The known limit: a value that arrives in pieces further apart than the
// quiet time is passed on as it is.
func TestValueSplitAcrossTheQuietTimeIsReleasedAsItIs(t *testing.T) {
	ft := newFakeTimers()
	var out bytes.Buffer
	w := quietScrubber(ft, secret).Writer(&out)
	io.WriteString(w, "x "+secret[:5])
	ft.timer(-1).f()
	io.WriteString(w, secret[5:])
	w.Close()
	if out.String() != "x "+secret {
		t.Fatalf("came out as %q", out.String())
	}
}

func TestReaderQuietReleaseWhileTheSourceWaits(t *testing.T) {
	ft := newFakeTimers()
	src, feed := io.Pipe()
	defer feed.Close()
	r := quietScrubber(ft, secret).Reader(src)
	defer r.Close()
	go io.WriteString(feed, "prompt> ")
	select {
	case <-ft.armed:
	case <-time.After(5 * time.Second):
		t.Fatal("the reader never took the bytes")
	}
	go ft.timer(-1).f()
	got := make(chan string, 1)
	go func() {
		b := make([]byte, 8)
		n, _ := io.ReadFull(r, b)
		got <- string(b[:n])
	}()
	select {
	case s := <-got:
		if s != "prompt> " {
			t.Fatalf("read %q", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the held tail was not released while the source waited")
	}
}
