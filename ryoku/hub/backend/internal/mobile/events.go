package mobile

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type activity struct {
	ReviewIDs    []string      `json:"reviewIds,omitempty"`
	Working      *[]string     `json:"working,omitempty"`
	Unlocked     bool          `json:"unlocked"`
	Clipboard    bool          `json:"clipboard"`
	Files        bool          `json:"files"`
	Capture      *captureOffer `json:"capture,omitempty"`
	Inbox        []transfer    `json:"inbox"`
	ClipRevision string        `json:"clipRevision,omitempty"`
	Revision     string        `json:"revision"`
}

func (s Service) sessionPath(id string) string {
	return filepath.Join(s.Dir, "session-"+id)
}

func (s Service) connected(id string) bool {
	if !validID(id) {
		return false
	}
	f, err := os.Open(s.sessionPath(id))
	if err != nil {
		return false
	}
	defer f.Close()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == syscall.EWOULDBLOCK
}

func (s Service) events(w http.ResponseWriter, r *http.Request, st state, id string) {
	s.touchPhone(id, r)
	if f, err := os.OpenFile(s.sessionPath(id), os.O_CREATE|os.O_RDONLY, 0600); err == nil {
		defer f.Close()
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	}
	deadline := time.Now().Add(8 * time.Second)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	previous := r.Header.Get("X-Ryoku-Revision")
	wantsClip := r.Header.Get("X-Ryoku-Clipboard") == "1"
	var changes <-chan string
	var reviews, working []string
	// The phone says which lists it wants. Both come from one engine call, once per poll.
	askReviews := r.Header.Get("X-Ryoku-Reviews") == "1"
	wantWorking := r.Header.Get("X-Ryoku-Ryoni") == "1"
	askWorking := wantWorking
	var marker string
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		open := s.eventUnlocked(r.Context())
		event := activity{Unlocked: open, Clipboard: open && st.Clipboard, Files: open && st.Files, Inbox: []transfer{}}
		phone := st.forPhone(id)
		if !open {
			phone = lockedAccess(phone)
		}
		if (askReviews && ryoniReview(phone)) || (askWorking && ryoniAccess(phone)) {
			askReviews, askWorking = false, false
			reviews, working = ryoniPoll(ctx, st.Keys[id])
			if len(reviews) > 0 && !s.ryoniStillAllowed(r, ryoniReview) {
				reviews = nil
			}
			if len(working) > 0 && !s.ryoniStillAllowed(r, ryoniAccess) {
				working = nil
			}
		}
		if !ryoniReview(phone) {
			reviews = nil
		}
		if !wantWorking || !ryoniAccess(phone) {
			working = nil
		}
		event.ReviewIDs = reviews
		if working != nil {
			list := working
			event.Working = &list
		}
		if event.Files {
			event.Capture = st.offer(id)
			event.Inbox = s.pending(st, id)
		}
		if event.Clipboard && wantsClip {
			if changes == nil {
				changes = s.clipEvents(ctx, id)
				marker = <-changes
			}
			event.ClipRevision = marker
		}
		data, _ := json.Marshal(event)
		event.Revision = hash(string(data))[:32]
		if previous != event.Revision || !time.Now().Before(deadline) {
			send(w, 200, event)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case m, ok := <-changes:
			if ok {
				marker = m
			} else {
				changes = nil
				wantsClip = false
				marker = ""
			}
		}
		var err error
		st, err = s.read()
		if err != nil {
			fail(w, 503, "Sharing unavailable")
			return
		}
		if st.authorized(r) != id {
			fail(w, 401, "Pair this phone again")
			return
		}
	}
}

// Ask the shell on its control socket so idle connections never spawn a process per tick.
func (s Service) eventUnlocked(ctx context.Context) bool {
	if s.Shell == nil {
		return s.unlocked(ctx)
	}
	conn, err := s.Shell()
	if err != nil {
		return s.unlocked(ctx)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	if _, err := io.WriteString(conn, "lock status\n"); err != nil {
		return false
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && line == "unlocked\n"
}

// Watch Ryoku's selection metadata. Only a per-device, opaque revision leaves the desktop.
func (s Service) clipEvents(ctx context.Context, id string) <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		if s.Shell == nil {
			return
		}
		conn, err := s.Shell()
		if err != nil {
			return
		}
		defer conn.Close()
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		defer stop()
		_ = conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
		if _, err := io.WriteString(conn, "subscribe clipboard\n"); err != nil {
			return
		}
		s.clipStream(ctx, id, conn, ch)
	}()
	return ch
}

func (s Service) clipStream(ctx context.Context, id string, conn net.Conn, ch chan<- string) {
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(nil, 1<<20)
	last := ""
	for scanner.Scan() {
		_ = conn.SetReadDeadline(time.Time{})
		var frame struct {
			Entries []struct {
				ID uint64
				At int64
			}
		}
		if json.Unmarshal(scanner.Bytes(), &frame) != nil {
			return
		}
		marker := s.monitor.marker + id
		if len(frame.Entries) > 0 {
			marker += fmt.Sprint(frame.Entries[0])
		}
		next := hash(marker)[:32]
		if next == last {
			continue
		}
		last = next
		select {
		case ch <- next:
		case <-ctx.Done():
			return
		}
	}
}
