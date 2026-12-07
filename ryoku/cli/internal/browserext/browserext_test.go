package browserext

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// testEnv is a machine in a temp dir: a home, a system root, the packaged
// extension files, and a PATH holding only the named browsers.
func testEnv(t *testing.T, bins ...string) Env {
	t.Helper()
	dir := t.TempDir()
	path := map[string]string{}
	for _, b := range bins {
		path[b] = filepath.Join(dir, "bin", b)
	}
	e := Env{
		Home:       filepath.Join(dir, "home"),
		RuntimeDir: filepath.Join(dir, "run"),
		Root:       filepath.Join(dir, "root"),
		LookPath: func(name string) (string, error) {
			if p, ok := path[name]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		},
	}.Defaults()
	mkdir(t, e.Home)
	return e
}

func mkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, p, body string) {
	t.Helper()
	mkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSON(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("parse %s: %v", p, err)
	}
	return m
}

// shipPackage lays the packaged extension files under the root: an xpi and
// a CRX3 whose manifest names version.
func shipPackage(t *testing.T, e Env, version string) {
	t.Helper()
	write(t, e.XPI(), "signed xpi")
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	f, _ := zw.Create("manifest.json")
	f.Write([]byte(`{"manifest_version":3,"version":"` + version + `"}`))
	zw.Close()
	var crx bytes.Buffer
	crx.WriteString("Cr24")
	binary.Write(&crx, binary.LittleEndian, uint32(3))
	binary.Write(&crx, binary.LittleEndian, uint32(4))
	crx.WriteString("\x12\x02ab") // a header the version reader skips
	crx.Write(zb.Bytes())
	write(t, e.CRX(), crx.String())
}

func firefoxRoot(t *testing.T, e Env) string {
	t.Helper()
	root := e.Sys("/usr/lib/firefox")
	write(t, filepath.Join(root, "application.ini"), "[App]\n")
	return root
}

func TestHostManifestsFollowWhereEachBrowserReads(t *testing.T) {
	e := testEnv(t)
	// A fresh Firefox 147 profile lives under XDG_CONFIG_HOME; the host
	// manifest still belongs in ~/.mozilla.
	mkdir(t, filepath.Join(e.ConfigHome, "mozilla", "firefox"))
	mkdir(t, filepath.Join(e.Home, ".librewolf"))
	mkdir(t, filepath.Join(e.ConfigHome, "chromium"))
	for _, b := range Browsers {
		if e.UsesProfile(b) {
			if _, err := e.EnsureHost(b); err != nil {
				t.Fatal(err)
			}
		}
	}
	ff := readJSON(t, filepath.Join(e.Home, ".mozilla", "native-messaging-hosts", HostName+".json"))
	if ff["path"] != e.Launcher() || ff["allowed_extensions"].([]any)[0] != FirefoxExtID {
		t.Fatalf("firefox manifest = %v", ff)
	}
	// LibreWolf reads ~/.mozilla now and ~/.librewolf in older builds.
	if _, err := os.Stat(filepath.Join(e.Home, ".librewolf", "native-messaging-hosts", HostName+".json")); err != nil {
		t.Fatalf("legacy librewolf manifest: %v", err)
	}
	cr := readJSON(t, filepath.Join(e.ConfigHome, "chromium", "NativeMessagingHosts", HostName+".json"))
	origins := cr["allowed_origins"].([]any)
	if origins[0] != "chrome-extension://"+ChromiumID+"/" || origins[1] != "chrome-extension://"+LegacyChromiumID+"/" {
		t.Fatalf("origins = %v", origins)
	}
	// A manifest naming only the old id is stale and gets rewritten.
	old := filepath.Join(e.ConfigHome, "chromium", "NativeMessagingHosts", HostName+".json")
	write(t, old, `{"name":"ryoku_theme","path":"`+e.Launcher()+`","allowed_origins":["chrome-extension://`+LegacyChromiumID+`/"]}`)
	b, _ := ByID("chromium")
	if pending, _ := e.HostPending(b); len(pending) != 1 {
		t.Fatalf("stale allow-list not noticed: %v", pending)
	}
}

