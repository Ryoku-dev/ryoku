package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMachineIdentityUsesOnlyKnownFields(t *testing.T) {
	env := map[string]string{"XDG_SESSION_TYPE": "wayland", "XDG_CURRENT_DESKTOP": "Example"}
	m := machineIdentity("PRETTY_NAME=\"Example Linux\"\nID=example\nVERSION_ID=42\nSECRET=hidden\n", "RELEASE=v2.0\nNAME=Hyperion\nCHANNEL=testing\nSECRET=hidden\n", "6.12.3\n", func(key string) string { return env[key] })
	if m.OSName != "Example Linux" || m.OSID != "example" || m.OSVersion != "42" || m.RyokuRelease != "v2.0" || m.RyokuName != "Hyperion" || m.RyokuChannel != "testing" || m.Kernel != "6.12.3" || m.Architecture != runtime.GOARCH || m.Desktop != "Example" || m.SessionType != "wayland" {
		t.Fatalf("unexpected identity: %+v", m)
	}
	encoded, err := json.Marshal(m)
	if err != nil || strings.Contains(string(encoded), "hidden") {
		t.Fatalf("identity leaked unknown field: %s, %v", encoded, err)
	}
	unknown := machineIdentity("", "", "", func(string) string { return "" })
	encoded, _ = json.Marshal(unknown)
	if strings.Contains(string(encoded), "desktop") || strings.Contains(string(encoded), "os_name") {
		t.Fatalf("unknown fields invented: %s", encoded)
	}
}

func TestCompositorUsesProviderCapabilities(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "ryoku")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(`printf '%s\n' '{"name":"example","instance":"opaque-session"}'`)
	name, status := detectCompositor(context.Background())
	if name != "example" || status != "live" {
		t.Fatalf("live provider: %q %q", name, status)
	}
	write(`printf '%s\n' '{"name":"example"}'`)
	name, status = detectCompositor(context.Background())
	if name != "" || status != "unavailable" {
		t.Fatalf("configured provider mistaken for live: %q %q", name, status)
	}
}

func TestContextDoesNotWaitForClassification(t *testing.T) {
	for _, mode := range []string{"unavailable", "slow"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "called")
			if mode == "slow" {
				script := "#!/bin/sh\nprintf called > \"$ONI_CLASSIFIER_MARKER\"\nexec /bin/sleep 30\n"
				if err := os.WriteFile(filepath.Join(dir, "ryoku-hub"), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", dir)
			t.Setenv("ONI_CLASSIFIER_MARKER", marker)
			t.Setenv("RYOKU_VAULT_SHARE", dir)
			result, err := localContext(context.Background(), "find settings")
			if err != nil {
				t.Fatal(err)
			}
			if result.ClassificationStatus != "not_requested" {
				t.Fatalf("classification status: %q", result.ClassificationStatus)
			}
			if result.Machine.Architecture == "" || result.Knowledge == nil || len(result.Guidance) == 0 {
				t.Fatalf("incomplete local context: %+v", result)
			}
			guidance := strings.Join(result.Guidance, "\n")
			if !strings.Contains(guidance, "ryoku wm to discover") || strings.Contains(guidance, "ryoku wm --help") {
				t.Fatalf("invalid command guidance: %s", guidance)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatal("context invoked the classifier")
			}
		})
	}
}
