package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	wm "ryoku-wm"
)

func rosterOf(t *testing.T, dir string, settings map[string]any, states map[string]string) rosterFacts {
	t.Helper()
	return rosterFacts{store: effectStore(settings), effects: installedEffects("", dir), keys: everyEffectKey,
		states: states, heads: upstreamHeads(dir), userDir: dir}
}

func entryOf(t *testing.T, f rosterFacts, id string) rosterEntry {
	t.Helper()
	list := f.plugins()
	i := slices.IndexFunc(list, func(p rosterEntry) bool { return p.ID == id })
	if i < 0 {
		t.Fatalf("%s is not listed", id)
	}
	return list[i]
}

func TestRosterStatus(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "border/pulse", "pulse", "")
	if err := writeEffectReceipt(filepath.Join(dir, "border/pulse"), umbrielRepo, stablePin); err != nil {
		t.Fatal(err)
	}
	writeEffect(t, dir, "cursor/glow", "glow", "")
	selected := map[string]any{"border": "pulse"}
	for _, tc := range []struct {
		id, want string
		settings map[string]any
		states   map[string]string
	}{
		{"border/pulse", "ready", nil, map[string]string{}},
		{"border/pulse", "running", selected, map[string]string{"pulse": "compiled"}},
		{"border/pulse", "failed", selected, map[string]string{"pulse": "failed"}},
		{"border/pulse", "failed", selected, map[string]string{}},
		{"border/pulse", "unreachable", selected, nil},
		{"cursor/glow", "stale", nil, nil},
		{"backdrop/glass", "missing", nil, nil},
	} {
		p := entryOf(t, rosterOf(t, dir, tc.settings, tc.states), tc.id)
		if p.Status != tc.want {
			t.Errorf("%s with %v: %s, want %s", tc.id, tc.states, p.Status, tc.want)
		}
		if p.Loaded && p.Status != "running" {
			t.Errorf("%s is loaded but %s", tc.id, p.Status)
		}
	}
	if p := entryOf(t, rosterOf(t, dir, selected, nil), "border/pulse"); p.SettingKey != "wm.umbriel.effects.border" {
		t.Errorf("settings button opens %s", p.SettingKey)
	}
}

func TestEveryRosterEntryOpensASettingsRow(t *testing.T) {
	rows, err := loadSchemaRows()
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, r := range rows {
		all.Write(r)
	}
	for _, p := range rosterOf(t, t.TempDir(), nil, nil).plugins() {
		if !strings.Contains(all.String(), `"`+p.SettingKey+`"`) {
			t.Errorf("%s opens %q, which is not a settings row", p.ID, p.SettingKey)
		}
	}
	if !slices.Contains(capsManifest, wm.CapPlugins) {
		t.Error("the page is not offered without the plugins capability")
	}
}

func TestPendingNamesSelectedEffectsWithoutFiles(t *testing.T) {
	f := rosterOf(t, t.TempDir(), map[string]any{"backdrop": "glass"}, nil)
	got := pendingEffects(effectRoster{Toolchain: rosterToolchain{OK: true}, Plugins: f.plugins()})
	if !got.Pending || strings.Join(got.Plugins, ",") != "Glass" {
		t.Fatalf("pending = %+v", got)
	}
	f = rosterOf(t, t.TempDir(), nil, nil)
	if got := pendingEffects(effectRoster{Plugins: f.plugins()}); got.Pending {
		t.Fatalf("nothing is selected, but pending = %+v", got)
	}
	f = rosterOf(t, t.TempDir(), map[string]any{"border": "beach-surf"}, nil)
	p := entryOf(t, f, "border/beach-surf")
	if p.Installed || p.Detail != "Selected, but its files are gone" {
		t.Fatalf("a chosen repository effect with no files: %+v", p)
	}
}

