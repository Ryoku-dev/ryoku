package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func oniHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local/state"))
	return home
}

func writeOniFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func checkOniFile(t *testing.T, path, want string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != want {
		t.Fatalf("%s: got %q, %v, want %q", path, b, err, want)
	}
}

func checkOniResult(t *testing.T, checkOnly bool, status recStatus) {
	t.Helper()
	if result := reconcileRetiredOni(checkOnly); result.status != status {
		t.Fatalf("checkOnly=%v: got %+v, want %v", checkOnly, result, status)
	}
}

func TestRetiredOniAfterHyakki(t *testing.T) {
	home := oniHome(t)
	const launcher = `[Desktop Entry]
Type=Application
Name=Oni
Comment=Connect your harnesses, models and keys to the desktop
Exec=ryoni-app
Icon=dev.ryoku.oni
Terminal=false
StartupWMClass=dev.ryoku.oni
Categories=Utility;
Keywords=assistant;harness;keys;variables;logins;models;
`
	data := filepath.Join(home, ".local/share")
	old := filepath.Join(data, "applications/dev.ryoku.oni.desktop")
	writeOniFile(t, retiredHyakkiMarker(), "")
	writeOniFile(t, old, launcher)
	keep := []string{
		".local/bin/onid", ".local/bin/ryoku-ryoni-engine", ".local/share/applications/ryoku-ryoni.desktop",
		".local/share/ryoni/app/.installed", ".config/ryoku/oni/settings.json", ".local/state/ryoku/oni/history",
		".local/state/ryoku/ryoni-engine/workspace.json", ".config/systemd/user/ryoni-runtime.service",
	}
	for _, rel := range keep {
		writeOniFile(t, filepath.Join(home, rel), "keep")
	}
	link := filepath.Join(home, ".local/bin/ryoni")
	if err := os.Symlink("../share/ryoni/app/bin/ryoku-ryoni", link); err != nil {
		t.Fatal(err)
	}
	checkOniResult(t, true, recWouldFix)
	checkOniFile(t, old, launcher)
	if _, err := os.Stat(filepath.Join(data, "ryoku/retired")); !os.IsNotExist(err) {
		t.Fatal("preview created an archive")
	}
	checkOniResult(t, false, recFixed)
	checkOniResult(t, false, recOK)
	files, err := filepath.Glob(filepath.Join(data, "ryoku/retired/oni-*/dev.ryoku.oni.desktop"))
	if err != nil || len(files) != 1 {
		t.Fatalf("archive %v, %v", files, err)
	}
	checkOniFile(t, files[0], launcher)
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatal("old launcher still present")
	}
	if _, err := os.Readlink(link); err != nil {
		t.Fatal(err)
	}
	for _, rel := range keep {
		checkOniFile(t, filepath.Join(home, rel), "keep")
	}
}

func oniLayer(t *testing.T, path, layer, id, current, previous string, absent bool) {
	t.Helper()
	r := oniReceipt{Harness: id, File: oniDigest([]byte(current)), Part: oniDigest([]byte("oni")), Absent: absent}
	if !absent {
		r.Backup = oniDigest([]byte(previous))
		writeOniFile(t, path+layer+"backup", previous)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	writeOniFile(t, path+layer+"receipt", string(b))
}

func TestRetiredOniRestoresBothClaudeLayers(t *testing.T) {
	for _, hookFirst := range []bool{true, false} {
		home := oniHome(t)
		path := filepath.Join(home, ".claude/settings.json")
		first, second, id1, id2 := ".oni-hook-", ".oni-", "", "claude"
		if !hookFirst {
			first, second, id1, id2 = second, first, id2, id1
		}
		writeOniFile(t, path, "both")
		oniLayer(t, path, first, id1, "one", "original", false)
		oniLayer(t, path, second, id2, "both", "one", false)
		checkOniResult(t, true, recWouldFix)
		checkOniFile(t, path, "both")
		checkOniResult(t, false, recFixed)
		checkOniFile(t, path, "original")
		checkOniResult(t, false, recOK)
	}
}

func TestRetiredOniArchivesOnlyReceiptedClientFiles(t *testing.T) {
	home := oniHome(t)
	models := filepath.Join(home, ".omp/agent/models.yml")
	hook := filepath.Join(home, ".omp/agent/extensions/ryoku-oni.ts")
	skill := filepath.Join(home, ".omp/agent/skills/ryoku-oni/SKILL.md")
	writeOniFile(t, models, "gate")
	oniLayer(t, models, ".oni-", "omp", "gate", "", true)
	writeOniFile(t, hook, "hook")
	writeOniFile(t, hook+".ryoku-receipt", oniDigest([]byte("hook"))+"\ndir /unused\n")
	writeOniFile(t, skill, "mine")
	checkOniResult(t, false, recFixed)
	for _, name := range []string{models, models + ".oni-receipt", hook, hook + ".ryoku-receipt"} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Errorf("%s still exists", name)
		}
	}
	checkOniFile(t, skill, "mine")
	checkOniResult(t, false, recOK)
}

func TestRetiredOniProtectsEditsAndLinks(t *testing.T) {
	for _, changed := range []string{"config", "backup", "receipt", "link", "directory"} {
		t.Run(changed, func(t *testing.T) {
			home := oniHome(t)
			dir := filepath.Join(home, ".pi/agent")
			if changed == "directory" {
				if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(t.TempDir(), dir); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, "models.json")
			oniLayer(t, path, ".oni-", "pi", "wired", "before", false)
			want := "wired"
			if changed == "config" {
				want = "customized"
			}
			if changed == "link" {
				writeOniFile(t, filepath.Join(home, "mine"), want)
				if err := os.Symlink(filepath.Join(home, "mine"), path); err != nil {
					t.Fatal(err)
				}
			} else {
				writeOniFile(t, path, want)
			}
			if changed == "backup" || changed == "receipt" {
				writeOniFile(t, path+".oni-"+changed, "modified")
			}
			checkOniResult(t, true, recWarn)
			checkOniResult(t, false, recWarn)
			checkOniFile(t, path, want)
		})
	}
}

func TestRetiredOniRefusesUnknownInstaller(t *testing.T) {
	home := oniHome(t)
	prefix := filepath.Join(home, ".local")
	script := filepath.Join(prefix, "share/ryoni/lifecycle.py")
	writeOniFile(t, script, "changed")
	writeOniFile(t, filepath.Join(prefix, "share/ryoni/install-receipt.json"), `{"version":1,"prefix":"`+prefix+`"}`)
	checkOniResult(t, false, recWarn)
	checkOniFile(t, script, "changed")
	for _, rel := range []string{"bin/ryoku-ryoni", "share/ryoni/app/bin/ryoni", "share/ryoni/desktop/../app/.installed", "share/ryoni/omp/omp"} {
		if oniInstallPath(prefix, prefix+"/"+rel) {
			t.Fatalf("unexpected old installer ownership of %s", rel)
		}
	}
}
