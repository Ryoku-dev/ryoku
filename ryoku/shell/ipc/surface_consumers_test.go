package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A surface id nobody consumes makes its button or keybind do nothing, as the
// desktop menu's Change wallpaper did after the frame menus left (#1159). Every
// id the shell, the launcher or this daemon requests must have a consumer.
func TestEveryRequestedSurfaceHasConsumer(t *testing.T) {
	root := filepath.Join("..", "quickshell", "shell")
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	body := read(filepath.Join(root, "ShellBody.qml"))
	start := strings.Index(body, "function onSurfaceRequested")
	end := strings.Index(body[start:], "\n    }\n")
	if start < 0 || end < 0 {
		t.Fatal("ShellBody.qml onSurfaceRequested switch not found")
	}
	consumed := map[string]bool{
		"sidebar-left": true, // SidebarState
		"ask":          true, // ShellState.routeOwnedSurface
	}
	for _, m := range regexp.MustCompile(`case "([^"]+)":`).FindAllStringSubmatch(body[start:start+end], -1) {
		consumed[m[1]] = true
	}
	// Only a bar style hosting frame menus (ShellState.surfaceHosts) shows these.
	styleOwned := map[string]bool{"polkit": true, "keyring": true, "tools": true}

	requested := map[string]string{}
	add := func(id, where string) {
		requested[strings.SplitN(id, "#", 2)[0]] = where
	}
	for cmd, id := range surfaceCommands {
		add(id, "daemon surfaceCommands["+cmd+"]")
	}
	lit := regexp.MustCompile(`requestSurface(?:Active)?\("([^"]+)"`)
	surf := regexp.MustCompile(`surface: "([^"]+)"`)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		re := lit
		if strings.HasSuffix(p, "actions/catalog.js") {
			re = surf
		} else if !strings.HasSuffix(p, ".qml") {
			return nil
		}
		for _, m := range re.FindAllStringSubmatch(read(p), -1) {
			add(m[1], p)
		}
		return nil
	})

	for id, where := range requested {
		if !consumed[id] && !styleOwned[id] {
			t.Errorf("surface %q requested by %s has no consumer", id, where)
		}
	}
}
