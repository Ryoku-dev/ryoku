package browserext

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOniSystemPolicy(t *testing.T) {
	e := testEnv(t)
	write(t, e.Sys(oniPackages+"/ryoku-1.3.0.xpi"), "fixture packaged XPI")
	for id, root := range map[string]string{"firefox": "/usr/lib/firefox", "zen": "/opt/zen-browser-bin"} {
		write(t, e.Sys(root+"/application.ini"), "[App]")
		policy := e.Sys(root + "/distribution/policies.json")
		write(t, policy, `{"policies":{"DisableTelemetry":true}}`)
		if got, err := e.oniSystem("status", id); err != nil || !got.Available || got.Installed {
			t.Fatalf("%s before install: %+v, %v", id, got, err)
		}
		if got, err := e.oniSystem("install", id); err != nil || !got.Installed {
			t.Fatalf("%s install: %+v, %v", id, got, err)
		}
		doc, ok := readPolicy(policy)
		if !ok || doc.Policies.ExtensionSettings[FirefoxExtID].Mode != "normal_installed" ||
			policyEntryURL(policy) != "file://"+oniPackages+"/ryoku-1.3.0.xpi" || policySignaturesOff(policy) {
			t.Fatalf("%s got the wrong extension policy", id)
		}
		foreign := `{"policies":{"ExtensionSettings":{"ryoku-theme@ryoku.arch":{"installation_mode":"blocked"}}}}`
		write(t, policy, foreign)
		if _, err := e.oniSystem("install", id); err == nil {
			t.Fatalf("%s overwrote an administrator's policy", id)
		}
		if data, err := os.ReadFile(policy); err != nil || string(data) != foreign {
			t.Fatalf("%s changed policy after refusing install: %v", id, err)
		}
		// Disconnect takes back only what this added.
		write(t, policy, `{"policies":{"DisableTelemetry":true}}`)
		if got, err := e.oniSystem("install", id); err != nil || !got.Installed {
			t.Fatalf("%s reinstall: %+v, %v", id, got, err)
		}
		// A policy on disk always has its record, or removal would never see it.
		if got := recordedBrowsers(e.Sys(OniRecord)); len(got) != 1 || got[0] != id {
			t.Fatalf("%s record = %v", id, got)
		}
		if got, err := e.oniSystem("remove", id); err != nil || got.Installed {
			t.Fatalf("%s remove: %+v, %v", id, got, err)
		}
		if got, err := e.oniSystem("remove", id); err != nil || got.Installed {
			t.Fatalf("%s remove again: %+v, %v", id, got, err)
		}
		if data, err := os.ReadFile(policy); err != nil || !bytes.Contains(data, []byte(`"DisableTelemetry": true`)) ||
			policyEntryURL(policy) != "" {
			t.Fatalf("%s after remove: %s", id, data)
		}
	}
}

// Ryoni can be uninstalled while its root-owned Gecko policy stays on the
// machine. The read still has to name the entry, and the removal still has to
// reach the revert, which works from the record.
func TestOniSystemRemovesAfterThePackageLeft(t *testing.T) {
	e := testEnv(t)
	write(t, e.Sys(oniPackages+"/ryoku-1.3.0.xpi"), "fixture packaged XPI")
	root := e.Sys("/usr/lib/firefox")
	write(t, root+"/application.ini", "[App]")
	policy := root + "/distribution/policies.json"
	write(t, policy, `{"policies":{"DisableTelemetry":true}}`)
	if got := oniAnswer(t, e, "install", "firefox"); got["installed"] != true {
		t.Fatalf("install: %v", got)
	}
	if err := os.RemoveAll(e.Sys(oniPackages)); err != nil {
		t.Fatal(err)
	}
	if got := oniAnswer(t, e, "status", "firefox"); got["available"] != true || got["held"] != true {
		t.Fatalf("status with the package gone: %v", got)
	}
	if got := oniAnswer(t, e, "remove", "firefox"); got["held"] == true || got["installed"] == true {
		t.Fatalf("remove with the package gone: %v", got)
	}
	if entry := policyEntryURL(policy); entry != "" {
		t.Fatalf("the policy still holds %s", entry)
	}
	if got := recordedBrowsers(e.Sys(OniRecord)); len(got) != 0 {
		t.Fatalf("record after the removal = %v", got)
	}
}

