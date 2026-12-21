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
	"strings"
	"testing"
	"time"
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
	}
	// Everything under the system root is root's; the home is the person's.
	root := e.Root
	e.RootOwned = func(p string) bool { return strings.HasPrefix(p, root+string(filepath.Separator)) }
	e.Procs = func() []Proc { return nil }
	e = e.Defaults()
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

// Match the manifest and shlex-quoted launcher written by Oni's browser/register.py.
func installOniHost(t *testing.T, e Env, b Browser) (string, string, string) {
	t.Helper()
	path := e.HostManifestPaths(b)[0]
	launcher := filepath.Join(filepath.Dir(path), "oni-helper-browser-host")
	bin := filepath.Join(e.Home, ".local", "bin", "oni-helper")
	if b.Gecko {
		bin = filepath.Join(e.Home, "Oni's tools", "oni-helper")
	}
	if err := writeFile(bin, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	quoted := bin
	if strings.ContainsAny(bin, " '") {
		quoted = "'" + strings.ReplaceAll(bin, "'", `'"'"'`) + "'"
	}
	shim := "#!/bin/sh\n# Managed by Oni Helper\nexec " + quoted + " browser-host \"$@\"\n"
	if err := writeFile(launcher, []byte(shim), 0o700); err != nil {
		t.Fatal(err)
	}
	m := e.HostManifest(b)
	m["description"], m["path"] = "Ryoku palette and Oni Helper", launcher
	if !b.Gecko {
		m["allowed_origins"] = []string{"chrome-extension://" + ChromiumID + "/"}
	}
	if err := writeJSON(path, m, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, launcher, bin
}

func TestEnsureHostPreservesOni(t *testing.T) {
	for _, id := range []string{"chromium", "google-chrome", "firefox", "zen", "librewolf"} {
		t.Run(id, func(t *testing.T) {
			e := testEnv(t)
			b, _ := ByID(id)
			path, launcher, _ := installOniHost(t, e, b)
			// Only LibreWolf's separate legacy directory needs the shared launcher.
			if pending, shared := e.HostPending(b); len(pending) != len(e.HostManifestPaths(b))-1 || shared != (id == "librewolf") {
				t.Fatalf("pending = %v, shared launcher = %v", pending, shared)
			}
			for _, sharedReady := range []bool{false, true} {
				if sharedReady {
					if err := e.writeLauncher(); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := e.EnsureHost(b); err != nil {
					t.Fatal(err)
				}
				if got := readJSON(t, path)["path"]; got != launcher {
					t.Fatalf("replaced Oni host with %v", got)
				}
				if pending, shared := e.HostPending(b); len(pending) != 0 || shared {
					t.Fatalf("still pending: %v, shared launcher = %v", pending, shared)
				}
			}
		})
	}
}

func TestEnsureHostRepairsBrokenOni(t *testing.T) {
	for _, failure := range []string{
		"wrong id", "extra origin", "wrong type", "wrong Gecko id", "foreign path",
		"missing launcher", "not executable", "no marker", "wrong command", "missing binary",
	} {
		t.Run(failure, func(t *testing.T) {
			e := testEnv(t)
			b, _ := ByID("chromium")
			if failure == "wrong Gecko id" {
				b, _ = ByID("firefox")
			}
			path, launcher, bin := installOniHost(t, e, b)
			doc := readJSON(t, path)
			var err error
			switch failure {
			case "wrong id":
				doc["allowed_origins"] = []string{"chrome-extension://" + LegacyChromiumID + "/"}
			case "extra origin":
				doc["allowed_origins"] = e.HostManifest(b)["allowed_origins"]
			case "wrong Gecko id":
				doc["allowed_extensions"] = []string{"other@example.org"}
			case "wrong type":
				doc["type"] = "other"
			case "foreign path":
				other := filepath.Join(e.Home, filepath.Base(launcher))
				err = os.Link(launcher, other)
				doc["path"] = other
			case "missing launcher":
				err = os.Remove(launcher)
			case "not executable":
				err = os.Chmod(launcher, 0o600)
			case "no marker":
				write(t, launcher, "#!/bin/sh\nexec "+bin+" browser-host \"$@\"\n")
			case "wrong command":
				write(t, launcher, "#!/bin/sh\n# Managed by Oni Helper\nexit 1\n")
			case "missing binary":
				err = os.Remove(bin)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := writeJSON(path, doc, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := e.EnsureHost(b); err != nil {
				t.Fatal(err)
			}
			if got := readJSON(t, path)["path"]; got != e.Launcher() {
				t.Fatalf("preserved broken host %v", got)
			}
		})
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

// A kill between the policy rename and the record must not leave a policy that
// no removal ever takes back, so the entry is noted before the file is written.
func TestInterruptedPolicyWriteStaysRecorded(t *testing.T) {
	e := testEnv(t)
	shipPackage(t, e, "1.1.0")
	root := firefoxRoot(t, e)
	dist := filepath.Join(root, "distribution")
	write(t, dist, "not a directory")
	dst := filepath.Join(dist, "policies.json")
	b, _ := ByID("firefox")
	if err := e.InstallSystem(b); err == nil {
		t.Fatal("a policy that cannot be written must fail the install")
	}
	if got := e.RecordedBrowsers(); len(got) != 1 || got[0] != "firefox" {
		t.Fatalf("record = %v, want the interrupted policy noted before the write", got)
	}
	// The killed child's rename landed after all; removal still knows it.
	if err := os.Remove(dist); err != nil {
		t.Fatal(err)
	}
	write(t, dst, `{"policies":{"ExtensionSettings":{"ryoku-theme@ryoku.arch":{"installation_mode":"normal_installed","install_url":"file:///usr/share/ryoku/browser/ryoku-theme.xpi"}}}}`)
	if err := e.RemoveSystem(b); err != nil {
		t.Fatal(err)
	}
	if e.policyHasEntry(dst) {
		t.Fatal("the interrupted policy survived removal")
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
	mark := filepath.Join(e.RuntimeDir, "ryoku", "browser", "browsers", "chromium-"+strconv.Itoa(os.Getpid()))
	write(t, mark, "")
	write(t, filepath.Join(e.RuntimeDir, "ryoku", "browser", "browsers", "brave-0"), "")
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

// omni writes an omni.ja at root whose AppConstants carry the add-on rules.
func omni(t *testing.T, root string, requireSigning, appScope, sideload bool) {
	t.Helper()
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	f, _ := zw.Create("modules/AppConstants.sys.mjs")
	f.Write([]byte("export var AppConstants = Object.freeze({\n  MOZ_REQUIRE_SIGNING: " + strconv.FormatBool(requireSigning) +
		",\n\n  MOZ_UNSIGNED_APP_SCOPE: " + strconv.FormatBool(appScope) +
		",\n\n  MOZ_ALLOW_ADDON_SIDELOAD: " + strconv.FormatBool(sideload) + ",\n});\n"))
	zw.Close()
	write(t, filepath.Join(root, "application.ini"), "[App]\n")
	write(t, filepath.Join(root, "omni.ja"), zb.String())
}

// shipSource lays the packaged, unpacked Firefox extension (no signed xpi).
func shipSource(t *testing.T, e Env, version string) {
	t.Helper()
	src := e.Sys(filepath.Join(e.Share, "dist", "firefox"))
	write(t, filepath.Join(src, "manifest.json"), `{"manifest_version":2,"version":"`+version+`"}`)
	write(t, filepath.Join(src, "src", "background.js"), "// bg\n")
}

func TestReadGeckoBuild(t *testing.T) {
	dir := t.TempDir()
	omni(t, dir, false, true, false)
	b, err := ReadGeckoBuild(dir)
	if err != nil || b.RequireSigning || !b.UnsignedAppScope || b.AllowSideload {
		t.Fatalf("build = %+v %v", b, err)
	}
	if _, err := ReadGeckoBuild(t.TempDir()); err == nil {
		t.Fatal("no omni.ja must be an error")
	}
}

// A Zen unpacked into the home takes unsigned add-ons: the person's part
// packs the xpi, installs it by policy with the signature check off, and
// takes back only what it added.
func TestZenWithoutSigningInstallsUnsignedByPolicy(t *testing.T) {
	e := testEnv(t)
	shipSource(t, e, "1.1.0")
	root := filepath.Join(e.Home, ".local", "opt", "zen")
	omni(t, root, false, true, false)
	dst := filepath.Join(root, "distribution", "policies.json")
	write(t, dst, `{"policies":{"DisableTelemetry":true,"Preferences":{"ui.x":{"Value":1}}}}`)
	b, _ := ByID("zen")
	if p := e.Plan(b); p.Method != MethodUnsigned {
		t.Fatalf("plan = %+v", p)
	}
	if e.NeedsSystem(b) {
		t.Fatal("a Zen in the home needs no root")
	}
	if st := e.BrowserStatus(b); st.State != StateAvailable || !strings.Contains(st.Reason, SignaturePref) {
		t.Fatalf("status before = %+v", st)
	}
	for range 2 {
		if system, err := e.InstallUser(b); err != nil || system {
			t.Fatalf("install: system=%v err=%v", system, err)
		}
	}
	xpi := filepath.Join(e.DataHome, "ryoku", "browser", "ryoku-theme-1.1.0-unsigned.xpi")
	zr, err := zip.OpenReader(xpi)
	if err != nil || len(zr.File) != 2 || zr.File[0].Name != "manifest.json" {
		t.Fatalf("xpi: %v", err)
	}
	zr.Close()
	pol := readJSON(t, dst)["policies"].(map[string]any)
	mine := pol["ExtensionSettings"].(map[string]any)[FirefoxExtID].(map[string]any)
	prefs := pol["Preferences"].(map[string]any)
	if mine["install_url"] != "file://"+xpi || prefs[SignaturePref].(map[string]any)["Value"] != false || prefs["ui.x"] == nil || pol["DisableTelemetry"] != true {
		t.Fatalf("policy = %v", pol)
	}
	if !e.Installed(b) || len(e.RecordedBrowsers()) != 0 || len(e.UserRecordedBrowsers()) != 1 {
		t.Fatalf("installed=%v sys=%v user=%v", e.Installed(b), e.RecordedBrowsers(), e.UserRecordedBrowsers())
	}
	// A new package version is a new URL, so the browser updates; the old xpi goes.
	shipSource(t, e, "1.2.0")
	if e.Installed(b) {
		t.Fatal("a version bump must be reinstalled")
	}
	if _, err := e.InstallUser(b); err != nil || !e.Installed(b) {
		t.Fatalf("reinstall: %v", err)
	}
	if _, err := os.Stat(xpi); !os.IsNotExist(err) {
		t.Fatal("the old xpi stays behind")
	}
	if err := e.RemoveUser(b); err != nil {
		t.Fatal(err)
	}
	pol = readJSON(t, dst)["policies"].(map[string]any)
	if pol["ExtensionSettings"] != nil || pol["Preferences"].(map[string]any)[SignaturePref] != nil || pol["Preferences"].(map[string]any)["ui.x"] == nil || pol["DisableTelemetry"] != true {
		t.Fatalf("after remove = %v", pol)
	}
	if m, _ := filepath.Glob(filepath.Join(e.DataHome, "ryoku", "browser", "*.xpi")); len(m) != 0 || len(e.UserRecordedBrowsers()) != 0 {
		t.Fatalf("left: %v %v", m, e.UserRecordedBrowsers())
	}
}

// The person's own signature-check setting is never taken back.
func TestUnsignedKeepsThePersonsSignaturePref(t *testing.T) {
	e := testEnv(t)
	shipSource(t, e, "1.1.0")
	root := filepath.Join(e.Home, ".local", "opt", "zen")
	omni(t, root, false, false, false)
	dst := filepath.Join(root, "distribution", "policies.json")
	write(t, dst, `{"policies":{"Preferences":{"xpinstall.signatures.required":{"Value":false,"Status":"locked"}}}}`)
	b, _ := ByID("zen")
	if _, err := e.InstallUser(b); err != nil || !e.Installed(b) {
		t.Fatalf("install: %v", err)
	}
	if err := e.RemoveUser(b); err != nil {
		t.Fatal(err)
	}
	pref := readJSON(t, dst)["policies"].(map[string]any)["Preferences"].(map[string]any)[SignaturePref].(map[string]any)
	if pref["Status"] != "locked" {
		t.Fatalf("pref = %v", pref)
	}
}

// A packaged Firefox that requires signing but loads unsigned add-ons from
// its own folder gets a pointer there, written by root.
func TestFirefoxAppScopePointerIsRoots(t *testing.T) {
	e := testEnv(t, "firefox")
	shipSource(t, e, "1.1.0")
	root := e.Sys("/usr/lib/firefox")
	omni(t, root, true, true, true)
	b, _ := ByID("firefox")
	if p := e.Plan(b); p.Method != MethodAppScope {
		t.Fatalf("plan = %+v", p)
	}
	ptr := filepath.Join(root, "browser", "extensions", FirefoxExtID)
	if system, err := e.InstallUser(b); err != nil || !system {
		t.Fatalf("user part: system=%v err=%v", system, err)
	}
	if _, err := os.Stat(ptr); !os.IsNotExist(err) {
		t.Fatal("the person's part wrote into a system install")
	}
	if err := e.InstallSystem(b); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(ptr)
	if strings.TrimSpace(string(body)) != "/usr/share/ryoku/browser/dist/firefox" || !e.Installed(b) {
		t.Fatalf("pointer = %q installed=%v", body, e.Installed(b))
	}
	if err := e.RemoveSystem(b); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(ptr)); !os.IsNotExist(err) {
		t.Fatal("the extensions folder Ryoku made stays behind")
	}
}

func TestSigningOnlyFirefoxIsManualWithSteps(t *testing.T) {
	e := testEnv(t, "firefox")
	shipSource(t, e, "1.1.0")
	omni(t, e.Sys("/usr/lib/firefox"), true, true, false)
	b, _ := ByID("firefox")
	st := e.BrowserStatus(b)
	if st.State != StateManual || st.Auto || !strings.Contains(st.Reason, "signed by Mozilla") || !strings.Contains(st.Next, "about:debugging") || !strings.Contains(st.Next, "restarts") {
		t.Fatalf("status = %+v", st)
	}
}

// Chromium takes external extensions when it starts, so the words follow
// whether it runs and since when.
func TestChromiumStateFollowsTheBrowser(t *testing.T) {
	e := testEnv(t, "chromium")
	shipPackage(t, e, "1.1.0")
	b, _ := ByID("chromium")
	if st := e.BrowserStatus(b); st.State != StateAvailable || st.Next != "Press Install." {
		t.Fatalf("before = %+v", st)
	}
	if _, err := e.InstallUser(b); err != nil {
		t.Fatal(err)
	}
	ext := filepath.Join(e.ConfigHome, "chromium", "External Extensions", ChromiumID+".json")
	fi, _ := os.Stat(ext)
	var procs []Proc
	e.Procs = func() []Proc { return procs }
	if st := e.BrowserStatus(b); st.State != StateInstalled || !strings.HasPrefix(st.Next, "Open Chromium") {
		t.Fatalf("not running = %+v", st)
	}
	procs = []Proc{{Browser: "chromium", Start: fi.ModTime().Add(-time.Hour)}}
	if st := e.BrowserStatus(b); st.Next != "Restart Chromium." {
		t.Fatalf("open since before = %+v", st)
	}
	procs = []Proc{{Browser: "chromium", Start: fi.ModTime().Add(time.Second)}}
	if st := e.BrowserStatus(b); !strings.Contains(st.Next, "Load unpacked") {
		t.Fatalf("started after but not taken = %+v", st)
	}
	mkdir(t, filepath.Join(e.ConfigHome, "chromium", "Default", "Extensions", ChromiumID))
	if st := e.BrowserStatus(b); !strings.Contains(st.Next, "chrome://extensions") || strings.Contains(st.Next, "Load unpacked") {
		t.Fatalf("taken, not connected = %+v", st)
	}
	write(t, filepath.Join(e.RuntimeDir, "ryoku", "browser", "browsers", "chromium-"+strconv.Itoa(os.Getpid())), "")
	if st := e.BrowserStatus(b); st.State != StateConnected || st.Next != "" || st.Reason == "" {
		t.Fatalf("connected = %+v", st)
	}
}

func TestExeBrowser(t *testing.T) {
	for exe, want := range map[string]string{
		"/usr/lib/chromium/chromium":        "chromium",
		"/usr/lib/firefox/firefox":          "firefox",
		"/home/p/.local/opt/zen/zen":        "zen",
		"/opt/google/chrome/chrome":         "google-chrome",
		"/opt/brave.com/brave/brave":        "brave",
		"/usr/lib/chromium/chrome_crashpad": "",
	} {
		if got := ExeBrowser(exe); got != want {
			t.Errorf("%s = %q, want %q", exe, got, want)
		}
	}
}
