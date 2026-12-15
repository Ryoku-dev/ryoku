package mobile

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAndroidDeviceList(t *testing.T) {
	list := adbList("List of devices attached\nABC123    device usb:2-2 model:Pixel_7 transport_id:2\n192.168.1.8:34045\tunauthorized\nfoo._adb-tls-connect._tcp.    offline\n--bad device\n")
	if len(list) != 3 || list[0].Model != "Pixel 7" || list[1].State != "unauthorized" || list[2].Serial != "foo._adb-tls-connect._tcp." {
		t.Fatalf("devices %#v", list)
	}
}

func TestMirrorAuthorization(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	write := func(name, script string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	adb := write("Android/Sdk/platform-tools/adb", `
case "$1" in
  devices) echo 'test-unit   device model:Lab_Phone'; echo 'other    unauthorized';;
  pair) test "$#" = 2 && read code && test "${#code}" = 6 && echo 'Successfully paired to device';;
  connect) echo 'failed to connect to device';;
esac`)
	write(".local/opt/scrcpy/scrcpy", `
test "$1" = "--serial=test-unit" && test "$2" = "--no-clipboard-autosync" && test "$ADB" = "$HOME/Android/Sdk/platform-tools/adb" && echo started > "$HOME/launched"
`)
	for _, serial := range []string{"other", "new", "-e", ""} {
		if err := (Service{}).mirrorCommand([]string{"start", serial}, &bytes.Buffer{}); err == nil {
			t.Fatalf("accepted %q", serial)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "launched")); !os.IsNotExist(err) {
		t.Fatal("launched without approval")
	}
	if err := (Service{}).mirrorCommand([]string{"start", "test-unit"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "launched")); err != nil {
		t.Fatal(err)
	}
	const address = "192.168.0.1:31337"
	if err := adbWireless(context.Background(), adb, "pair", address, strings.NewReader("005123\n")); err != nil {
		t.Fatal(err)
	}
	if err := adbWireless(context.Background(), adb, "connect", address, strings.NewReader("")); err == nil {
		t.Fatal("missed ADB failure reported with exit 0")
	}
	for _, address := range []string{"host:1234", "192.168.1.1:0", "8.8.8.8:1234", "127.0.0.1:1000"} {
		if err := adbWireless(context.Background(), adb, "pair", address, strings.NewReader("101010\n")); err == nil {
			t.Fatalf("accepted %q", address)
		}
	}
	if err := adbWireless(context.Background(), adb, "pair", address, strings.NewReader("X21230\n")); err == nil {
		t.Fatal("accepted malformed code")
	}
}

func TestWirelessDiscovery(t *testing.T) {
	f := setup(t)
	_, id := f.pair()
	installFakeMirror(t)
	req := httptest.NewRequest("GET", "/v1/status", nil)
	req.RemoteAddr = "192.168.1.8:51000"
	req.Header.Set("X-Forwarded-For", "192.168.1.9")
	f.touchPhone(id, req)
	data := f.command("mirror", "devices", id)
	peer, _ := data["peer"].(map[string]any)
	if peer["state"] != "available" || peer["connect"] != "192.168.1.8:47111" {
		t.Fatalf("No connection offered for the paired phone: %v", data)
	}
	if _, err := os.Stat(os.Getenv("HOME") + "/connected"); !os.IsNotExist(err) {
		t.Fatal("passive discovery connected to an ADB device")
	}
}

func installFakeMirror(t *testing.T) {
	t.Helper()
	for name, body := range map[string]string{
		"adb": `
case "$1" in
  devices)
    echo 'unrelated   device model:USB'
    echo '192.168.1.9:47777   device model:Other'
    if [ -f "$HOME/connected" ]; then echo 'adb-correct._adb-tls-connect._tcp. device model:Matched_Phone'; fi ;;
  mdns) echo 'adb-other _adb-tls-connect._tcp. 192.168.1.9:47777'
        echo 'adb-correct _adb-tls-connect._tcp. 192.168.1.8:47111';;
  connect) test "$2" = '192.168.1.8:47111' || exit 1; echo "$2" > "$HOME/connected"; echo "connected to $2";;
esac`,
		"scrcpy": `echo "$1" > "$HOME/launched"`,
	} {
		if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), name), []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMirrorPeerRequiresUnambiguousLANMatch(t *testing.T) {
	const host = "192.168.1.8"
	const other = "another _adb-tls-connect._tcp. 192.168.1.9:34000\n"
	const pair = "mine _adb-tls-pairing._tcp. 192.168.1.8:40002\n"
	const connect = "mine _adb-tls-connect._tcp 192.168.1.8:40001\n"
	for _, test := range []struct{ name, services, serial, state string }{
		{"known over mDNS", connect, "mine._adb-tls-connect._tcp. device", "ready"},
		{"same paired endpoint twice", connect, "192.168.1.8:40001 device\nmine._adb-tls-connect._tcp. device", "ready"},
		{"known over IP", connect, "192.168.1.8:40001 device", "ready"},
		{"manual address", other, "192.168.1.8:40001 device", "ready"},
		{"other phone", other, "another._adb-tls-connect._tcp. device", "unseen"},
		{"different port", connect, "192.168.1.8:40002 device", "available"},
		{"offline", other, "192.168.1.8:40001 offline", "offline"},
		{"no auth", connect, "mine._adb-tls-connect._tcp unauthorized", "unauthorized"},
		{"ambiguous", connect + "dup _adb-tls-connect._tcp 192.168.1.8:40003\n", "mine._adb-tls-connect._tcp. device", "ambiguous"},
		{"conflicting host", connect + "mine _adb-tls-connect._tcp 192.168.1.9:40001\n", "mine._adb-tls-connect._tcp. device", "ambiguous"},
		{"pairing port", pair + connect, "192.168.1.8:40002 device", "pairing"},
		{"legacy", "adb-legacy _adb._tcp 192.168.1.8:5555\n", "", "unseen"},
		{"zero port", "adb-example _adb-tls-connect._tcp 192.168.1.8:0\n", "", "unseen"},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := androidPeer(host, test.services, adbList(test.serial))
			if p.State != test.state || (p.Device != nil) != (test.state == "ready") {
				t.Fatalf("peer %+v", p)
			}
		})
	}
	for _, src := range []string{"127.0.0.1:1000", "100.99.1.2:11111", "example.org:90", "8.8.8.8:5555", "[::1]:7000", "192.168.1.8:0"} {
		if mirrorLAN(src) != "" {
			t.Fatalf("matched %s", src)
		}
	}
}

