package connect

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"sync"
	"time"
	"unicode/utf8"
)

// minScrubbed is the shortest value the scrubber replaces. A shorter one
// would match ordinary words and numbers all through an output, and where
// the replacements fell would say more about the value than replacing it
// hides.
const minScrubbed = 6

// DefaultQuiet suits a terminal or a streamed answer: short enough that a
// prompt or the last line of an answer shows at once, long enough that a
// value written in one go arrives whole.
const DefaultQuiet = 20 * time.Millisecond

// Secret is one value to hide, shown as [Name].
type Secret struct {
	Name  string
	Value []byte
}

// Stopper stops a timer; *time.Timer is one.
type Stopper interface{ Stop() bool }

// ScrubOptions set how a scrubber's streams release what they hold back.
type ScrubOptions struct {
	// Quiet is how long a Reader or Writer waits for a new byte before it
	// releases the tail it holds back. 0 releases it only at the end.
	Quiet time.Duration
	// AfterFunc starts the quiet timer; nil uses time.AfterFunc.
	AfterFunc func(d time.Duration, f func()) Stopper
}

// Scrubber replaces every form of a set of values in a text or a stream
// with [NAME].
//
// Nothing it releases depends on the values except a whole form being
// replaced: a stream always holds back the last bytes it saw, as many as
// the longest form less one, whatever they are, and releases them at the
// end or after the quiet time with whole forms replaced and nothing else.
// So output that echoes input cannot be used to test guesses one character
// at a time. Two limits remain. A value that arrives in pieces further
// apart than the quiet time is not hidden, and a whole correct guess is
// still confirmed by its replacement, so scrubbing is a net for accidents,
// not a guarantee. Values under six bytes are not hidden.
//
// A Scrubber does not change after it is made and is safe to share; each
// Reader and Writer keeps its own state.
type Scrubber struct {
	// forms are sorted longest first across every value, so the first whole
	// match at a position is the longest one and a value holding another is
	// replaced whole.
	forms     []form
	byFirst   [256][]int
	longest   int
	quiet     time.Duration
	afterFunc func(d time.Duration, f func()) Stopper
}

type form struct{ text, replacement []byte }

// NewScrubber makes a scrubber for every secret at once.
func NewScrubber(secrets []Secret, opts ScrubOptions) *Scrubber {
	s := &Scrubber{quiet: opts.Quiet, afterFunc: opts.AfterFunc}
	if s.afterFunc == nil {
		s.afterFunc = func(d time.Duration, f func()) Stopper { return time.AfterFunc(d, f) }
	}
	for _, secret := range secrets {
		if len(secret.Value) < minScrubbed {
			continue
		}
		replacement := []byte("[" + secret.Name + "]")
		for _, text := range valueForms(secret.Value) {
			if len(text) > 0 {
				s.forms = append(s.forms, form{text: text, replacement: replacement})
			}
		}
	}
	// longest first; equal forms meet and only the first is kept, compared
	// as bytes so no form is ever copied into a string that cannot be wiped
	slices.SortStableFunc(s.forms, func(a, b form) int {
		if len(a.text) != len(b.text) {
			return len(b.text) - len(a.text)
		}
		return bytes.Compare(a.text, b.text)
	})
	kept := s.forms[:0]
	for _, f := range s.forms {
		if len(kept) > 0 && bytes.Equal(kept[len(kept)-1].text, f.text) {
			clear(f.text)
			continue
		}
		kept = append(kept, f)
	}
	clear(s.forms[len(kept):])
	s.forms = kept
	s.index()
	return s
}

func (s *Scrubber) index() {
	s.byFirst = [256][]int{}
	s.longest = 0
	for i, f := range s.forms {
		s.byFirst[f.text[0]] = append(s.byFirst[f.text[0]], i)
		s.longest = max(s.longest, len(f.text))
	}
}

// Size is how many bytes the forms take, for sizing the memory MoveTo
// takes them into.
func (s *Scrubber) Size() int {
	n := 0
	for _, f := range s.forms {
		n += len(f.text)
	}
	return n
}

