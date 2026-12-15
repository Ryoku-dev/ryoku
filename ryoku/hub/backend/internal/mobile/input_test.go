package mobile

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakePointer(t *testing.T) string {
	t.Helper()
	root := os.Getenv("HOME")
	helper := `#!/bin/sh
if [ "$1" = "--direct" ]; then echo "$DIRECT"; exit 0; fi
while IFS= read -r line; do
    printf '%s\n' "$line" >> "$HOME/log"
    echo ok
done
echo closed >> "$HOME/log"
`
	if err := os.WriteFile(filepath.Join(root, "ryoku-hub-input"), []byte(helper), 0700); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestInputPermissionsAndCommands(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	const move = `{"action":"move","x":50,"y":-11}`
	f.expect(401, "", "POST", "input", move)
	f.command("allow", "input", "off")
	f.expect(403, token, "POST", "input", move)
	f.command("allow", "input", "on")
	f.expect(503, token, "POST", "input", move)
	root := fakePointer(t)
	for _, data := range []string{
		`{"action":"move","x":2049}`, `{"action":"text","text":"abc\nkey Return"}`,
		`{"action":"key","key":"Super_L"}`, `{"action":"click","text":"unexpected"}`,
		`{"action":"text","text":"` + strings.Repeat("x", 513) + `"}`,
		`{"action":"text","text":"\u0000"}`, `{"action":"launch"}`,
		`{"action":"point-click","x":-1,"y":0}`, `{"action":"point-drag","x":2,"y":65536}`,
		`{"action":"point-click","x":42}`, `{"action":"point-move","x":null,"y":42}`,
		`{"action":"point-right","x":1,"y":2,"key":"Escape"}`,
	} {
		f.expect(400, token, "POST", "input", data)
	}
	for _, data := range []string{
		move, `{"action":"click"}`, `{"action":"right"}`, `{"action":"text","text":"Ryoku 東京"}`,
		`{"action":"key","key":"Return"}`, `{"action":"scroll","y":5}`, `{"action":"drag","x":1}`,
	} {
		f.expect(200, token, "POST", "input", data)
	}
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "POST", "input", move)
	got, err := os.ReadFile(filepath.Join(root, "log"))
	if err != nil || string(got) != "move 50 -11\nclick\nright\ntext Ryoku 東京\nkey Return\nscroll 0 5\ndrag 1 0\nclosed\n" {
		t.Fatalf("unexpected input %q %v", got, err)
	}
	t.Setenv("LOCK", "unlocked")
	f.command("allow", "input", "off")
	f.expect(403, token, "POST", "input", move)
	f.command("revoke", id)
	f.expect(401, token, "POST", "input", move)
}

func TestDirectTouchFollowsDisplayChanges(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	fakePointer(t)
	check := func(want bool) {
		t.Helper()
		status := f.expect(200, token, "GET", "status", "")
		if strings.Contains(status, `"directTouch":true`) != want {
			t.Fatalf("expected direct touch capability %t", want)
		}
	}
	t.Setenv("DIRECT", "yes")
	f.command("allow", "input", "off")
	check(false)
	f.command("allow", "input", "on")
	check(true)
	t.Setenv("DIRECT", "no")
	check(false)
	t.Setenv("DIRECT", "yes")
	check(true)
	t.Setenv("LOCK", "locked")
	check(false)
}

func TestDirectTouchRequiresCurrentViewer(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	other, _ := f.pair()
	const click = `{"action":"point-click","x":0,"y":65535}`
	f.command("allow", "screen", "off")
	f.expect(403, token, "POST", "input", click)
	b := newInputBridge(f.Service)
	defer b.stop()
	viewer := id
	b.direct = func(device string) bool { return device == viewer }
	request := func(body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/input", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		b.handle(w, r, state{}, id)
		if w.Code != want {
			t.Fatalf("input status %d, want %d", w.Code, want)
		}
	}
	request(click, 403)
	f.command("allow", "screen", "on")
	f.expect(403, token, "POST", "input", click)
	f.expect(403, other, "POST", "input", click)
	root := fakePointer(t)
	request(click, 200)
	request(`{"action":"point-right","x":100,"y":10}`, 200)
	request(`{"action":"point-move","x":77,"y":3000}`, 200)
	request(`{"action":"point-drag","x":65535,"y":0}`, 200)
	viewer = "another-phone"
	request(click, 403)
	viewer = id
	f.command("allow", "input", "off")
	request(click, 403)
	got, err := os.ReadFile(filepath.Join(root, "log"))
	if err != nil || string(got) != "point-click 0 65535\npoint-right 100 10\npoint-move 77 3000\npoint-drag 65535 0\nclosed\n" {
		t.Fatalf("unexpected direct input %q %v", got, err)
	}
}

func TestInputDragDisconnect(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	f.command("allow", "input", "on")
	root := os.Getenv("HOME")
	helper := `#!/bin/sh
while read -r line; do echo ok; done
echo released > "$HOME/released"
`
	if err := os.WriteFile(filepath.Join(root, "ryoku-hub-input"), []byte(helper), 0700); err != nil {
		t.Fatal(err)
	}
	f.expect(200, token, "POST", "input", `{"action":"drag","x":10}`)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(root, "released")); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("lost release left a drag active")
}
