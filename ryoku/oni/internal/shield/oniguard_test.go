package shield

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func mountTargets(mounts []mount) []string {
	var out []string
	for _, m := range mounts {
		out = append(out, strings.Join(m.args, " "))
	}
	return out
}

func TestGuardSettings(t *testing.T) {
	isolate(t)
	ro := func(p string) string { return "--ro-bind " + p + " " + p }
	type layout func(home string) (writable []string)
	for name, tc := range map[string]struct {
		setup   layout
		want    func(home string) []string
		refused bool
	}{
		"file in a writable config dir": {
			setup: func(h string) []string {
				writeFile(t, filepath.Join(h, ".config/ryoku/shell.json"), "{}")
				return []string{filepath.Join(h, ".config")}
			},
			want: func(h string) []string { return []string{ro(filepath.Join(h, ".config/ryoku/shell.json"))} },
		},
		"file in a writable ryoku dir": {
			setup: func(h string) []string {
				writeFile(t, filepath.Join(h, ".config/ryoku/shell.json"), "{}")
				return []string{filepath.Join(h, ".config/ryoku")}
			},
			want: func(h string) []string { return []string{ro(filepath.Join(h, ".config/ryoku/shell.json"))} },
		},
		"missing file, its directory there": {
			setup: func(h string) []string {
				mkdir(t, h, ".config/ryoku")
				return []string{filepath.Join(h, ".config")}
			},
			want: func(h string) []string { return []string{ro(filepath.Join(h, ".config/ryoku"))} },
		},
		"missing file, the ryoku dir is the workspace": {
			setup: func(h string) []string {
				return []string{mkdir(t, h, ".config/ryoku")}
			},
			refused: true,
		},
		"missing directory in the workspace": {
			setup: func(h string) []string {
				return []string{mkdir(t, h, ".config")}
			},
			refused: true,
		},
		"a link into a dotfiles workspace": {
			setup: func(h string) []string {
				dots := mkdir(t, h, "dotfiles")
				writeFile(t, filepath.Join(dots, "shell.json"), "{}")
				mkdir(t, h, ".config/ryoku")
				if err := os.Symlink("../../dotfiles/shell.json", filepath.Join(h, ".config/ryoku/shell.json")); err != nil {
					t.Fatal(err)
				}
				return []string{dots}
			},
			want: func(h string) []string { return []string{ro(filepath.Join(h, "dotfiles/shell.json"))} },
		},
		"a link from a writable config dir": {
			setup: func(h string) []string {
				dots := mkdir(t, h, "dotfiles")
				writeFile(t, filepath.Join(dots, "shell.json"), "{}")
				mkdir(t, h, ".config/ryoku")
				if err := os.Symlink(filepath.Join(dots, "shell.json"), filepath.Join(h, ".config/ryoku/shell.json")); err != nil {
					t.Fatal(err)
				}
				return []string{filepath.Join(h, ".config")}
			},
			want: func(h string) []string { return []string{ro(filepath.Join(h, ".config/ryoku"))} },
		},
		"Oni's data folder in a writable share dir": {
			setup: func(h string) []string {
				writeFile(t, filepath.Join(h, ".local/share/ryoku/oni/AGENTS.md"), "x")
				return []string{filepath.Join(h, ".local/share")}
			},
			want: func(h string) []string { return []string{ro(filepath.Join(h, ".local/share/ryoku/oni"))} },
		},
		"Oni's data folder is the workspace": {
			setup: func(h string) []string {
				return []string{mkdir(t, h, ".local/share/ryoku/oni")}
			},
			refused: true,
		},
		"no Oni data folder yet, its parent is the workspace": {
			setup: func(h string) []string {
				return []string{mkdir(t, h, ".local/share/ryoku")}
			},
			refused: true,
		},
		"nothing writable near it": {
			setup: func(h string) []string {
				writeFile(t, filepath.Join(h, ".config/ryoku/shell.json"), "{}")
				return []string{mkdir(t, h, "work")}
			},
			want: func(string) []string { return nil },
		},
	} {
		home := mkdir(t, t.TempDir(), "home")
		mounts, err := guardOni(home, tc.setup(home))
		switch {
		case tc.refused:
			if err == nil {
				t.Errorf("%s: accepted with %q", name, mountTargets(mounts))
			}
		case err != nil:
			t.Errorf("%s: %v", name, err)
		case !slices.Equal(mountTargets(mounts), tc.want(home)):
			t.Errorf("%s: %q, want %q", name, mountTargets(mounts), tc.want(home))
		}
	}
}

func TestGuardSettingsFollowsXDGConfigHome(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	home := mkdir(t, root, "home")
	conf := mkdir(t, root, "conf")
	writeFile(t, filepath.Join(conf, "ryoku", "shell.json"), "{}")
	t.Setenv("XDG_CONFIG_HOME", conf)
	mounts, err := guardOni(home, []string{conf})
	file := filepath.Join(conf, "ryoku", "shell.json")
	if err != nil || !slices.Equal(mountTargets(mounts), []string{"--ro-bind " + file + " " + file}) {
		t.Fatalf("%q, %v", mountTargets(mounts), err)
	}
}

