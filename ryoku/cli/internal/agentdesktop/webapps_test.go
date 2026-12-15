package agentdesktop

import (
	"os"
	"path/filepath"
	"testing"
)

// The flag goes into every Chromium flags file and comes out again without
// touching the owner's own flags.
func TestWebAppsFlagKeepsTheOwnersFlags(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PATH", dir)
	own := filepath.Join(dir, "vesktop-flags.conf")
	if err := os.WriteFile(own, []byte("# mine\n--ozone-platform=wayland\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if webAppsReadable() {
		t.Fatal("on before it was set")
	}
	for range 2 {
		if err := setWebAppsReadable(true); err != nil {
			t.Fatal(err)
		}
	}
	if !webAppsReadable() {
		t.Fatal("still off after set true")
	}
	body, _ := os.ReadFile(own)
	if string(body) != "# mine\n--ozone-platform=wayland\n"+renderFlag+"\n" {
		t.Fatalf("vesktop flags: %q", body)
	}
	if err := setWebAppsReadable(false); err != nil {
		t.Fatal(err)
	}
	body, _ = os.ReadFile(own)
	if string(body) != "# mine\n--ozone-platform=wayland\n" || webAppsReadable() {
		t.Fatalf("off left %q", body)
	}
	if body, _ := os.ReadFile(filepath.Join(dir, "electron-flags.conf")); len(body) != 0 {
		t.Fatalf("electron flags kept %q", body)
	}
}
