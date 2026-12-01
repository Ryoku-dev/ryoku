package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeFontconfig puts fc-match and fc-cache on PATH. A test font file holds
// its family name; fc-cache rebuilds the known families from the static set
// plus every font file under the user's font folder, and fc-match answers a
// family only once it is known, like fontconfig does.
type fakeFontconfig struct {
	t   *testing.T
	dir string
}

func installFakeFontconfig(t *testing.T, withCache bool, static ...string) *fakeFontconfig {
	t.Helper()
	fake := &fakeFontconfig{t: t, dir: t.TempDir()}
	bin := filepath.Join(fake.dir, "bin")
	writeShellTestFile(t, filepath.Join(bin, "fc-match"), `#!/bin/sh
if [ -e "$FAKE_FC/known/$3" ]; then printf '%s' "$3"; else printf 'DejaVu Sans'; fi
`, 0o755)
	if withCache {
		writeShellTestFile(t, filepath.Join(bin, "fc-cache"), `#!/bin/sh
echo "$*" >> "$FAKE_FC/cache.log"
rm -rf "$FAKE_FC/known"
cp -r "$FAKE_FC/static" "$FAKE_FC/known"
find "$XDG_DATA_HOME/fonts" -type f \( -name '*.ttf' -o -name '*.otf' \) 2>/dev/null | while IFS= read -r f; do
	touch "$FAKE_FC/known/$(cat "$f")"
done
`, 0o755)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		t.Setenv("PATH", bin)
	}
	t.Setenv("FAKE_FC", fake.dir)
	for _, sub := range []string{"static", "known"} {
		if err := os.MkdirAll(filepath.Join(fake.dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, family := range static {
			writeShellTestFile(t, filepath.Join(fake.dir, sub, family), "", 0o644)
		}
	}
	return fake
}

func (fake *fakeFontconfig) cacheCalls() []string {
	raw, err := os.ReadFile(filepath.Join(fake.dir, "cache.log"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		fake.t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func inkwellFonts() []ShellFont {
	return []ShellFont{
		{Family: "Ink Sans", Files: []string{"data/fonts/ink/InkSans-Regular.ttf", "data/fonts/ink/InkSans-Bold.ttf"}, License: "OFL-1.1", LicenseFile: "data/fonts/ink/OFL.txt"},
		{Family: "Ink Mono", Files: []string{"data/fonts/inkmono/InkMono.otf"}, License: "OFL-1.1"},
	}
}

func inkwellShell(fonts []ShellFont) ShellManifest {
	shell := testShellManifest()
	shell.Fonts = fonts
	shell.Provides[presetKind] = []ShellContribution{{
		ID: "inkwell-dusk", Name: "Dusk", File: "data/presets/inkwell-dusk.json",
		Data: map[string]any{"components": map[string]any{}, "settings": map[string]any{},
			"system": map[string]any{"fonts": map[string]any{"ui": "Ink Sans", "mono": "Ink Mono"}}},
	}}
	return shell
}

func inkwellFiles(regular string) []shellTestFile {
	files := append(defaultShellFiles(),
		shellTestFile{path: "data/presets/inkwell-dusk.json", body: "{}\n"},
		shellTestFile{path: "data/fonts/ink/InkSans-Regular.ttf", body: regular},
		shellTestFile{path: "data/fonts/ink/InkSans-Bold.ttf", body: "Ink Sans"},
		shellTestFile{path: "data/fonts/ink/OFL.txt", body: "SIL Open Font License\n"},
		shellTestFile{path: "data/fonts/inkmono/InkMono.otf", body: "Ink Mono"},
	)
	return files
}

// publishInkwell publishes inkwell at version to the local catalogue.
func publishInkwell(f *shellFixture, version string, shell ShellManifest, files []shellTestFile) ProductEntry {
	f.t.Helper()
	entry := f.addCatalogueItem("subshells", "inkwell", shell, files, nil)
	if version == entry.Version {
		return entry
	}
	path := filepath.Join(f.catalogue, "subshells", "inkwell", "manifest.json")
	var manifest ProductManifest
	raw, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		f.t.Fatal(err)
	}
	manifest.Version = version
	if raw, err = json.Marshal(manifest); err != nil {
		f.t.Fatal(err)
	}
	writeShellTestFile(f.t, path, string(raw), 0o644)
	entry = f.addCatalogueItem("subshells", "inkwell", shell, nil, func(next *ProductEntry) {
		next.Version, next.ManifestSHA256 = version, testSHA(raw)
	})
	// addCatalogueItem rewrote the manifest with no files; put the real one back
	writeShellTestFile(f.t, path, string(raw), 0o644)
	return entry
}

func installInkwell(t *testing.T, f *shellFixture, version string, files []shellTestFile) {
	t.Helper()
	entry := publishInkwell(f, version, inkwellShell(inkwellFonts()), files)
	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}
}

func inkwellFontsFixture(t *testing.T, withCache bool, static ...string) (*shellFixture, *fakeFontconfig) {
	t.Helper()
	f := newShellFixture(t)
	real := lookFontInstalled
	installFakeLook(t)
	lookFontInstalled = real
	fc := installFakeFontconfig(t, withCache, static...)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "fontFamily": "Geologica", "terminalFontFamily": "Martian Mono"})
	installInkwell(t, f, "1.0.0", inkwellFiles("Ink Sans"))
	return f, fc
}

func inkSansDir(f *shellFixture) string {
	return filepath.Join(f.home, "data", "fonts", "ryostore", "inkwell", "ink-sans")
}

func inkwellReceipt(t *testing.T) Receipt {
	t.Helper()
	receipt, err := readReceipt("subshells", "inkwell")
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

func TestItemFontsInstallOnlyWhenAThemeNeedsThem(t *testing.T) {
	f, fc := inkwellFontsFixture(t, true, "Ink Mono")
	// installing the item installs no font
	if _, err := os.Stat(filepath.Join(f.home, "data", "fonts")); !os.IsNotExist(err) {
		t.Fatalf("installing the item touched the font folder: %v", err)
	}

	var out bytes.Buffer
	if err := applyLookPreset("inkwell", "inkwell-dusk", &out); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"InkSans-Regular.ttf": "Ink Sans", "InkSans-Bold.ttf": "Ink Sans", "OFL.txt": "SIL Open Font License\n"} {
		raw, err := os.ReadFile(filepath.Join(inkSansDir(f), name))
		if err != nil || string(raw) != body {
			t.Fatalf("%s = %q, %v", name, raw, err)
		}
	}
	// Ink Mono already resolved, so the item's copy stays out
	if _, err := os.Stat(filepath.Join(f.home, "data", "fonts", "ryostore", "inkwell", "ink-mono")); !os.IsNotExist(err) {
		t.Fatalf("an installed family was installed again: %v", err)
	}
	if calls := fc.cacheCalls(); len(calls) != 1 || calls[0] != "-f "+filepath.Join(f.home, "data", "fonts", "ryostore", "inkwell") {
		t.Fatalf("fc-cache calls = %q", calls)
	}
	shell := f.readConfig("shell.json")
	if shell["fontFamily"] != "Ink Sans" || shell["terminalFontFamily"] != "Ink Mono" {
		t.Fatalf("fonts not applied: %v\n%s", shell, out.String())
	}
	receipt := inkwellReceipt(t)
	if len(receipt.Fonts) != 1 || receipt.Fonts[0].Family != "Ink Sans" || len(receipt.Fonts[0].Files) != 3 {
		t.Fatalf("receipt fonts = %+v", receipt.Fonts)
	}
	if receipt.Fonts[0].Files[0].Source != "data/fonts/ink/InkSans-Regular.ttf" || receipt.Fonts[0].Files[0].Destination != "InkSans-Regular.ttf" {
		t.Fatalf("receipt font file = %+v", receipt.Fonts[0].Files[0])
	}

	// restoring the previous look keeps the fonts installed
	if err := restoreLook(); err != nil {
		t.Fatal(err)
	}
	if f.readConfig("shell.json")["fontFamily"] != "Geologica" {
		t.Fatal("restore did not put the user's font back")
	}
	if !isRegularFile(filepath.Join(inkSansDir(f), "InkSans-Regular.ttf")) || len(inkwellReceipt(t).Fonts) != 1 {
		t.Fatal("restore removed the installed font")
	}
}

func TestItemFontsAlreadyResolvedAreLeftAlone(t *testing.T) {
	f, fc := inkwellFontsFixture(t, true, "Ink Sans", "Ink Mono")
	var out bytes.Buffer
	if err := applyLookPreset("inkwell", "inkwell-dusk", &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.home, "data", "fonts")); !os.IsNotExist(err) {
		t.Fatalf("resolved families were installed: %v", err)
	}
	if calls := fc.cacheCalls(); calls != nil {
		t.Fatalf("fc-cache ran: %q", calls)
	}
	if receipt := inkwellReceipt(t); receipt.Fonts != nil {
		t.Fatalf("receipt fonts = %+v", receipt.Fonts)
	}
	if f.readConfig("shell.json")["fontFamily"] != "Ink Sans" {
		t.Fatal("resolved font not applied")
	}
}

