package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	wm "ryoku-wm"
)

// A capability the manifest claims but wm.All() omits never reaches a QML
// consumer: the caps frame carries one boolean per All() entry, so the shell
// reads the gate as false and the affordance silently disappears.
func TestManifestIsDeliverable(t *testing.T) {
	all := map[wm.Capability]bool{}
	for _, c := range wm.All() {
		all[c] = true
	}
	for _, c := range capsManifest {
		if !all[c] {
			t.Errorf("manifest claims %q but wm.All() omits it, so it never rides the caps frame", c)
		}
	}
}

// Umbriel draws a layer's popup at the layer's own height, so the dock's app
// name stayed under the window it should lie over. Claiming this hides it again.
func TestDeniesPopupsAboveWindows(t *testing.T) {
	c := wm.Caps{Supports: capsManifest}
	if c.Has(wm.CapPopupsAboveWindows) {
		t.Error("Umbriel draws the popups of a bottom layer under the windows; the manifest must not claim otherwise")
	}
}

// The advertised rule vocabulary is the writer's own table, so it cannot
// drift from what rulesSettings renders.
func TestRuleVocabularyMatchesWriter(t *testing.T) {
	if len(windowRuleActionIDs) != len(windowRuleActions) {
		t.Fatalf("advertised %d actions for %d table entries", len(windowRuleActionIDs), len(windowRuleActions))
	}
	seen := map[string]bool{}
	for _, id := range windowRuleActionIDs {
		if seen[id] {
			t.Errorf("duplicate window rule action %q", id)
		}
		seen[id] = true
		if _, ok := lookupWindowRuleAction(id); !ok {
			t.Errorf("advertised action %q has no writer", id)
		}
	}
	seen = map[string]bool{}
	for _, f := range appOverrideFields {
		if seen[f] {
			t.Errorf("duplicate app override field %q", f)
		}
		seen[f] = true
	}
}

func TestCapsManifestHonoursClaims(t *testing.T) {
	want := []wm.Capability{
		wm.CapWorkspaces, wm.CapMonitorConfig, wm.CapNativeOverview, wm.CapOverviewState,
		wm.CapOutputPower, wm.CapSessionExit, wm.CapTouchpadToggle, wm.CapTitleBar,
		wm.CapAnimations, wm.CapWindowRules, wm.CapLayerRules, wm.CapPaletteBorder,
		wm.CapOutputHdr, wm.CapCursorSet, wm.CapTiledLayout, wm.CapStackingLayout,
		wm.CapWindowWorkspaceMap, wm.CapWorkspaceMoveToOutput,
		// Umbriel 1.1.0, measured in a nested session: setFloating and the
		// quiet move, ext-image-copy-capture, region pointer routing under an
		// exclusive keyboard grab, and release binds.
		wm.CapTargetedWindowControl, wm.CapPersistentScreenCapture,
		wm.CapKeyboardGrabSharesPointer, wm.CapReleaseBinds,
	}
	for _, c := range want {
		found := false
		for _, have := range capsManifest {
			if have == c {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("capsManifest missing %s", c)
		}
	}
}

// Umbriel's shipped rules blur behind every window from a kept copy, so the
// shell has to keep the visualizer on the desktop until blur is off.
func TestClaimsKeptPictureBlurOnEveryWindow(t *testing.T) {
	c := wm.Caps{Supports: capsManifest}
	for _, capability := range []wm.Capability{wm.CapCachedWindowBlur, wm.CapBlursEveryWindow} {
		if !c.Has(capability) {
			t.Errorf("capsManifest missing %q", capability)
		}
	}
}

// Umbriel 1.1 moves a floating window by id, but sizes only the focused one and
// by a fraction of the output, so window.place cannot be
// honoured honestly. Claiming windowFloat without windowPlace is what keeps
// the shell from calling it.
func TestCapsDoesNotClaimWindowPlace(t *testing.T) {
	for _, have := range capsManifest {
		if have == wm.CapWindowPlace {
			t.Fatal("capsManifest claims windowPlace, which this provider cannot perform")
		}
	}
	for _, want := range []wm.Capability{wm.CapWindowFloat, wm.CapNightLight} {
		found := false
		for _, have := range capsManifest {
			if have == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("capsManifest is missing %s", want)
		}
	}
}

// Kit's command catalog, which also feeds `ryoku agent reference` and the MCP
// search, marks each row with the compositors it runs on and shows "Only on"
// elsewhere. Every row that runs on both Hyprland and niri runs through the
// seam on Umbriel too, unless it is an act this provider refuses; an act row
// lists Umbriel exactly when this provider performs it.
func TestKitCatalogListsWhatUmbrielRuns(t *testing.T) {
	body, err := os.ReadFile("../../shell/quickshell/shell/modules/kit/sections/commands/catalog/ryoku-cli.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Commands []struct {
			ID, Command string
			Compositors []string
		}
	}
	if err := json.Unmarshal(body, &catalog); err != nil {
		t.Fatal(err)
	}
	performed := actsPerformed(t)
	for _, row := range catalog.Commands {
		if len(row.Compositors) == 0 {
			continue
		}
		listed := slices.Contains(row.Compositors, "umbriel")
		fields := strings.Fields(row.Command)
		if len(fields) >= 4 && fields[0] == "ryoku" && fields[1] == "wm" && fields[2] == "act" {
			runs := performed[fields[3]]
			if runs != listed {
				t.Errorf("%s: Umbriel performs it = %v, catalog lists Umbriel = %v", row.ID, runs, listed)
			}
			continue
		}
		if slices.Contains(row.Compositors, "hyprland") && slices.Contains(row.Compositors, "niri") && !listed {
			t.Errorf("%s runs on Hyprland and niri but the catalog leaves Umbriel out", row.ID)
		}
	}
}

// actsPerformed reads the action ids runAct has a case for from the source, so
// no act runs (nightlight.off would stop the real backend).
func actsPerformed(t *testing.T) map[string]bool {
	t.Helper()
	fset := token.NewFileSet()
	values := map[string]string{}
	seam, err := parser.ParseFile(fset, "../action.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(seam, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok && len(spec.Values) == 1 {
			if lit, ok := spec.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				values[spec.Names[0].Name], _ = strconv.Unquote(lit.Value)
			}
		}
		return true
	})
	act, err := parser.ParseFile(fset, "act.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	performed := map[string]bool{}
	for _, decl := range act.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "runAct" {
			ast.Inspect(fn, func(n ast.Node) bool {
				if clause, ok := n.(*ast.CaseClause); ok {
					for _, expr := range clause.List {
						if sel, ok := expr.(*ast.SelectorExpr); ok && values[sel.Sel.Name] != "" {
							performed[values[sel.Sel.Name]] = true
						}
					}
				}
				return true
			})
		}
	}
	if !performed["window.focus"] {
		t.Fatal("could not read runAct's cases")
	}
	return performed
}
