package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Oni's bots may start on an event instead of a time: a webhook call, or a
// change on this computer. onid exits when it has nothing to do, so the
// shell, which runs for the whole login, watches for it. onid hands the
// shell what to watch over the supervisor link (a "triggers" line, sent
// whenever it changes and each time the link starts), the shell keeps it
// in a small file so a restarted shell watches before onid next runs, and
// when an event comes the shell starts onid as the start socket would and
// sends the event.
//
// Nothing polls and nothing listens without a reason. The webhook port is
// open, on loopback only, while at least one webhook schedule is on; the
// battery, network and lock changes come from the topics the shell already
// keeps, and USB changes from the kernel's uevents, read only while a USB
// schedule is on. A watcher blocks until something changes.
//
// A webhook call must carry its schedule's secret in the X-Oni-Secret
// header, never in the address; the shell keeps only the secret's SHA-256.
// A payload is at most 200 KiB of text, refused from a browser page (any
// call with an Origin), and must match the schedule's pattern when it has
// one. It goes to onid in a private file in onid's runtime folder, since
// the link's lines are short.

const (
	oniHookBytes  = 200 << 10
	oniHookHeader = "X-Oni-Secret"
	// oniEventTries bounds how often an event is offered to an onid that
	// is still starting.
	oniEventTries = 4
)

// oniTriggerSet is what onid asks the shell to watch.
type oniTriggerSet struct {
	Port   int             `json:"port,omitempty"`
	Hooks  []oniHookWatch  `json:"hooks"`
	Events []oniEventWatch `json:"events"`
}

type oniHookWatch struct {
	ID    string `json:"id"`
	Hash  string `json:"hash"`
	Match string `json:"match,omitempty"`
}

type oniEventWatch struct {
	Source string `json:"source"`
	On     string `json:"on"`
	Below  int    `json:"below,omitempty"`
}

// valid refuses a set the shell would not act on.
func (t oniTriggerSet) valid() bool {
	if len(t.Hooks) > 64 || len(t.Events) > 64 || t.Port < 0 || t.Port > 65535 || (len(t.Hooks) > 0 && t.Port == 0) {
		return false
	}
	for _, h := range t.Hooks {
		if !oniHookID(h.ID) || len(h.Hash) != 64 || len(h.Match) > 1024 {
			return false
		}
		if _, err := hex.DecodeString(h.Hash); err != nil {
			return false
		}
		if _, err := regexp.Compile(h.Match); err != nil {
			return false
		}
	}
	for _, e := range t.Events {
		ons := map[string][]string{
			"battery": {"plugged", "unplugged", "low"}, "network": {"online", "offline"},
			"usb": {"added", "removed"}, "session": {"locked", "unlocked", "login"},
		}[e.Source]
		if !slices.Contains(ons, e.On) || e.Below < 0 || e.Below > 99 {
			return false
		}
	}
	return true
}

func oniHookID(id string) bool {
	if !strings.HasPrefix(id, "h-") || len(id) > 40 {
		return false
	}
	for _, r := range id[2:] {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return len(id) > 2
}

// oniTriggers watches for onid's event schedules.
type oniTriggers struct {
	path string
	// deliver starts onid and sends it one line; false means onid did not
	// take it, because it is off or still starting.
	deliver func(message any) bool
	// hooks is the private folder a webhook payload waits in for onid.
	hooks string
	// topic is one of the shell's own topics.
	topic func(name string) *stateTopic
	// usb watches the kernel's USB events and lists the devices attached.
	usb     func() (<-chan struct{}, func(), error)
	usbList func() map[string]bool
	listen  func(addr string) (net.Listener, error)
	// login is the file that marks a login's first start of the shell;
	// loginDue says this start is that one, until the first watch.
	login    string
	loginDue bool
	retry    time.Duration

	mu      sync.Mutex
	set     oniTriggerSet
	paused  bool
	applied bool
	stops   []func()
	server  *http.Server
	addr    string
}

func oniTriggersFile() string { return filepath.Join(stateDir(), "ryoku", "oni-triggers.json") }

func oniLoginMarker() string {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = filepath.Join(os.TempDir(), fmt.Sprintf("ryoku-%d", os.Getuid()))
	}
	return filepath.Join(base, "ryoku", "oni-login")
}

