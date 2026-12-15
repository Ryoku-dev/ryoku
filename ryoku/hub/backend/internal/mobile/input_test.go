package mobile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInputPermissionsAndCommands(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	const move = `{"action":"move","x":50,"y":-11}`
	f.expect(401, "", "POST", "input", move)
	f.expect(403, token, "POST", "input", move)
	f.command("allow", "input", "on")
	f.expect(503, token, "POST", "input", move)
	root := os.Getenv("HOME")
	helper := `#!/bin/sh
while IFS= read -r line; do
    printf '%s\n' "$line" >> "$HOME/log"
    echo ok
done
echo closed >> "$HOME/log"
`
	if err := os.WriteFile(filepath.Join(root, "ryoku-hub-input"), []byte(helper), 0700); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{
		`{"action":"move","x":2049}`, `{"action":"text","text":"abc\nkey Return"}`,
		`{"action":"key","key":"Super_L"}`, `{"action":"click","text":"unexpected"}`,
		`{"action":"text","text":"` + strings.Repeat("x", 513) + `"}`,
		`{"action":"text","text":"\u0000"}`, `{"action":"launch"}`,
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