func TestItemFontsUninstallRemovesThem(t *testing.T) {
	f, fc := inkwellFontsFixture(t, true, "Ink Mono")
	if err := applyLookPreset("inkwell", "inkwell-dusk", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := removeProduct(context.Background(), "subshells", "inkwell"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.home, "data", "fonts", "ryostore", "inkwell")); !os.IsNotExist(err) {
		t.Fatalf("uninstall left the fonts: %v", err)
	}
	calls := fc.cacheCalls()
	if len(calls) != 2 || calls[1] != "-f "+filepath.Join(f.home, "data", "fonts", "ryostore") {
		t.Fatalf("fc-cache calls = %q", calls)
	}
	if lookFontInstalled("Ink Sans") {
		t.Fatal("fontconfig still resolves the removed family")
	}
}

func TestItemFontsUpdateReplacesChangedFiles(t *testing.T) {
	f, fc := inkwellFontsFixture(t, true, "Ink Mono")
	if err := applyLookPreset("inkwell", "inkwell-dusk", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	before := inkwellReceipt(t).Fonts[0].Files

	// 1.1.0 changes the regular face, drops the bold one and adds an italic
	fonts := inkwellFonts()
	fonts[0].Files = []string{"data/fonts/ink/InkSans-Regular.ttf", "data/fonts/ink/InkSans-Italic.ttf"}
	files := []shellTestFile{}
	for _, file := range inkwellFiles("Ink Sans\n") {
		if file.path != "data/fonts/ink/InkSans-Bold.ttf" {
			files = append(files, file)
		}
	}
	files = append(files, shellTestFile{path: "data/fonts/ink/InkSans-Italic.ttf", body: "Ink Sans"})
	entry := publishInkwell(f, "1.1.0", inkwellShell(fonts), files)
	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}

	if raw, err := os.ReadFile(filepath.Join(inkSansDir(f), "InkSans-Regular.ttf")); err != nil || string(raw) != "Ink Sans\n" {
		t.Fatalf("regular face = %q, %v", raw, err)
	}
	if !isRegularFile(filepath.Join(inkSansDir(f), "InkSans-Italic.ttf")) {
		t.Fatal("the new face was not installed")
	}
	if _, err := os.Stat(filepath.Join(inkSansDir(f), "InkSans-Bold.ttf")); !os.IsNotExist(err) {
		t.Fatalf("the dropped face stayed: %v", err)
	}
	receipt := inkwellReceipt(t)
	if receipt.Version != "1.1.0" || len(receipt.Fonts) != 1 || len(receipt.Fonts[0].Files) != 3 {
		t.Fatalf("receipt = %s %+v", receipt.Version, receipt.Fonts)
	}
	if receipt.Fonts[0].Files[0].SHA256 == before[0].SHA256 || receipt.Fonts[0].Files[0].SHA256 != testSHA([]byte("Ink Sans\n")) {
		t.Fatal("receipt kept the old regular face's hash")
	}
	if calls := fc.cacheCalls(); len(calls) != 2 {
		t.Fatalf("fc-cache calls = %q", calls)
	}

	// an update that no longer ships the family removes it
	entry = publishInkwell(f, "1.2.0", inkwellShell(inkwellFonts()[1:]), inkwellFiles("Ink Sans"))
	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.home, "data", "fonts", "ryostore", "inkwell")); !os.IsNotExist(err) {
		t.Fatalf("a family the item dropped stayed: %v", err)
	}
	if receipt := inkwellReceipt(t); receipt.Fonts != nil {
		t.Fatalf("receipt fonts = %+v", receipt.Fonts)
	}
}

