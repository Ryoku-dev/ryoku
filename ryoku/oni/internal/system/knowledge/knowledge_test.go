package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func knowledgeFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	wiki := filepath.Join(root, "wiki")
	if err := os.Mkdir(wiki, 0700); err != nil {
		t.Fatal(err)
	}
	data := "# Desktop\n\n## Apps\n\nLaunch applications from the launcher.\n\n## Storage\n\nInspect disk space and storage.\n\n## Memory\n\nInspect RAM and memory.\n\n## Integration\n\nOni connects a harness.\n"
	if err := os.WriteFile(filepath.Join(wiki, "desktop.md"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_VAULT_SHARE", root)
	t.Setenv("RYOKU_REPO", "")
	return root
}

func TestKnowledgePackagedRootAndPrecedence(t *testing.T) {
	base := t.TempDir()
	packaged := filepath.Join(base, "packaged")
	repo := filepath.Join(base, "repo")
	override := filepath.Join(base, "override")
	for root, label := range map[string]string{
		packaged:                              "packaged",
		filepath.Join(repo, "ryoku", "vault"): "repository",
		override:                              "override",
	} {
		wiki := filepath.Join(root, "wiki")
		if err := os.MkdirAll(wiki, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wiki, "guide.md"), []byte("# Guide\n\nLauncher instructions from "+label+".\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	previous := shippedKnowledgeRoot
	shippedKnowledgeRoot = packaged
	t.Cleanup(func() { shippedKnowledgeRoot = previous })
	t.Setenv("RYOKU_VAULT_SHARE", "")
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	assertSource := func(want string) {
		t.Helper()
		hits, err := searchKnowledge("launcher")
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if len(hits) != 0 {
				t.Fatalf("expected no hits, got %#v", hits)
			}
			return
		}
		if len(hits) != 1 || !strings.Contains(hits[0].Text, "from "+want) {
			t.Fatalf("expected %s knowledge, got %#v", want, hits)
		}
	}

	assertSource("packaged")
	t.Setenv("RYOKU_REPO", repo)
	assertSource("repository")
	t.Setenv("RYOKU_VAULT_SHARE", override)
	assertSource("override")
	t.Setenv("RYOKU_VAULT_SHARE", filepath.Join(base, "missing-override"))
	assertSource("")
	t.Setenv("RYOKU_VAULT_SHARE", "")
	t.Setenv("RYOKU_REPO", filepath.Join(base, "missing-repo"))
	assertSource("packaged")
	shippedKnowledgeRoot = filepath.Join(base, "missing-package")
	assertSource("")
}

func TestKnowledgeRecordedSourceAndUnsafeMarkers(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "state")
	repo := filepath.Join(base, "checkout")
	packaged := filepath.Join(base, "packaged")
	private := filepath.Join(base, "private")
	for root, label := range map[string]string{
		filepath.Join(repo, "ryoku", "vault"): "source",
		packaged:                              "package",
		private:                               "private",
	} {
		wiki := filepath.Join(root, "wiki")
		if err := os.MkdirAll(wiki, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wiki, "guide.md"), []byte("# Guide\n\nLauncher instructions from "+label+".\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(state, "ryoku"), 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(state, "ryoku", "repo")
	previous := shippedKnowledgeRoot
	shippedKnowledgeRoot = packaged
	t.Cleanup(func() { shippedKnowledgeRoot = previous })
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("RYOKU_VAULT_SHARE", "")
	t.Setenv("RYOKU_REPO", "")

	assertSource := func(want string) {
		t.Helper()
		hits, err := searchKnowledge("launcher")
		if err != nil || len(hits) != 1 || !strings.Contains(hits[0].Text, "from "+want) {
			t.Fatalf("expected %s knowledge, got %#v, %v", want, hits, err)
		}
	}
	writeMarker := func(value string) {
		t.Helper()
		if err := os.WriteFile(marker, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	assertSource("package")
	writeMarker(repo + "\n")
	assertSource("source")
	t.Setenv("RYOKU_REPO", filepath.Join(base, "missing-checkout"))
	assertSource("source")
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("RYOKU_VAULT_SHARE", packaged)
	assertSource("package")
	t.Setenv("RYOKU_VAULT_SHARE", "")

	for _, invalid := range []string{
		"relative/checkout",
		repo + "/../checkout",
		private,
		strings.Repeat("x", 4097),
	} {
		writeMarker(invalid)
		assertSource("package")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(base, "marker-target")
	if err := os.WriteFile(target, []byte(repo), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, marker); err != nil {
		t.Fatal(err)
	}
	assertSource("package")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "checkout-link")
	if err := os.Symlink(repo, link); err != nil {
		t.Fatal(err)
	}
	writeMarker(link)
	assertSource("package")
	writeMarker(repo)
	wiki := filepath.Join(repo, "ryoku", "vault", "wiki")
	if err := os.Rename(wiki, wiki+"-original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(private, "wiki"), wiki); err != nil {
		t.Fatal(err)
	}
	assertSource("package")
}

func TestKnowledgeRelevantAndUnrelated(t *testing.T) {
	knowledgeFixture(t)
	for _, tc := range []struct{ query, title string }{
		{"launch applications", "Apps"},
		{"disk space", "Storage"},
		{"RAM memory", "Memory"},
		{"Oni harness", "Integration"},
	} {
		hits, err := searchKnowledge(tc.query)
		if err != nil || len(hits) == 0 || hits[0].Title != tc.title || !strings.Contains(hits[0].Text, "Source: wiki/desktop.md") {
			t.Fatalf("%q: hits=%#v err=%v", tc.query, hits, err)
		}
	}
	for _, query := range []string{"", "orbital mechanics and black holes", "chocolate cake recipe"} {
		hits, err := searchKnowledge(query)
		if err != nil || len(hits) != 0 {
			t.Fatalf("unrelated query %q: hits=%#v err=%v", query, hits, err)
		}
	}
}

func TestKnowledgePrefersRelevantBodiesWithinSections(t *testing.T) {
	root := knowledgeFixture(t)
	data := "# Desktop\n\n" +
		"The desktop supports a wallpaper.\n\n" +
		"Keyboard shortcuts can be customized.\n\n" +
		"## Audio\n\n" +
		"- Adjust volume from quick settings.\n" +
		"- Pair a Bluetooth device.\n\n" +
		"## Other\n\n" +
		"Audio volume can be adjusted per application.\n"
	if err := os.WriteFile(filepath.Join(root, "wiki", "mixed.md"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	hits, err := searchKnowledge("desktop")
	if err != nil || len(hits) != 1 || !strings.Contains(hits[0].Text, "desktop supports") {
		t.Fatalf("heading-only paragraphs returned: hits=%#v err=%v", hits, err)
	}

	hits, err = searchKnowledge("audio volume")
	if err != nil || len(hits) != 2 || hits[0].Title != "Other" ||
		!strings.Contains(hits[0].Text, "Audio volume") ||
		hits[1].Title != "Audio" || !strings.Contains(hits[1].Text, "Adjust volume") {
		t.Fatalf("body matches and list context: hits=%#v err=%v", hits, err)
	}
	for _, hit := range hits {
		if strings.Contains(hit.Text, "Bluetooth") || !strings.Contains(hit.Text, "Source: wiki/mixed.md") {
			t.Fatalf("irrelevant or unattributed hit: %#v", hit)
		}
	}
}

func TestKnowledgeBoundsAndTruncation(t *testing.T) {
	root := knowledgeFixture(t)
	data := "# Long\n\n" + strings.Repeat("wallpaper ", 300) + "\n"
	if err := os.WriteFile(filepath.Join(root, "wiki", "long.md"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	hits, err := searchKnowledge(strings.Repeat("あ", knowledgeQueryLimit) + " wallpaper")
	if err != nil || len(hits) != 0 {
		t.Fatalf("unbounded query: hits=%#v err=%v", hits, err)
	}
	hits, err = searchKnowledge("wallpaper")
	if err != nil || len(hits) != 1 || utf8.RuneCountInString(hits[0].Text) > knowledgeTextLimit || !strings.Contains(hits[0].Text, "Source: wiki/long.md") {
		t.Fatalf("truncated hit: hits=%#v err=%v", hits, err)
	}
	hits, err = searchKnowledge("applications disk storage memory ram oni harness wallpaper")
	if err != nil || len(hits) != knowledgeHitLimit {
		t.Fatalf("hit bound: hits=%#v err=%v", hits, err)
	}
	if got := truncateKnowledge("a猫bc", 2); got != "a猫" {
		t.Fatalf("UTF-8 truncation = %q", got)
	}
}

func TestKnowledgeIgnoresPrivateMemoryAndSymlinks(t *testing.T) {
	root := knowledgeFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	const secret = "privatequartzmemorymarker"
	private := filepath.Join(home, "memory.md")
	if err := os.WriteFile(private, []byte("# Private\n\n"+secret+" applications"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(private, filepath.Join(root, "wiki", "linked.md")); err != nil {
		t.Fatal(err)
	}
	hits, err := searchKnowledge(secret)
	if err != nil || len(hits) != 0 {
		t.Fatalf("private query: hits=%#v err=%v", hits, err)
	}
	hits, err = searchKnowledge("applications")
	if err != nil || len(hits) == 0 {
		t.Fatalf("applications query: hits=%#v err=%v", hits, err)
	}
	for _, hit := range hits {
		if strings.Contains(hit.Title+hit.Text, secret) {
			t.Fatalf("private memory leaked: %#v", hit)
		}
	}
}
