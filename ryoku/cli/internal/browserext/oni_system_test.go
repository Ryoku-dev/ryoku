package browserext

import (
	"bytes"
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
