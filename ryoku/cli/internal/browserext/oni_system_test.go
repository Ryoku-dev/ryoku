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
	if got := oniAnswer(t, e, "install", "firefox"); !got["installed"] {
		t.Fatalf("install: %v", got)
	}
	if err := os.RemoveAll(e.Sys(oniPackages)); err != nil {
		t.Fatal(err)
	}
	if got := oniAnswer(t, e, "status", "firefox"); !got["available"] || !got["held"] {
		t.Fatalf("status with the package gone: %v", got)
	}
	if got := oniAnswer(t, e, "remove", "firefox"); got["held"] || got["installed"] {
		t.Fatalf("remove with the package gone: %v", got)
	}
	if entry := policyEntryURL(policy); entry != "" {
		t.Fatalf("the policy still holds %s", entry)
	}
	if got := recordedBrowsers(e.Sys(OniRecord)); len(got) != 0 {
		t.Fatalf("record after the removal = %v", got)
	}
}

// A policy that names another packaged version is not the installed one, but it
// is still a Ryoku entry, so a removal answers that it holds something.
func TestOniSystemHoldsAnOtherVersionEntry(t *testing.T) {
	e := testEnv(t)
	write(t, e.Sys(oniPackages+"/ryoku-1.3.0.xpi"), "fixture packaged XPI")
	root := e.Sys("/usr/lib/firefox")
	write(t, root+"/application.ini", "[App]")
	policy := root + "/distribution/policies.json"
	stale := `{"policies":{"ExtensionSettings":{"ryoku-theme@ryoku.arch":` +
		`{"installation_mode":"normal_installed","install_url":"file:///opt/ryoni/oni-helper/browser/packages/ryoku-1.2.0.xpi"}}}}`
	write(t, policy, stale)
	if got := oniAnswer(t, e, "status", "firefox"); got["installed"] || !got["held"] {
		t.Fatalf("status with an older entry: %v", got)
	}
	// Nothing of ours is recorded, so the removal leaves the administrator's file
	// alone and still says the entry is here.
	if got := oniAnswer(t, e, "remove", "firefox"); !got["held"] {
		t.Fatalf("remove of an unrecorded entry: %v", got)
	}
	if data, err := os.ReadFile(policy); err != nil || string(data) != stale {
		t.Fatalf("the removal rewrote a policy it never wrote: %s", data)
	}
}

// oniAnswer is what `ryoku browser <verb> <id>` prints, as the helper reads it.
// The root half is called directly: a test never hands anything to pkexec.
func oniAnswer(t *testing.T, e Env, verb, id string) map[string]bool {
	t.Helper()
	got, err := e.oniSystem(verb, id)
	if err != nil {
		t.Fatalf("%s %s: %v", verb, id, err)
	}
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]bool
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
