package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func packedCategoryFixture(t *testing.T, id string) (*shellFixture, string) {
	t.Helper()
	f := newShellFixture(t)
	entry := f.addCatalogueItem("barstyles", id, testShellManifest(), defaultShellFiles(), nil)
	if err := installProduct(context.Background(), f.cache(), "barstyles", entry); err != nil {
		t.Fatal(err)
	}
	old, _, _ := productDestination("barstyles", id)
	f.entries["barstyles"] = nil
	f.writeRegistry("barstyles")
	f.addCatalogueItem("subshells", id, testShellManifest(), defaultShellFiles(), func(entry *ProductEntry) {
		entry.DownloadPaused = true
	})
	f.writeConfig("shell.json", map[string]any{"barStyle": id, "subshell": "python", "unrelated": "keep"})
	return f, old
}

func TestPackedBarCategoryMigrationPreservesSelections(t *testing.T) {
	for _, id := range []string{"iris", "nomarchy"} {
		t.Run(id, func(t *testing.T) {
			f, old := packedCategoryFixture(t, id)
			if err := migrateLegacyShellProducts(context.Background(), f.cache()); err != nil {
				t.Fatal(err)
			}
			current, err := readReceipt("subshells", id)
			if err != nil || current.Shell == nil {
				t.Fatalf("new subshell receipt: %#v, %v", current, err)
			}
			if _, err := os.Lstat(old); !os.IsNotExist(err) {
				t.Fatalf("old packed destination survived: %v", err)
			}
			if _, err := os.Lstat(receiptPath("barstyles", id)); !os.IsNotExist(err) {
				t.Fatalf("old receipt survived: %v", err)
			}
			state := f.readConfig("shell.json")
			if state["barStyle"] != id || state["subshell"] != "python" || state["unrelated"] != "keep" {
				t.Fatalf("migration changed independent settings: %#v", state)
			}
			if err := migrateLegacyShellProducts(context.Background(), f.cache()); err != nil {
				t.Fatalf("migration is not idempotent: %v", err)
			}
		})
	}
}

func TestPackedCategoryMigrationPreservesModifiedSource(t *testing.T) {
	f, old := packedCategoryFixture(t, "iris")
	file := filepath.Join(old, shellBundleName)
	handle, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = handle.WriteString("local change")
	_ = handle.Close()
	if err := migrateLegacyShellProducts(context.Background(), f.cache()); err == nil {
		t.Fatal("modified packed source was accepted")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("modified payload was removed: %v", err)
	}
	if _, err := os.Stat(receiptPath("subshells", "iris")); !os.IsNotExist(err) {
		t.Fatalf("new receipt appeared despite modified source: %v", err)
	}
}