func TestPhoneMirrorGrantAndLifecycle(t *testing.T) {
	f := setup(t)
	installFakeMirror(t)
	token, id := f.pair()
	other, otherID := f.pair()
	f.command("allow", "mirror", "off", otherID)
	f.command("allow", "mirror", "off", id)
	f.expect(403, token, "GET", "mirror/status", "")
	f.command("allow", "mirror", "on", id)
	f.expect(403, other, "GET", "mirror/status", "")
	f.expect(400, token, "POST", "mirror/start", `{"address":"192.168.1.9:47777"}`)
	if got := f.expect(200, token, "GET", "mirror/status", ""); strings.TrimSpace(got) != `{"state":"lan-required"}` {
		t.Fatal(got)
	}
	f.expect(409, token, "POST", "mirror/start", "{}")
	b := &mirrorBridge{Service: f.Service}
	req := func(method string) *http.Request {
		r := httptest.NewRequest(method, "/", strings.NewReader("{}"))
		r.RemoteAddr = "192.168.1.8:48000"
		r.Header.Set("Authorization", "Bearer "+token)
		return r
	}
	check := httptest.NewRecorder()
	b.mirrorStatus(check, req("GET"), state{}, id)
	if got := strings.TrimSpace(check.Body.String()); got != `{"state":"available"}` {
		t.Fatal(got)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "scrcpy"), []byte("#!/bin/sh\necho \"$1\" > \"$HOME/launched\"\nexec /usr/bin/sleep 6\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{200, 409} {
		w := httptest.NewRecorder()
		b.mirrorStart(w, req("POST"), state{}, id)
		if w.Code != status {
			t.Fatalf("expected %d, got %d %s", status, w.Code, w.Body)
		}
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "launched"))
	if err != nil || strings.TrimSpace(string(raw)) != "--serial=adb-correct._adb-tls-connect._tcp." {
		t.Fatalf("%q %v", raw, err)
	}
	f.command("allow", "mirror", "off", id)
	for range 30 {
		if b.session.TryLock() {
			b.session.Unlock()
			return
		}
		time.Sleep(75 * time.Millisecond)
	}
	t.Fatal("revoking access did not stop the phone-initiated mirror")
}
