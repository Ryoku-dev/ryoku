package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// oniDeliveries records what the triggers sent onid.
type oniDeliveries struct {
	mu    sync.Mutex
	lines []map[string]any
	ok    bool
}

func (d *oniDeliveries) deliver(message any) bool {
	data, _ := json.Marshal(message)
	var line map[string]any
	_ = json.Unmarshal(data, &line)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lines = append(d.lines, line)
	return d.ok
}

func (d *oniDeliveries) all() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]map[string]any(nil), d.lines...)
}

func (d *oniDeliveries) wait(t *testing.T, n int) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(d.all()) < n {
		if time.Now().After(deadline) {
			t.Fatalf("delivered %v, want %d lines", d.all(), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return d.all()
}

func newTestTriggers(t *testing.T, topics map[string]*stateTopic) (*oniTriggers, *oniDeliveries) {
	t.Helper()
	dir := t.TempDir()
	d := &oniDeliveries{ok: true}
	tr := newOniTriggersAt(filepath.Join(dir, "state", "oni-triggers.json"), filepath.Join(dir, "run", "ryoku", "oni-login"), d.deliver, func(name string) *stateTopic { return topics[name] })
	tr.hooks = filepath.Join(dir, "run", "onid", "hooks")
	tr.retry = 10 * time.Millisecond
	tr.listen = func(string) (net.Listener, error) { return net.Listen("tcp4", "127.0.0.1:0") }
	t.Cleanup(tr.pause)
	return tr, d
}

func hashOf(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// The webhook port is open only while a webhook is on, takes the secret
// only in its header, refuses browsers, size and non-text, and passes a
// matching payload to onid in a private file.
func TestOniTriggersWebhook(t *testing.T) {
	tr, d := newTestTriggers(t, nil)
	tr.resume()
	if tr.listening() != "" {
		t.Fatal("the webhook port is open with no webhook")
	}
	tr.update(oniTriggerSet{Port: 47615, Hooks: []oniHookWatch{{ID: "h-abc1", Hash: hashOf("s3cret"), Match: "deploy"}}, Events: []oniEventWatch{}})
	addr := tr.listening()
	if addr == "" {
		t.Fatal("the webhook port did not open")
	}
	post := func(path, secret, body string, header map[string]string) (int, string) {
		req, _ := http.NewRequest(http.MethodPost, "http://"+addr+path, strings.NewReader(body))
		if secret != "" {
			req.Header.Set(oniHookHeader, secret)
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var sb strings.Builder
		buf := make([]byte, 512)
		n, _ := res.Body.Read(buf)
		sb.Write(buf[:n])
		return res.StatusCode, sb.String()
	}
	if res, err := http.Get("http://" + addr + "/hook/h-abc1"); err != nil || res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %v, %v", res, err)
	}
	for _, tc := range []struct {
		path, secret, body string
		header             map[string]string
		code               int
	}{
		{"/hook/h-abc1", "s3cret", "deploy", map[string]string{"Origin": "https://evil.test"}, http.StatusForbidden},
		{"/hook/h-abc1?secret=s3cret", "", "deploy", nil, http.StatusBadRequest},
		{"/hook/h-abc1", "wrong", "deploy", nil, http.StatusUnauthorized},
		{"/hook/h-nope", "s3cret", "deploy", nil, http.StatusUnauthorized},
		{"/hook/h-abc1", "s3cret", strings.Repeat("x", oniHookBytes+1), nil, http.StatusRequestEntityTooLarge},
		{"/hook/h-abc1", "s3cret", "deploy \xff", nil, http.StatusUnsupportedMediaType},
		{"/hook/h-abc1", "s3cret", "build finished", nil, http.StatusAccepted},
	} {
		if code, _ := post(tc.path, tc.secret, tc.body, tc.header); code != tc.code {
			t.Errorf("%s %q: %d, want %d", tc.path, tc.body[:min(len(tc.body), 20)], code, tc.code)
		}
	}
	if len(d.all()) != 0 {
		t.Fatalf("refused calls reached onid: %v", d.all())
	}
	if code, text := post("/hook/h-abc1", "s3cret", "deploy v2", nil); code != http.StatusAccepted || !strings.HasPrefix(text, "Accepted") {
		t.Fatalf("a good call = %d %q", code, text)
	}
	line := d.wait(t, 1)[0]
	file, _ := line["file"].(string)
	if line["t"] != "hook" || line["id"] != "h-abc1" || filepath.Dir(file) != tr.hooks {
		t.Fatalf("delivered = %v", line)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "deploy v2" {
		t.Fatalf("payload file = %q, %v", data, err)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Fatalf("payload file mode = %v", info.Mode())
	}
	d.mu.Lock()
	d.ok = false
	d.mu.Unlock()
	if code, _ := post("/hook/h-abc1", "s3cret", "deploy v3", nil); code != http.StatusServiceUnavailable {
		t.Fatalf("a call onid could not take = %d", code)
	}
	if entries, _ := os.ReadDir(tr.hooks); len(entries) != 1 {
		t.Fatalf("payloads left: %d", len(entries))
	}
	tr.pause()
	if tr.listening() != "" {
		t.Fatal("the port stayed open while paused")
	}
	if _, err := net.DialTimeout("tcp4", addr, time.Second); err == nil {
		t.Fatal("the port still answers")
	}
	tr.resume()
	tr.update(oniTriggerSet{Hooks: []oniHookWatch{}, Events: []oniEventWatch{}})
	if tr.listening() != "" {
		t.Fatal("the port stayed open with no webhook left")
	}
}

// Changes are edges between frames: the first frame only seeds.
func TestOniTriggerEdges(t *testing.T) {
	wants := []oniEventWatch{{Source: "battery", On: "low", Below: 20}, {Source: "battery", On: "plugged"}, {Source: "battery", On: "unplugged"}}
	bat := func(pct float64, ac bool) map[string]any {
		return map[string]any{"present": true, "pct": pct, "on_ac": ac}
	}
	if ev := batteryEdges(bat(21, false), bat(19, false), wants); len(ev) != 1 || ev[0].On != "low" || ev[0].Below != 20 {
		t.Fatalf("falling below = %+v", ev)
	}
	if ev := batteryEdges(bat(19, false), bat(18, false), wants); len(ev) != 0 {
		t.Fatalf("staying below = %+v", ev)
	}
	if ev := batteryEdges(bat(21, true), bat(19, true), wants); len(ev) != 0 {
		t.Fatalf("falling while plugged in = %+v", ev)
	}
	if ev := batteryEdges(bat(50, false), bat(50, true), wants); len(ev) != 1 || ev[0].On != "plugged" {
		t.Fatalf("plugging in = %+v", ev)
	}
	if ev := batteryEdges(bat(50, true), bat(50, false), wants[:1]); len(ev) != 0 {
		t.Fatalf("unplugging nobody waits for = %+v", ev)
	}
	net := func(online bool) map[string]any {
		return map[string]any{"connection": map[string]any{"online": online, "kind": "wifi"}}
	}
	if ev := networkEdges(net(true), net(false), []oniEventWatch{{Source: "network", On: "offline"}}); len(ev) != 1 || ev[0].Data["kind"] != "wifi" {
		t.Fatalf("going offline = %+v", ev)
	}
	if ev := networkEdges(net(true), net(true), []oniEventWatch{{Source: "network", On: "offline"}}); len(ev) != 0 {
		t.Fatalf("no change = %+v", ev)
	}
	lock := func(l bool) map[string]any { return map[string]any{"locked": l} }
	if ev := sessionEdges(lock(false), lock(true), []oniEventWatch{{Source: "session", On: "locked"}}); len(ev) != 1 || ev[0].On != "locked" {
		t.Fatalf("locking = %+v", ev)
	}
	if (oniTriggerSet{Events: []oniEventWatch{{Source: "battery", On: "online"}}}).valid() || (oniTriggerSet{Hooks: []oniHookWatch{{ID: "h-a", Hash: hashOf("x")}}}).valid() {
		t.Fatal("a set the shell cannot act on is valid")
	}
}

// Watched topics report their changes to onid, the set is kept for the
// next start of the shell, and the login event comes once per login.
func TestOniTriggersWatchTopicsAndLogin(t *testing.T) {
	topics := map[string]*stateTopic{"battery": newStateTopic(), "presence": newStateTopic()}
	topics["battery"].publish([]byte(`{"present":true,"pct":21,"on_ac":false}`))
	tr, d := newTestTriggers(t, topics)
	set := oniTriggerSet{Hooks: []oniHookWatch{}, Events: []oniEventWatch{
		{Source: "battery", On: "low", Below: 20}, {Source: "session", On: "login"}, {Source: "session", On: "locked"},
	}}
	tr.update(set)
	if len(d.all()) != 0 {
		t.Fatal("a paused watch sent something")
	}
	tr.resume()
	lines := d.wait(t, 1)
	if lines[0]["source"] != "session" || lines[0]["change"] != "login" {
		t.Fatalf("login = %v", lines)
	}
	topics["battery"].publish([]byte(`{"present":true,"pct":19,"on_ac":false}`))
	lines = d.wait(t, 2)
	if l := lines[1]; l["t"] != "event" || l["source"] != "battery" || l["change"] != "low" || l["below"] != float64(20) || !strings.Contains(l["data"].(string), `"pct":19`) {
		t.Fatalf("low = %v", l)
	}
	topics["presence"].publish([]byte(`{"locked":false}`))
	topics["presence"].publish([]byte(`{"locked":true}`))
	if l := d.wait(t, 3)[2]; l["source"] != "session" || l["change"] != "locked" {
		t.Fatalf("locked = %v", l)
	}
	tr.pause()
	topics["presence"].publish([]byte(`{"locked":false}`))
	topics["presence"].publish([]byte(`{"locked":true}`))
	time.Sleep(50 * time.Millisecond)
	if len(d.all()) != 3 {
		t.Fatalf("a paused watch sent %v", d.all())
	}

	again := newOniTriggersAt(tr.path, tr.login, d.deliver, func(name string) *stateTopic { return topics[name] })
	if len(again.set.Events) != 3 {
		t.Fatalf("the kept set = %+v", again.set)
	}
	again.resume()
	t.Cleanup(again.pause)
	time.Sleep(50 * time.Millisecond)
	if len(d.all()) != 3 {
		t.Fatalf("a second start of the shell in one login sent %v", d.all()[3:])
	}
}

// USB changes come from the kernel's events only while a USB schedule is
// on, as devices added and removed.
func TestOniTriggersUSB(t *testing.T) {
	tr, d := newTestTriggers(t, nil)
	changes := make(chan struct{}, 1)
	var opened, stopped int
	var mu sync.Mutex
	devices := map[string]bool{"1-1": true}
	tr.usb = func() (<-chan struct{}, func(), error) {
		mu.Lock()
		opened++
		mu.Unlock()
		return changes, func() {
			mu.Lock()
			stopped++
			mu.Unlock()
		}, nil
	}
	tr.usbList = func() map[string]bool {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]bool{}
		for k := range devices {
			out[k] = true
		}
		return out
	}
	tr.resume()
	if opened != 0 {
		t.Fatal("USB events were read with no USB schedule")
	}
	tr.update(oniTriggerSet{Hooks: []oniHookWatch{}, Events: []oniEventWatch{{Source: "usb", On: "added"}, {Source: "usb", On: "removed"}}})
	mu.Lock()
	devices = map[string]bool{"1-2": true}
	mu.Unlock()
	changes <- struct{}{}
	lines := d.wait(t, 2)
	got := map[string]string{}
	for _, l := range lines {
		got[l["change"].(string)] = l["data"].(string)
	}
	if !strings.Contains(got["added"], "1-2") || !strings.Contains(got["removed"], "1-1") {
		t.Fatalf("usb = %v", lines)
	}
	tr.update(oniTriggerSet{Hooks: []oniHookWatch{}, Events: []oniEventWatch{}})
	mu.Lock()
	defer mu.Unlock()
	if opened != 1 || stopped != 1 {
		t.Fatalf("opened %d, stopped %d", opened, stopped)
	}
}

// The link hands the shell onid's triggers and breaks on a set it cannot
// act on.
func TestOniLinkCarriesTriggers(t *testing.T) {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	conns := make([]net.Conn, 2)
	for i, fd := range pair {
		file := os.NewFile(uintptr(fd), "link")
		conns[i], err = net.FileConn(file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	got := make(chan oniTriggerSet, 2)
	link := startOniLink(conns[0], nil, nil, nil, nil, func(s oniTriggerSet) { got <- s })
	t.Cleanup(func() {
		link.close()
		_ = conns[1].Close()
	})
	reader := bufio.NewReader(conns[1])
	oniReadLine(t, conns[1], reader)
	oniSendLine(t, conns[1], `{"t":"triggers","port":47615,"hooks":[{"id":"h-ab","hash":"`+hashOf("x")+`"}],"events":[{"source":"usb","on":"added"}]}`)
	select {
	case s := <-got:
		if s.Port != 47615 || len(s.Hooks) != 1 || s.Events[0].Source != "usb" {
			t.Fatalf("triggers = %+v", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the triggers never arrived")
	}
	oniSendLine(t, conns[1], `{"t":"triggers","hooks":[{"id":"../x","hash":"00"}],"events":[]}`)
	deadline := time.Now().Add(5 * time.Second)
	for !oniLinkClosed(link) {
		if time.Now().After(deadline) {
			t.Fatal("a bad set did not break the link")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
