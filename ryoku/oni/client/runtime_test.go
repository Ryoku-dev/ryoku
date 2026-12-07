package client

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"ryoku/oni/wire"
)

func TestRuntimeDirCreatesPrivateDirectory(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	dir, err := RuntimeDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(base, "onid") {
		t.Fatalf("got %s", dir)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("directory %v, %v", info, err)
	}
	path, err := SocketPath(wire.SideAdmin)
	if err != nil || path != filepath.Join(base, "onid", "control.sock") {
		t.Fatalf("admin socket %q, %v", path, err)
	}
}

func TestRuntimeDirFallsBackToTempDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("TMPDIR", tmp)
	dir, err := RuntimeDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(tmp, fmt.Sprintf("onid-%d", os.Getuid())); dir != want {
		t.Fatalf("got %s, want %s", dir, want)
	}
}

func TestRuntimeDirRefusesUnsafeDirectories(t *testing.T) {
	cases := map[string]func(t *testing.T, path string){
		"open mode": func(t *testing.T, path string) {
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"symlink to a private directory": func(t *testing.T, path string) {
			target := filepath.Join(filepath.Dir(path), "elsewhere")
			if err := os.Mkdir(target, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		},
		"regular file": func(t *testing.T, path string) {
			if err := os.WriteFile(path, nil, 0o700); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			t.Setenv("XDG_RUNTIME_DIR", base)
			setup(t, filepath.Join(base, "onid"))
			if dir, err := RuntimeDir(); err == nil {
				t.Fatalf("accepted %s", dir)
			}
			if _, err := Dial(t.Context(), wire.SideAgent); err == nil {
				t.Fatal("Dial accepted the directory")
			}
		})
	}
}
