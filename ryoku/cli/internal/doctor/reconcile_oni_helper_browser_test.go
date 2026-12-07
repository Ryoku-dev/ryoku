package doctor

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/browserext"
)

// oniHelperBox is a home with Chromium in use, the extension packaged under a
// temporary system root, and no real browser reachable on PATH.
func oniHelperBox(t *testing.T) (home string, sudo *[][]string) {
	t.Helper()
	home = t.TempDir()
	root := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("PATH", t.TempDir())
	browserRoot = root
	origSudo := oniHelperSudo
	calls := [][]string{}
	sudo = &calls
	oniHelperSudo = func(args ...string) error {
		calls = append(calls, args)
		return nil
	}
	t.Cleanup(func() {
		browserRoot = ""
		oniHelperSudo = origSudo
	})
	browserMkdir(t, filepath.Join(home, ".config", "chromium"))
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	f, _ := zw.Create("manifest.json")
	f.Write([]byte(`{"version":"1.1.0"}`))
	zw.Close()
	var crx bytes.Buffer
	crx.WriteString("Cr24")
	binary.Write(&crx, binary.LittleEndian, uint32(3))
	binary.Write(&crx, binary.LittleEndian, uint32(0))
	crx.Write(zb.Bytes())
	share := filepath.Join(root, "usr", "share", "ryoku", "browser")
	browserMkdir(t, share)
	if err := os.WriteFile(filepath.Join(share, "ryoku-theme.crx"), crx.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return home, sudo
}

func oniHelperSwitch(t *testing.T, home string, on bool) {
	t.Helper()
	dir := filepath.Join(home, ".config", "ryoku")
	browserMkdir(t, dir)
	body := `{"oni":{"on":true,"helper":{"on":false}}}`
	if on {
		body = `{"oni":{"on":true,"helper":{"on":true}}}`
	}
	if err := os.WriteFile(filepath.Join(dir, "shell.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileOniHelperBrowserFollowsTheSwitch(t *testing.T) {
	home, sudo := oniHelperBox(t)
	ext := filepath.Join(home, ".config", "chromium", "External Extensions", browserext.ChromiumID+".json")

	// Off and nothing added: nothing to do.
	oniHelperSwitch(t, home, false)
	if r := reconcileOniHelperBrowser(false); r.status != recOK {
		t.Fatalf("off: %s", r.status.label())
	}

	oniHelperSwitch(t, home, true)
	if r := reconcileOniHelperBrowser(true); r.status != recWouldFix {
		t.Fatalf("on, check-only: %s", r.status.label())
	}
	if _, err := os.Stat(ext); !os.IsNotExist(err) {
		t.Fatal("check-only wrote the extension file")
	}
	if r := reconcileOniHelperBrowser(false); r.status != recFixed || !strings.Contains(r.detail, "Chromium") {
		t.Fatalf("on: %s %q", r.status.label(), r.detail)
	}
	if _, err := os.Stat(ext); err != nil {
		t.Fatalf("extension file: %v", err)
	}
	if r := reconcileOniHelperBrowser(false); r.status != recOK {
		t.Fatalf("on, second run: %s", r.status.label())
	}

	oniHelperSwitch(t, home, false)
	if r := reconcileOniHelperBrowser(false); r.status != recFixed {
		t.Fatalf("turned off: %s", r.status.label())
	}
	if _, err := os.Stat(ext); !os.IsNotExist(err) {
		t.Fatal("extension file left after the switch went off")
	}
	if len(*sudo) != 0 {
		t.Fatalf("chromium needs no root: %v", *sudo)
	}
}

func TestReconcileOniHelperBrowserRemovesRecordedSystemPart(t *testing.T) {
	home, sudo := oniHelperBox(t)
	oniHelperSwitch(t, home, false)
	rec := filepath.Join(browserRoot, "var", "lib", "ryoku", "oni-helper-browser.json")
	browserMkdir(t, filepath.Dir(rec))
	if err := os.WriteFile(rec, []byte(`{"entries":[{"browser":"firefox","kind":"policy","path":"/x"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := reconcileOniHelperBrowser(false); r.status != recFixed {
		t.Fatalf("status %s", r.status.label())
	}
	if len(*sudo) != 1 || strings.Join((*sudo)[0], " ") != "ryoku-host oni-helper remove --system firefox" {
		t.Fatalf("sudo = %v", *sudo)
	}
}
