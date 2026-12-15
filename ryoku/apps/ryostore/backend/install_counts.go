package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Only an explicit install gets a result slot. Synchronisation, dependencies
// and repairs use the same transaction without one.
type installCountKey struct{ category, id string }

func officialCountSource(category, base string) bool {
	switch category {
	case "subshells", "rices":
		return base == defaultCatalogBase || base == unstableCatalogBase
	case "fastfetch", "lockscreens":
		return base == defaultExtrasBase
	}
	return false
}

var installCountHelper = func() string {
	if os.Geteuid() == 0 || os.Getuid() != os.Geteuid() || os.Getgid() != os.Getegid() {
		return ""
	}
	// Both the desktop package and local deploy install the pair together.
	exe, err := os.Executable()
	if err != nil || !filepath.IsAbs(exe) {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "ryostore-content")
}

func installCountsEnabled() bool {
	enabled := filepath.Join(storeStateDir(), "install-counts", "enabled")
	info, err := os.Lstat(enabled)
	if err != nil || !filepath.IsAbs(enabled) || !info.Mode().IsRegular() || info.Size() != 4 || os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return false
	}
	data, err := os.ReadFile(enabled)
	return err == nil && string(data) == "yes\n"
}

func recordInstallCount(category, id string) {
	if !installCountsEnabled() {
		return
	}
	helper := installCountHelper()
	if helper == "" {
		return
	}
	// This helper only queues locally and rechecks consent. A missing,
	// older or busy helper must never fail the completed install.
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	_ = exec.CommandContext(ctx, helper, "record-install", category, id).Run()
}