func TestPackedCategoryMigrationRefusesUnownedContent(t *testing.T) {
	for _, kind := range []string{"file", "empty-directory", "directory", "symlink", "dangling-symlink"} {
		t.Run(kind, func(t *testing.T) {
			f, old := packedCategoryFixture(t, "iris")
			extra := filepath.Join(old, "user-settings.json")
			outside := filepath.Join(f.home, "user-data")
			writeShellTestFile(t, outside, "keep outside\n", 0o600)
			switch kind {
			case "file":
				writeShellTestFile(t, extra, `{"keep":true}`, 0o600)
			case "empty-directory", "directory":
				if err := os.Mkdir(extra, 0o700); err != nil {
					t.Fatal(err)
				}
				if kind == "directory" {
					writeShellTestFile(t, filepath.Join(extra, "settings"), "keep nested\n", 0o600)
				}
			case "symlink", "dangling-symlink":
				target := outside
				if kind == "dangling-symlink" {
					target += "-missing"
				}
				if err := os.Symlink(target, extra); err != nil {
					t.Fatal(err)
				}
			}
			f.writeConfig("launcher.json", map[string]any{"variant": "user-launcher"})
			beforeReceipt, err := os.ReadFile(receiptPath("barstyles", "iris"))
			if err != nil {
				t.Fatal(err)
			}
			beforeShell, beforeLauncher := f.readConfig("shell.json"), f.readConfig("launcher.json")
			beforeBundle, err := os.ReadFile(filepath.Join(old, shellBundleName))
			if err != nil {
				t.Fatal(err)
			}

			if err := migrateLegacyShellProducts(context.Background(), f.cache()); err == nil {
				t.Error("migration accepted unowned content")
			}
			if _, err := os.Lstat(extra); err != nil {
				t.Errorf("unowned %s was lost: %v", kind, err)
			}
			if kind == "file" {
				if data, err := os.ReadFile(extra); err != nil || string(data) != `{"keep":true}` {
					t.Errorf("unowned file changed: %s, %v", data, err)
				}
			}
			if kind == "directory" {
				if data, err := os.ReadFile(filepath.Join(extra, "settings")); err != nil || string(data) != "keep nested\n" {
					t.Errorf("nested user data changed: %s, %v", data, err)
				}
			}
			if kind == "symlink" || kind == "dangling-symlink" {
				if target, err := os.Readlink(extra); err != nil || target != outside && target != outside+"-missing" {
					t.Errorf("unowned symlink changed: %q, %v", target, err)
				}
			}
			if data, err := os.ReadFile(outside); err != nil || string(data) != "keep outside\n" {
				t.Errorf("outside user data changed: %s, %v", data, err)
			}
			if data, err := os.ReadFile(receiptPath("barstyles", "iris")); err != nil || !bytes.Equal(data, beforeReceipt) {
				t.Errorf("old receipt changed: %v", err)
			}
			if data, err := os.ReadFile(filepath.Join(old, shellBundleName)); err != nil || !bytes.Equal(data, beforeBundle) {
				t.Errorf("old bundle changed: %v", err)
			}
			newDestination, _, err := productDestination("subshells", "iris")
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{receiptPath("subshells", "iris"), newDestination} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Errorf("new install appeared despite refusal at %s: %v", path, err)
				}
			}
			if !reflect.DeepEqual(f.readConfig("shell.json"), beforeShell) || !reflect.DeepEqual(f.readConfig("launcher.json"), beforeLauncher) {
				t.Error("refused migration changed selections")
			}
		})
	}
}

func TestPackedCategoryMigrationRefusesSymlinkRoot(t *testing.T) {
	f, old := packedCategoryFixture(t, "iris")
	moved := filepath.Join(f.home, "user-directory")
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, old); err != nil {
		t.Fatal(err)
	}
	before := f.readConfig("shell.json")
	if err := migrateLegacyShellProducts(context.Background(), f.cache()); err == nil {
		t.Error("migration accepted a symlink root")
	}
	if target, err := os.Readlink(old); err != nil || target != moved {
		t.Errorf("symlink root changed: %q, %v", target, err)
	}
	if _, err := os.Stat(filepath.Join(moved, shellBundleName)); err != nil {
		t.Errorf("symlink target changed: %v", err)
	}
	if productInstalled("subshells", "iris") || !reflect.DeepEqual(f.readConfig("shell.json"), before) {
		t.Error("symlink-root refusal changed the install or selection")
	}
}

func TestPackedCategoryMigrationPreservesContentAddedDuringInstall(t *testing.T) {
	f, old := packedCategoryFixture(t, "iris")
	extra := filepath.Join(old, "user-settings.json")
	previous := productTransactionCheckpoint
	t.Cleanup(func() { productTransactionCheckpoint = previous })
	productTransactionCheckpoint = func(phase string) error {
		if phase == "ready" {
			return os.WriteFile(extra, []byte(`{"keep":true}`), 0o600)
		}
		return nil
	}
	if err := migrateLegacyShellProducts(context.Background(), f.cache()); err == nil {
		t.Error("migration did not report changed source content")
	}
	if data, err := os.ReadFile(extra); err != nil || string(data) != `{"keep":true}` {
		t.Fatalf("concurrently added user file was lost: %s, %v", data, err)
	}
	if _, err := readReceipt("barstyles", "iris"); err != nil {
		t.Fatalf("old receipt lost after source changed: %v", err)
	}
}