func newOniTriggers(path string, deliver func(any) bool, topic func(string) *stateTopic) *oniTriggers {
	return newOniTriggersAt(path, oniLoginMarker(), deliver, topic)
}

// newOniTriggersAt keeps its set at path and marks the login at login.
func newOniTriggersAt(path, login string, deliver func(any) bool, topic func(string) *stateTopic) *oniTriggers {
	t := &oniTriggers{
		path: path, deliver: deliver, topic: topic, paused: true,
		hooks: filepath.Join(oniRuntimeDir(), "hooks"), usb: func() (<-chan struct{}, func(), error) { return watchUSBChanges("") },
		usbList: func() map[string]bool { return usbDevices(usbDevicesRoot) },
		listen:  func(addr string) (net.Listener, error) { return net.Listen("tcp4", addr) },
		login:   login, retry: 5 * time.Second,
		set: oniTriggerSet{Hooks: []oniHookWatch{}, Events: []oniEventWatch{}},
	}
	var saved oniTriggerSet
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &saved) == nil && saved.valid() {
		t.set = saved
	}
	t.loginDue = t.markLogin()
	return t
}

// markLogin marks this login's first start of the shell and reports
// whether this is it: the runtime folder, and the mark in it, end with
// the login.
func (t *oniTriggers) markLogin() bool {
	if t.login == "" {
		return false
	}
	if _, err := os.Lstat(t.login); err == nil {
		return false
	}
	if os.MkdirAll(filepath.Dir(t.login), 0o700) != nil || os.WriteFile(t.login, nil, 0o600) != nil {
		return false
	}
	return true
}

// update is onid naming what to watch.
func (t *oniTriggers) update(set oniTriggerSet) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if reflect.DeepEqual(set, t.set) && t.applied {
		return
	}
	t.set = set
	t.saveLocked()
	t.applyLocked()
}

func (t *oniTriggers) resume() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.paused = false
	t.applyLocked()
}

func (t *oniTriggers) pause() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.paused = true
	t.applyLocked()
}

// listening is the address the webhook port listens on, "" when closed.
func (t *oniTriggers) listening() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.addr
}

func (t *oniTriggers) saveLocked() {
	if t.path == "" {
		return
	}
	data, err := json.Marshal(t.set)
	if err != nil || os.MkdirAll(filepath.Dir(t.path), 0o700) != nil {
		return
	}
	tmp := t.path + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, t.path)
	}
}

// applyLocked stops every watcher and starts the ones the set needs.
func (t *oniTriggers) applyLocked() {
	for _, stop := range t.stops {
		stop()
	}
	t.stops = nil
	if t.server != nil {
		_ = t.server.Close()
		t.server, t.addr = nil, ""
	}
	t.applied = !t.paused
	if t.paused {
		return
	}
	// only the watch this start of the shell begins with sees the login
	defer func() { t.loginDue = false }()
	if len(t.set.Hooks) > 0 {
		t.serveLocked()
	}
	bySource := map[string][]oniEventWatch{}
	for _, e := range t.set.Events {
		bySource[e.Source] = append(bySource[e.Source], e)
	}
	for source, wants := range bySource {
		switch source {
		case "battery":
			t.watchTopic("battery", wants, batteryEdges)
		case "network":
			t.watchTopic("network", wants, networkEdges)
		case "session":
			t.watchTopic("presence", wants, sessionEdges)
			if t.loginDue && wanted(wants, "login") {
				go t.fire("session", oniEvent{On: "login", Data: map[string]any{}})
			}
		case "usb":
			t.watchUSB(wants)
		}
	}
}

// oniEvent is one change to send onid.
type oniEvent struct {
	On    string
	Below int
	Data  map[string]any
}

// edgeFunc reads a topic frame against the last one and names the changes
// between them; the first frame only seeds.
type edgeFunc func(prev, cur map[string]any, wants []oniEventWatch) []oniEvent

