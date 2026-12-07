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

func TestRyoniReachesBackendAsFirstLoginWithoutInternet(t *testing.T) {
	m := newModel()
	m.picks["username"] = "owner"
	m.pwHash = sha512Crypt("test password", "salt")
	m.keep = appDefaultsForVariant(m.variant)
	env, err := m.installEnvChecked()
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := envValue(env, "RYOKU_FIRST_LOGIN"); ok {
		t.Fatalf("Ryoni chosen by default: RYOKU_FIRST_LOGIN=%q", got)
	}
	m.keep["ryoni"] = true
	m.netOnline = false
	if env, err = m.installEnvChecked(); err != nil {
		t.Fatal(err)
	}
	if got := accountEnvValue(env, "RYOKU_FIRST_LOGIN"); got != "ryoni" {
		t.Fatalf("first-login choices = %q", got)
	}
	if got := accountEnvValue(env, "RYOKU_OPTIONAL_DOWNLOADS"); got != "" {
		t.Fatalf("Ryoni became a download: %q", got)
	}
	if reason := m.reviewBlockReason(); strings.Contains(reason, "optional downloads") {
		t.Fatalf("Ryoni is treated as a download: %q", reason)
	}
}
