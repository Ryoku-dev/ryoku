package agentdesktop

import (
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestOpaqueWindowAndWorkspaceIDs(t *testing.T) {
	state := wm.Snapshot{
		Windows:    []wm.Window{{ID: "0xcaff", AppID: "demo.editor", Title: "Open\nfile\u202e"}},
		Workspaces: []wm.Workspace{{ID: "73", Index: 1, Name: "Editing"}},
	}
	if _, _, err := resolveParameter(windowID, "focused", state); err == nil {
		t.Fatal("implicit focus selector was accepted")
	}
	if _, _, err := resolveParameter(workspaceID, "1", state); err == nil {
		t.Fatal("presentation index was accepted as a workspace ID")
	}
	for _, test := range []struct {
		arg   parameter
		value string
		label string
	}{
		{windowID, "0xcaff", "Open file (0xcaff)"},
		{workspaceID, "73", "Editing (Workspace 73)"},
	} {
		value, target, err := resolveParameter(test.arg, test.value, state)
		if err != nil || value != test.value || target != test.label {
			t.Fatalf("%s = %q, %q, %v", test.arg.Name, value, target, err)
		}
	}
}

func TestAgentArgumentRejection(t *testing.T) {
	for _, test := range []struct {
		arg   parameter
		value string
	}{
		{arg("desktopId", "desktop-id"), "/tmp/example.desktop"},
		{arg("image", "local-file"), "some/image.png"},
		{arg("volume", "percent"), "150"},
		{arg("width", "size"), "0"},
		{arg("hz", "refresh-rate"), "NaN"},
		{onOff, "toggle"},
		{arg("page", "identifier"), "lock\nsession"},
	} {
		if _, _, err := resolveParameter(test.arg, test.value, wm.Snapshot{}); err == nil {
			t.Errorf("%s accepted %q", test.arg.Name, test.value)
		}
	}
}

func TestPromptAndHookExplainTheSameWorkflow(t *testing.T) {
	var out strings.Builder
	if err := Run([]string{"hook"}, &out); err != nil {
		t.Fatal(err)
	}
	if body := out.String(); !strings.Contains(body, "SessionStart") || !strings.Contains(body, "ryoku agent manifest") {
		t.Fatal("SessionStart does not describe the CLI")
	}
}
