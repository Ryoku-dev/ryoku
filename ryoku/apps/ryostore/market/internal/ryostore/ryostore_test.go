package ryostore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fakeCLI(t *testing.T) (*Client, string) {
	t.Helper()
	dir := t.TempDir()
	program := filepath.Join(dir, "ryostore")
	log := filepath.Join(dir, "args")
	script := `#!/bin/sh
printf '%s\n' "$@" > "$FAKE_ARGS"
if [ "$FAKE_FAIL" = 1 ]; then echo 'store refused the operation' >&2; exit 7; fi
printf '%s' "$FAKE_OUTPUT"
`
	if err := os.WriteFile(program, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_ARGS", log)
	t.Setenv("FAKE_FAIL", "")
	t.Setenv("FAKE_OUTPUT", "")
	return New(program), log
}
func assertArgs(t *testing.T, path string, expected ...string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("arguments = %#v, want %#v", got, expected)
	}
}
func TestCatalogPreservesAvailabilityAndMetadata(t *testing.T) {
	client, log := fakeCLI(t)
	t.Setenv("FAKE_OUTPUT", `{"generatedAt":"now","revision":"r1","windowManager":"niri","offline":true,"machine":{"memoryGB":8,"graphics":"integrated","modest":true},"categories":[{"id":"subshells","name":"Shells","offline":true,"error":"network failed"}],"items":[{"id":"shell","category":"subshells","source":"other","sourceName":"Other","name":"Shell","installed":true,"downloadPaused":true,"downloadPauseReason":"paused","unavailable":true,"unavailableEdition":true,"unavailableReason":"unsupported","requiredPackageManagers":["pacman"],"metadata":{"nested":{"value":"kept"}},"settings":{"ipc":"shell","call":"open","args":["settings"],"hubEditor":"editor"},"partGates":[{"kind":"bar","id":"shell","requiredWindowManager":"hyprland","unavailable":true}],"parts":{"bar":{"bytes":42,"files":3,"name":"Bar"}}}]}`)
	cat, err := client.Catalog(context.Background(), true, "subshells")
	if err != nil {
		t.Fatal(err)
	}
	assertArgs(t, log, "catalog", "--refresh", "--category", "subshells")
	item := cat.Items[0]
	if !cat.Offline || cat.Categories[0].Error != "network failed" || item.Source != "other" || item.Category != "subshells" || item.ID != "shell" || !item.Unavailable || !item.UnavailableEdition || !item.DownloadPaused || item.DownloadPauseReason != "paused" || item.UnavailableReason != "unsupported" || item.Settings.Call != "open" || !item.PartGates[0].Unavailable || item.Parts["bar"].Bytes != 42 || item.Metadata["nested"].(map[string]any)["value"] != "kept" {
		t.Fatalf("lost catalogue fields: %#v", cat)
	}
}
func TestProductArgumentsAndFailure(t *testing.T) {
	client, log := fakeCLI(t)
	ctx := context.Background()
	item := ItemRef{Category: "subshells", ID: "shell; touch /tmp/not-a-command", Source: "community"}
	if err := client.Install(ctx, item, []string{"bar", "dock"}); err != nil {
		t.Fatal(err)
	}
	assertArgs(t, log, "install", "subshells", item.ID, "--source", "community", "--part", "bar", "--part", "dock")
	item.Source = "ryostore-revamped"
	if err := client.Remove(ctx, item, []string{"bar"}); err != nil {
		t.Fatal(err)
	}
	assertArgs(t, log, "remove", "subshells", item.ID, "--part", "bar")
	t.Setenv("FAKE_FAIL", "1")
	err := client.Install(ctx, item, nil)
	var commandErr *CommandError
	if !errors.As(err, &commandErr) || !strings.Contains(err.Error(), "store refused the operation") {
		t.Fatalf("failure lost: %v", err)
	}
}
func TestSourceCommands(t *testing.T) {
	client, log := fakeCLI(t)
	ctx := context.Background()
	t.Setenv("FAKE_OUTPUT", `{"schema":1,"sources":[{"id":"community","status":"error","error":"offline","installed":2}]}`)
	list, err := client.Sources(ctx)
	if err != nil || list.Schema != 1 || list.Sources[0].Error != "offline" || list.Sources[0].Installed != 2 {
		t.Fatalf("sources: %#v %v", list, err)
	}
	assertArgs(t, log, "sources", "list", "--json")
	t.Setenv("FAKE_OUTPUT", `{"id":"community","name":"My store","enabled":true}`)
	source, err := client.AddSource(ctx, "https://example.test", "My store")
	if err != nil || source.ID != "community" {
		t.Fatalf("add: %#v %v", source, err)
	}
	assertArgs(t, log, "sources", "add", "https://example.test", "--name", "My store")
	if _, err := client.SetSourceEnabled(ctx, "community", false); err != nil {
		t.Fatal(err)
	}
	assertArgs(t, log, "sources", "disable", "community")
	t.Setenv("FAKE_OUTPUT", `{"id":"community","removed":true,"installed":2,"note":"retained"}`)
	removed, err := client.RemoveSource(ctx, "community")
	if err != nil || !removed.Removed || removed.Installed != 2 || removed.Note != "retained" {
		t.Fatalf("remove: %#v %v", removed, err)
	}
	assertArgs(t, log, "sources", "remove", "community")
}
func TestInvalidJSONIsAnError(t *testing.T) {
	client, _ := fakeCLI(t)
	for _, output := range []string{"", "not json", `{} {}`} {
		t.Setenv("FAKE_OUTPUT", output)
		if _, err := client.Catalog(context.Background(), false, ""); err == nil {
			t.Fatalf("accepted %q", output)
		}
	}
}
