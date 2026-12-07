package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ryoku/oni/wire"
)

func TestToolOpAsksControlForTheCallersHiddenList(t *testing.T) {
	home := t.TempDir()
	toolTestFile(t, filepath.Join(home, ".other-harness", "auth.json"), "secret", 0o600)
	toolTestFile(t, filepath.Join(home, "notes"), "abc", 0o644)
	var hiddenFor []wire.Requester
	deps := Deps{
		Authorizer: authorizerFunc(func(context.Context, Ask) error { return nil }),
		Hidden: func(who wire.Requester) []string {
			hiddenFor = append(hiddenFor, who)
			return []string{filepath.Join(home, ".other-harness")}
		},
	}
	r := registrar{}
	Register(r, deps)
	measure := func(who wire.Requester) map[string]bool {
		t.Helper()
		value, err := r[wire.OpTool](fakeCall{ctx: context.Background(), args: `{"argv":["system","disk-usage","--","` + home + `"]}`, who: who})
		if err != nil {
			t.Fatal(err)
		}
		var result toolDiskUsageResult
		if err := json.Unmarshal(value.(wire.ToolResult).Value, &result); err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, e := range result.Entries {
			names[e.Name] = true
		}
		return names
	}
	shielded := wire.Requester{Session: "s1", Harness: "codex", Shielded: true}
	if names := measure(shielded); names[".other-harness"] || !names["notes"] {
		t.Fatalf("a shielded caller saw another harness's folder: %v", names)
	}
	if len(hiddenFor) != 1 || hiddenFor[0] != shielded {
		t.Fatalf("control was asked for the hidden list of %v", hiddenFor)
	}
	if names := measure(wire.Requester{Session: "s2"}); !names[".other-harness"] {
		t.Fatalf("an unshielded caller lost a folder: %v", names)
	}
	if len(hiddenFor) != 1 {
		t.Fatal("an unshielded caller's hidden list was looked up")
	}
}

func TestShieldedCallerDoesNotFindHiddenApps(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	secretApps := filepath.Join(user, "applications", "private")
	toolTestFile(t, filepath.Join(secretApps, "vault.desktop"), "[Desktop Entry]\nType=Application\nName=Vault\nExec=vault\n", 0o644)
	toolTestFile(t, filepath.Join(user, "applications", "editor.desktop"), "[Desktop Entry]\nType=Application\nName=Editor\nExec=editor\n", 0o644)
	hiddenBin, openBin := t.TempDir(), t.TempDir()
	toolTestFile(t, filepath.Join(hiddenBin, "editor-secret-tool"), "never run", 0o755)
	toolTestFile(t, filepath.Join(openBin, "editor-cli"), "never run", 0o755)
	t.Setenv("PATH", hiddenBin+string(os.PathListSeparator)+openBin)
	shielded := allowAll
	shielded.Requester = wire.Requester{Shielded: true}
	shielded.Hidden = []string{secretApps, hiddenBin}

	value, err := Execute(context.Background(), []string{"apps", "list"}, shielded)
	if err != nil {
		t.Fatal(err)
	}
	if apps := value.(toolApps).Apps; len(apps) != 1 || apps[0].Name != "Editor" {
		t.Fatalf("a shielded caller listed a hidden app: %+v", apps)
	}
	if _, err := Execute(context.Background(), []string{"apps", "inspect", "private-vault"}, shielded); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("a shielded caller inspected a hidden app: %v", err)
	}
	value, err = Execute(context.Background(), []string{"apps", "inspect", "editor"}, shielded)
	if err != nil {
		t.Fatal(err)
	}
	if got := value.(appInterfaces).Commands; !slices.Equal(got, []string{"editor-cli"}) {
		t.Fatalf("a shielded caller saw a hidden PATH folder: %v", got)
	}

	value, err = Execute(context.Background(), []string{"apps", "list"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if apps := value.(toolApps).Apps; len(apps) != 2 {
		t.Fatalf("an unshielded caller lost an app: %+v", apps)
	}
}
