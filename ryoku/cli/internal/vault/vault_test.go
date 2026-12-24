package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testEnvironment(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	share := filepath.Join(root, "share")
	for _, dir := range []string{home, filepath.Join(share, "skills", "ryoku"), filepath.Join(share, "skills", "ryoku-styles"), filepath.Join(share, "skills", "ryoku-cleanup"), filepath.Join(share, "wiki", "styles", "material"), filepath.Join(root, "base"), filepath.Join(root, "bin"), filepath.Join(root, "cache"), filepath.Join(root, "runtime")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, text := range map[string]string{
		"skills/ryoku/SKILL.md":           "---\nname: ryoku\n---\n",
		"skills/ryoku-styles/SKILL.md":    "---\nname: ryoku-styles\n---\n",
		"skills/ryoku-cleanup/SKILL.md":   "---\nname: ryoku-cleanup\n---\n",
		"wiki/README.md":                  "# Wiki\n",
		"wiki/styles/material/README.md":  "# Material\n",
		"wiki/styles/material/style.json": "{}\n",
	} {
		if err := os.WriteFile(filepath.Join(share, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "runtime"))
	t.Setenv("RYOKU_CONFIG_BASE", filepath.Join(root, "base"))
	t.Setenv("PATH", filepath.Join(root, "bin"))
	t.Setenv("RYOKU_VAULT_SHARE", share)
	t.Setenv("RYOKU_VAULT_VERSION", "test")
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	t.Setenv("RYOKU_WM", "")
	t.Setenv("RYOKU_REPO", "")
	return home
}

func TestFencedRegenerationPreservesProse(t *testing.T) {
	doc := "My note\n\n" + generatedBegin + "\nold\n" + generatedEnd + "\n\nKeep this too\n"
	got := ReplaceFenced(doc, "new")
	if !strings.Contains(got, "My note") || !strings.Contains(got, "Keep this too") {
		t.Fatalf("outside prose was lost: %q", got)
	}
	if strings.Contains(got, "\nold\n") || !strings.Contains(got, "\nnew\n") {
		t.Fatalf("generated body was not replaced: %q", got)
	}
}

func TestWireIsIdempotentAndReplacesRashinBlock(t *testing.T) {
	home := testEnvironment(t)
	claude := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(claude, "CLAUDE.md")
	old := "User prose\n\n" + oldPointerBegin + "\nold\n" + oldPointerEnd + "\n"
	if err := os.WriteFile(file, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Wire(); err != nil {
		t.Fatal(err)
	}
	if err := Wire(); err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(doc), pointerBegin) != 1 || strings.Contains(string(doc), oldPointerBegin) || !strings.Contains(string(doc), "User prose") {
		t.Fatalf("unexpected wired document: %q", doc)
	}
}

func TestWirePreservesHarnessInstructionSymlink(t *testing.T) {
	home := testEnvironment(t)
	claude := filepath.Join(home, ".claude")
	dotfiles := filepath.Join(home, "dotfiles")
	if err := os.MkdirAll(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dotfiles, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dotfiles, "CLAUDE.md")
	if err := os.WriteFile(target, []byte("Dotfiles prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(claude, "CLAUDE.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := Wire(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("harness instruction symlink was replaced: info=%v err=%v", info, err)
	}
	doc := readFile(target)
	if !strings.Contains(doc, "Dotfiles prose") || !strings.Contains(doc, pointerBegin) {
		t.Fatalf("symlink target was not wired: %q", doc)
	}
	if err := Unwire(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("unwire replaced the harness instruction symlink: info=%v err=%v", info, err)
	}
	if strings.Contains(readFile(target), pointerBegin) {
		t.Fatal("unwire left the pointer in the symlink target")
	}
}

func TestSkillLinksOnlyUseExistingParentsAndUnwireOptsOut(t *testing.T) {
	home := testEnvironment(t)
	for _, dir := range []string{filepath.Join(home, ".claude"), filepath.Join(home, ".agents")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldLink := filepath.Join(home, ".claude", "skills", "ryoku")
	if err := os.MkdirAll(filepath.Dir(oldLink), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/usr/share/ryoku/rashin/skills/ryoku", oldLink); err != nil {
		t.Fatal(err)
	}
	if err := Wire(); err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{".claude", ".agents"} {
		for _, name := range []string{"ryoku", "ryoku-styles", "ryoku-cleanup"} {
			link := filepath.Join(home, parent, "skills", name)
			if target, err := os.Readlink(link); err != nil || target != sourceDir(filepath.Join("skills", name)) {
				t.Fatalf("skill link %s points to %q: %v", link, target, err)
			}
		}
	}
	if !Wired() {
		t.Fatal("wire left a skill unlinked")
	}
	if _, err := os.Lstat(filepath.Join(home, ".codex")); !os.IsNotExist(err) {
		t.Fatalf("wire created an absent harness parent: %v", err)
	}
	if err := Unwire(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ryoku", "ryoku-styles", "ryoku-cleanup"} {
		if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", name)); !os.IsNotExist(err) {
			t.Fatalf("unwire left the %s skill link: %v", name, err)
		}
	}
	if !IsOptedOut() {
		t.Fatal("unwire did not record the opt-out")
	}
	if err := Refresh(); err != nil {
		t.Fatal(err)
	}
	if Wired() {
		t.Fatal("refresh rewired an opted-out vault")
	}
}

func TestWireLinksSkillsIntoRyoniProfileOnceItExists(t *testing.T) {
	home := testEnvironment(t)
	if err := Wire(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".omp")); !os.IsNotExist(err) {
		t.Fatalf("wire made Ryoni's profile: %v", err)
	}
	skills := filepath.Join(home, ".omp", "profiles", "ryoni", "agent", "skills")
	own := filepath.Join(skills, "ryoku-styles")
	if err := os.MkdirAll(own, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(own, "SKILL.md"), []byte("---\nname: ryoku-styles\n---\nmine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Wire(); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(filepath.Join(skills, "ryoku")); err != nil || target != sourceDir(filepath.Join("skills", "ryoku")) {
		t.Fatalf("ryoku in Ryoni's profile points to %q: %v", target, err)
	}
	if body, err := os.ReadFile(filepath.Join(own, "SKILL.md")); err != nil || !strings.HasSuffix(string(body), "mine\n") {
		t.Fatalf("wire replaced a folder it does not own: %q, %v", body, err)
	}
	if err := Unwire(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(skills, "ryoku")); !os.IsNotExist(err) {
		t.Fatalf("unwire left the link in Ryoni's profile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(own, "SKILL.md")); err != nil {
		t.Fatalf("unwire removed a folder it does not own: %v", err)
	}
}

func TestOwnsSkillLinkMatchesWholeName(t *testing.T) {
	root := t.TempDir()
	for name, want := range map[string]bool{"ryoku": true, "ryoku-styles": true, "ryoku-cleanup": true, "ryoku-rice": false} {
		source := filepath.Join(root, "elsewhere", name)
		if err := os.MkdirAll(source, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\nname: "+name+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, name)
		if err := os.Symlink(source, link); err != nil {
			t.Fatal(err)
		}
		if got := ownsSkillLink(link); got != want {
			t.Errorf("ownsSkillLink(%s) = %t, want %t", name, got, want)
		}
	}
}

func TestWikiMirrorsStylePagesAndDropsRetiredOnes(t *testing.T) {
	testEnvironment(t)
	wiki := filepath.Join(Path(), "wiki")
	retired := filepath.Join(wiki, "styles", "material", "gone.md")
	if err := os.MkdirAll(filepath.Dir(retired), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(retired, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// NixOS links the shipped folder into its profile
	share := os.Getenv("RYOKU_VAULT_SHARE")
	if err := os.Rename(filepath.Join(share, "wiki"), filepath.Join(share, "store")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("store", filepath.Join(share, "wiki")); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"README.md", "styles/material/README.md", "styles/material/style.json"} {
		if !fileExists(filepath.Join(wiki, name)) {
			t.Errorf("wiki/%s was not mirrored", name)
		}
	}
	if fileExists(retired) {
		t.Error("a page the package no longer ships was kept")
	}
}

func TestMigrationMergesMemoryAndJournalWithoutOverwrite(t *testing.T) {
	testEnvironment(t)
	if err := Ensure(); err != nil {
		t.Fatal(err)
	}
	newNote := filepath.Join(Path(), "memory", "note.txt")
	if err := os.WriteFile(newNote, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := legacyPath()
	for _, dir := range []string{filepath.Join(old, "memory"), filepath.Join(old, "journal")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	legacyAgents := "Before the old fence\n\n<!-- rashin:generated:begin -->\nlegacy\n<!-- rashin:generated:end -->\n\nAfter the old fence\n"
	if err := os.WriteFile(filepath.Join(old, "AGENTS.md"), []byte(legacyAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	legacySystem := "# Legacy system\n\n<!-- rashin:generated:begin -->\nold system\n<!-- rashin:generated:end -->\n\nKeep this machine note\n"
	if err := os.WriteFile(filepath.Join(old, "system.md"), []byte(legacySystem), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "memory", "note.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "journal", "2026-11-10.md"), []byte("journal"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "personal.txt"), []byte("personal"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(); err != nil {
		t.Fatal(err)
	}
	agents := readFile(filepath.Join(Path(), "AGENTS.md"))
	if !strings.Contains(agents, "Before the old fence") || !strings.Contains(agents, "After the old fence") || strings.Contains(agents, "legacy\n") {
		t.Fatalf("legacy AGENTS prose was not preserved cleanly: %q", agents)
	}
	if err := writeGenerated("system.md", "# System", "current system"); err != nil {
		t.Fatal(err)
	}
	system := readFile(filepath.Join(Path(), "system.md"))
	if !strings.Contains(system, "# Legacy system") || !strings.Contains(system, "Keep this machine note") || !strings.Contains(system, "current system") || strings.Contains(system, "old system") {
		t.Fatalf("legacy generated-file prose was not preserved: %q", system)
	}
	if got := readFile(newNote); got != "new" {
		t.Fatalf("new note was overwritten: %q", got)
	}
	if got := readFile(newNote + ".rashin-1"); got != "old" {
		t.Fatalf("old note was not kept as a conflict: %q", got)
	}
	if !fileExists(filepath.Join(Path(), "journal", "2026-11-10.md")) || !fileExists(filepath.Join(Path(), "personal.txt")) {
		t.Fatal("migration did not move journal and user files")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("legacy vault remains: %v", err)
	}
	if err := Migrate(); err != nil {
		t.Fatalf("idempotent migration failed: %v", err)
	}
}