func TestItemFontsWithoutFcCacheInstallWithANote(t *testing.T) {
	f, _ := inkwellFontsFixture(t, false, "Ink Mono")
	var out bytes.Buffer
	if err := applyLookPreset("inkwell", "inkwell-dusk", &out); err != nil {
		t.Fatal(err)
	}
	if !isRegularFile(filepath.Join(inkSansDir(f), "InkSans-Regular.ttf")) {
		t.Fatal("the family was not installed")
	}
	if !strings.Contains(out.String(), "fc-cache is not installed") {
		t.Fatalf("no note about fc-cache: %q", out.String())
	}
	// this fake fontconfig only learns of a font through fc-cache, so the
	// user's font stays
	if f.readConfig("shell.json")["fontFamily"] != "Geologica" || !strings.Contains(out.String(), "Kept your font: Ink Sans") {
		t.Fatalf("font applied though fontconfig does not resolve it: %q", out.String())
	}
}

func TestItemFontsRefuseUnsafePaths(t *testing.T) {
	good := ShellFont{Family: "Ink Sans", Files: []string{"data/fonts/InkSans.ttf"}, License: "OFL-1.1"}
	for name, edit := range map[string]func(*ShellFont){
		"parent":           func(font *ShellFont) { font.Files = []string{"../InkSans.ttf"} },
		"absolute":         func(font *ShellFont) { font.Files = []string{"/usr/share/fonts/InkSans.ttf"} },
		"inner parent":     func(font *ShellFont) { font.Files = []string{"data/../../InkSans.ttf"} },
		"backslash":        func(font *ShellFont) { font.Files = []string{`data\InkSans.ttf`} },
		"not a font":       func(font *ShellFont) { font.Files = []string{"data/fonts/InkSans.woff2"} },
		"no files":         func(font *ShellFont) { font.Files = nil },
		"same file name":   func(font *ShellFont) { font.Files = []string{"a/Ink.ttf", "b/Ink.ttf"} },
		"licence parent":   func(font *ShellFont) { font.LicenseFile = "../OFL.txt" },
		"no licence":       func(font *ShellFont) { font.License = "" },
		"empty family":     func(font *ShellFont) { font.Family = "" },
		"control in name":  func(font *ShellFont) { font.Family = "Ink\nSans" },
		"padded family":    func(font *ShellFont) { font.Family = " Ink Sans" },
		"licence collides": func(font *ShellFont) { font.LicenseFile = "other/InkSans.ttf" },
	} {
		font := good
		font.Files = append([]string{}, good.Files...)
		edit(&font)
		if err := validateShellFonts("subshells/inkwell", []ShellFont{font}); err == nil {
			t.Errorf("%s: accepted %+v", name, font)
		}
	}
	if err := validateShellFonts("subshells/inkwell", []ShellFont{good}); err != nil {
		t.Fatal(err)
	}
	twice := good
	twice.Family = "ink sans"
	if err := validateShellFonts("subshells/inkwell", []ShellFont{good, twice}); err == nil {
		t.Error("accepted one family listed twice")
	}

	// a shipped item.toml carrying an unsafe path is refused
	f := newShellFixture(t)
	f.addShipped("demo", shippedTOML("demo")+`
[[fonts]]
family = "Ink Sans"
files = ["../../evil.ttf"]
license = "OFL-1.1"
`)
	if _, err := shellItemFromTOML(filepath.Join(f.shipped, "subshells", "demo", "item.toml"), "subshells", "demo"); err == nil {
		t.Error("item.toml with an unsafe font path was accepted")
	}

	// a receipt recording a font outside its folder is refused
	if err := validateReceiptFonts("subshells/inkwell", []ReceiptFont{{Family: "Ink Sans", Files: []ReceiptFile{{
		Source: "data/fonts/InkSans.ttf", Destination: "../InkSans.ttf", SHA256: testSHA(nil), Mode: "0644",
	}}}}); err == nil {
		t.Error("receipt font outside its folder was accepted")
	}
}

