package chat

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ryoku/oni/internal/redact"
	"ryoku/oni/wire"
)

// A kept chat is a folder under Options.Dir named by its id:
//
//	meta.json     the summary and what Oni needs to resume it
//	events.jsonl  one ChatEvent per line
//
// Every string either holds is redacted and then Kura-scrubbed before it
// is written, so a secret a harness printed does not reach the disk. Text
// and thought deltas of one message are merged on the way (a line takes the
// sequence number of its last delta), so a secret split across deltas is
// seen whole; a transcript read back has fewer, longer text events than the
// feed carried. The folder lies in Oni's state, which every shield hides.

// flushAfter is how long merged deltas wait for more before they are
// written.
const flushAfter = 250 * time.Millisecond

// meta is meta.json. Info carries the chat's lineage; Links are the chats
// linked into it, ForkFrom and ForkTitle an exact fork not yet made, and
// Fresh a harness session whose next prompt still owes it a recap.
type meta struct {
	Info       wire.ChatInfo `json:"info"`
	ACPSession string        `json:"acpSession,omitempty"`
	Workspace  string        `json:"workspace"`
	OwnedWork  bool          `json:"ownedWork,omitempty"`
	Seq        int64         `json:"seq"`
	Turn       int           `json:"turn"`
	Links      []string      `json:"links,omitempty"`
	ForkFrom   string        `json:"forkFrom,omitempty"`
	ForkTitle  string        `json:"forkTitle,omitempty"`
	Fresh      bool          `json:"fresh,omitempty"`
}

// store writes one chat's folder. Writes are queued and done in order by
// one goroutine, so cleaning (which may ask the Kura keeper) never holds up
// the chat.
type store struct {
	dir   string
	clean func(string) string
	logf  func(string, ...any)

	mu      sync.Mutex
	queue   []job
	wake    chan struct{}
	done    chan struct{}
	closed  bool
	removed bool
}

type job struct {
	ev   *wire.ChatEvent
	meta *meta
}

// openStore starts the writer of chat id's folder.
func (h *Host) openStore(id string) *store {
	scrub := h.o.Scrub
	s := &store{
		dir: filepath.Join(h.o.Dir, id),
		clean: func(text string) string {
			text = redact.Text(text)
			if scrub != nil {
				text = scrub(text)
			}
			return text
		},
		logf: h.logf,
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}
	go s.run()
	return s
}

func (s *store) push(j job) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.queue = append(s.queue, j)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *store) event(ev wire.ChatEvent) { s.push(job{ev: &ev}) }

func (s *store) meta(m meta) { s.push(job{meta: &m}) }

// close writes what is queued and stops the writer.
func (s *store) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		<-s.done
		return
	}
	s.closed = true
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	<-s.done
}

// remove stops the writer and deletes the folder.
func (s *store) remove() {
	s.mu.Lock()
	s.removed = true
	s.queue = nil
	s.mu.Unlock()
	s.close()
	_ = os.RemoveAll(s.dir)
}

func (s *store) run() {
	defer close(s.done)
	var pending *wire.ChatEvent
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	flush := func() {
		if pending != nil {
			s.append(*pending)
			pending = nil
		}
	}
	for {
		s.mu.Lock()
		jobs := s.queue
		s.queue = nil
		closed, removed := s.closed, s.removed
		s.mu.Unlock()
		if removed {
			return
		}
		for _, j := range jobs {
			if j.meta != nil {
				s.writeMeta(*j.meta)
				continue
			}
			ev := *j.ev
			if merged, ok := merge(pending, ev); ok {
				pending = merged
				continue
			}
			flush()
			if ev.Kind == wire.ChatEvText || ev.Kind == wire.ChatEvThought {
				pending = &ev
				continue
			}
			s.append(ev)
		}
		if closed {
			flush()
			return
		}
		if pending != nil {
			timer.Reset(flushAfter)
		}
		select {
		case <-s.wake:
		case <-timer.C:
			flush()
		}
	}
}

// merge adds ev to pending when both are deltas of one message.
func merge(pending *wire.ChatEvent, ev wire.ChatEvent) (*wire.ChatEvent, bool) {
	if pending == nil || pending.Kind != ev.Kind {
		return nil, false
	}
	var a, b wire.ChatTextData
	if json.Unmarshal(pending.Data, &a) != nil || json.Unmarshal(ev.Data, &b) != nil || a.Message != b.Message {
		return nil, false
	}
	a.Delta += b.Delta
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, false
	}
	out := ev
	out.Data = raw
	return &out, true
}