func TestDownloadKeepsTheOldCopyWhenItFails(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "cursor/glow", "glow", "")
	path := filepath.Join(dir, "cursor/glow/effect.toml")
	before, _ := os.ReadFile(path)
	fail := func(string) ([]byte, error) { return nil, errors.New("network down") }
	report, err := refreshEffects(rosterOf(t, dir, nil, nil), []string{"--stale"}, fail)
	if err != nil || report.Failed["cursor/glow"] == "" {
		t.Fatalf("failure not reported: %+v, %v", report, err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatal("a failed download changed the installed copy")
	}
	fetch := func(url string) ([]byte, error) {
		if strings.HasSuffix(url, ".toml") {
			return before, nil
		}
		return []byte("vec4 x;"), nil
	}
	if report, err = refreshEffects(rosterOf(t, dir, nil, nil), []string{"--stale"}, fetch); err != nil || !slices.Equal(report.Built, []string{"cursor/glow"}) {
		t.Fatalf("update: %+v, %v", report, err)
	}
	if p := entryOf(t, rosterOf(t, dir, nil, nil), "cursor/glow"); p.Status != "ready" || p.Version == "" {
		t.Fatalf("after the update: %+v", p)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "cursor/.effect-*")); len(left) != 0 {
		t.Fatalf("left behind %v", left)
	}
	if _, err := refreshEffects(rosterOf(t, dir, nil, nil), []string{"../../etc"}, fetch); err == nil {
		t.Fatal("an unknown effect was accepted")
	}
}

func TestRebuildLeavesAnotherEffectInTheFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	dir := filepath.Join(data, "ryoku", "umbriel-effects")
	repo := t.TempDir()
	writeEffect(t, repo, "border/pulse", "my-pulse", "")
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "mine")
	url := "file://" + repo
	writeEffect(t, dir, "border/pulse", "my-pulse", "")
	if err := writeEffectReceipt(filepath.Join(dir, "border/pulse"), url, "abc"); err != nil {
		t.Fatal(err)
	}
	fetch := func(string) ([]byte, error) {
		t.Fatal("rebuild fetched the pinned pulse over another effect")
		return nil, nil
	}
	report, err := refreshEffects(rosterOf(t, dir, map[string]any{"border": "my-pulse"}, nil), []string{"border/pulse"}, fetch)
	if err != nil || report.Failed["border/pulse"] != "" {
		t.Fatalf("rebuild: %+v, %v", report, err)
	}
	after, err := os.ReadFile(filepath.Join(dir, "border/pulse/effect.toml"))
	if err != nil || !strings.Contains(string(after), "my-pulse") || strings.Contains(string(after), "[effects.preset.pulse]") {
		t.Fatalf("rebuild replaced my-pulse: %s", after)
	}
	if p := entryOf(t, rosterOf(t, dir, nil, nil), "border/pulse"); p.Name == "Pulse" && p.Rebuildable {
		t.Fatalf("Pulse can still install over my-pulse: %+v", p)
	}
}

func TestRemoveTakesTheEffectInAKnownFolder(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "border/pulse", "my-pulse", "")
	facts := rosterOf(t, dir, nil, nil)
	custom := entryOf(t, facts, "border/pulse")
	if custom.Name != "My pulse" || !custom.Removable || !custom.Installed {
		t.Fatalf("custom effect: %+v", custom)
	}
	var pulse rosterEntry
	for _, p := range facts.plugins() {
		if p.Name == "Pulse" {
			pulse = p
		}
	}
	if pulse.ID == "" || pulse.ID == custom.ID || pulse.Removable || pulse.Detail != "That folder holds another effect" {
		t.Fatalf("Pulse row: %+v", pulse)
	}
	if err := removeEffect(facts, "border/pulse"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "border/pulse")); !os.IsNotExist(err) {
		t.Fatal("my-pulse is still installed")
	}
	if p := entryOf(t, rosterOf(t, dir, nil, nil), "border/pulse"); p.Name != "Pulse" || p.Installed {
		t.Fatalf("after removal: %+v", p)
	}
}