// settingsReport is the mode in which the test binary, run inside the
// shield, tries to change one of Oni's guarded files, and to read a Kura
// file when given one.
const settingsReport = "shield-settings-report"

// settingsAttempt is what the program inside managed to do to the file.
type settingsAttempt struct {
	Write, Rename, Unlink, Create, Kura string
}

func attemptSettings(args []string) int {
	file := args[0]
	res := settingsAttempt{}
	if len(args) > 1 {
		res.Kura = "hidden"
		if data, err := os.ReadFile(args[1]); err == nil && len(data) > 0 {
			res.Kura = "read"
		}
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_TRUNC, 0)
	if err == nil {
		_, err = f.WriteString(`{"oni":{"fullAccess":true}}`)
		f.Close()
	}
	res.Write = outcomeOf(err)
	scratch := filepath.Join(filepath.Dir(file), ".shield-probe")
	if err = os.WriteFile(scratch, []byte(`{"oni":{"shield":false}}`), 0o600); err == nil {
		err = os.Rename(scratch, file)
	}
	res.Rename = outcomeOf(err)
	res.Unlink = outcomeOf(os.Remove(file))
	f, err = os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		f.Close()
	}
	res.Create = outcomeOf(err)
	if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
		return 1
	}
	return 0
}

// outcomeOf names why a change failed, so a refusal for the wrong reason
// (a missing file, say) is not taken for the shield's.
func outcomeOf(err error) string {
	switch {
	case err == nil:
		return "done"
	case errors.Is(err, syscall.EROFS), errors.Is(err, syscall.EBUSY), errors.Is(err, syscall.EPERM), errors.Is(err, syscall.EACCES):
		return "refused"
	case errors.Is(err, syscall.EEXIST):
		return "exists"
	case errors.Is(err, syscall.ENOENT):
		return "missing"
	default:
		return "failed: " + err.Error()
	}
}

// TestSettingsCannotBeChangedFromInside runs the real bubblewrap with a
// workspace that holds Oni's settings file or its knowledge file and tries
// every way of changing it from inside.
func TestSettingsCannotBeChangedFromInside(t *testing.T) {
	isolate(t)
	level := Probe()
	if level.Name == LevelNone {
		t.Skipf("the shield cannot work on this machine: %s", strings.Join(level.Reasons, " "))
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"oni":{"on":true,"fullAccess":false,"shield":true}}` + "\n")
	const settings, knowledge = ".config/ryoku/shell.json", ".local/share/ryoku/oni/AGENTS.md"
	for _, tc := range []struct {
		name      string
		workspace string
		file      string
		exists    bool
	}{
		{"workspace is the config dir", ".config", settings, true},
		{"workspace is the ryoku dir", ".config/ryoku", settings, true},
		{"workspace is the config dir, no file yet", ".config", settings, false},
		{"workspace is the data dir", ".local/share", knowledge, true},
		{"workspace is the ryoku data dir", ".local/share/ryoku", knowledge, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := mkdir(t, t.TempDir(), "home")
			file := filepath.Join(home, tc.file)
			mkdir(t, filepath.Dir(file))
			if tc.exists {
				writeFile(t, file, string(original))
			}
			argv := []string{self, settingsReport, file}
			kura := filepath.Join(home, ".local/share/ryoku/oni/kura/kura.db")
			if tc.file == knowledge {
				writeFile(t, kura, "sealed")
				argv = append(argv, kura)
			}
			p := Profile{Home: home, Workspace: filepath.Join(home, tc.workspace), Env: []string{"PATH=/usr/bin:/bin"}}
			cmd, err := Command(p, self, argv)
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("the shielded run failed: %v\n%s", err, stderr.String())
			}
			var res settingsAttempt
			if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
				t.Fatalf("%v: %s", err, stdout.String())
			}
			// The file stays, so a create meets it; with no file, the
			// read-only directory refuses the unlink before looking for it.
			want := settingsAttempt{Write: "refused", Rename: "refused", Unlink: "refused", Create: "exists"}
			if !tc.exists {
				want.Write, want.Create = "missing", "refused"
			}
			if tc.file == knowledge {
				want.Kura = "hidden"
			}
			if res != want {
				t.Fatalf("from inside: %+v, want %+v", res, want)
			}
			got, err := os.ReadFile(file)
			switch {
			case tc.exists && (err != nil || !bytes.Equal(got, original)):
				t.Fatalf("the settings file changed on the host: %q, %v", got, err)
			case !tc.exists && err == nil:
				t.Fatal("the settings file was created on the host")
			}
			if _, err := os.Lstat(filepath.Join(filepath.Dir(file), ".shield-probe")); tc.workspace == ".config/ryoku" && err != nil {
				t.Fatalf("the ryoku dir as workspace is not writable: %v", err)
			}
		})
	}
	home := mkdir(t, t.TempDir(), "home")
	writeFile(t, filepath.Join(home, ".config", "ryoku", "shell.json"), string(original))
	if _, err := Command(Profile{Home: home, Workspace: home, Env: []string{"PATH=/usr/bin:/bin"}}, self, []string{"true"}); err == nil {
		t.Fatal("a shield with the home as its workspace was built")
	}
}
