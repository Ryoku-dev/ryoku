package main

import (
	"strings"
	"testing"
)

func TestOptionalDownloadsReachBackendAndNeedInternet(t *testing.T) {
	m := newModel()
	m.picks["username"] = "owner"
	m.pwHash = sha512Crypt("test password", "salt")
	m.keep = appDefaultsForVariant(m.variant)
	m.keep["valen"], m.keep["codex"] = true, true
	m.netOnline = true
	env, err := m.installEnvChecked()
	if err != nil {
		t.Fatal(err)
	}
	if got := accountEnvValue(env, "RYOKU_OPTIONAL_DOWNLOADS"); got != "valen,codex" {
		t.Fatalf("downloads = %q", got)
	}
	m.netOnline = false
	if reason := m.reviewBlockReason(); !strings.Contains(strings.ToLower(reason), "internet") {
		t.Fatalf("missing network warning: %q", reason)
	}
}
