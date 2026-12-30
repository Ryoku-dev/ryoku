package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	wm "ryoku-wm"
)

// Runs the steps that write into a home twice: once on an empty home to learn
// every file they lay, then on a home that has an own file at each of those
// paths. restore.sh has to give all of them back.
// tests/payload-parity.sh passes the config every edition really ships.
func TestRestoreGivesBackEveryFile(t *testing.T) {
	base := os.Getenv("RYOKU_TEST_BASE")
	if base == "" {
		t.Skip("RYOKU_TEST_BASE is set by tests/payload-parity.sh")
	}
	bin, payload := onlyFileTools(t), t.TempDir()
	stub := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// each stub writes where the real program does
	stub("ryoku", `cp -R "$RYOKU_TEST_BASE/." "$HOME/.config/"`)
	stub("ryoku-hub", `for f in .bashrc .bash_profile .zshrc; do echo loader >> "$HOME/$f"; done`)
	stub("xdg-mime", `echo "$@" >> "$HOME/.config/mimeapps.list"`)
	for _, name := range []string{"systemctl", "sudo", "localectl"} {
		stub(name, "exit 0")
	}
	for _, rel := range []string{
		"ryoku/assets/brand/a.svg", "ryoku/assets/wallpapers/a.png",
		"ryoku/apps/npm/npmrc", "ryoku/apps/nvim/ryoku-nvim.desktop",
	} {
		writeTestFile(t, filepath.Join(payload, rel), "shipped")
	}
	system := ryokuSystemBin
	ryokuSystemBin = bin
	t.Cleanup(func() { ryokuSystemBin = system })

	for _, compositor := range wm.AllProviders() {
		t.Run(compositor, func(t *testing.T) {
			install := func(home string) string {
				t.Setenv("HOME", home)
				f := &facts{homeDir: home, username: "someone", userShell: loginShellPath["zsh"], distro: archLinux, kbLayout: "de"}
				p := &plan{compositor: compositor, shell: "zsh", browser: "firefox", fileManager: "nautilus"}
				e := newEngine(f, p, false, "main", payload)
				if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
					t.Fatal(err)
				}
				for _, step := range []func(*engine) error{stepBackup, stepConfigs, stepLoginShell} {
					if err := step(e); err != nil {
						t.Fatal(err)
					}
				}
				return e.restorePath
			}

			empty, home := t.TempDir(), t.TempDir()
			install(empty)
			own := homeFiles(t, empty)
			if len(own) < 100 {
				t.Fatalf("only %d files laid, the shipped config is not all there", len(own))
			}
			for rel := range own {
				own[rel] = "my own " + rel
				writeTestFile(t, filepath.Join(home, rel), own[rel])
			}
			writeTestFile(t, filepath.Join(home, ".config/ryoku/desktop.json"), `{"mine": true}`)
			own[".config/ryoku/desktop.json"] = `{"mine": true}`

			restore := install(home)
			if out, err := exec.Command("bash", restore).CombinedOutput(); err != nil {
				t.Fatalf("restore.sh: %v\n%s", err, out)
			}
			after := homeFiles(t, home)
			for rel, want := range own {
				if after[rel] != want {
					t.Errorf("%s did not come back: add it to backupCopy", rel)
				}
			}
		})
	}
}

