package i18n

import (
	"os"
	"path/filepath"
	"testing"
)

// A catalog on disk translates; a string it does not carry stays English.
func TestUseTranslatesAndFallsBack(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "de.json"), `{"Power limit":"Leistungsgrenze"}`)
	t.Setenv("RYOKU_I18N_DIR", dir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	if got := Use("de"); got != "de" {
		t.Fatalf("Use(de) = %q", got)
	}
	if got := T("Power limit"); got != "Leistungsgrenze" {
		t.Errorf("T(Power limit) = %q, want Leistungsgrenze", got)
	}
	if got := T("Not in catalog"); got != "Not in catalog" {
		t.Errorf("missing key = %q, want the English source", got)
	}
}

// sync.py strips its keys, so a padded string has to find its words.
func TestPaddedStringsAreTranslated(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "de.json"), `{"on the bar":"auf der Leiste","[y/N]":"[y/N]","1. edit":"1. bearbeiten"}`)
	t.Setenv("RYOKU_I18N_DIR", dir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	Use("de")
	for in, want := range map[string]string{
		" on the bar": " auf der Leiste",
		"  1. edit\n": "  1. bearbeiten\n",
		" not there ": " not there ",
		"  ":          "  ",
	} {
		if got := T(in); got != want {
			t.Errorf("T(%q) = %q, want %q", in, got, want)
		}
	}
}

// The user overlay beats the shipped catalog, so a hand fix survives an update.
func TestOverlayWins(t *testing.T) {
	shipped, cfg := t.TempDir(), t.TempDir()
	write(t, filepath.Join(shipped, "de.json"), `{"Bar":"Leiste"}`)
	if err := os.MkdirAll(filepath.Join(cfg, "ryoku", "i18n"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(cfg, "ryoku", "i18n", "de.json"), `{"Bar":"Balken"}`)
	t.Setenv("RYOKU_I18N_DIR", shipped)
	t.Setenv("XDG_CONFIG_HOME", cfg)

	Use("de")
	if got := T("Bar"); got != "Balken" {
		t.Errorf("T(Bar) = %q, want the overlay's Balken", got)
	}
}

// Tf fills the translated format, so an argument lands wherever the target
// language puts it rather than where English did.
func TestTfUsesTranslatedOrder(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "de.json"), `{"formatting %s as %s":"%[2]s als %[1]s"}`)
	t.Setenv("RYOKU_I18N_DIR", dir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	Use("de")
	if got := Tf("formatting %s as %s", "/dev/sda1", "btrfs"); got != "btrfs als /dev/sda1" {
		t.Errorf("Tf = %q", got)
	}
}

// Resolution order: an explicit code, then RYOKU_LANG, then shell.json, then
// the POSIX locale, and a regional tag with no catalog falls back to its base.
func TestResolve(t *testing.T) {
	cfg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfg, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(cfg, "ryoku", "shell.json"), `{"language":"Español"}`)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("RYOKU_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "de_AT.UTF-8")

	if got := Resolve("Deutsch"); got != "de" {
		t.Errorf("explicit native name -> %q, want de", got)
	}
	if got := Resolve("auto"); got != "es" {
		t.Errorf("auto -> %q, want es from shell.json", got)
	}
	write(t, filepath.Join(cfg, "ryoku", "shell.json"), `{"language":"Auto"}`)
	if got := Resolve(""); got != "de" {
		t.Errorf("locale de_AT -> %q, want the de catalog", got)
	}
	t.Setenv("LANG", "C")
	if got := Resolve(""); got != "en" {
		t.Errorf("locale C -> %q, want en", got)
	}
}

// Every Portuguese spelling means the one catalog that ships, and a system
// locale whose region has no file of its own reads it too.
func TestPortugueseFoldsOntoTheBrazilianCatalog(t *testing.T) {
	cfg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfg, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(cfg, "ryoku", "shell.json"), `{"language":"auto"}`)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("RYOKU_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "pt_PT.UTF-8")

	for _, v := range []string{"pt", "pt_PT", "pt-PT", "Português", "Portuguese", "Português (BR)", "pt_BR"} {
		if got := Match(v); got != "pt_BR" {
			t.Errorf("Match(%q) = %q, want pt_BR", v, got)
		}
	}
	if got := Resolve(""); got != "pt_BR" {
		t.Errorf("locale pt_PT -> %q, want pt_BR", got)
	}
}

// A language Ryoku no longer ships matches nothing, and Resolve does not
// rewrite it as whatever locale the machine happens to speak.
func TestRemovedLanguagesMatchNothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("RYOKU_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "pl_PL.UTF-8")

	for _, v := range []string{"pl", "Polski", "Polish", "zh_CN", "العربية"} {
		if got := Match(v); got != "" {
			t.Errorf("Match(%q) = %q, want \"\"", v, got)
		}
		if got := Resolve(v); got != "en" {
			t.Errorf("Resolve(%q) = %q, want en", v, got)
		}
	}
}

func TestRTL(t *testing.T) {
	if _, ok := Find("pt_BR"); !ok {
		t.Error("pt_BR missing from the language table")
	}
	// no shipped row is right to left any more, so the directions are checked
	// against an invented table.
	Languages()
	restore := langs
	t.Cleanup(func() { langs = restore })
	langs = []Language{{Code: "en", Dir: "ltr"}, {Code: "ar", Dir: "rtl"}}
	if IsRTL("en") {
		t.Error("English should not be right to left")
	}
	if !IsRTL("ar") {
		t.Error("Arabic should be right to left")
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
