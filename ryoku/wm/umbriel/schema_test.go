package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// defaultsLeaves flattens the defaults verb's wm.umbriel subtree into the
// dotted leaf keys it declares, arrays counting as leaves themselves.
func defaultsLeaves(t *testing.T) map[string]bool {
	t.Helper()
	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	defer func() { stdout = old }()
	if err := runDefaults(); err != nil {
		t.Fatal(err)
	}
	stdout.Flush()
	var tree map[string]any
	if err := json.Unmarshal(buf.Bytes(), &tree); err != nil {
		t.Fatal(err)
	}
	umbriel, _ := tree["wm"].(map[string]any)["umbriel"].(map[string]any)
	leaves := map[string]bool{}
	var walk func(prefix string, obj map[string]any)
	walk = func(prefix string, obj map[string]any) {
		for key, value := range obj {
			path := "wm.umbriel." + key
			if prefix != "" {
				path = "wm.umbriel." + prefix + "." + key
			}
			if child, isMap := value.(map[string]any); isMap && len(child) > 0 {
				walk(strings.TrimPrefix(path, "wm.umbriel."), child)
				continue
			}
			leaves[path] = true
		}
	}
	walk("", umbriel)
	return leaves
}

func TestSchemaRowsUseUmbrielDomain(t *testing.T) {
	raw, err := loadSchemaRows()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("no schema rows loaded")
	}
	for _, item := range raw {
		var row map[string]any
		if err := json.Unmarshal(item, &row); err != nil {
			t.Fatal(err)
		}
		key, _ := row["key"].(string)
		if key == "" && row["ctl"] == "install" {
			continue
		}
		if !strings.HasPrefix(key, "wm.umbriel.") {
			t.Fatalf("schema key %q is not in the Umbriel domain", key)
		}
	}
}

// Every exclusive row the Hub can show must have a defaults leaf behind it,
// or the row reads dead and hides; every defaults leaf in the Umbriel
// domain must have a row or a writer-only reason to exist. Both directions
// are checked against the real defaults output.
func TestSchemaRowsMatchDefaultsLeaves(t *testing.T) {
	leaves := defaultsLeaves(t)
	raw, err := loadSchemaRows()
	if err != nil {
		t.Fatal(err)
	}
	rowKeys := map[string]bool{}
	for _, item := range raw {
		var row map[string]any
		if err := json.Unmarshal(item, &row); err != nil {
			t.Fatal(err)
		}
		key, _ := row["key"].(string)
		rowKeys[key] = true
		if key == "" {
			continue
		}
		// Curve and window-style leaves are deliberately unseeded: a seeded
		// default there shadows the neutral wobble/style writers in stores
		// the daemon already seeded. Absence inherits the global curve.
		if strings.HasSuffix(key, ".curve") || key == "wm.umbriel.anim.windowsIn.style" || key == "wm.umbriel.anim.windowsOut.style" || key == "wm.umbriel.windowsDragPhysics" {
			continue
		}
		if !leaves[key] {
			t.Errorf("schema row %s has no defaults leaf", key)
		}
	}
	var missing []string
	for leaf := range leaves {
		if !rowKeys[leaf] {
			missing = append(missing, leaf)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("defaults leaves without a schema row: %s", strings.Join(missing, ", "))
	}
}

func TestSchemaListInstalledProfiles(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	if err := os.MkdirAll(filepath.Join(data, "ryoku", "keysounds", "my-pack"), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	defer func() { stdout = old }()
	if err := runSchema(); err != nil {
		t.Fatal(err)
	}
	stdout.Flush()
	var rows []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	var opts []string
	for _, row := range rows {
		if row["key"] == profileRowKey {
			raw, _ := json.Marshal(row["opts"])
			if err := json.Unmarshal(raw, &opts); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(opts) == 0 {
		t.Fatalf("no %s row in the schema", profileRowKey)
	}
	seen := map[string]bool{}
	for _, name := range opts {
		if seen[name] {
			t.Errorf("profile %q listed twice in %v", name, opts)
		}
		seen[name] = true
	}
	for _, want := range []string{"my-pack", "cherry-mx-brown"} {
		if !seen[want] {
			t.Errorf("profile %q missing from %v", want, opts)
		}
	}
}

// Per-layout rows follow the neutral layout choice, as Hyprland's do: pick
// dwindle in Settings and only its rows stay. All-layout rows carry no
// condition and always show.
func TestLayoutRowsFollowTheSelectedLayout(t *testing.T) {
	raw, err := loadSchemaRows()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"wm.umbriel.dwindle.preserveSplit":           "dwindle",
		"wm.umbriel.master.position":                 "master",
		"wm.umbriel.scrolling.centerFocused":         "scrolling",
		"wm.umbriel.scrolling.defaultExtentFraction": "scrolling",
		"wm.umbriel.stacking.dropZones":              "stacking",
	}
	always := map[string]bool{
		"wm.umbriel.struts.left":         true,
		"wm.umbriel.extentPresets":       true,
		"wm.umbriel.tabs.defaultDisplay": true,
	}
	seen := map[string]bool{}
	for _, item := range raw {
		var row map[string]any
		if err := json.Unmarshal(item, &row); err != nil {
			t.Fatal(err)
		}
		key, _ := row["key"].(string)
		if layout, ok := want[key]; ok {
			seen[key] = true
			cond, _ := row["when"].(map[string]any)["desktop.appearance.layout"].([]any)
			if len(cond) != 1 || cond[0] != layout {
				t.Errorf("%s when = %v, want layout %s only", key, row["when"], layout)
			}
		}
		if always[key] {
			seen[key] = true
			if _, has := row["when"]; has {
				t.Errorf("%s must stay visible for every layout, has when %v", key, row["when"])
			}
		}
	}
	for key := range want {
		if !seen[key] {
			t.Errorf("layout row %s missing", key)
		}
	}
	for key := range always {
		if !seen[key] {
			t.Errorf("all-layout row %s missing", key)
		}
	}
}