func TestItemFontsRefuseALinkedFontFolder(t *testing.T) {
	f, _ := inkwellFontsFixture(t, true, "Ink Mono")
	elsewhere := filepath.Join(f.home, "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(f.home, "data", "fonts", "ryostore")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(root, "inkwell")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := applyLookPreset("inkwell", "inkwell-dusk", &out); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("fonts were written through the link: %v", entries)
	}
	if f.readConfig("shell.json")["fontFamily"] != "Geologica" || !strings.Contains(out.String(), "could not be installed") {
		t.Fatalf("font applied through a refused install: %q", out.String())
	}
	if inkwellReceipt(t).Fonts != nil {
		t.Fatal("a refused install was recorded")
	}
}

func TestShippedItemFontsInstallFromItsFolder(t *testing.T) {
	f := newShellFixture(t)
	real := lookFontInstalled
	installFakeLook(t)
	lookFontInstalled = real
	installFakeFontconfig(t, true)
	f.addShipped("demo", defaultPresetTOML("demo", `
[[fonts]]
family = "Demo Serif"
files = ["data/fonts/DemoSerif.ttf"]
license = "OFL-1.1"
`))
	root := filepath.Join(f.shipped, "subshells", "demo")
	writeShellTestFile(t, filepath.Join(root, "data", "fonts", "DemoSerif.ttf"), "Demo Serif", 0o644)
	writeShellTestFile(t, filepath.Join(root, "data", "presets", "demo-default.json"),
		`{"components":{},"settings":{},"system":{"fonts":{"ui":"Demo Serif"}}}`, 0o644)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "fontFamily": "Geologica"})
	if err := applyLookPreset("demo", "demo-default", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !isRegularFile(filepath.Join(f.home, "data", "fonts", "ryostore", "demo", "demo-serif", "DemoSerif.ttf")) {
		t.Fatal("the shipped item's family was not installed")
	}
	if f.readConfig("shell.json")["fontFamily"] != "Demo Serif" {
		t.Fatal("the installed family was not applied")
	}
}