// watchTopic reports the changes of one of the shell's topics.
func (t *oniTriggers) watchTopic(name string, wants []oniEventWatch, edges edgeFunc) {
	topic := t.topic(name)
	if topic == nil {
		return
	}
	sub := topic.subscribe()
	done := make(chan struct{})
	var once sync.Once
	t.stops = append(t.stops, func() {
		once.Do(func() {
			close(done)
			topic.unsubscribe(sub)
		})
	})
	source := map[string]string{"battery": "battery", "network": "network", "presence": "session"}[name]
	go func() {
		var prev map[string]any
		for {
			select {
			case <-done:
				return
			case frame, ok := <-sub.frames:
				if !ok {
					return
				}
				var cur map[string]any
				if json.Unmarshal(frame, &cur) != nil {
					continue
				}
				if prev != nil {
					for _, ev := range edges(prev, cur, wants) {
						t.fire(source, ev)
					}
				}
				prev = cur
			}
		}
	}()
}

func wanted(wants []oniEventWatch, on string) bool {
	return slices.ContainsFunc(wants, func(e oniEventWatch) bool { return e.On == on })
}

func boolOf(m map[string]any, key string) (bool, bool) {
	v, ok := m[key].(bool)
	return v, ok
}

func numberOf(m map[string]any, key string) (float64, bool) {
	v, ok := m[key].(float64)
	return v, ok
}

// batteryEdges: plugged in, unplugged, and the charge falling below a
// level while on battery.
func batteryEdges(prev, cur map[string]any, wants []oniEventWatch) []oniEvent {
	if present, _ := boolOf(cur, "present"); !present {
		return nil
	}
	var out []oniEvent
	pctWas, ok1 := numberOf(prev, "pct")
	pct, ok2 := numberOf(cur, "pct")
	acWas, ok3 := boolOf(prev, "on_ac")
	ac, ok4 := boolOf(cur, "on_ac")
	data := map[string]any{"pct": pct, "onAc": ac}
	if ok3 && ok4 && acWas != ac {
		on := "unplugged"
		if ac {
			on = "plugged"
		}
		if wanted(wants, on) {
			out = append(out, oniEvent{On: on, Data: data})
		}
	}
	if ok1 && ok2 && ok4 && !ac {
		for _, w := range wants {
			if w.On == "low" && pctWas >= float64(w.Below) && pct < float64(w.Below) {
				out = append(out, oniEvent{On: "low", Below: w.Below, Data: data})
			}
		}
	}
	return out
}

// networkEdges: the computer going online or offline.
func networkEdges(prev, cur map[string]any, wants []oniEventWatch) []oniEvent {
	online := func(m map[string]any) (bool, bool) {
		c, ok := m["connection"].(map[string]any)
		if !ok {
			return false, false
		}
		return boolOf(c, "online")
	}
	was, ok1 := online(prev)
	now, ok2 := online(cur)
	if !ok1 || !ok2 || was == now {
		return nil
	}
	on := "offline"
	if now {
		on = "online"
	}
	if !wanted(wants, on) {
		return nil
	}
	data := map[string]any{}
	if c, ok := cur["connection"].(map[string]any); ok {
		if kind, ok := c["kind"].(string); ok {
			data["kind"] = kind
		}
	}
	return []oniEvent{{On: on, Data: data}}
}

// sessionEdges: the screen locking and unlocking.
func sessionEdges(prev, cur map[string]any, wants []oniEventWatch) []oniEvent {
	was, ok1 := boolOf(prev, "locked")
	now, ok2 := boolOf(cur, "locked")
	if !ok1 || !ok2 || was == now {
		return nil
	}
	on := "unlocked"
	if now {
		on = "locked"
	}
	if !wanted(wants, on) {
		return nil
	}
	return []oniEvent{{On: on, Data: map[string]any{}}}
}

// watchUSB reports devices added and removed while a USB schedule is on.
func (t *oniTriggers) watchUSB(wants []oniEventWatch) {
	changes, stop, err := t.usb()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Oni triggers: USB events: %v\n", err)
		return
	}
	t.stops = append(t.stops, stop)
	last := t.usbList()
	go func() {
		for range changes {
			now := t.usbList()
			if now == nil {
				continue
			}
			for name := range now {
				if !last[name] && wanted(wants, "added") {
					t.fire("usb", oniEvent{On: "added", Data: map[string]any{"device": name}})
				}
			}
			for name := range last {
				if !now[name] && wanted(wants, "removed") {
					t.fire("usb", oniEvent{On: "removed", Data: map[string]any{"device": name}})
				}
			}
			last = now
		}
	}()
}

