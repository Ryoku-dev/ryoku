package main

import (
	"context"
	"strings"
	"testing"
)

func TestShellComponentScreenshotsResolveWithoutInstalling(t *testing.T) {
	f := newShellFixture(t)
	shell := testShellManifest()
	shell.BarScreenshots = []string{"screenshots/bar.png"}
	shell.Provides.Dock = []ShellDockContribution{{ID: "demo-dock", Name: "Demo Dock", Entry: "qml/Scene.qml", Screenshots: []string{"screenshots/dock.png"}}}
	shell.Provides.Launcher = []ShellLauncherContribution{{ID: "demo-search", Name: "Demo Search", Entry: "qml/Scene.qml", Screenshots: []string{"screenshots/search.png"}}}
	files := append(defaultShellFiles(), shellTestFile{path: "screenshots/bar.png", body: "bar"}, shellTestFile{path: "screenshots/dock.png", body: "dock"}, shellTestFile{path: "screenshots/search.png", body: "search"})
	f.addCatalogueItem("subshells", "demo", shell, files, nil)
	items, _, err := newShellItemProvider("subshells", nil).Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Installed || len(items[0].Previews) != 3 {
		t.Fatalf("previews without install: %#v", items)
	}
	for _, preview := range items[0].Previews {
		if len(preview.Screenshots) != 1 || !strings.HasSuffix(preview.Screenshots[0], "/subshells/demo/screenshots/"+map[string]string{"bar": "bar.png", "dock": "dock.png", "launcher": "search.png"}[preview.Kind]) {
			t.Fatalf("wrong component media: %#v", preview)
		}
	}
}

func TestShellComponentScreenshotsRejectEscapingPaths(t *testing.T) {
	for _, path := range []string{"../secret.png", "qml/Scene.qml", "screenshots/../secret.png", "/tmp/secret.png"} {
		shell := testShellManifest()
		shell.BarScreenshots = []string{path}
		if validateShellManifest("demo", shell) == nil {
			t.Fatalf("accepted screenshot path %q", path)
		}
	}
}
