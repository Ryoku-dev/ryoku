package mobile

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func (f *fixture) access(token string) permissions {
	f.t.Helper()
	var p permissions
	if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "status", "")), &p); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func TestPhoneSharingDefaults(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	want := permissions{
		Clipboard: true, Files: true, Controls: true, Preview: true, Music: true, Binder: true,
		Screen: true, Input: true, Downloads: true, Bots: true, Updates: true,
		phoneGrants: phoneGrants{Mirror: true, Ryoni: true, Reviews: true, RyoniLocked: true},
	}
	if got := f.access(a); got != want {
		t.Fatalf("new phone access: %+v", got)
	}
	f.command("allow", "music", "off")
	f.command("allow", "mirror", "off", id)
	f.command("allow", "ryoni", "off", id)
	b, _ := f.pair()
	want.Music = false
	if got := f.access(b); got != want {
		t.Fatalf("second phone access: %+v", got)
	}
	want.phoneGrants = phoneGrants{}
	if got := f.access(a); got != want {
		t.Fatalf("first phone access changed: %+v", got)
	}
	f.expect(403, a, "POST", "mirror/start", "{}")
	f.command("allow", "mirror", "on", id)
	if !f.access(a).Mirror {
		t.Fatal("mirror grant not restored")
	}
	t.Setenv("LOCK", "locked")
	if got := f.access(a); got != (permissions{}) {
		t.Fatalf("first phone access while locked: %+v", got)
	}
	// A new phone keeps Ryoni while locked, and nothing else.
	if got := f.access(b); got != (permissions{Bots: true,
		phoneGrants: phoneGrants{Ryoni: true, Reviews: true, RyoniLocked: true}}) {
		t.Fatalf("access while locked: %+v", got)
	}
}

func TestRyoniLockedGrant(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	grant := func() bool {
		f.t.Helper()
		body, err := json.Marshal(f.command("status")["devices"])
		if err != nil {
			f.t.Fatal(err)
		}
		var devices []phoneGrants
		if err := json.Unmarshal(body, &devices); err != nil || len(devices) != 1 {
			f.t.Fatalf("devices: %s", body)
		}
		return devices[0].RyoniLocked
	}
	if !grant() {
		t.Fatal("a new phone did not get Ryoni while locked")
	}
	f.command("allow", "ryoniLocked", "off", id)
	if grant() {
		t.Fatal("grant not removed")
	}
	var again struct{ Token string }
	if err := json.Unmarshal([]byte(f.expect(200, token, "POST", "pair", f.invite())), &again); err != nil || again.Token == "" {
		t.Fatalf("re-pair: %v", err)
	}
	token = again.Token
	if grant() {
		t.Fatal("re-pairing widened what the phone may do")
	}
	f.command("allow", "ryoniLocked", "on", id)
	if !grant() {
		t.Fatal("grant not enabled")
	}
	f.command("allow", "ryoni", "off", id)
	if grant() {
		t.Fatal("turning Ryoni off left the locked grant")
	}
	t.Setenv("LOCK", "locked")
	if err := f.Run([]string{"allow", "ryoniLocked", "on", id}, io.Discard); err == nil {
		t.Fatal("enabled the locked grant while locked")
	}
	t.Setenv("LOCK", "unlocked")
	if err := f.Run([]string{"allow", "ryoniLocked", "on", id}, io.Discard); err == nil {
		t.Fatal("enabled the locked grant without the Ryoni grant")
	}
	f.command("allow", "ryoni", "on", id)
	f.command("allow", "ryoniLocked", "on", id)
	// A record from before this grant exists may not gain access on update.
	path := filepath.Join(f.Dir, "state.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := bytes.ReplaceAll(raw, []byte(`,"ryoniLocked":true`), nil)
	if bytes.Equal(old, raw) {
		t.Fatal("the grant is not stored")
	}
	if err := replaceFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCK", "locked")
	if got := f.access(token); got != (permissions{}) {
		t.Fatalf("an old record reached Ryoni while locked: %+v", got)
	}
}