func TestChromiumUserInstallAndRemove(t *testing.T) {
	e := testEnv(t, "chromium")
	b, _ := ByID("chromium")
	if !e.Present(b) {
		t.Fatal("chromium on PATH is present")
	}
	if ok, reason := e.Auto(b); ok || reason == "" {
		t.Fatalf("no packaged crx must not be automatic: %v %q", ok, reason)
	}
	shipPackage(t, e, "1.1.0")
	system, err := e.InstallUser(b)
	if err != nil || system {
		t.Fatalf("install: system=%v err=%v", system, err)
	}
	ext := readJSON(t, filepath.Join(e.ConfigHome, "chromium", "External Extensions", ChromiumID+".json"))
	if ext["external_crx"] != "/usr/share/ryoku/browser/ryoku-theme.crx" || ext["external_version"] != "1.1.0" {
		t.Fatalf("external file = %v", ext)
	}
	if !e.Installed(b) {
		t.Fatal("installed after install")
	}
	// A new package version makes the file stale.
	shipPackage(t, e, "1.2.0")
	if e.Installed(b) {
		t.Fatal("a version bump must be reinstalled")
	}
	if _, err := e.InstallUser(b); err != nil || !e.Installed(b) {
		t.Fatalf("reinstall: %v", err)
	}
	if err := e.RemoveUser(b); err != nil || e.Installed(b) {
		t.Fatalf("remove: %v installed=%v", err, e.Installed(b))
	}
}

func TestFirefoxPolicyMergesAndRemovesOnlyItsEntry(t *testing.T) {
	e := testEnv(t)
	shipPackage(t, e, "1.1.0")
	root := firefoxRoot(t, e)
	dst := filepath.Join(root, "distribution", "policies.json")
	write(t, dst, `{"policies":{"DisableAppUpdate":true,"ExtensionSettings":{"other@x":{"installation_mode":"blocked"}}}}`)
	b, _ := ByID("firefox")
	if !e.Present(b) || !e.NeedsSystem(b) {
		t.Fatal("a packaged Firefox is present and needs root")
	}
	if system, err := e.InstallUser(b); err != nil || !system {
		t.Fatalf("user part: system=%v err=%v", system, err)
	}
	for range 2 {
		if err := e.InstallSystem(b); err != nil {
			t.Fatal(err)
		}
	}
	if !e.Installed(b) {
		t.Fatal("installed after the system part")
	}
	doc := readJSON(t, dst)
	pol := doc["policies"].(map[string]any)
	ext := pol["ExtensionSettings"].(map[string]any)
	mine := ext[FirefoxExtID].(map[string]any)
	if pol["DisableAppUpdate"] != true || ext["other@x"] == nil || mine["install_url"] != "file:///usr/share/ryoku/browser/ryoku-theme.xpi" || mine["installation_mode"] != "normal_installed" {
		t.Fatalf("merged policy = %v", doc)
	}
	if got := e.RecordedBrowsers(); len(got) != 1 || got[0] != "firefox" {
		t.Fatalf("record = %v", got)
	}
	if err := e.RemoveSystem(b); err != nil {
		t.Fatal(err)
	}
	doc = readJSON(t, dst)
	pol = doc["policies"].(map[string]any)
	ext = pol["ExtensionSettings"].(map[string]any)
	if _, ok := ext[FirefoxExtID]; ok || ext["other@x"] == nil || pol["DisableAppUpdate"] != true {
		t.Fatalf("after remove = %v", doc)
	}
	if _, err := os.Stat(e.Sys(e.Record)); !os.IsNotExist(err) {
		t.Fatal("empty record must be removed")
	}
}

func TestFirefoxPolicyFileRyokuCreatedIsDeleted(t *testing.T) {
	e := testEnv(t)
	shipPackage(t, e, "1.1.0")
	root := firefoxRoot(t, e)
	b, _ := ByID("firefox")
	if err := e.InstallSystem(b); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "distribution", "policies.json")
	if !e.policyHasEntry(dst) {
		t.Fatal("policy not created")
	}
	if err := e.RemoveSystem(b); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("a policy file Ryoku created and emptied must go")
	}
}

