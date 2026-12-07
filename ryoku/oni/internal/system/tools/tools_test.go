package tools

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The raw failure text the package logs is noise in test output; tests that
// check it swap in their own writer.
func TestMain(m *testing.M) {
	diagnostics = io.Discard
	os.Exit(m.Run())
}

func toolTestFile(t *testing.T, path, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}

func toolTestWaitFile(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		got, err := os.ReadFile(path)
		if err == nil && string(got) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("launcher output %q, want %q: %v", got, want, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type authorizerFunc func(context.Context, Ask) error

func (f authorizerFunc) Authorize(ctx context.Context, ask Ask) error { return f(ctx, ask) }

// allowAll is a caller whose every approval is granted at once.
var allowAll = Env{Authorizer: authorizerFunc(func(context.Context, Ask) error { return nil })}

func toolTestEnvironment(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	user := filepath.Join(root, "user")
	system := filepath.Join(root, "system")
	t.Setenv("XDG_DATA_HOME", user)
	t.Setenv("XDG_DATA_DIRS", system)
	return user, system
}

func TestToolAppsDiscoveryAndPriority(t *testing.T) {
	user, system := toolTestEnvironment(t)
	toolTestFile(t, filepath.Join(system, "applications", "editor.desktop"), "[Desktop Entry]\nType=Application\nName=System Editor\n", 0644)
	toolTestFile(t, filepath.Join(user, "applications", "editor.desktop"), "[Desktop Entry]\nType=Application\nName=Personal Editor\nComment=Edit files\n", 0644)
	toolTestFile(t, filepath.Join(system, "applications", "hidden.desktop"), "[Desktop Entry]\nType=Application\nName=Hidden System\n", 0644)
	toolTestFile(t, filepath.Join(user, "applications", "hidden.desktop"), "[Desktop Entry]\nHidden=true\n", 0644)
	toolTestFile(t, filepath.Join(user, "applications", "nested", "paint.desktop"), "[Desktop Entry]\nType=Application\nName=Painter\n", 0644)
	toolTestFile(t, filepath.Join(user, "applications", "internal.desktop"), "[Desktop Entry]\nType=Application\nName=Internal\nNoDisplay=true\n", 0644)
	value, err := Execute(context.Background(), []string{"apps", "list"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	apps := value.(toolApps)
	if apps.Truncated || len(apps.Apps) != 2 || apps.Apps[0].ID != "nested-paint.desktop" || apps.Apps[1].Name != "Personal Editor" {
		t.Fatalf("unexpected applications: %+v", apps)
	}
	value, err = Execute(context.Background(), []string{"apps", "find", "EDIT"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	matches := value.(toolApps)
	if len(matches.Apps) != 1 || matches.Apps[0].ID != "editor.desktop" {
		t.Fatalf("unexpected matches: %+v", matches)
	}
	if _, err := Execute(context.Background(), []string{"apps", "open", "hidden.desktop"}, allowAll); err == nil {
		t.Fatal("hidden app was opened")
	}
}

func TestToolAppsSymlinkedProfilesAndMasks(t *testing.T) {
	user, system := toolTestEnvironment(t)
	profile := filepath.Join(t.TempDir(), "profile-apps")
	toolTestFile(t, filepath.Join(profile, "target.desktop"), "[Desktop Entry]\nType=Application\nName=Target\n", 0644)
	toolTestFile(t, filepath.Join(profile, "a", "masked.desktop"), "[Desktop Entry]\nHidden=true\n", 0644)
	toolTestFile(t, filepath.Join(profile, "a-masked.desktop"), "[Desktop Entry]\nType=Application\nName=Should be masked\n", 0644)
	hidden := filepath.Join(t.TempDir(), "hidden")
	toolTestFile(t, hidden, "[Desktop Entry]\nHidden=true\n", 0644)
	toolTestFile(t, filepath.Join(system, "applications", "hidden.desktop"), "[Desktop Entry]\nType=Application\nName=Lower priority\n", 0644)
	for link, target := range map[string]string{
		filepath.Join(user, "applications"):      profile,
		filepath.Join(profile, "alias.desktop"):  filepath.Join(profile, "target.desktop"),
		filepath.Join(profile, "hidden.desktop"): hidden,
		filepath.Join(profile, "loop"):           profile,
	} {
		if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	value, err := Execute(context.Background(), []string{"apps", "list"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	apps := value.(toolApps)
	if apps.Truncated || len(apps.Apps) != 2 {
		t.Fatalf("unexpected applications: %+v", apps)
	}
	app, err := findToolApp(context.Background(), "alias.desktop", nil)
	if err != nil || app.Name != "Target" {
		t.Fatalf("symlinked desktop: %+v, %v", app, err)
	}
	for _, id := range []string{"hidden.desktop", "a-masked.desktop"} {
		if _, err := findToolApp(context.Background(), id, nil); err == nil {
			t.Fatalf("masked app %q was discoverable", id)
		}
	}
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "args")
	t.Setenv("PATH", bin)
	t.Setenv("TOOL_TEST_LOG", log)
	toolTestFile(t, filepath.Join(bin, "gio"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TOOL_TEST_LOG\"\n", 0755)
	if _, err := Execute(context.Background(), []string{"apps", "open", "alias"}, allowAll); err != nil {
		t.Fatal(err)
	}
	toolTestWaitFile(t, log, "launch\n"+filepath.Join(profile, "alias.desktop")+"\n")
}

func TestToolDiskUsageClientWorkingDirectories(t *testing.T) {
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(original) })
	first, second := t.TempDir(), t.TempDir()
	toolTestFile(t, filepath.Join(first, "first"), "one", 0644)
	toolTestFile(t, filepath.Join(second, "second"), "two", 0644)
	var requests [][]string
	for _, dir := range []string{first, second} {
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		args, err := ClientArgs([]string{"system", "disk-usage", "."})
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, args)
	}
	for i, dir := range []string{first, second} {
		value, err := Execute(context.Background(), requests[i], allowAll)
		if err != nil {
			t.Fatal(err)
		}
		result := value.(toolDiskUsageResult)
		if result.Path != dir || len(result.Entries) != 1 || result.Entries[0].Name != []string{"first", "second"}[i] {
			t.Fatalf("client %d: %+v", i, result)
		}
	}
	args, err := ClientArgs([]string{"system", "disk-usage", "--", "-relative"})
	if err != nil || args[3] != filepath.Join(second, "-relative") {
		t.Fatalf("separator path: %v, %v", args, err)
	}
	args, err = ClientArgs([]string{"system", "disk-usage", first})
	if err != nil || args[2] != first {
		t.Fatalf("absolute path: %v, %v", args, err)
	}
	if _, err := ClientArgs([]string{"system", "disk-usage", "bad\x00path"}); err == nil {
		t.Fatal("accepted invalid path")
	}
	if _, err := Execute(context.Background(), []string{"system", "disk-usage", "."}, allowAll); err == nil {
		t.Fatal("daemon accepted a relative path")
	}
}

func TestToolLaunchArgumentsAndValidation(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	appPath := filepath.Join(user, "applications", "editor.desktop")
	toolTestFile(t, appPath, "[Desktop Entry]\nType=Application\nName=Editor\n", 0644)
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "args")
	t.Setenv("PATH", bin)
	t.Setenv("TOOL_TEST_LOG", log)
	toolTestFile(t, filepath.Join(bin, "gio"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TOOL_TEST_LOG\"\n", 0755)
	toolTestFile(t, filepath.Join(bin, "xdg-open"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TOOL_TEST_LOG\"\n", 0755)
	if _, err := Execute(context.Background(), []string{"apps", "open", "editor"}, allowAll); err != nil {
		t.Fatal(err)
	}
	toolTestWaitFile(t, log, "launch\n"+appPath+"\n")
	for _, id := range []string{"../editor", "-option", "editor;touch-pwned", "editor/path"} {
		if _, err := Execute(context.Background(), []string{"apps", "open", id}, allowAll); err == nil {
			t.Fatalf("accepted app ID %q", id)
		}
	}
	url := "https://example.org/a?q=one;touch-pwned"
	log = filepath.Join(t.TempDir(), "browser-args")
	t.Setenv("TOOL_TEST_LOG", log)
	if _, err := Execute(context.Background(), []string{"browser", "open", url}, allowAll); err != nil {
		t.Fatal(err)
	}
	toolTestWaitFile(t, log, url+"\n")
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "https://user@example.org/", "https://example.org/\nnext", "https:///missing"} {
		if _, err := Execute(context.Background(), []string{"browser", "open", bad}, allowAll); err == nil {
			t.Fatalf("accepted URL %q", bad)
		}
	}
}

func TestToolLaunchSurvivesCancellation(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "finished")
	t.Setenv("PATH", bin)
	t.Setenv("TOOL_TEST_LOG", log)
	toolTestFile(t, filepath.Join(bin, "xdg-open"), "#!/bin/sh\n/bin/sleep 0.1\nprintf done > \"$TOOL_TEST_LOG\"\n", 0755)
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := Execute(ctx, []string{"browser", "open", "https://example.org/"}, allowAll); err != nil {
		t.Fatal(err)
	}
	cancel()
	toolTestWaitFile(t, log, "done")
}

func TestToolMemoryAndErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "meminfo")
	toolTestFile(t, file, "MemTotal: 1000 kB\nMemAvailable: 600 kB\n", 0644)
	value, err := toolMemory(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	memory := value.(map[string]any)
	if memory["total_bytes"] != uint64(1024000) || memory["available_bytes"] != uint64(614400) {
		t.Fatalf("memory: %#v", memory)
	}
	toolTestFile(t, file, "MemTotal: 1 kB\n", 0644)
	if _, err := toolMemory(context.Background(), file); err == nil {
		t.Fatal("accepted incomplete memory data")
	}
	if _, err := Execute(context.Background(), []string{"system", "arbitrary"}, allowAll); err == nil {
		t.Fatal("accepted unsupported operation")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Execute(ctx, []string{"desktop", "status"}, allowAll); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestToolDiskAndDesktopStatus(t *testing.T) {
	dir := t.TempDir()
	value, err := toolDisk(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	disk := value.(map[string]any)
	if disk["path"] != dir || disk["total_bytes"].(uint64) == 0 {
		t.Fatalf("disk: %#v", disk)
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "TestDesktop")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("DISPLAY", "")
	value, err = Execute(context.Background(), []string{"desktop", "status"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	status := value.(map[string]any)
	if status["desktop"] != "TestDesktop" || status["session_type"] != "wayland" || status["wayland"] != true || status["x11"] != false {
		t.Fatalf("desktop: %#v", status)
	}
}

func TestToolBrowserSelection(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	appPath := filepath.Join(user, "applications", "firefox.desktop")
	toolTestFile(t, appPath, "[Desktop Entry]\nType=Application\nName=Firefox\n", 0644)
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "browser-args")
	t.Setenv("PATH", bin)
	t.Setenv("TOOL_TEST_LOG", log)
	toolTestFile(t, filepath.Join(bin, "gio"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TOOL_TEST_LOG\"\n", 0755)
	url := "https://www.youtube.com/"
	_, err := Execute(context.Background(), []string{"browser", "open", "--browser", "firefox", url}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	toolTestWaitFile(t, log, "launch\n"+appPath+"\n"+url+"\n")
	if _, err := Execute(context.Background(), []string{"browser", "open", "--browser", "../firefox", url}, allowAll); err == nil {
		t.Fatal("accepted unsafe browser ID")
	}
	if _, err := Execute(context.Background(), []string{"browser", "open", "--browser", "missing", url}, allowAll); err == nil {
		t.Fatal("accepted missing browser")
	}
}

func TestToolDiskUsage(t *testing.T) {
	root := t.TempDir()
	toolTestFile(t, filepath.Join(root, "large", "one"), "123456", 0644)
	toolTestFile(t, filepath.Join(root, "large", "nested", "two"), "1234", 0644)
	toolTestFile(t, filepath.Join(root, "small"), "abc", 0644)
	if err := os.Symlink(filepath.Join(root, "large"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	value, err := Execute(context.Background(), []string{"system", "disk-usage", "--", root}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(toolDiskUsageResult)
	if result.Partial || result.Truncated || len(result.Entries) != 2 || result.Entries[0].Name != "large" || result.Entries[0].Bytes != 10 || result.Entries[1].Name != "small" || result.Entries[1].Bytes != 3 {
		t.Fatalf("disk usage: %+v", result)
	}
	if _, err := Execute(context.Background(), []string{"system", "disk-usage", root}, allowAll); err != nil {
		t.Fatalf("plain path: %v", err)
	}
	if _, err := Execute(context.Background(), []string{"system", "disk-usage", "-unsafe"}, allowAll); err == nil {
		t.Fatal("accepted leading-dash path without separator")
	}
	if _, err := toolDiskUsage(context.Background(), filepath.Join(root, "link"), nil); err == nil {
		t.Fatal("followed symlink root")
	}
}

func TestToolDiskUsageExcludesNestedSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	toolTestFile(t, filepath.Join(root, "dir", "nested", "file"), "abc", 0644)
	toolTestFile(t, filepath.Join(outside, "file"), "outside contents", 0644)
	if err := os.Symlink(outside, filepath.Join(root, "dir", "nested", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "dir"), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(context.Background(), []string{"system", "disk-usage", "--", filepath.Join(root, "alias", "nested")}, allowAll); err == nil {
		t.Fatal("accepted symlink in root path")
	}
	value, err := Execute(context.Background(), []string{"system", "disk-usage", "--", root}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(toolDiskUsageResult)
	if result.Partial || len(result.Entries) != 1 || result.Entries[0].Name != "dir" || result.Entries[0].Bytes != 3 {
		t.Fatalf("nested symlink included: %+v", result)
	}
}

func TestToolDiskUsageConcurrentDirectoryReplacement(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	target := filepath.Join(root, "item")
	parked := filepath.Join(base, "parked")
	outside := filepath.Join(base, "outside")
	toolTestFile(t, filepath.Join(target, "file"), "x", 0644)
	toolTestFile(t, filepath.Join(outside, "file"), "outside contents must not be counted", 0644)
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		for {
			select {
			case <-stop:
				done <- nil
				return
			default:
			}
			if err := os.Rename(target, parked); err != nil {
				done <- err
				return
			}
			if err := os.Symlink(outside, target); err != nil {
				done <- err
				return
			}
			if err := os.Remove(target); err != nil {
				done <- err
				return
			}
			if err := os.Rename(parked, target); err != nil {
				done <- err
				return
			}
		}
	}()
	defer func() {
		close(stop)
		if err := <-done; err != nil {
			t.Errorf("replace directory: %v", err)
		}
	}()
	for range 100 {
		value, err := Execute(context.Background(), []string{"system", "disk-usage", "--", root}, allowAll)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range value.(toolDiskUsageResult).Entries {
			if entry.Bytes > 1 {
				t.Fatalf("followed replaced directory: %+v", entry)
			}
		}
	}
}