// MoveTo copies every form into memory that alloc hands out, such as a
// locked block, and wipes the copy it held. On an error the forms not yet
// moved stay where they were.
func (s *Scrubber) MoveTo(alloc func(n int) ([]byte, error)) error {
	for i := range s.forms {
		moved, err := alloc(len(s.forms[i].text))
		if err != nil {
			return err
		}
		copy(moved, s.forms[i].text)
		clear(s.forms[i].text)
		s.forms[i].text = moved
	}
	return nil
}

// Wipe zeroes every form, so no copy of a value stays in the scrubber;
// afterwards it replaces nothing. The caller makes sure no Text, Reader or
// Writer of it runs meanwhile.
func (s *Scrubber) Wipe() {
	for _, f := range s.forms {
		clear(f.text)
	}
	s.forms = nil
	s.index()
}

// NewValueScrubber makes a scrubber for one value with the default quiet
// time.
func NewValueScrubber(name string, value []byte) *Scrubber {
	return NewScrubber([]Secret{{Name: name, Value: value}}, ScrubOptions{Quiet: DefaultQuiet})
}

// valueForms are the ways a value comes back inside an output: as it is; in
// base64 with both alphabets, with and without padding; as the part of a
// longer base64 text that the value alone decides, at each of the three
// places it can start within a 3-byte group; percent-encoded for a query and
// for a path; escaped in a JSON string, with and without HTML escaping; and
// in lower and upper hex.
func valueForms(v []byte) [][]byte {
	forms := [][]byte{
		bytes.Clone(v),
		base64.StdEncoding.AppendEncode(nil, v),
		base64.RawStdEncoding.AppendEncode(nil, v),
		base64.URLEncoding.AppendEncode(nil, v),
		base64.RawURLEncoding.AppendEncode(nil, v),
	}
	// skip is how many leading bytes of the value share their 3-byte group
	// with whatever came before it. The rest, cut to whole groups, encodes to
	// characters no neighbour changes. A slice under minScrubbed bytes is
	// left out for the same reason a short value is.
	for skip := range 3 {
		n := (len(v) - skip) / 3 * 3
		if n < minScrubbed {
			continue
		}
		middle := v[skip : skip+n]
		forms = append(forms, base64.RawStdEncoding.AppendEncode(nil, middle), base64.RawURLEncoding.AppendEncode(nil, middle))
	}
	forms = append(forms, []byte(url.QueryEscape(string(v))), []byte(url.PathEscape(string(v))))
	if utf8.Valid(v) {
		for _, html := range []bool{true, false} {
			var b bytes.Buffer
			encoder := json.NewEncoder(&b)
			encoder.SetEscapeHTML(html)
			if encoder.Encode(string(v)) == nil {
				quoted := bytes.TrimSuffix(b.Bytes(), []byte("\n"))
				forms = append(forms, bytes.Clone(quoted[1:len(quoted)-1]))
			}
		}
	}
	lower := hex.AppendEncode(nil, v)
	return append(forms, lower, bytes.ToUpper(lower))
}

// Text returns text with every whole form replaced.
func (s *Scrubber) Text(text string) string {
	if len(s.forms) == 0 || text == "" {
		return text
	}
	out, _ := s.replace(nil, []byte(text), len(text))
	return string(out)
}

// replace appends data to out with every whole form that starts before
// limit replaced, and returns the index of the first byte it did not take.
// Only a whole form ever changes what it does.
func (s *Scrubber) replace(out, data []byte, limit int) ([]byte, int) {
	emitted, i := 0, 0
	for i < limit {
		matched := -1
		for _, k := range s.byFirst[data[i]] {
			text := s.forms[k].text
			if len(text) <= len(data)-i && bytes.Equal(data[i:i+len(text)], text) {
				matched = k
				break
			}
		}
		if matched < 0 {
			i++
			continue
		}
		out = append(out, data[emitted:i]...)
		out = append(out, s.forms[matched].replacement...)
		i += len(s.forms[matched].text)
		emitted = i
	}
	return append(out, data[emitted:i]...), i
}

