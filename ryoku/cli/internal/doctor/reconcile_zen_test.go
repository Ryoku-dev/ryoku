package doctor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"ryoku-cli/internal/browserext"
)

func TestReconcileZen(t *testing.T) {
	// No Zen install anywhere is a clean no-op, so an update never touches a
	// user who does not have Zen.
	if r := reconcileZenInto([]string{filepath.Join(t.TempDir(), "absent")}, false, ""); r.status != recOK {
		t.Fatalf("absent Zen: status %v, want ok", r.status)
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "application.ini"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "distribution", "policies.json")

	// Check-only reports the pending apply and writes nothing.
	if r := reconcileZenInto([]string{root}, true, ""); r.status != recWouldFix {
		t.Fatalf("check-only: status %v, want todo", r.status)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("check-only wrote the policy; it must only report")
	}

	// A packages-owned policies.json is already in place with the Zen packager's
	// own keys; the reconciler must keep them, not overwrite the file.
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	packager := []byte(`{"policies":{"DisableAppUpdate":true,"DefaultSerialGuardSetting":3}}`)
	if err := os.WriteFile(dst, packager, 0o644); err != nil {
		t.Fatal(err)
	}

	// Apply merges the Ryoku policy onto the packager's file.
	if r := reconcileZenInto([]string{root}, false, ""); r.status != recFixed {
		t.Fatalf("apply: status %v, want fixed", r.status)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("policy not written: %v", err)
	}
	var doc struct {
		Policies struct {
			DisableAppUpdate          bool           `json:"DisableAppUpdate"`
			DefaultSerialGuardSetting int            `json:"DefaultSerialGuardSetting"`
			DisableTelemetry          bool           `json:"DisableTelemetry"`
			ExtensionSettings         map[string]any `json:"ExtensionSettings"`
			Preferences               map[string]any `json:"Preferences"`
		} `json:"policies"`
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("policy is not valid JSON: %v", err)
	}
	// The packager's own keys survive the merge.
	if !doc.Policies.DisableAppUpdate || doc.Policies.DefaultSerialGuardSetting != 3 {
		t.Fatal("merge discarded the Zen packager's own policies")
	}
	// Ryoku's own prefs are applied.
	if !doc.Policies.DisableTelemetry || len(doc.Policies.Preferences) == 0 {
		t.Fatal("Ryoku policy keys were not applied")
	}
	// Doctor installs no extension of its own: Oni Helper owns that, and only
	// a legacy Ryoku policy migrates (see TestZenPolicyOniExtension).
	if len(doc.Policies.ExtensionSettings) != 0 {
		t.Fatalf("unexpected extensions installed: %v", doc.Policies.ExtensionSettings)
	}

	// A second run changes nothing (idempotent).
	if r := reconcileZenInto([]string{root}, false, ""); r.status != recOK {
		t.Fatalf("second apply: status %v, want ok (idempotent)", r.status)
	}

	// A drifted policy is reconverged.
	if err := os.WriteFile(dst, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := reconcileZenInto([]string{root}, false, ""); r.status != recFixed {
		t.Fatalf("stale rewrite: status %v, want fixed", r.status)
	}
}

// A Zen that already carries the retired desktop palette entry is switched to the
// packaged Oni add-on; the administrator's other entries keep their place.
func TestReconcileZenMigratesLegacyPolicy(t *testing.T) {
	// The note it records is checked by TestReconcileZenRecordsTheMigratedPolicy;
	// here the root record stays out of the way.
	previous := recordOniPolicy
	recordOniPolicy = func(string, string) error { return nil }
	t.Cleanup(func() { recordOniPolicy = previous })
	xpi := filepath.Join(t.TempDir(), "ryoku-1.4.0.xpi")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "application.ini"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "distribution", "policies.json")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"policies":{"DisableAppUpdate":true,"ExtensionSettings":{"` + browserext.FirefoxExtID +
		`":{"installation_mode":"normal_installed","install_url":"file:///usr/share/ryoku/browser/ryoku-theme.xpi"},"uBlock0@ublockorigin":{"installation_mode":"allowed"}}}}`
	if err := os.WriteFile(dst, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	if r := reconcileZenInto([]string{root}, true, xpi); r.status != recWouldFix {
		t.Fatalf("check-only: status %v, want todo", r.status)
	}
	if r := reconcileZenInto([]string{root}, false, xpi); r.status != recFixed {
		t.Fatalf("apply: status %v, want fixed", r.status)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Policies struct {
			DisableAppUpdate  bool `json:"DisableAppUpdate"`
			ExtensionSettings map[string]struct {
				Mode string `json:"installation_mode"`
				URL  string `json:"install_url"`
			} `json:"ExtensionSettings"`
		} `json:"policies"`
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("policy is not valid JSON: %v", err)
	}
	entry, ok := doc.Policies.ExtensionSettings[browserext.FirefoxExtID]
	if !ok || entry.URL != "file://"+xpi || entry.Mode != "normal_installed" {
		t.Fatalf("legacy entry did not migrate: %v", doc.Policies.ExtensionSettings)
	}
	if !doc.Policies.DisableAppUpdate ||
		doc.Policies.ExtensionSettings["uBlock0@ublockorigin"].Mode != "allowed" {
		t.Fatalf("the merge lost the packager or administrator entries: %s", got)
	}
	if r := reconcileZenInto([]string{root}, false, xpi); r.status != recOK {
		t.Fatalf("second apply: status %v, want ok (idempotent)", r.status)
	}
}

// The entry doctor migrated into a Zen the distribution owns is noted in the
// record `ryoku browser remove zen` reads, so removal takes it back.
func TestReconcileZenRecordsTheMigratedPolicy(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "application.ini"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "distribution", "policies.json")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"policies":{"ExtensionSettings":{"` + browserext.FirefoxExtID +
		`":{"installation_mode":"normal_installed","install_url":"file:///usr/share/ryoku/browser/ryoku-theme.xpi"}}}}`
	if err := os.WriteFile(dst, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	var notes []string
	previous := recordOniPolicy
	recordOniPolicy = func(browser, path string) error { notes = append(notes, browser+" "+path); return nil }
	t.Cleanup(func() { recordOniPolicy = previous })

	// A read-only pass reports the migration and records nothing.
	if r := reconcileZenInto([]string{root}, true, "ryoku.xpi"); r.status != recWouldFix {
		t.Fatalf("check-only: status %v, want todo", r.status)
	}
	if len(notes) != 0 {
		t.Fatalf("a read-only pass recorded %v", notes)
	}
	// Without a packaged add-on doctor applies its own keys but migrates nothing,
	// so there is no entry of ours to note.
	if r := reconcileZenInto([]string{root}, false, ""); r.status != recFixed {
		t.Fatalf("no package: status %v, want fixed", r.status)
	}
	if len(notes) != 0 {
		t.Fatalf("a Zen left alone was recorded %v", notes)
	}
	xpi := filepath.Join(t.TempDir(), "ryoku-1.4.0.xpi")
	if r := reconcileZenInto([]string{root}, false, xpi); r.status != recFixed {
		t.Fatalf("apply: status %v, want fixed", r.status)
	}
	if len(notes) != 1 || notes[0] != "zen "+dst {
		t.Fatalf("record calls = %v, want the one migrated policy", notes)
	}
	// A second run has nothing to migrate and writes the record no further.
	if r := reconcileZenInto([]string{root}, false, xpi); r.status != recOK {
		t.Fatalf("second apply: status %v, want ok", r.status)
	}
	if len(notes) != 1 {
		t.Fatalf("record calls after a settled Zen = %v", notes)
	}
}

// The real note names the packaged path and the browser the verb removes, in the
// shape ryoku-host reads, and it lands in the record before the policy is asked
// to change.
func TestRecordOniRecordNotesTheSystemPolicy(t *testing.T) {
	previous := browserRoot
	browserRoot = t.TempDir()
	t.Cleanup(func() { browserRoot = previous })
	record := filepath.Join(browserRoot, browserext.OniRecord)
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	const dst = "/usr/lib/zen-browser-bin/distribution/policies.json"
	for range 2 {
		if err := recordOniRecord("zen", dst); err != nil {
			t.Fatal(err)
		}
	}
	body, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Entries []struct {
			Browser, Kind, Path string
		}
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("record is not the shape ryoku-host reads: %v", err)
	}
	if len(doc.Entries) != 1 || doc.Entries[0].Browser != "zen" || doc.Entries[0].Kind != "policy" || doc.Entries[0].Path != dst {
		t.Fatalf("record = %s", body)
	}
}

func TestReconcileZenIgnoresLauncherDirectory(t *testing.T) {
	root := t.TempDir()
	launcher := filepath.Join(root, "zen-browser")
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nexec /opt/zen/zen-bin \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	if r := reconcileZenInto([]string{root}, false, ""); r.status != recOK {
		t.Fatalf("launcher directory: status %v, want ok", r.status)
	}
	if _, err := os.Stat(filepath.Join(root, "distribution")); !os.IsNotExist(err) {
		t.Fatal("launcher directory was modified as if it were a Zen install")
	}
}

func TestZenPolicyOniExtension(t *testing.T) {
	xpi := "/opt/ryoni/oni-helper/browser/packages/ryoku-1.3.0.xpi"
	original := []byte(`{"policies":{"ExtensionSettings":{"ryoku-theme@ryoku.arch":{"installation_mode":"normal_installed","install_url":"file:///usr/share/ryoku/browser/ryoku-theme.xpi"},"other":{"installation_mode":"allowed"}}}}`)
	if bytes.Contains(zenPolicyBytes(nil, xpi), []byte("ryoku-theme@ryoku.arch")) {
		t.Fatal("doctor connected a browser with no existing Ryoku policy")
	}
	if bytes.Contains(zenPolicyBytes(original, ""), []byte("ryoku-theme@ryoku.arch")) {
		t.Fatal("doctor suggested an extension without a packaged XPI")
	}
	want := zenPolicyBytes(original, xpi)
	if !bytes.Contains(want, []byte("file://"+xpi)) || bytes.Contains(want, []byte("/usr/share/ryoku/browser")) {
		t.Fatalf("legacy Zen policy did not switch to the packaged Oni extension: %s", want)
	}
	edited := bytes.Replace(original, []byte("normal_installed"), []byte("force_installed"), 1)
	if bytes.Contains(zenPolicyBytes(edited, xpi), []byte("ryoku-theme@ryoku.arch")) {
		t.Fatal("doctor overrode the administrator's extension policy")
	}
}