func TestAddFromRepositoryAndRemove(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	repo := t.TempDir()
	// one needs two, which comes along with it.
	writeEffect(t, repo, "border/one", "one-x", "", "../two/effect.toml")
	writeEffect(t, repo, "border/two", "two-x", "")
	writeEffect(t, repo, "border/ring-a", "ring-a", "", "../ring-b/effect.toml")
	writeEffect(t, repo, "border/ring-b", "ring-b", "", "../ring-a/effect.toml")
	writeEffect(t, repo, "border/pulse", "pulse", "")
	if err := os.WriteFile(filepath.Join(repo, "border/one/preview.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "one")
	url := "file://" + repo

	// An effect Ryoku ships is refused, but only where this machine has it.
	built, failed := []string{"border/one"}, 2
	if findEffect(installedEffects(bundledEffectsDir(), ""), "border", "pulse") == nil {
		built, failed = []string{"border/one", "border/pulse"}, 1
	}
	report, err := addEffects(url, []string{"border/one", "border/pulse", "border/none", "border/ring-a"})
	if err != nil || !slices.Equal(report.Built, built) || len(report.Failed) != failed+1 || !strings.Contains(report.Failed["border/ring-a"], "each other") {
		t.Fatalf("add: %+v, %v", report, err)
	}
	dir := userEffectsDir()
	if _, err := os.Stat(filepath.Join(dir, "border/one/preview.png")); err == nil {
		t.Error("a preview was copied")
	}
	facts := func(settings map[string]any) rosterFacts { return rosterOf(t, dir, settings, nil) }
	if p := entryOf(t, facts(nil), "border/two"); p.Bundled || p.Status != "ready" || p.Repo != url {
		t.Fatalf("the companion was not added: %+v", p)
	}
	git("commit", "-q", "--allow-empty", "-m", "two")
	if err := checkEffectRepositories(dir, facts(nil).effects); err != nil {
		t.Fatal(err)
	}
	if p := entryOf(t, facts(nil), "border/one"); p.Status != "stale" {
		t.Fatalf("after a new commit: %+v", p)
	}
	if err := removeEffect(facts(map[string]any{"border": "one-x"}), "border/one"); err == nil {
		t.Error("removed an effect in use")
	}
	if err := removeEffect(facts(nil), "border/two"); err == nil {
		t.Error("removed an effect another one needs")
	}
	if err := removeEffect(facts(nil), "border/one"); err != nil {
		t.Fatal(err)
	}
	if err := removeEffect(facts(nil), "border/two"); err != nil {
		t.Errorf("the companion stays after the effect that needed it is gone: %v", err)
	}
	if err := cloneEffects("ext::sh -c true", nil); err == nil {
		t.Error("accepted an address that runs a command")
	}
}

func TestGitOutputIsCapped(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\ni=0\nwhile [ \"$i\" -lt 2000 ]; do\n  printf '%s\\n' 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx' >&2\n  i=$((i+1))\ndone\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, err := gitOutput(context.Background(), "status")
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("unbounded git output: %v", err)
	}
}

func TestCloneRefusesALargeRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	writeEffect(t, repo, "border/big", "big", "")
	// A local clone ignores the partial-clone filter, so this is the case
	// where the download itself has to stop.
	if err := os.WriteFile(filepath.Join(repo, "border/big/shader.glsl"), make([]byte, effectFetchLimit+1), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "big")
	err := cloneEffects("file://"+repo, func(string, string) error {
		t.Fatal("a repository over the download limit was read")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("large repository: %v", err)
	}
}

func TestAddDoesNotKeepAFailedCompanion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	repo := t.TempDir()
	writeEffect(t, repo, "border/needs", "needs-x", "", "../helper/effect.toml")
	writeEffect(t, repo, "border/helper", "helper-x", "")
	if err := os.WriteFile(filepath.Join(repo, "border/helper/notes.txt"), make([]byte, effectFileLimit+1), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "one")
	report, err := addEffects("file://"+repo, []string{"border/helper", "border/needs"})
	if err != nil || len(report.Built) != 0 || report.Failed["border/helper"] == "" || report.Failed["border/needs"] == "" {
		t.Fatalf("failed companion: %+v, %v", report, err)
	}
	dir := userEffectsDir()
	for _, id := range []string{"border/helper", "border/needs"} {
		if _, err := os.Stat(filepath.Join(dir, id, "effect.toml")); err == nil {
			t.Errorf("%s was left installed after its copy failed", id)
		}
	}
}

func commitRepo(t *testing.T, repo string) {
	t.Helper()
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "one")
}