// stream is the scrubbing state of one output that arrives in pieces: the
// tail it holds back.
type stream struct {
	s    *Scrubber
	held []byte
}

// feed appends what can be released of the held tail and p: everything but
// the last bytes, as many as the longest form less one, with whole forms
// replaced. Every form starting before that point fits in what was seen, so
// no decision waits on what the bytes are.
func (st *stream) feed(out, p []byte) []byte {
	data := p
	if len(st.held) > 0 {
		st.held = append(st.held, p...)
		data = st.held
	}
	limit := len(data) - max(st.s.longest-1, 0)
	out, i := st.s.replace(out, data, max(limit, 0))
	st.held = append(st.held[:0], data[i:]...)
	return out
}

// release appends the held tail with whole forms replaced and empties it.
func (st *stream) release(out []byte) []byte {
	out, _ = st.s.replace(out, st.held, len(st.held))
	st.held = st.held[:0]
	return out
}

var errWriterClosed = errors.New("The scrubbing writer is closed.")

// Writer returns a writer that scrubs what it is given and writes the rest
// on to w. With a quiet time, the held tail is written to w from a timer
// when no new byte came in time; writes to w from one Writer never overlap.
// Close writes what is still held; it does not close w. A failed write to w
// fails every later call.
func (s *Scrubber) Writer(w io.Writer) io.WriteCloser {
	return &scrubWriter{st: stream{s: s}, w: w}
}

type scrubWriter struct {
	mu     sync.Mutex
	st     stream
	w      io.Writer
	out    []byte
	timer  Stopper
	gen    uint64
	err    error
	closed bool
}

func (sw *scrubWriter) Write(p []byte) (int, error) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.closed {
		return 0, errWriterClosed
	}
	if sw.err != nil {
		return 0, sw.err
	}
	sw.stopTimer()
	sw.out = sw.st.feed(sw.out[:0], p)
	if err := sw.emit(); err != nil {
		return 0, err
	}
	if q := sw.st.s.quiet; q > 0 {
		gen := sw.gen
		sw.timer = sw.st.s.afterFunc(q, func() { sw.quietRelease(gen) })
	}
	return len(p), nil
}

// stopTimer stops the quiet timer and makes a callback already on its way
// do nothing.
func (sw *scrubWriter) stopTimer() {
	if sw.timer != nil {
		sw.timer.Stop()
		sw.timer = nil
	}
	sw.gen++
}

func (sw *scrubWriter) quietRelease(gen uint64) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.closed || sw.err != nil || gen != sw.gen {
		return
	}
	sw.timer = nil
	sw.out = sw.st.release(sw.out[:0])
	sw.emit()
}

func (sw *scrubWriter) emit() error {
	if len(sw.out) == 0 {
		return nil
	}
	if _, err := sw.w.Write(sw.out); err != nil {
		sw.err = err
		return err
	}
	return nil
}

func (sw *scrubWriter) Close() error {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.closed {
		return nil
	}
	sw.closed = true
	sw.stopTimer()
	if sw.err != nil {
		return sw.err
	}
	sw.out = sw.st.release(sw.out[:0])
	return sw.emit()
}

// abort closes the writer without releasing the held tail.
func (sw *scrubWriter) abort() {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.closed = true
	sw.stopTimer()
	sw.st.held = sw.st.held[:0]
}

// Reader returns a reader that yields what r yields, scrubbed. It reads r
// on its own goroutine so the quiet release can hand over the held tail
// while r is still waiting for more. Close stops that goroutine once r
// returns; it does not close r. When r fails, the held tail is dropped and
// the failure is returned.
func (s *Scrubber) Reader(r io.Reader) io.ReadCloser {
	pr, pw := io.Pipe()
	sw := &scrubWriter{st: stream{s: s}, w: pw}
	go func() {
		if _, err := io.Copy(sw, r); err != nil {
			sw.abort()
			pw.CloseWithError(err)
			return
		}
		pw.CloseWithError(sw.Close())
	}()
	return pr
}