func (s *store) ensureDir() bool {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		s.logf("could not make %s: %v", s.dir, err)
		return false
	}
	return true
}

// append writes one cleaned event line.
func (s *store) append(ev wire.ChatEvent) {
	if !s.ensureDir() {
		return
	}
	ev.Data = cleanJSON(ev.Data, s.clean)
	line, err := json.Marshal(ev)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(s.dir, "events.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		s.logf("could not keep a chat event: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		s.logf("could not keep a chat event: %v", err)
	}
}

// writeMeta replaces meta.json.
func (s *store) writeMeta(m meta) {
	if !s.ensureDir() {
		return
	}
	m.Info.Title = s.clean(m.Info.Title)
	m.Info.Preview = s.clean(m.Info.Preview)
	m.Info.Error = s.clean(m.Info.Error)
	m.Info.Activity = s.clean(m.Info.Activity)
	m.ForkTitle = s.clean(m.ForkTitle)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(s.dir, ".meta-*")
	if err != nil {
		s.logf("could not keep a chat summary: %v", err)
		return
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), filepath.Join(s.dir, "meta.json")) != nil {
		_ = os.Remove(tmp.Name())
		s.logf("could not keep a chat summary")
	}
}

// cleanJSON runs clean over every string in a JSON value.
func cleanJSON(raw json.RawMessage, clean func(string) string) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return raw
	}
	out, err := json.Marshal(cleanValue(v, clean))
	if err != nil {
		return raw
	}
	return out
}

func cleanValue(v any, clean func(string) string) any {
	switch t := v.(type) {
	case string:
		return clean(t)
	case []any:
		for i := range t {
			t[i] = cleanValue(t[i], clean)
		}
	case map[string]any:
		for k := range t {
			t[k] = cleanValue(t[k], clean)
		}
	}
	return v
}

// readEvents reads a kept transcript.
func readEvents(dir string) ([]wire.ChatEvent, error) {
	f, err := os.Open(filepath.Join(dir, "events.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []wire.ChatEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		var ev wire.ChatEvent
		if json.Unmarshal(sc.Bytes(), &ev) == nil {
			out = append(out, ev)
		}
	}
	return out, sc.Err()
}

// saveMetaLocked queues the chat's summary for its folder.
func (c *chat) saveMetaLocked() {
	if c.store == nil {
		return
	}
	c.store.meta(meta{Info: c.info, ACPSession: c.acpSession, Workspace: c.workspace, OwnedWork: c.ownedWork, Seq: c.seq, Turn: c.turn,
		Links: c.links, ForkFrom: c.forkFrom, ForkTitle: c.forkTitle, Fresh: c.fresh})
}

func (c *chat) closeStore() {
	c.mu.Lock()
	st := c.store
	c.mu.Unlock()
	if st != nil {
		st.close()
	}
}

// loadKept reads the summaries of the kept chats. A chat that was running
// when the last onid ended rests stopped.
func (h *Host) loadKept() []*chat {
	entries, err := os.ReadDir(h.o.Dir)
	if err != nil {
		return nil
	}
	var out []*chat
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(h.o.Dir, e.Name())
		data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err != nil {
			continue
		}
		var m meta
		if json.Unmarshal(data, &m) != nil || m.Info.ID != e.Name() {
			h.logf("skipped the unreadable chat %s", e.Name())
			continue
		}
		if m.Info.State != wire.ChatFailed {
			m.Info.State = wire.ChatStopped
		}
		m.Info.Alive, m.Info.Pending, m.Info.TurnStarted, m.Info.Activity = false, 0, nil, ""
		m.Info.Children = nil
		c := &chat{
			h: h, info: m.Info, acpSession: m.ACPSession, workspace: m.Workspace, ownedWork: m.OwnedWork,
			seq: m.Seq, turn: m.Turn, perms: map[string]*perm{},
			links: m.Links, forkFrom: m.ForkFrom, forkTitle: m.ForkTitle, fresh: m.Fresh,
		}
		c.published = c.info
		c.store = h.openStore(m.Info.ID)
		out = append(out, c)
	}
	return out
}

// loadLocked reads the transcript of a kept chat into memory once.
func (c *chat) loadLocked() error {
	if c.loaded {
		return nil
	}
	events, err := readEvents(filepath.Join(c.h.o.Dir, c.info.ID))
	if err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not read this chat's transcript.")
	}
	if len(events) > maxMemoryEvents {
		events = events[len(events)-maxMemoryEvents:]
	}
	c.events, c.loaded = events, true
	if n := len(events); n > 0 && events[n-1].Seq > c.seq {
		c.seq = events[n-1].Seq
	}
	return nil
}
