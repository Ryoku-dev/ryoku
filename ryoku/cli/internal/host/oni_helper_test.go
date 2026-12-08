package host

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/browserext"
)

// oniHelperApp is ryoku-host on a machine in a temp dir with the named
// browsers on PATH, the extension packaged, and a Firefox install.
func oniHelperApp(t *testing.T, uid int, bins ...string) (*App, *fakeRunner, *bytes.Buffer, *bytes.Buffer, browserext.Env) {
	t.Helper()
	dir := t.TempDir()
	on := map[string]bool{}
	for _, b := range bins {
		on[b] = true
	}
	env := browserext.Env{
		Home: filepath.Join(dir, "home"), Root: filepath.Join(dir, "root"),
		LookPath: func(name string) (string, error) {
			if on[name] {
				return filepath.Join(dir, "bin", name), nil
			}
			return "", errors.New("absent")
		},
		RootOwned: func(p string) bool {
			return strings.HasPrefix(p, filepath.Join(dir, "root")+string(filepath.Separator))
		},
		Procs: func() []browserext.Proc { return nil },
	}.Defaults()
	mustWrite(t, env.XPI(), "xpi")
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
	mustWrite(t, env.CRX(), crx.String())
	runner := &fakeRunner{}
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	app := New(Config{Runner: runner, Stdout: stdout, Stderr: stderr, Getenv: func(string) string { return "" }, UID: uid, UIDSet: true, BrowserEnv: &env})
	return app, runner, stdout, stderr, env
}

func mustWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOniHelperInstallAsksPolkitOnlyForTheSystemPart(t *testing.T) {
	app, runner, stdout, stderr, env := oniHelperApp(t, 1000, "chromium", "firefox")
	mustWrite(t, env.Sys("/usr/lib/firefox/application.ini"), "")
	if code := app.Execute([]string{"oni-helper", "install"}); code != ExitOK {
		t.Fatalf("install = %d: %s", code, stderr)
	}
	// Each browser it set up gets a line saying what to do next.
	if !strings.Contains(stdout.String(), "Chromium: Open Chromium;") {
		t.Fatalf("stdout = %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(env.ConfigHome, "chromium", "External Extensions", browserext.ChromiumID+".json")); err != nil {
		t.Fatalf("chromium needs no root and is installed directly: %v", err)
	}
	if len(runner.commands) != 1 || argv(runner.commands[0]) != "pkexec /usr/bin/ryoku-host oni-helper install --system firefox" {
		t.Fatalf("commands = %v", runner.commands)
	}
}

func TestOniHelperNamedBrowserWithoutAutomaticInstall(t *testing.T) {
	app, runner, _, stderr, _ := oniHelperApp(t, 1000, "brave")
	if code := app.Execute([]string{"oni-helper", "install", "brave"}); code != ExitAbsent {
		t.Fatalf("brave = %d", code)
	}
	if !strings.Contains(stderr.String(), "brave://extensions") || !strings.Contains(stderr.String(), "/usr/share/ryoku/browser/dist/chromium") || len(runner.commands) != 0 {
		t.Fatalf("stderr %q commands %v", stderr, runner.commands)
	}
	if code := app.Execute([]string{"oni-helper", "install", "vivaldi"}); code != ExitAbsent {
		t.Fatalf("absent vivaldi = %d", code)
	}
	if code := app.Execute([]string{"oni-helper", "install", "netscape"}); code != ExitUsage {
		t.Fatalf("unknown browser = %d", code)
	}
}

func TestOniHelperSystemPartRunsOnlyAsRoot(t *testing.T) {
	app, _, _, _, _ := oniHelperApp(t, 1000, "firefox")
	if code := app.Execute([]string{"oni-helper", "install", "--system", "firefox"}); code != ExitFailure {
		t.Fatalf("--system as a user = %d", code)
	}
	root, _, _, stderr, env := oniHelperApp(t, 0, "firefox")
	if code := root.Execute([]string{"oni-helper", "install"}); code != ExitFailure {
		t.Fatalf("user part as root = %d", code)
	}
	mustWrite(t, env.Sys("/usr/lib/firefox/application.ini"), "")
	if code := root.Execute([]string{"oni-helper", "install", "--system", "firefox"}); code != ExitOK {
		t.Fatalf("--system as root = %d: %s", code, stderr)
	}
	if got := env.RecordedBrowsers(); len(got) != 1 || got[0] != "firefox" {
		t.Fatalf("record = %v", got)
	}
	// Removing with no names takes back every recorded browser.
	if code := root.Execute([]string{"oni-helper", "remove", "--system"}); code != ExitOK {
		t.Fatalf("remove --system = %d: %s", code, stderr)
	}
	if got := env.RecordedBrowsers(); len(got) != 0 {
		t.Fatalf("record after remove = %v", got)
	}
}

func TestOniHelperRemoveAsksPolkitForRecordedBrowsers(t *testing.T) {
	app, runner, _, stderr, env := oniHelperApp(t, 1000, "chromium")
	mustWrite(t, env.Sys(env.Record), `{"entries":[{"browser":"firefox","kind":"policy","path":"/x"}]}`)
	ext := filepath.Join(env.ConfigHome, "chromium", "External Extensions", browserext.ChromiumID+".json")
	mustWrite(t, ext, "{}")
	if code := app.Execute([]string{"oni-helper", "remove"}); code != ExitOK {
		t.Fatalf("remove = %d: %s", code, stderr)
	}
	if _, err := os.Stat(ext); !os.IsNotExist(err) {
		t.Fatal("chromium external file left")
	}
	if len(runner.commands) != 1 || argv(runner.commands[0]) != "pkexec /usr/bin/ryoku-host oni-helper remove --system firefox" {
		t.Fatalf("commands = %v", runner.commands)
	}
}

func TestOniHelperStatusJSON(t *testing.T) {
	app, _, stdout, _, _ := oniHelperApp(t, 1000, "chromium")
	if code := app.Execute([]string{"oni-helper", "status"}); code != ExitOK {
		t.Fatalf("status = %d", code)
	}
	var s browserext.Status
	if err := json.Unmarshal(stdout.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Browsers) != 1 || s.Browsers[0].ID != "chromium" || !s.Browsers[0].Auto || s.Browsers[0].Installed || !s.Package.CRX || s.Package.Version != "1.1.0" {
		t.Fatalf("status = %+v", s)
	}
}
