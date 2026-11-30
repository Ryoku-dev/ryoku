package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReconcileFixedThemeName(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	bin := t.TempDir()
	stub := filepath.Join(bin, "ryoku-shell")
	script := "#!/bin/sh\nprintf '%s' '[{\"id\":\"Default\",\"dynamic\":true},{\"id\":\"Nord Dark\"}]'\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	dir := filepath.Join(root, "ryoku")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "ryogami.json")

	for _, tc := range []struct {
		name, stored string
		want         recStatus
	}{
		{"picker preset id", `{"theme":{"staticTheme":"ayu-mirage"}}`, recWarn},
		{"catalog name", `{"theme":{"staticTheme":"Nord Dark"}}`, recOK},
		{"custom seeds", `{"theme":{"staticTheme":"custom"}}`, recOK},
		{"absent key", `{"theme":{"policy":"fixed"}}`, recOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.stored), 0o644); err != nil {
				t.Fatal(err)
			}
			got := reconcileFixedThemeName(false)
			if got.status != tc.want {
				t.Fatalf("status=%v detail=%q remedy=%q, want %v", got.status, got.detail, got.remedy, tc.want)
			}
			if tc.want == recWarn && !strings.Contains(got.detail, "ayu-mirage") {
				t.Errorf("warning does not name the stale value: %q", got.detail)
			}
			if tc.want == recWarn && got.remedy == "" {
				t.Error("warning needs a fix hint")
			}
		})
	}
}
