package main

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func marked(name string) bool {
	body, err := os.ReadFile(filepath.Join(secureDir(), "secure-"+name))
	return err == nil && string(body) == strconv.Itoa(os.Getpid())
}

func waitMarked(t *testing.T, name string, want bool) {
	t.Helper()
	for range 100 {
		if marked(name) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s: agents held back is %v, want %v", name, !want, want)
}

// Agents typed into the admin password card, so every card says when it is up.
func TestPasswordSurfacesHoldAgentsBack(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	old := secureLinger
	secureLinger = 30 * time.Millisecond
	t.Cleanup(func() { secureLinger = old })

	if err := os.MkdirAll(secureDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(secureDir(), "secure-polkit")
	if err := os.WriteFile(stale, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &daemon{}
	d.startSecure()
	if _, err := os.Stat(stale); err == nil {
		t.Error("a mark of the last shell stayed")
	}

	useFakeHelper(t, fakePolkitHelper(t, "read u\nread c\nprintf 'PAM_PROMPT_ECHO_OFF Password: \\n'\nread pw\n"))
	me, err := user.Current()
	if err != nil {
		t.Skip("no current user")
	}
	uid, _ := parseUint32(me.Uid)
	a := &polkitAgent{topic: d.registerTopic("polkit")}
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.BeginAuthentication("x", "Install", "", nil, "cookie", []polkitIdentity{{Kind: "unix-user", Details: map[string]dbus.Variant{"uid": dbus.MakeVariant(uid)}}})
	}()
	waitMarked(t, "polkit", true)
	a.cancelCurrent()
	<-done
	waitMarked(t, "polkit", false)

	field := d.callHandler("agent.secure")
	for _, on := range []bool{true, false} {
		body, _ := json.Marshal(map[string]bool{"on": on})
		if _, err := field(body); err != nil {
			t.Fatal(err)
		}
		waitMarked(t, "field", on)
	}
	// every panel has a mark of its own, so one that closes does not free the keys of another
	for _, body := range []string{`{"on":true,"name":"power"}`, `{"on":true,"name":"launcher-DP-1"}`, `{"on":false}`, `{"on":false,"name":"launcher-DP-1"}`} {
		if _, err := field(json.RawMessage(body)); err != nil {
			t.Fatal(err)
		}
	}
	waitMarked(t, "panel-launcher-DP-1", false)
	if !marked("panel-power") {
		t.Error("the power menu lost its mark when the launcher closed")
	}
	// off and on again at once: the late removal must not win
	secureSurface("keyring", true)
	secureSurface("keyring", false)
	secureSurface("keyring", true)
	time.Sleep(4 * secureLinger)
	if !marked("keyring") {
		t.Error("the second card holds nobody back")
	}
}
