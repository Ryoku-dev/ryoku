package mobile

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStagedUpdate(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	path := filepath.Join(t.TempDir(), "Hub.apk")
	stage := func(manifest string) string {
		var apk bytes.Buffer
		z := zip.NewWriter(&apk)
		file, err := z.Create("AndroidManifest.xml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write([]byte(manifest)); err != nil {
			t.Fatal(err)
		}
		if err = z.Close(); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, apk.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		f.command("update", path)
		return apk.String()
	}
	body := stage("first")
	digest := hash(body)
	endpoint := "update/" + digest
	checkOffer := func(want bool) {
		t.Helper()
		if strings.Contains(f.expect(200, token, "GET", "status", ""), digest) != want {
			t.Fatalf("wrong update visibility, expected %v", want)
		}
	}
	f.command("allow", "updates", "off")
	checkOffer(false)
	f.expect(403, token, "GET", endpoint, "")
	f.command("allow", "updates", "on")
	checkOffer(true)
	f.expect(401, "", "GET", endpoint, "")
	if err := os.WriteFile(path, []byte("not an APK"), 0600); err != nil {
		t.Fatal(err)
	}
	if f.stageAPK(path) == nil {
		t.Fatal("accepted an invalid APK")
	}
	if got := f.expect(200, token, "GET", endpoint, ""); got != body {
		t.Fatal("staged APK changed")
	}
	t.Setenv("LOCK", "locked")
	checkOffer(false)
	f.expect(403, token, "GET", endpoint, "")
	t.Setenv("LOCK", "unlocked")
	stage("second")
	checkOffer(false)
	f.expect(404, token, "GET", endpoint, "")
}
