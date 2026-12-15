package mobile

import (
	"encoding/json"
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
		phoneGrants: phoneGrants{Mirror: true, Ryoni: true, Reviews: true},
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
	if got := f.access(b); got != (permissions{}) {
		t.Fatalf("access while locked: %+v", got)
	}
}