// An entry Ryoku never recorded is not Ryoku's to take back. The revert works from
// the record and leaves an administrator's file byte for byte, so asking root for it
// changes nothing and the next read says the same again, forever. The read names the
// file that holds it instead, and the removal answers without a password.
func TestOniSystemReportsAnUnrecordedEntryAsForeign(t *testing.T) {
	e := testEnv(t)
	write(t, e.Sys(oniPackages+"/ryoku-1.3.0.xpi"), "fixture packaged XPI")
	root := e.Sys("/usr/lib/firefox")
	write(t, root+"/application.ini", "[App]")
	policy := root + "/distribution/policies.json"
	stale := `{"policies":{"ExtensionSettings":{"ryoku-theme@ryoku.arch":` +
		`{"installation_mode":"normal_installed","install_url":"file:///opt/ryoni/oni-helper/browser/packages/ryoku-1.2.0.xpi"}}}}`
	write(t, policy, stale)
	if got := oniAnswer(t, e, "status", "firefox"); got["installed"] == true || got["held"] == true ||
		got["foreign"] != policy {
		t.Fatalf("status of an entry Ryoku did not write = %v, want foreign %s", got, policy)
	}
	if got := oniAnswer(t, e, "remove", "firefox"); got["held"] == true || got["foreign"] != policy {
		t.Fatalf("remove of an entry Ryoku did not write = %v", got)
	}
	if data, err := os.ReadFile(policy); err != nil || string(data) != stale {
		t.Fatalf("the removal rewrote a policy it never wrote: %s", data)
	}
	// Nothing of ours is recorded, so the person's half settles this with a read.
	if status, err := e.oniSystem("status", "firefox"); err != nil || !oniAnswersAlone("remove", status) {
		t.Fatalf("remove of a foreign entry answers alone = %v, err %v", oniAnswersAlone("remove", status), err)
	}
}

// A recorded entry at another packaged version is not the installed one, and it is
// still Ryoku's to take back.
func TestOniSystemHoldsARecordedEntryOfAnyVersion(t *testing.T) {
	e := testEnv(t)
	write(t, e.Sys(oniPackages+"/ryoku-1.3.0.xpi"), "fixture packaged XPI")
	root := e.Sys("/usr/lib/firefox")
	write(t, root+"/application.ini", "[App]")
	policy := root + "/distribution/policies.json"
	write(t, policy, `{"policies":{"DisableTelemetry":true}}`)
	if got := oniAnswer(t, e, "install", "firefox"); got["installed"] != true {
		t.Fatalf("install: %v", got)
	}
	older := `{"policies":{"ExtensionSettings":{"ryoku-theme@ryoku.arch":` +
		`{"installation_mode":"normal_installed","install_url":"file:///opt/ryoni/oni-helper/browser/packages/ryoku-1.2.0.xpi"}}}}`
	write(t, policy, older)
	if got := oniAnswer(t, e, "status", "firefox"); got["installed"] == true || got["held"] != true {
		t.Fatalf("status of a recorded older entry = %v", got)
	}
	if got := oniAnswer(t, e, "remove", "firefox"); got["held"] == true || got["foreign"] != nil {
		t.Fatalf("remove of a recorded older entry = %v", got)
	}
	if entry := policyEntryURL(policy); entry != "" {
		t.Fatalf("the recorded entry was left behind: %s", entry)
	}
}

// The browser can be uninstalled while its record still notes the policy. That note
// is the only proof there is something to clear, so the read says it holds one.
func TestOniSystemHoldsWhatTheRecordNotesWithoutTheBrowser(t *testing.T) {
	e := testEnv(t)
	write(t, e.Sys(oniPackages+"/ryoku-1.3.0.xpi"), "fixture packaged XPI")
	root := e.Sys("/usr/lib/firefox")
	write(t, root+"/application.ini", "[App]")
	write(t, root+"/distribution/policies.json", `{"policies":{"DisableTelemetry":true}}`)
	if got := oniAnswer(t, e, "install", "firefox"); got["installed"] != true {
		t.Fatalf("install: %v", got)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if got := oniAnswer(t, e, "status", "firefox"); got["held"] != true {
		t.Fatalf("status with the browser gone and the record noting it = %v", got)
	}
	if status, err := e.oniSystem("status", "firefox"); err != nil || oniAnswersAlone("remove", status) {
		t.Fatalf("remove of a noted entry answers alone = %v, err %v", oniAnswersAlone("remove", status), err)
	}
	// The privileged remove must drop the note, or the prompt repeats forever.
	if got := oniAnswer(t, e, "remove", "firefox"); got["held"] == true {
		t.Fatalf("remove with the browser gone still holds: %v", got)
	}
	if got := oniAnswer(t, e, "status", "firefox"); got["held"] == true {
		t.Fatalf("status after remove = %v", got)
	}
}

// oniAnswer is what `ryoku browser <verb> <id>` prints, as the helper reads it.
// The root half is called directly: a test never hands anything to pkexec.
func oniAnswer(t *testing.T, e Env, verb, id string) map[string]any {
	t.Helper()
	got, err := e.oniSystem(verb, id)
	if err != nil {
		t.Fatalf("%s %s: %v", verb, id, err)
	}
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%s %s: %v (%s)", verb, id, err, body)
	}
	return out
}

