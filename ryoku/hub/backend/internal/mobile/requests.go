package mobile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"
)

// Requests the phone already sent to the Ryoni engine, kept beside state.json so an
// answer that never arrived can be given again instead of doing the work twice.
// shortcut: only the newest 400 requests are kept, so a phone that retries after a very
// long pause may act twice. Raise the cap if a phone needs a longer memory.
const maxRequests = 400

var requestLock sync.Mutex

// running marks the requests this process is working on, so a phone that sends the same id
// again while the first is still going waits for that answer instead of hearing about a clash.
var running = map[string]chan struct{}{}

func runKey(phone, request string) string { return phone + "\x00" + request }

var requestID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// onceBudget is how long a Ryoni action may run after the phone stopped listening.
const onceBudget = 150 * time.Second

type requestEntry struct {
	Phone  string `json:"phone"`
	ID     string `json:"request"`
	At     int64  `json:"at"`
	State  string `json:"state"`
	Status int    `json:"status,omitempty"`
	Body   string `json:"answer,omitempty"`
}

func (s Service) requestPath() string { return filepath.Join(s.Dir, "requests.json") }

// withRequests holds the lock file around the ledger. The command line revokes a phone in
// another process, so a mutex in this one is not enough: the shape is state.go's change.
func (s Service) withRequests(fn func() error) error {
	file, err := os.OpenFile(filepath.Join(s.Dir, "requests.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	return fn()
}

// errDamaged says the ledger is there but is not a list anyone can read, so no one knows
// which requests already ran. It is not the same as a file that is not there.
var errDamaged = errors.New("damaged request ledger")

func (s Service) loadRequests() ([]requestEntry, error) {
	data, err := os.ReadFile(s.requestPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []requestEntry
	if json.Unmarshal(data, &list) != nil {
		return nil, errDamaged
	}
	return list, nil
}

// beginRequest writes a request down before the engine is asked. It says whether the
// request is new, and returns the entry of one it has seen before.
func (s Service) beginRequest(phone, request string) (entry requestEntry, fresh bool, err error) {
	requestLock.Lock()
	defer requestLock.Unlock()
	err = s.withRequests(func() error {
		list, err := s.loadRequests()
		if errors.Is(err, errDamaged) {
			// Whether this id ran before is unknown, so it is written down alone and left
			// started: the phone hears that the answer is unclear and looks before sending again.
			// shortcut: only the first request after the damage is caught. A phone does send one
			// thing at a time, but a message for another thread, or another phone asking first,
			// puts a new request in front of the repeat, and then that repeat runs a second time.
			entry = requestEntry{Phone: phone, ID: request, At: time.Now().Unix(), State: "started"}
			fresh = false
			return s.saveRequests([]requestEntry{entry})
		}
		if err != nil {
			return err
		}
		for _, seen := range list {
			if seen.Phone == phone && seen.ID == request {
				entry, fresh = seen, false
				return nil
			}
		}
		entry = requestEntry{Phone: phone, ID: request, At: time.Now().Unix(), State: "started"}
		if err := s.saveRequests(append(list, entry)); err != nil {
			return err
		}
		running[runKey(phone, request)] = make(chan struct{})
		fresh = true
		return nil
	})
	if err != nil {
		return entry, false, err
	}
	return
}

// releaseRequest says this process is done with it. The ledger holds the answer before this
// runs, so a phone that waits here cannot wake to an empty row.
func releaseRequest(phone, request string) {
	requestLock.Lock()
	defer requestLock.Unlock()
	key := runKey(phone, request)
	if fin := running[key]; fin != nil {
		delete(running, key)
		close(fin)
	}
}

// waitForRequest blocks until this process is done with that request, or until the
// connection that asked ends. The answer is read from the ledger afterwards.
func (s Service) waitForRequest(phone, request string, ctx context.Context) {
	requestLock.Lock()
	fin := running[runKey(phone, request)]
	requestLock.Unlock()
	if fin == nil {
		return
	}
	select {
	case <-fin:
	case <-ctx.Done():
	}
}

// requestRow reads one phone's entry back, and says whether the ledger still holds it. A list
// it could not read holds nothing it can promise about.
func (s Service) requestRow(phone, request string) (requestEntry, bool) {
	var found requestEntry
	_ = s.withRequests(func() error {
		list, err := s.loadRequests()
		if err != nil {
			return err
		}
		for _, entry := range list {
			if entry.Phone == phone && entry.ID == request {
				found = entry
			}
		}
		return nil
	})
	return found, found.ID != ""
}

// endRequest closes a ledger entry with the answer the phone got, or removes it when the
// engine did not run the request, so the phone may send it again.
func (s Service) endRequest(phone, request string, status int, body string) {
	requestLock.Lock()
	defer requestLock.Unlock()
	_ = s.withRequests(func() error {
		list, err := s.loadRequests()
		if err != nil {
			return err // an empty list would erase rows nobody could count
		}
		kept := list[:0]
		for _, entry := range list {
			if entry.Phone == phone && entry.ID == request {
				if status == 0 {
					continue
				}
				entry.State, entry.Status, entry.Body = "done", status, body
			}
			kept = append(kept, entry)
		}
		return s.saveRequests(kept)
	})
}

// dropRequests forgets everything recorded for a phone that is gone.
func (s Service) dropRequests(phone string) {
	requestLock.Lock()
	defer requestLock.Unlock()
	_ = s.withRequests(func() error {
		list, err := s.loadRequests()
		if err != nil {
			return err
		}
		kept := list[:0]
		for _, entry := range list {
			if entry.Phone != phone {
				kept = append(kept, entry)
			}
		}
		return s.saveRequests(kept)
	})
}

func (s Service) saveRequests(list []requestEntry) error {
	if len(list) > maxRequests {
		list = list[len(list)-maxRequests:]
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return s.Write(s.requestPath(), data, 0600)
}

// recorder holds one JSON answer, so it reaches the phone and the ledger unchanged.
type recorder struct {
	w        http.ResponseWriter
	status   int
	body     bytes.Buffer
	kept     int // the answer for the ledger when the phone was refused after the work ran
	keptBody string
	drop     bool // the answer is words for a commit, not a result: the row goes and the phone may ask again, even after a late refusal
}

func (rec *recorder) Header() http.Header { return rec.w.Header() }

func (rec *recorder) WriteHeader(status int) { rec.status = status }

func (rec *recorder) Write(data []byte) (int, error) { return rec.body.Write(data) }

// replay is the answer the phone does not get now: the engine did its work, so the next try
// with the same id must hear it rather than send the message a second time.
func (rec *recorder) replay(status int, data any) {
	var body bytes.Buffer
	if json.NewEncoder(&body).Encode(data) != nil {
		return
	}
	rec.kept = status
	rec.keptBody = body.String()
}

func (rec *recorder) flush() {
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	rec.w.WriteHeader(rec.status)
	_, _ = rec.w.Write(rec.body.Bytes())
}

// once guards the Ryoni actions a phone cannot safely repeat. An id it has sent before
// gets the first answer again; an action that may still be running is refused, because
// sending it twice is worse than sending it none.
func (s Service) once(fn endpoint) endpoint {
	return func(w http.ResponseWriter, r *http.Request, st state, id string) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			fail(w, 400, "Invalid request")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var peek struct{ Request string }
		if json.Unmarshal(body, &peek) != nil {
			fn(w, r, st, id)
			return
		}
		if peek.Request == "" {
			fn(w, r, st, id)
			return
		}
		if !requestID.MatchString(peek.Request) {
			fail(w, 400, "Invalid request")
			return
		}
		_, fresh, err := s.beginRequest(id, peek.Request)
		if err != nil {
			failCode(w, 503, "Couldn’t save that request. Try again.", "offline")
			return
		}
		if !fresh {
			// A request this process is still working on is not a clash: the phone waits for the
			// answer it is owed. The wait ends with this connection, never with the work.
			s.waitForRequest(id, peek.Request, r.Context())
			row, kept := s.requestRow(id, peek.Request)
			if !kept {
				// The first try came to nothing before the engine moved, so nothing happened and
				// the phone may ask again instead of hearing about a result nobody can name.
				failCode(w, 503, ryoniUnavailable, "offline")
				return
			}
			if row.State != "done" {
				// Left started by a bridge that died, or still running past this connection.
				failCode(w, 409, ryoniUncertain, "uncertain")
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(row.Status)
			_, _ = w.Write([]byte(row.Body))
			return
		}
		defer releaseRequest(id, peek.Request)
		// The answer is replayed as it was sent, so a retry of a finished request reads
		// the same. The ledger records what the engine did, not what the phone was told:
		// a refusal after the work is done still leaves the answer here.
		//
		// A phone on a train loses its connection while the engine works. The action has to
		// finish and reach the ledger anyway, or the retry after the tunnel sends it a second
		// time. Each engine call keeps its own shorter limit inside this one.
		run, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), onceBudget)
		defer cancel()
		rec := &recorder{w: w}
		fn(rec, r.WithContext(run), st, id)
		code := ""
		var problem struct{ Code string }
		if json.Unmarshal(rec.body.Bytes(), &problem) == nil {
			code = problem.Code
		}
		switch {
		case rec.drop:
			s.endRequest(id, peek.Request, 0, "")
		case rec.kept != 0:
			s.endRequest(id, peek.Request, rec.kept, rec.keptBody)
		case rec.status >= 200 && rec.status < 300:
			s.endRequest(id, peek.Request, rec.status, rec.body.String())
		case code == "uncertain":
		default:
			s.endRequest(id, peek.Request, 0, "")
		}
		rec.flush()
	}
}
