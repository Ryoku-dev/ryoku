package mobile

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPhonePresence(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	headers := map[string]string{"X-Ryoku-Battery": "0", "X-Ryoku-Charging": "1"}
	f.request("", "GET", "events", nil, headers)
	device := func() map[string]any {
		return f.command("status")["devices"].([]any)[0].(map[string]any)
	}
	if device()["active"] != nil {
		t.Fatal("unauthenticated presence")
	}
	f.request(token, "GET", "events", nil, headers)
	d := device()
	if d["active"] != true || d["charging"] != true || d["battery"] != float64(0) {
		t.Fatal(d)
	}
	headers["X-Ryoku-Battery"] = "250"
	f.request(token, "GET", "status", nil, headers)
	if device()["battery"] != nil {
		t.Fatal("invalid battery")
	}
	if err := os.WriteFile(f.phonePath(id), []byte(`{"At":1,"Battery":23}`), 0600); err != nil {
		t.Fatal(err)
	}
	if d := device(); d["active"] != nil || d["battery"] != nil {
		t.Fatal("stale presence", d)
	}
	f.command("revoke", id)
	if _, err := os.Stat(f.phonePath(id)); !os.IsNotExist(err) {
		t.Fatal("presence survived unpairing")
	}
}

func TestKitReceipts(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	other, otherID := f.pair()
	kit := func() map[string]any { return f.command("status", "--kit") }
	f.expect(200, token, "POST", "files?name=cover.jpg", "one")
	f.expect(200, other, "POST", "files?name=cover.jpg", "two")
	f.expect(200, token, "POST", "clipboard", `{"text":"private text"}`)
	local := kit()
	files := local["received"].([]any)
	latest := local["latest"].(map[string]any)
	if len(files) != 2 || files[0].(map[string]any)["name"] != "cover (1).jpg" || files[0].(map[string]any)["device"] != otherID || latest["device"] != id || latest["from"] != "Ryoku" || latest["at"] == nil {
		t.Fatal(local)
	}
	data, _ := json.Marshal(local)
	state, _ := os.ReadFile(filepath.Join(f.Dir, "state.json"))
	if strings.Contains(string(data), "digest") || strings.Contains(string(data)+string(state), "private text") || strings.Contains(f.expect(200, other, "GET", "status", ""), "cover") || f.command("status")["latest"] != nil {
		t.Fatal("private information leaked")
	}
	key := latest["id"].(string)
	if f.command("reveal", key)["text"] != "private text" {
		t.Fatal("missing selection")
	}
	denied := func() {
		t.Helper()
		if f.Run([]string{"reveal", key}, io.Discard) == nil {
			t.Fatal("unexpected reveal")
		}
	}
	t.Setenv("LOCK", "locked")
	denied()
	t.Setenv("LOCK", "unlocked")
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "contents"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	denied()
	f.expect(200, other, "POST", "clipboard", `{"text":"private text"}`)
	denied()
	key = kit()["latest"].(map[string]any)["id"].(string)
	f.command("clear", id)
	if len(kit()["received"].([]any)) != 1 || kit()["latest"] == nil {
		t.Fatal("cleared another device")
	}
	if _, err := os.Stat(filepath.Join(receivedDir(), "cover.jpg")); err != nil {
		t.Fatal(err)
	}
	f.pruneOffers(time.Now().Add(3 * time.Minute).Unix())
	denied()
	if kit()["latest"] != nil {
		t.Fatal("text survived expiry")
	}
	f.command("revoke", otherID)
	if kit()["received"] != nil && len(kit()["received"].([]any)) != 0 {
		t.Fatal("receipt survived unpairing")
	}
}

func TestKitInvitations(t *testing.T) {
	f := setup(t)
	old := f.command("pair", "--host", "10.0.2.2")
	current := f.command("pair", "--host", "10.0.2.2")
	f.command("cancel", old["invite"].(string))
	if f.command("status", "--kit")["invite"] != current["invite"] {
		t.Fatal("cancelled an unrelated code")
	}
	f.command("cancel", current["invite"].(string))
	if f.command("status")["pairing"] != false {
		t.Fatal("code still valid")
	}
	if f.Run([]string{"pair", "--qr", "10.0.2.2"}, io.Discard) == nil || f.command("status")["pairing"] != false {
		t.Fatal("published a code without qrencode")
	}
}

func TestWithdrawWaitingFile(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	_, peer := f.pair()
	path := filepath.Join(os.Getenv("HOME"), "demo")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	key := f.command("send", path, id)["id"].(string)
	if f.Run([]string{"withdraw", peer, key}, io.Discard) == nil {
		t.Fatal("other phone's transfer withdrawn")
	}
	f.expect(200, token, "GET", "files/"+key, "")
	f.command("withdraw", id, key)
	f.expect(404, token, "GET", "files/"+key, "")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