// A split install carries a family's files only with the parts that hold them.
func TestItemFontsFollowTheInstalledParts(t *testing.T) {
	f := newShellFixture(t)
	real := lookFontInstalled
	installFakeLook(t)
	lookFontInstalled = real
	fc := installFakeFontconfig(t, true)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "fontFamily": "Geologica"})

	shell := splitShell()
	shell.Fonts = []ShellFont{{Family: "Ink Sans", Files: []string{"data/fonts/ink/InkSans.ttf"}, License: "OFL-1.1", LicenseFile: "data/fonts/ink/OFL.txt"}}
	shell.Provides[presetKind] = []ShellContribution{{
		ID: "split-dusk", Name: "Dusk", File: "data/presets/split-dusk.json",
		Data: map[string]any{"components": map[string]any{}, "settings": map[string]any{},
			"system": map[string]any{"fonts": map[string]any{"ui": "Ink Sans"}}},
	}}
	files := append(splitFiles(),
		shellTestFile{path: "data/presets/split-dusk.json", body: "{}\n"},
		shellTestFile{path: "data/fonts/ink/InkSans.ttf", body: "Ink Sans"},
		shellTestFile{path: "data/fonts/ink/OFL.txt", body: "OFL\n"},
	)
	parts := splitParts()
	fontFiles := []string{"data/fonts/ink/InkSans.ttf", "data/fonts/ink/OFL.txt"}
	bar := parts[partBar]
	bar.Files = append(bar.Files, fontFiles...)
	parts[partBar] = bar
	desktop := parts[partDesktop]
	desktop.Files = append(desktop.Files, append(fontFiles, "data/presets/split-dusk.json")...)
	parts[partDesktop] = desktop
	parts["preset/split-dusk"] = ProductPart{Files: []string{"data/presets/split-dusk.json"}}
	entry := f.addSplitItem("split", "1.0.0", shell, files, parts, nil)
	ctx := context.Background()
	if err := installProductParts(ctx, f.cache(), "subshells", entry, []string{"preset/split-dusk", splitDockPart}); err != nil {
		t.Fatal(err)
	}
	fontDir := filepath.Join(f.home, "data", "fonts", "ryostore", "split")

	// without the bar the item does not carry the family: skipped, with a note
	var out bytes.Buffer
	if err := applyLookPreset("split", "split-dusk", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Kept your font: Ink Sans is not installed.") {
		t.Fatalf("notes = %q", out.String())
	}
	if _, err := os.Stat(fontDir); !os.IsNotExist(err) {
		t.Fatalf("a family the parts do not carry was installed: %v", err)
	}

	// with the bar it installs
	if err := installProductParts(ctx, f.cache(), "subshells", entry, []string{partBar}); err != nil {
		t.Fatal(err)
	}
	if err := applyLookPreset("split", "split-dusk", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !isRegularFile(filepath.Join(fontDir, "ink-sans", "InkSans.ttf")) || f.readConfig("shell.json")["fontFamily"] != "Ink Sans" {
		t.Fatal("the family was not installed with the bar part")
	}

	// removing the bar removes what the remaining parts no longer carry
	if err := removeProductParts(ctx, "", "subshells", "split", []string{partBar}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fontDir); !os.IsNotExist(err) {
		t.Fatalf("the family outlived the part that carried it: %v", err)
	}
	receipt, err := readReceipt("subshells", "split")
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Fonts != nil {
		t.Fatalf("receipt fonts = %+v", receipt.Fonts)
	}
	if calls := fc.cacheCalls(); len(calls) != 2 || calls[1] != "-f "+filepath.Join(f.home, "data", "fonts", "ryostore") {
		t.Fatalf("fc-cache calls = %q", calls)
	}
}