// A removal with no Ryoku entry of ours to take back answers on its own, so the
// person is not asked for a password for nothing. The package can be gone with
// Ryoni and the policy still here, which is a removal the root half must do.
func TestOniRemovalAsksRootOnlyForSomethingToTakeBack(t *testing.T) {
	for _, answer := range []struct {
		body    string
		remove  bool
		install bool
	}{
		{`{"available":false,"installed":false,"held":false}`, true, false},
		{`{"available":true,"installed":false,"held":false}`, true, false},
		{`{"available":true,"installed":false,"held":false,"foreign":"/usr/lib/firefox/distribution/policies.json"}`, true, false},
		{`{"available":true,"installed":false,"held":true}`, false, false},
		{`{"available":false,"installed":false,"held":true}`, false, false},
		{`{"available":true,"installed":true,"held":true}`, false, true},
	} {
		var status oniSystemStatus
		if err := json.Unmarshal([]byte(answer.body), &status); err != nil {
			t.Fatal(err)
		}
		if got := oniAnswersAlone("remove", status); got != answer.remove {
			t.Fatalf("remove of %s answers alone = %v, want %v", answer.body, got, answer.remove)
		}
		if got := oniAnswersAlone("install", status); got != answer.install {
			t.Fatalf("install of %s answers alone = %v, want %v", answer.body, got, answer.install)
		}
	}
}

// The polkit rule for dev.ryoku.browser.manage matches only the packaged host,
// and pkexec takes a bare name from the caller's PATH. This machine has a
// writable ~/.local/bin/ryoku-host.
func TestOniEscalateNamesThePackagedHost(t *testing.T) {
	cmd := oniEscalate("install", "firefox")
	if len(cmd.Args) != 5 || cmd.Args[0] != "pkexec" || cmd.Args[1] != "/usr/bin/ryoku-host" ||
		cmd.Args[2] != "browser" || cmd.Args[3] != "install" || cmd.Args[4] != "firefox" {
		t.Fatalf("argv = %q", cmd.Args)
	}
}

// The doctor notes a policy it migrated from a process that is not root, so the
// record has to come back in the shape ryoku-host reads and stay one entry.
func TestRecordSystemPolicyIsIdempotent(t *testing.T) {
	const path = "/usr/lib/zen-browser-bin/distribution/policies.json"
	next, changed, err := RecordSystemPolicy(nil, "zen", path)
	if err != nil || !changed {
		t.Fatalf("first note: changed=%v err=%v", changed, err)
	}
	want := recordEntry{Browser: "zen", Kind: "policy", Path: path}
	if rec, err := parseRecord(next); err != nil || len(rec.Entries) != 1 || rec.Entries[0] != want {
		t.Fatalf("record = %+v, err = %v", rec, err)
	}
	if again, changed, err := RecordSystemPolicy(next, "zen", path); err != nil || changed || !bytes.Equal(again, next) {
		t.Fatalf("second note: changed=%v err=%v body=%s", changed, err, again)
	}
	// Another browser's entry is kept beside it.
	more, changed, err := RecordSystemPolicy(next, "firefox", "/usr/lib/firefox/distribution/policies.json")
	if rec, err := parseRecord(more); err != nil || !changed || len(rec.Entries) != 2 {
		t.Fatalf("record = %+v, changed = %v, err = %v", rec, changed, err)
	}
}

func TestOniSystemRefusesWritableOrLinkedTargets(t *testing.T) {
	e := testEnv(t)
	write(t, e.Sys(oniPackages+"/ryoku-1.3.0.xpi"), "fixture packaged XPI")
	root := e.Sys("/usr/lib/firefox")
	write(t, filepath.Join(root, "application.ini"), "[App]")
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, "distribution")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.oniSystem("install", "firefox"); err == nil {
		t.Fatal("followed a linked system policy directory")
	}
	if _, err := e.oniSystem("install", "chromium"); err == nil {
		t.Fatal("accepted a non-Gecko browser")
	}
}
