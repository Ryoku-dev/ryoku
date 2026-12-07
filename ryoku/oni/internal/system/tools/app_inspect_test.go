package tools

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestInspectAppInterfacesFindsExecutableCompanions(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	toolTestFile(t, filepath.Join(user, "applications", "music.desktop"), "[Desktop Entry]\nType=Application\nName=Music\nExec=music --private-argument\n", 0644)
	first, second := t.TempDir(), t.TempDir()
	t.Setenv("PATH", first+string(os.PathListSeparator)+second)
	for _, name := range []string{"music", "music-cli", "music-diagnostics", "music-unexecutable", "musical"} {
		mode := os.FileMode(0755)
		if name == "music-unexecutable" {
			mode = 0644
		}
		toolTestFile(t, filepath.Join(first, name), "never execute", mode)
	}
	toolTestFile(t, filepath.Join(second, "music-cli"), "duplicate", 0755)
	value, err := Execute(context.Background(), []string{"apps", "inspect", "music"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	got := value.(appInterfaces)
	if got.ID != "music.desktop" || got.Name != "Music" || got.Launcher != "music" || got.Truncated || !reflect.DeepEqual(got.Commands, []string{"music", "music-cli", "music-diagnostics"}) {
		t.Fatalf("unexpected interfaces: %+v", got)
	}
}

func TestInspectAppInterfacesFindsReverseDomainCompanion(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	toolTestFile(t, filepath.Join(user, "applications", "org.example.Music.desktop"), "[Desktop Entry]\nType=Application\nName=Music\nExec=env EXTRA=1 music\n", 0644)
	toolTestFile(t, filepath.Join(dir, "music-cli"), "never execute", 0755)
	got, err := inspectAppInterfaces(context.Background(), "org.example.Music", nil)
	if err != nil || !reflect.DeepEqual(got.Commands, []string{"music-cli"}) {
		t.Fatalf("reverse-domain companion: %+v, %v", got, err)
	}
}

func TestInspectAppInterfacesRejectsUnknownAndCancelled(t *testing.T) {
	user, _ := toolTestEnvironment(t)
	toolTestFile(t, filepath.Join(user, "applications", "paint.desktop"), "[Desktop Entry]\nType=Application\nName=Paint\nExec=paint\n", 0644)
	if _, err := inspectAppInterfaces(context.Background(), "../paint", nil); err == nil {
		t.Fatal("accepted a path instead of a desktop ID")
	}
	if _, err := inspectAppInterfaces(context.Background(), "missing", nil); err == nil {
		t.Fatal("accepted an unknown application")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := inspectAppInterfaces(ctx, "paint", nil); err == nil {
		t.Fatal("ignored cancellation")
	}
}