func TestAddRefusesAFolderAnotherEffectUses(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	first, second := t.TempDir(), t.TempDir()
	writeEffect(t, first, "border/one", "one-x", "")
	writeEffect(t, second, "border/one", "other-x", "")
	commitRepo(t, first)
	commitRepo(t, second)
	if report, err := addEffects("file://"+first, []string{"border/one"}); err != nil || !slices.Equal(report.Built, []string{"border/one"}) {
		t.Fatalf("first add: %+v, %v", report, err)
	}
	offer, err := inspectEffects("file://" + second)
	if err != nil || len(offer.Plugins) != 1 || !offer.Plugins[0].Installed {
		t.Fatalf("the other repository's copy looked new: %+v, %v", offer, err)
	}
	report, err := addEffects("file://"+second, []string{"border/one"})
	if err != nil || report.Failed["border/one"] == "" || len(report.Built) != 0 {
		t.Fatalf("a second repository replaced the installed effect: %+v, %v", report, err)
	}
	body, err := os.ReadFile(filepath.Join(userEffectsDir(), "border/one/effect.toml"))
	if err != nil || !strings.Contains(string(body), "one-x") || strings.Contains(string(body), "other-x") {
		t.Fatalf("the installed effect was replaced: %s, %v", body, err)
	}
}

func TestRefreshUpdatesAKnownPresetFromItsRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// Shattered glass is a known preset. This case is the one where the package
	// does not already ship it, so Add can install a repository copy under that name.
	if findEffect(installedEffects(bundledEffectsDir(), ""), "animation", "shattered-glass") != nil {
		t.Skip("the package already ships shattered-glass")
	}
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	repo := t.TempDir()
	writeEffect(t, repo, "animation/shattered-glass", "shattered-glass", "")
	commitRepo(t, repo)
	url := "file://" + repo
	if report, err := addEffects(url, []string{"animation/shattered-glass"}); err != nil || !slices.Equal(report.Built, []string{"animation/shattered-glass"}) {
		t.Fatalf("first add: %+v, %v", report, err)
	}
	if err := os.WriteFile(filepath.Join(repo, "animation/shattered-glass/shader.glsl"), []byte("vec4 newer;"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	git("add", ".")
	git("commit", "-qm", "two")
	dir := userEffectsDir()
	fetch := func(string) ([]byte, error) {
		t.Fatal("refresh fetched the pinned shattered-glass over the repository copy")
		return nil, nil
	}
	report, err := refreshEffects(rosterOf(t, dir, nil, nil), []string{"animation/shattered-glass"}, fetch)
	if err != nil || report.Failed["animation/shattered-glass"] != "" || !slices.Equal(report.Built, []string{"animation/shattered-glass"}) {
		t.Fatalf("refresh: %+v, %v", report, err)
	}
	shader, err := os.ReadFile(filepath.Join(dir, "animation/shattered-glass/shader.glsl"))
	if err != nil || string(shader) != "vec4 newer;" {
		t.Fatalf("refresh left the old copy: %s, %v", shader, err)
	}
	if p := entryOf(t, rosterOf(t, dir, nil, nil), "animation/shattered-glass"); !p.Current || p.Status == "stale" {
		t.Fatalf("after refresh the repository copy still needs an update: %+v", p)
	}
	git("commit", "-q", "--allow-empty", "-m", "three")
	if err := checkEffectRepositories(dir, rosterOf(t, dir, nil, nil).effects); err != nil {
		t.Fatal(err)
	}
	if p := entryOf(t, rosterOf(t, dir, nil, nil), "animation/shattered-glass"); p.Status != "stale" {
		t.Fatalf("a newer commit in its repository was not noticed: %+v", p)
	}
	if p := entryOf(t, rosterOf(t, dir, map[string]any{"open": "shattered-glass"}, nil), "animation/shattered-glass"); p.Repair {
		t.Fatalf("a repository update was marked for the doctor: %+v", p)
	}
}

func TestPinnedDownloadUsesTheFixedCommit(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"cursor/glow", audioFeedID} {
		source, ok := pinnedEffect(id)
		if !ok {
			t.Fatalf("no pinned download for %s", id)
		}
		var urls []string
		fetch := func(url string) ([]byte, error) {
			urls = append(urls, url)
			return []byte("pinned"), nil
		}
		if err := installPinned(id, dir, fetch); err != nil {
			t.Fatal(err)
		}
		if len(urls) == 0 {
			t.Fatalf("%s downloaded nothing", id)
		}
		for _, url := range urls {
			if !strings.Contains(url, "/"+source.commit+"/") || strings.Contains(url, "/main/") || strings.Contains(url, "/master/") {
				t.Fatalf("%s left the fixed commit: %s", id, url)
			}
		}
	}
}