// onlyFileTools leaves a test nothing on PATH that could reach the real system.
func onlyFileTools(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range []string{"bash", "sh", "cp", "rm", "mkdir", "mv", "dirname", "date"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return bin
}

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// homeFiles reads every file of a test home but the installer's own state.
func homeFiles(t *testing.T, home string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(home, path)
		if d.IsDir() || strings.HasPrefix(rel, ".local/state/") {
			return nil
		}
		b, err := os.ReadFile(path)
		files[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// What a person makes after the install, and a dotfiles repo behind a link, are
// theirs too.
func TestRestoreLosesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	onlyFileTools(t)
	at := func(rel string) string { return filepath.Join(home, rel) }
	link := func(to, rel string) {
		if err := os.MkdirAll(filepath.Dir(at(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at(rel)); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, at("dots/shared"), "mine")
	writeTestFile(t, at("dots/btop/btop.conf"), "mine")
	link("../shared", "dots/btop/shared")
	link("../btop", "dots/btop/loop")
	link("../dots/btop", ".config/btop")
	writeTestFile(t, at("dots/conf.d/a.fish"), "mine")
	link("../../dots/conf.d", ".config/fish/conf.d")
	writeTestFile(t, at("dots/zshrc"), "mine")
	link("dots/zshrc", ".zshrc")
	writeTestFile(t, at("dots/my.service"), "mine")
	link("../../../../dots/my.service", ".config/systemd/user/default.target.wants/my.service")
	writeTestFile(t, at(".config/gtk-3.0/settings.ini"), "mine")
	writeTestFile(t, at(".config/zsh/sub/a"), "mine")
	if err := os.Chmod(at(".config/zsh/sub"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = filepath.WalkDir(home, func(path string, d fs.DirEntry, _ error) error {
			if d.IsDir() {
				return os.Chmod(path, 0o755)
			}
			return nil
		})
	})
	if err := syscall.Mkfifo(at(".config/zsh/pipe"), 0o600); err != nil {
		t.Fatal(err)
	}

	e := newEngine(&facts{homeDir: home, distro: archLinux}, &plan{}, false, "main", t.TempDir())
	if err := stepBackup(e); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(at(".config/btop/shared")); string(b) != "mine" {
		t.Errorf("a link out of the linked folder broke: %v", err)
	}
	if _, err := os.Readlink(at(".config/systemd/user/default.target.wants/my.service")); err != nil {
		t.Errorf("an enabled unit is no link any more: %v", err)
	}
	for _, rel := range []string{".config/btop/btop.conf", ".config/fish/conf.d/a.fish", ".zshrc", ".config/gtk-3.0/settings.ini"} {
		writeTestFile(t, at(rel), "shipped")
	}
	for _, rel := range []string{"dots/btop/btop.conf", "dots/conf.d/a.fish", "dots/zshrc"} {
		if b, _ := os.ReadFile(at(rel)); string(b) != "mine" {
			t.Errorf("the install wrote through a link into %s", rel)
		}
	}
	writeTestFile(t, at(".config/gtk-3.0/bookmarks"), "made later")

	if out, err := exec.Command("bash", e.restorePath).CombinedOutput(); err != nil {
		t.Fatalf("restore.sh: %v\n%s", err, out)
	}
	for _, rel := range []string{".config/btop/btop.conf", ".config/fish/conf.d/a.fish", ".zshrc", ".config/gtk-3.0/settings.ini", ".config/zsh/sub/a"} {
		if b, err := os.ReadFile(at(rel)); string(b) != "mine" {
			t.Errorf("%s did not come back: %q, %v", rel, b, err)
		}
	}
	for _, rel := range []string{".config/btop", ".config/fish/conf.d", ".zshrc"} {
		if _, err := os.Readlink(at(rel)); err != nil {
			t.Errorf("%s is no link any more: %v", rel, err)
		}
	}
	later, _ := filepath.Glob(filepath.Join(e.backupDir, "replaced-*/.config/gtk-3.0/bookmarks"))
	if len(later) != 1 {
		t.Errorf("a file made after the install is gone: %v", later)
	}
}

func TestBackupTakesOddLinks(t *testing.T) {
	home := t.TempDir()
	at := func(rel string) string { return filepath.Join(home, rel) }
	for _, dir := range []string{"store/zsh", "real/dots/config"} {
		if err := os.MkdirAll(at(dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, at("store/zsh/a"), "mine")
	links := map[string]string{
		"real/dots/config/self": "../../..", "real/dots/config/up": "..", "real/dots/config/dots": at("real/dots"),
		"real/dots/config/zsh": at("store/zsh"), "store/zsh/back": at("real/dots/config/zsh"), "conf": "real/dots/config",
	}
	for rel, to := range links {
		if err := os.Symlink(to, at(rel)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(at("store/zsh"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(at("store/zsh"), 0o755) })
	for _, rel := range []string{"self", "up", "dots", "zsh"} {
		if err := unlinkConfig(at("conf/"+rel), true, nil); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
	for _, rel := range []string{"self", "up", "dots"} {
		if to, _ := os.Readlink(at("conf/" + rel)); to != links["real/dots/config/"+rel] {
			t.Errorf("%s was not left alone", rel)
		}
	}
	if err := os.WriteFile(at("conf/zsh/new"), nil, 0o644); err != nil {
		t.Errorf("the copy of a read-only folder takes no files: %v", err)
	}
	if fi, err := os.Stat(at("conf/zsh")); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("a private folder is open to others: %v, %v", fi.Mode(), err)
	}

	// a run that stopped after the link was taken away and before the copy came
	if err := os.Rename(at("conf/zsh"), at("conf/zsh.ryoku-tmp")); err != nil {
		t.Fatal(err)
	}
	if err := unlinkConfig(at("conf/zsh"), true, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(at("conf/zsh/a")); string(b) != "mine" {
		t.Errorf("the config is missing after a second try: %v", err)
	}
	if left, _ := filepath.Glob(at("conf/*.ryoku-tmp")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestRestoreGivesBackARunitService(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("RYOKU_HOST_INIT", "runit")
	onlyFileTools(t)
	run := filepath.Join(home, ".config/service/waybar/run")
	writeTestFile(t, run, "my own service")
	f := &facts{homeDir: home, distro: voidLinux, softUnits: []string{"waybar.service"}}
	e := newEngine(f, &plan{softOff: true}, false, "main", t.TempDir())
	if err := stepBackup(e); err != nil {
		t.Fatal(err)
	}
	// a second run that resumes skips the backup step
	e.markStepDone("backup")
	f.prevRun = loadState(home)
	e = newEngine(f, &plan{softOff: true, resume: true}, false, "main", t.TempDir())
	if err := stepConflicts(e); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(run)); !os.IsNotExist(err) {
		t.Fatalf("the service still runs: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(home, ".config/service")); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", e.restorePath).CombinedOutput(); err != nil {
		t.Fatalf("restore.sh: %v\n%s", err, out)
	}
	if b, err := os.ReadFile(run); err != nil || string(b) != "my own service" {
		t.Fatalf("the service did not come back: %q, %v", b, err)
	}
}