// fire sends one event to onid, starting it, and offers it again a few
// times while onid is still starting.
func (t *oniTriggers) fire(source string, ev oniEvent) {
	data, _ := json.Marshal(ev.Data)
	line := struct {
		T      string `json:"t"`
		Source string `json:"source"`
		Change string `json:"change"`
		Below  int    `json:"below,omitempty"`
		Data   string `json:"data"`
	}{"event", source, ev.On, ev.Below, string(data)}
	var try func(n int)
	try = func(n int) {
		if t.deliver(line) || n+1 >= oniEventTries {
			return
		}
		time.AfterFunc(t.retry, func() { try(n + 1) })
	}
	try(0)
}

// serveLocked opens the webhook port on loopback.
func (t *oniTriggers) serveLocked() {
	addr := fmt.Sprintf("127.0.0.1:%d", t.set.Port)
	ln, err := t.listen(addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Oni triggers: cannot listen on %s for webhooks: %v\n", addr, err)
		return
	}
	hooks := map[string]oniHookWatch{}
	for _, h := range t.set.Hooks {
		hooks[h.ID] = h
	}
	srv := &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.hook(w, r, hooks) }),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	t.server, t.addr = srv, ln.Addr().String()
	go func() { _ = srv.Serve(ln) }()
}

// hook takes one webhook call.
func (t *oniTriggers) hook(w http.ResponseWriter, r *http.Request, hooks map[string]oniHookWatch) {
	reply := func(code int, text string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, text+"\n")
	}
	if r.Method != http.MethodPost {
		reply(http.StatusMethodNotAllowed, "Send the payload with POST.")
		return
	}
	if r.Header.Get("Origin") != "" {
		reply(http.StatusForbidden, "Web pages cannot call Oni's webhooks.")
		return
	}
	if r.URL.RawQuery != "" {
		reply(http.StatusBadRequest, "Oni's webhooks take no query; send the secret in the "+oniHookHeader+" header.")
		return
	}
	id, ok := strings.CutPrefix(r.URL.Path, "/hook/")
	h, known := hooks[id]
	given := sha256.Sum256([]byte(r.Header.Get(oniHookHeader)))
	want, _ := hex.DecodeString(h.Hash)
	if !ok || !known || subtle.ConstantTimeCompare(given[:], want) != 1 {
		reply(http.StatusUnauthorized, "That webhook does not exist, or the secret is wrong.")
		return
	}
	if r.ContentLength > oniHookBytes {
		reply(http.StatusRequestEntityTooLarge, "A payload is at most 200 KiB.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, oniHookBytes+1))
	if err != nil {
		reply(http.StatusBadRequest, "The payload could not be read.")
		return
	}
	if len(body) > oniHookBytes {
		reply(http.StatusRequestEntityTooLarge, "A payload is at most 200 KiB.")
		return
	}
	if !utf8.Valid(body) {
		reply(http.StatusUnsupportedMediaType, "A payload is text.")
		return
	}
	if h.Match != "" {
		if re, err := regexp.Compile(h.Match); err != nil || !re.Match(body) {
			reply(http.StatusAccepted, "Ignored: the payload does not match the schedule's pattern.")
			return
		}
	}
	file, err := t.keep(body)
	if err != nil {
		reply(http.StatusServiceUnavailable, "The shell could not keep the payload for Oni.")
		return
	}
	if !t.deliver(struct {
		T    string `json:"t"`
		ID   string `json:"id"`
		File string `json:"file"`
	}{"hook", id, file}) {
		_ = os.Remove(file)
		reply(http.StatusServiceUnavailable, "Oni is off or starting; try again shortly.")
		return
	}
	reply(http.StatusAccepted, "Accepted.")
}

// keep writes a payload into the private hooks folder for onid.
func (t *oniTriggers) keep(body []byte) (string, error) {
	if err := os.MkdirAll(t.hooks, 0o700); err != nil {
		return "", err
	}
	info, err := os.Lstat(t.hooks)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return "", errors.New("the hooks folder is not private")
	}
	f, err := os.CreateTemp(t.hooks, "hook-")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, bytes.NewReader(body)); err != nil {
		f.Close()
		_ = os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