func TestDoctorRepairsOnlyThePinnedCopy(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "cursor/glow", "glow", "")
	if p := entryOf(t, rosterOf(t, dir, map[string]any{"cursor": "glow"}, nil), "cursor/glow"); !p.Repair {
		t.Fatalf("a known effect behind its pin was not marked for repair: %+v", p)
	}
	writeEffect(t, dir, "border/beach-surf", "beach-surf", "")
	repo := "https://example.com/effects"
	if err := writeEffectReceipt(filepath.Join(dir, "border/beach-surf"), repo, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	f := rosterOf(t, dir, map[string]any{"border": "beach-surf"}, nil)
	f.heads = map[string]string{repo: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	if p := entryOf(t, f, "border/beach-surf"); p.Current || p.Repair {
		t.Fatalf("a newer repository commit was marked for the doctor: %+v", p)
	}
}

func TestDifferentKnownPresetInAPinnedFolderIsNotRepairable(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "cursor/glow", "trail", "")
	if err := writeEffectReceipt(filepath.Join(dir, "cursor/glow"), umbrielRepo, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	f := rosterOf(t, dir, map[string]any{"cursor": "trail"}, nil)
	for _, p := range f.plugins() {
		if p.ID == "cursor/glow" && p.Repair {
			t.Fatalf("a different preset in a pinned folder was marked for repair: %+v", p)
		}
	}
}

func TestPinnedRepairRechecksTheInstalledCopy(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "cursor/glow", "glow", "")
	f := rosterOf(t, dir, map[string]any{"cursor": "glow"}, nil)
	writeEffect(t, dir, "cursor/glow", "trail", "")
	if err := writeEffectReceipt(filepath.Join(dir, "cursor/glow"), umbrielRepo, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	report, err := refreshEffects(f, []string{"--stale", "--pinned", "cursor/glow"}, func(string) ([]byte, error) {
		t.Fatal("a replacement preset must not be downloaded over")
		return nil, nil
	})
	if err != nil || report.Failed["cursor/glow"] != "the installed copy is not a Ryoku-pinned effect" {
		t.Fatalf("pinned repair did not reject the changed copy: %+v, %v", report, err)
	}
}

// audioFeedTools puts a real Python and a pw-record stub first on PATH.
// python3 on this machine can be a shim that needs the rest of PATH.
func audioFeedTools(t *testing.T) {
	t.Helper()
	tools := t.TempDir()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	out, err := exec.Command(python, "-c", "import sys; print(sys.executable)").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(strings.TrimSpace(string(out)), filepath.Join(tools, "python3")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tools, "pw-record"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
}

func listenUnix(t *testing.T, path string) net.Listener {
	t.Helper()
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

func waitAudioFeed(t *testing.T, running bool) {
	t.Helper()
	for range 40 {
		if audioFeedRunning() == running && (running || len(audioAnalyserPids()) == 0) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	if running {
		t.Fatal("the feed is not running")
	}
	t.Fatal("the feed kept running")
}

func TestAudioFeedRunsWithoutSystemd(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	socket := filepath.Join(runtime, "umbriel.sock")
	t.Setenv("UMBRIEL_SOCKET", socket)
	listenUnix(t, socket)
	audioFeedTools(t)
	dir := filepath.Dir(audioFeedPath(userEffectsDir()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(audioFeedPath(userEffectsDir()), []byte("import time\ntime.sleep(30)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = audioFeedControl(false) })
	if err := audioFeedControl(true); err != nil {
		t.Fatal(err)
	}
	if !audioFeedRunning() {
		t.Fatal("the feed is not running after it was started")
	}
	if err := audioFeedControl(true); err != nil || len(audioFeedPids()) != 1 {
		t.Fatalf("a second start left %d feeds: %v", len(audioFeedPids()), err)
	}
	if err := audioFeedControl(false); err != nil {
		t.Fatal(err)
	}
	waitAudioFeed(t, false)
}

func TestAudioFeedReplacesALegacyAnalyser(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	socket := filepath.Join(runtime, "umbriel.sock")
	t.Setenv("UMBRIEL_SOCKET", socket)
	listenUnix(t, socket)
	audioFeedTools(t)
	script := audioFeedPath(userEffectsDir())
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("import time\ntime.sleep(30)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := exec.Command("python3", script)
	if err := legacy.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = legacy.Process.Kill(); _ = legacy.Wait() })
	t.Cleanup(func() { _ = audioFeedControl(false) })
	waitAudioFeed(t, true)
	if err := audioFeedControl(true); err != nil {
		t.Fatal(err)
	}
	pids := audioFeedPids()
	if len(pids) != 1 || pids[0] == legacy.Process.Pid {
		t.Fatalf("an analyser without a watcher was reused: %v", pids)
	}
}

func TestAudioFeedStopsWhenTheSocketIsGone(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	socket := filepath.Join(runtime, "umbriel.sock")
	t.Setenv("UMBRIEL_SOCKET", socket)
	ln := listenUnix(t, socket)
	audioFeedTools(t)
	dir := filepath.Dir(audioFeedPath(userEffectsDir()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(audioFeedPath(userEffectsDir()), []byte("import time\ntime.sleep(30)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = audioFeedControl(false) })
	if err := audioFeedControl(true); err != nil {
		t.Fatal(err)
	}
	_ = ln.Close()
	_ = os.Remove(socket)
	waitAudioFeed(t, false)
}

func TestAudioFeedMovesToTheNewSocket(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	first := filepath.Join(runtime, "umbriel-first.sock")
	t.Setenv("UMBRIEL_SOCKET", first)
	listenUnix(t, first)
	audioFeedTools(t)
	dir := filepath.Dir(audioFeedPath(userEffectsDir()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(audioFeedPath(userEffectsDir()), []byte("import time\ntime.sleep(30)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = audioFeedControl(false) })
	if err := audioFeedControl(true); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(runtime, "umbriel-second.sock")
	listenUnix(t, second)
	t.Setenv("UMBRIEL_SOCKET", second)
	if err := audioFeedControl(true); err != nil {
		t.Fatal(err)
	}
	pids := audioFeedPids()
	if len(pids) != 1 || audioFeedSocket(pids[0]) != second {
		t.Fatalf("the feed stayed on the earlier socket: %v", pids)
	}
}

func TestApplySucceedsWhenTheAudioFeedCannotStart(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	socket := filepath.Join(runtime, "umbriel.sock")
	t.Setenv("UMBRIEL_SOCKET", socket)
	listenUnix(t, socket)
	t.Setenv("PATH", t.TempDir())
	dir := filepath.Dir(audioFeedPath(userEffectsDir()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(audioFeedPath(userEffectsDir()), []byte("import time\ntime.sleep(30)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := audioFeedStorePath()
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"wm":{"umbriel":{"effects":{"border":"audio"}}},"desktop":{"appearance":{"windowRounding":12}}}`
	if err := os.WriteFile(store, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	old := stdout
	stdout = bufio.NewWriter(io.Discard)
	t.Cleanup(func() { stdout = old })
	if err := runApply([]string{store}); err != nil {
		t.Fatalf("a feed that cannot start rolled back the save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(config, "umbriel", "settings.toml")); err != nil {
		t.Fatal("the setting was not written")
	}
}

func TestAudioFeedIgnoresAnotherProgram(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	socket := filepath.Join(runtime, "umbriel.sock")
	t.Setenv("UMBRIEL_SOCKET", socket)
	listenUnix(t, socket)
	audioFeedTools(t)
	dir := filepath.Dir(audioFeedPath(userEffectsDir()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(audioFeedPath(userEffectsDir()), []byte("import time\ntime.sleep(30)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// An editor or a pager opened on the analyser carries its path too.
	other := exec.Command("/bin/bash", "-c", "while true; do sleep 1; done", "bash", audioFeedPath(userEffectsDir()))
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _, _ = other.Process.Wait() })
	t.Cleanup(func() { _ = audioFeedControl(false) })
	if slices.Contains(audioFeedPids(), other.Process.Pid) {
		t.Fatal("another program opened on the analyser was taken for the feed")
	}
	if err := audioFeedControl(true); err != nil {
		t.Fatal(err)
	}
	if !audioFeedRunning() || slices.Contains(audioFeedPids(), other.Process.Pid) {
		t.Fatal("the feed did not start beside the other program")
	}
	if err := audioFeedControl(false); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(other.Process.Pid, 0); err != nil {
		t.Fatal("stopping the feed also stopped the other program")
	}
}

func TestDevelopmentChannel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	stub := func(tool, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(when, prefix string, check bool) {
		t.Helper()
		ch := developmentChannel()
		if (prefix == "") != (ch.Command == "") || !strings.HasPrefix(ch.Command, prefix) || ch.Check != check {
			t.Errorf("%s: %+v", when, ch)
		}
		if ch.Command != "" && !strings.Contains(ch.Command, strings.Join(developmentPackages, " ")) {
			t.Errorf("%s: the portal and compositor must change together: %s", when, ch.Command)
		}
		if ch.Command != "" && !strings.Contains(ch.Text, "no way back to the stable packages") {
			t.Errorf("%s: the dialog does not say there is no way back: %q", when, ch.Text)
		}
	}
	stub("ryoku-host", `if [ "$1" = pkgmgr ]; then printf 'pacman\n'; else exit 1; fi`)
	stub("pacman", "exit 1")
	expect("no AUR helper", "", false)
	stub("paru", "exit 1")
	expect("stable packages", "paru -S --aur --confirm umbriel-git", false)
	stub("ryoku-host", `if [ "$1" = pkgmgr ]; then printf 'pacman\n'; fi`)
	expect("development packages", "paru -S --aur --confirm --rebuild", true)
	stub("pacman", "exit 0")
	expect("packaged in a repository", "sudo pacman -Syu", true)
	stub("ryoku-host", `printf 'dnf\n'`)
	expect("another package manager", "", false)
}

func TestCompositorReplaced(t *testing.T) {
	proc := t.TempDir()
	add := func(pid, comm, exe string) {
		t.Helper()
		if err := os.Mkdir(filepath.Join(proc, pid), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, pid, "comm"), []byte(comm+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(exe, filepath.Join(proc, pid, "exe")); err != nil {
			t.Fatal(err)
		}
	}
	add("1", "umbriel", "/usr/bin/umbriel")
	add("2", "other", "/usr/bin/other (deleted)")
	if compositorReplaced(proc) {
		t.Fatal("an unchanged compositor was reported as replaced")
	}
	add("3", "umbriel", "/usr/bin/umbriel (deleted)")
	if !compositorReplaced(proc) {
		t.Fatal("a replaced compositor was not noticed")
	}
}
