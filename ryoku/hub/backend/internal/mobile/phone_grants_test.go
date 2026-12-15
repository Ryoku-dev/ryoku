package mobile

import (
	"encoding/json"
	"testing"
)

func TestPhoneMirrorIsPerDevice(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	b, _ := f.pair()
	granted := func(token string) bool {
		var p permissions
		if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "status", "")), &p); err != nil {
			t.Fatal(err)
		}
		return p.Mirror
	}
	if granted(a) {
		t.Fatal("mirror start granted before opt-in")
	}
	f.command("allow", "mirror", "on", id)
	if !granted(a) || granted(b) {
		t.Fatal("incorrect mirror access")
	}
	f.expect(403, b, "POST", "mirror/start", "{}")
	f.command("allow", "mirror", "off", id)
	if granted(a) {
		t.Fatal("mirror start still granted")
	}
	f.expect(403, a, "POST", "mirror/start", "{}")
}
