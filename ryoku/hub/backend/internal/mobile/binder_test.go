package mobile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBinderAccess(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	f.command("allow", "binder", "off")
	for _, path := range []string{"binder", "binder/own", "binder/own?format=gif", "binder/fedcba9876543210"} {
		f.expect(401, "", "GET", path, "")
		f.expect(403, token, "GET", path, "")
	}
	f.expect(403, token, "POST", "binder", "picture")
	f.command("allow", "binder", "on")
	f.expect(400, token, "GET", "binder/1234", "")
	f.expect(400, token, "GET", "binder/own?format=source", "")
	f.expect(400, token, "GET", "binder/fedcba9876543210?format=gif", "")
	f.expect(400, token, "POST", "binder", "")
	f.expect(413, token, "POST", "binder", strings.Repeat("x", maxCardBytes+1))
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "POST", "binder", "picture")
	f.expect(403, token, "GET", "binder/own", "")
	f.command("revoke", id)
	f.expect(401, token, "POST", "binder", "picture")
}

func TestBinderOriginalRequired(t *testing.T) {
	for _, reason := range []string{"missing the original Ryoku file signature", "the Ryoku sticker or its original picture failed verification"} {
		if got := scanMessage(reason); !strings.Contains(got, "original PNG or GIF") {
			t.Fatal(got)
		}
	}
}

func TestBinderCards(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	f.command("allow", "binder", "on")
	script := `#!/bin/sh
[ "$1" = cards ] || exit 1
card='{"id":"fedcba9876543210","name":"Crane","verified":true,"hero":{"file":"/private"},"levels":[[2,3]]}'
case "$2" in
list) echo "{\"cards\":[$card],\"hidden\":1}" ;;
render) if [ "$4" = moving ]; then printf 'GIF89a1234' > "$5"; else printf '\211PNG\015\012\032\012PNG' > "$5"; fi;;
scan) if [ "$(/usr/bin/cat "$3")" = picture ]; then echo "$card"; else echo 'cannot add your own card to the binder: /private' >&2;exit 1; fi;;
*) exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "ryoku-hub"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{f.expect(200, token, "GET", "binder", ""), f.expect(200, token, "POST", "binder", "picture")} {
		if !strings.Contains(body, "Crane") || !strings.Contains(body, `"verified":true`) || strings.Contains(body, "hero") || strings.Contains(body, "levels") || strings.Contains(body, "hidden") {
			t.Fatal(body)
		}
	}
	if got := f.expect(422, token, "POST", "binder", "own"); !strings.Contains(got, "your card") || strings.Contains(got, "private") {
		t.Fatal(got)
	}
	if got := f.expect(200, token, "GET", "binder/own?format=gif", ""); got != "GIF89a1234" {
		t.Fatal("gif changed")
	}
	for _, id := range []string{"own", "fedcba9876543210"} {
		if got := f.expect(200, token, "GET", "binder/"+id, ""); !strings.HasPrefix(got, "\x89PNG") {
			t.Fatal("missing still")
		}
	}
	if paths, _ := filepath.Glob(filepath.Join(f.Dir, ".card-*")); len(paths) != 0 {
		t.Fatal("left a picture behind")
	}
}
