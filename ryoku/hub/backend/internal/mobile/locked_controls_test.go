package mobile

import (
	"encoding/json"
	"io"
	"testing"
)

func TestLockedGrant(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	_, other := f.pair()
	set := func(value string) error { return f.Run([]string{"allow", "lockedControls", value, id}, io.Discard) }
	enabled := func(target string) bool {
		raw, _ := json.Marshal(f.command("status")["devices"])
		var rows []struct {
			ID             string
			LockedControls bool
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		for _, d := range rows {
			if d.ID == target {
				return d.LockedControls
			}
		}
		t.Fatal("device missing")
		return false
	}
	if enabled(id) || enabled(other) {
		t.Fatal("not opt-in")
	}
	if err := set("on"); err != nil {
		t.Fatal(err)
	}
	if !enabled(id) || enabled(other) {
		t.Fatal("wrong phone")
	}
	t.Setenv("LOCK", "locked")
	if err := set("off"); err != nil || enabled(id) {
		t.Fatal("cannot revoke")
	}
	if set("on") == nil {
		t.Fatal("enabled while locked")
	}
	t.Setenv("LOCK", "")
	if set("on") == nil {
		t.Fatal("unknown lock state")
	}
	t.Setenv("LOCK", "unlocked")
	if err := set("on"); err != nil {
		t.Fatal(err)
	}
	var rotated struct{ Token string }
	if err := json.Unmarshal([]byte(f.expect(200, a, "POST", "pair", f.invite())), &rotated); err != nil || rotated.Token == "" {
		t.Fatal("credential rotation failed", err)
	}
	if enabled(id) {
		t.Fatal("credential rotation kept locked access")
	}
	t.Setenv("LOCK", "locked")
	f.expect(401, a, "POST", "control", `{"action":"mute"}`)
	f.expect(403, rotated.Token, "POST", "control", `{"action":"mute"}`)
	t.Setenv("LOCK", "unlocked")
	f.command("allow", "controls", "off")
	if set("on") == nil {
		t.Fatal("parent disabled")
	}
}

func TestLockedStatus(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	b, _ := f.pair()
	f.command("allow", "lockedControls", "on", id)
	t.Setenv("LOCK", "locked")
	if f.access(b) != (permissions{}) {
		t.Fatal("wrong phone")
	}
	want := permissions{Controls: true, Music: true, phoneGrants: phoneGrants{LockedControls: true}}
	if f.access(a) != want {
		t.Fatal("wrong locked permissions")
	}
	var snap snapshot
	if err := json.Unmarshal([]byte(f.expect(200, a, "GET", "status", "")), &snap); err != nil ||
		!snap.Locked || snap.CanLaunchTunes || !snap.HasPlayer || snap.NowPlaying != "Title" || snap.Volume != 25 || len(snap.Networks) != 0 || snap.Capture != nil || snap.SystemStats != nil {
		t.Fatal("bad locked status", err)
	}
	f.command("allow", "music", "off")
	want.Music = false
	if f.access(a) != want {
		t.Fatal("music parent ignored")
	}
	t.Setenv("LOCK", "unknown")
	if f.access(a) != (permissions{}) {
		t.Fatal("unknown state granted access")
	}
	t.Setenv("LOCK", "unlocked")
	if !f.access(a).Files {
		t.Fatal("unlocked access not restored")
	}
}

func TestLockedActions(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	b, _ := f.pair()
	f.command("allow", "lockedControls", "on", id)
	t.Setenv("LOCK", "locked")
	for _, action := range []string{"playPause", "previous", "next", "volume", "mute", "nextWallpaper"} {
		body := `{"action":"` + action + `","value":35}`
		f.expect(200, a, "POST", "control", body)
		f.expect(403, b, "POST", "control", body)
	}
	f.expect(400, a, "POST", "control", `{"action":"volume","value":101}`)
	f.expect(403, a, "POST", "control", `{"action":"openTunes"}`)
	f.expect(403, a, "POST", "control", `{"action":"lock"}`)
	f.expect(401, "", "POST", "control", `{"action":"mute"}`)
	for _, path := range []string{"clipboard", "desk", "screen", "wallpaper", "ryoni", "kit/downloads", "mirror/status", "binder", "files/any", "update/any"} {
		f.expect(403, a, "GET", path, "")
	}
	for _, path := range []string{"clipboard", "desk/open", "desk/commands", "capture/any", "files", "ryoni/review/approve", "tune/any"} {
		f.expect(403, a, "POST", path, `{}`)
	}
	f.expect(403, a, "POST", "input", `{"action":"click"}`)
	t.Setenv("LOCK", "unknown")
	f.expect(403, a, "POST", "control", `{"action":"mute"}`)
	t.Setenv("LOCK", "locked")
	f.expect(503, a, "POST", "pair", f.invite())
	f.expect(200, a, "GET", "events", "")
	f.command("allow", "controls", "off")
	f.command("allow", "controls", "on")
	f.expect(403, a, "POST", "control", `{"action":"mute"}`)
	f.expect(200, a, "DELETE", "pair", "")
	f.expect(401, a, "POST", "control", `{"action":"mute"}`)
}
