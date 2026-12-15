package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func deskTool(t *testing.T, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestDeskRequiresVisibleAppAndUnlockedControls(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	deskTool(t, "python3", `echo '[{"id":"org.ryoku.Test.desktop","name":"Test"}]'`)
	f.expect(401, "", "GET", "desk", "")
	f.expect(400, token, "POST", "desk/open", `{"id":"org.ryoku.Test.desktop","command":"other"}`)
	f.expect(404, token, "POST", "desk/open", `{"id":"--other"}`)
	f.expect(404, token, "POST", "desk/open", `{"id":"hidden.desktop"}`)
	f.expect(200, token, "POST", "desk/open", `{"id":"org.ryoku.Test.desktop"}`)
	data, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), "launch"))
	if strings.TrimSpace(string(data)) != "org.ryoku.Test.desktop" {
		t.Fatal("wrong launcher")
	}
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "GET", "desk", "")
	t.Setenv("LOCK", "unlocked")
	f.command("allow", "controls", "off")
	f.expect(403, token, "POST", "desk/open", `{"id":"org.ryoku.Test.desktop"}`)
}

func TestDeskCommandRequiresLocalConsentAndIsBoundToPhone(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	other, _ := f.pair()
	deskTool(t, "python3", `echo '[]'`)
	deskTool(t, "zenity", "exit 1")
	const proposal = `{"name":"Focus","command":"notify-send 'Focus time'"}`
	f.expect(409, token, "POST", "desk/commands", proposal)
	deskTool(t, "zenity", `printf '%s\n' "$@" > "$HOME/seen"`)
	deskTool(t, "systemd-run", `printf '%s\n' "$@" > "$HOME/run"`)
	f.expect(400, token, "POST", "desk/commands", `{"name":"Focus","command":"hidden\nline"}`)
	response := f.expect(200, token, "POST", "desk/commands", proposal)
	var item struct{ ID string }
	if json.Unmarshal([]byte(response), &item) != nil || !validID(item.ID) {
		t.Fatal(response)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "run")); !os.IsNotExist(err) {
		t.Fatal("approval executed the command")
	}
	if list := f.expect(200, token, "GET", "desk", ""); !strings.Contains(list, "Focus") || strings.Contains(list, "notify-send") {
		t.Fatal(list)
	}
	if strings.Contains(f.expect(200, other, "GET", "desk", ""), "Focus") {
		t.Fatal("cross-device leak")
	}
	body := `{"id":"` + item.ID + `"}`
	f.expect(404, other, "POST", "desk/open", body)
	f.expect(200, token, "POST", "desk/open", body)
	for _, name := range []string{"seen", "run"} {
		data, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), name))
		if !strings.Contains(string(data), "notify-send 'Focus time'") {
			t.Fatalf("wrong %s", name)
		}
	}
	f.expect(200, token, "DELETE", "desk/commands/"+item.ID, "")
	f.expect(404, token, "POST", "desk/open", body)
	f.expect(200, token, "POST", "desk/commands", proposal)
	f.command("revoke", id)
	st, _ := f.read()
	if data, _ := json.Marshal(st); strings.Contains(string(data), "notify-send") {
		t.Fatal("revoked command retained")
	}
}

func TestDeskIconsOnlyRequestedForThePicker(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	deskTool(t, "python3", `if [ "$4" = "--icons" ]; then
		echo '[{"id":"demo.desktop","name":"Demo","icon":"sample"}]'
	else
		echo '[{"id":"demo.desktop","name":"Demo"}]'
		: > "$HOME/cheap-check"
	fi`)
	if !strings.Contains(f.expect(200, token, "GET", "desk", ""), `"icon":"sample"`) {
		t.Fatal("picker lost the desktop icon")
	}
	f.expect(200, token, "POST", "desk/open", `{"id":"demo.desktop"}`)
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "cheap-check")); err != nil {
		t.Fatal("launch requested every icon")
	}
}
