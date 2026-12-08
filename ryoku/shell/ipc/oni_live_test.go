package main

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestOniLiveFocusedContext(t *testing.T) {
	if os.Getenv("RYOKU_LIVE_DBUS") != "oni-context-fixture" {
		t.Skip("requires the explicit Oni text-field fixture")
	}
	useLiveSession(t)
	fixturePID, err := strconv.Atoi(os.Getenv("RYOKU_ONI_FIXTURE_PID"))
	if err != nil || fixturePID <= 0 {
		t.Fatal("fixture PID is required")
	}
	client := wm.Open()
	state, err := client.State()
	client.Close()
	if err != nil {
		t.Fatal("cannot check focused fixture")
	}
	fixtureFocused := false
	fixtureWindow := os.Getenv("RYOKU_ONI_FIXTURE_WINDOW")
	for _, window := range state.Windows {
		if window.FocusOrder == 0 && window.Pid == fixturePID && (fixtureWindow == "" || window.ID == fixtureWindow) {
			fixtureFocused = true
		}
		if window.FocusOrder == 0 {
			t.Logf("provider focused pid=%d", window.Pid)
		}
	}
	if !fixtureFocused {
		t.Fatal("fixture is not the focused app in the Ryoku provider state")
	}
	got, err := oniFocusedContext()
	expectedSource := os.Getenv("RYOKU_ONI_FIXTURE_SOURCE")
	if expectedSource == "protected" {
		if !errors.Is(err, errOniProtectedField) {
			t.Fatalf("protected fixture: %v", err)
		}
		return
	}
	if expectedSource == "" {
		expectedSource = "field"
	}
	expectedText := "A short synthetic sentence for Oni."
	if fixtureWindow != "" {
		expectedText = "A synthetic browser draft for Oni."
		if expectedSource == "selection" {
			expectedText = "A separate highlighted test phrase."
		}
	}
	if os.Getenv("RYOKU_ONI_FIXTURE_ELECTRON") == "1" {
		expectedText = "A synthetic Electron draft for Oni."
	}
	if os.Getenv("RYOKU_ONI_FIXTURE_RICH") == "1" {
		expectedText = "A synthetic rich text draft.\nA second synthetic paragraph."
		if expectedSource == "selection" {
			expectedText = "rich text"
		}
	}
	if err != nil || got.Source != expectedSource || got.Text != expectedText {
		t.Fatalf("focused fixture context unavailable: source=%q length=%d expectedLength=%d err=%v", got.Source, len(got.Text), len(expectedText), err)
	}
}

// This opt-in preview runs the actual Oni bus handlers without starting a
// second desktop daemon or changing the live shell's socket and settings.
func TestOniLiveDesktopPreview(t *testing.T) {
	if os.Getenv("RYOKU_LIVE_DBUS") != "oni-preview" {
		t.Skip("requires an explicitly requested live desktop preview")
	}
	useLiveSession(t)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Clean(filepath.Join(wd, "../../.."))
	work := t.TempDir()
	runtime := os.Getenv("RYOKU_ONI_PREVIEW_RUNTIME")
	if runtime == "" {
		runtime = filepath.Join(work, "runtime")
	}
	if err := os.Mkdir(runtime, 0700); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"oni":    filepath.Join(repo, "ryoku/shell/quickshell/shell/modules/oni"),
		"Lithic": filepath.Join(repo, "docs/lithic/library/qml/Lithic"),
	} {
		if err := os.Symlink(target, filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(work, "Ryoku"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(repo, "ryoku/ui"), filepath.Join(work, "Ryoku/Ui")); err != nil {
		t.Fatal(err)
	}
	qml := `import QtQuick
import Quickshell
import Ryoku.Ui
import "oni"
ShellRoot {
    OniHelper { id: helper }
    OniScreen { id: screenAssistant }
    Timer { interval: 1500; running: Quickshell.env("RYOKU_ONI_SCREEN_AUTOSTART") === "1"; onTriggered: screenAssistant.open(Quickshell.screens[0]) }
    BusIpcHandler {
        target: "oni"
        function open(): void { helper.open() }
        function point(): void { helper.open() }
        function image(path: string): void { helper.image(path) }
        function screen(): void { screenAssistant.open(Quickshell.screens[0]) }
        function closeScreen(): void { screenAssistant.close() }
        function tap(): void { helper.tap() }
        function close(): void { helper.call("dismiss") }
        function status(): string { return JSON.stringify({ up: helper.up, surface: helper.surface, anchor: helper.anchor, hasText: !!helper.selection.text }) }
    }
}`
	if err := os.WriteFile(filepath.Join(work, "shell.qml"), []byte(qml), 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(runtime, "ryoku-shell.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	d := &daemon{quit: make(chan struct{}), oni: &oniService{enabled: true, run: oniRunBackend}}
	d.settings = newSettingsStore(filepath.Join(work, "shell.json"))
	d.settings.onChange = d.syncOni
	d.startOni()
	if err := d.settings.patch("oni", json.RawMessage(`{"on":true,"helper":{"on":true}}`)); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go d.handle(conn)
		}
	}()
	defer close(d.quit)
	liveRuntime := os.Getenv("XDG_RUNTIME_DIR")
	wayland := os.Getenv("WAYLAND_DISPLAY")
	if !strings.HasPrefix(wayland, "/") {
		wayland = filepath.Join(liveRuntime, wayland)
	}
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("WAYLAND_DISPLAY", wayland)
	cmd := exec.Command("qs", "--no-color", "-p", filepath.Join(work, "shell.qml"))
	cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+runtime, "WAYLAND_DISPLAY="+wayland, "RYOKU_BUS_CLIENT=shell", "QML_XHR_ALLOW_FILE_READ=1", "QML2_IMPORT_PATH="+work+":"+filepath.Join(os.Getenv("HOME"), ".local/lib/qt6/qml"))
	if err := cmd.Run(); err != nil {
		t.Fatal("desktop preview failed:", err)
	}
}