func TestPolicyTheAdminSetIsNeverRemoved(t *testing.T) {
	e := testEnv(t)
	shipPackage(t, e, "1.1.0")
	firefoxRoot(t, e)
	// The system file is present: it is a target beside the distribution file.
	etc := e.Sys("/etc/firefox/policies/policies.json")
	write(t, etc, `{"policies":{"ExtensionSettings":{"ryoku-theme@ryoku.arch":{"installation_mode":"force_installed","install_url":"file:///usr/share/ryoku/browser/ryoku-theme.xpi"}}}}`)
	b, _ := ByID("firefox")
	if targets := e.PolicyTargets(b); len(targets) != 1 || targets[0] != etc {
		t.Fatalf("targets = %v", targets)
	}
	if err := e.InstallSystem(b); err != nil {
		t.Fatal(err)
	}
	if len(e.RecordedBrowsers()) != 0 {
		t.Fatal("an entry found in place is not recorded")
	}
	if err := e.RemoveSystem(b); err != nil {
		t.Fatal(err)
	}
	if !e.policyHasEntry(etc) {
		t.Fatal("the admin's entry was removed")
	}
}

func TestZenEntryBelongsToTheTheme(t *testing.T) {
	e := testEnv(t)
	shipPackage(t, e, "1.1.0")
	write(t, filepath.Join(e.Sys("/opt/zen-browser-bin"), "application.ini"), "")
	b, _ := ByID("zen")
	if err := e.InstallSystem(b); err != nil {
		t.Fatal(err)
	}
	if !e.Installed(b) || len(e.RecordedBrowsers()) != 0 {
		t.Fatalf("zen installed=%v record=%v", e.Installed(b), e.RecordedBrowsers())
	}
	if roots := e.ZenRoots(); len(roots) != 1 {
		t.Fatalf("zen roots = %v", roots)
	}
}

func TestChromeSystemExternalFile(t *testing.T) {
	e := testEnv(t, "google-chrome-stable")
	shipPackage(t, e, "1.1.0")
	b, _ := ByID("google-chrome")
	if system, err := e.InstallUser(b); err != nil || !system {
		t.Fatalf("user part: %v %v", system, err)
	}
	if err := e.InstallSystem(b); err != nil {
		t.Fatal(err)
	}
	p := e.Sys("/usr/share/google-chrome/extensions/" + ChromiumID + ".json")
	if got := readJSON(t, p); got["external_version"] != "1.1.0" || !e.Installed(b) {
		t.Fatalf("chrome external = %v", got)
	}
	if err := e.RemoveSystem(b); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("chrome external file left behind")
	}
}

func TestStatusReportsManualPathsAndConnection(t *testing.T) {
	e := testEnv(t, "brave", "chromium")
	mark := filepath.Join(e.RuntimeDir, "ryoku", "oni-helper", "browsers", "chromium-"+strconv.Itoa(os.Getpid()))
	write(t, mark, "")
	write(t, filepath.Join(e.RuntimeDir, "ryoku", "oni-helper", "browsers", "brave-0"), "")
	s := e.Status()
	if len(s.Browsers) != 2 {
		t.Fatalf("browsers = %+v", s.Browsers)
	}
	for _, b := range s.Browsers {
		switch b.ID {
		case "chromium":
			if !b.Connected || b.Auto || b.Manual != "/usr/share/ryoku/browser/dist/chromium" || b.Family != "chromium" {
				t.Fatalf("chromium = %+v", b)
			}
		case "brave":
			if b.Connected || b.Auto || b.Reason == "" {
				t.Fatalf("brave = %+v", b)
			}
		}
	}
	ff, _ := ByID("firefox")
	if got := e.Manual(ff); got != "/usr/share/ryoku/browser/dist/firefox/manifest.json" {
		t.Fatalf("firefox manual = %s", got)
	}
}

func TestCRXVersionRefusesOtherFiles(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.crx")
	write(t, p, "PK\x03\x04 not a crx")
	if _, err := CRXVersion(p); err == nil {
		t.Fatal("a zip is not a CRX3")
	}
}
