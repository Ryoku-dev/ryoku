package control

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// A chat's question is answered only by the person, like any approval.
func TestChatPermissionIsThePersons(t *testing.T) {
	home(t, nil)
	r := start(t, func(o *Options) { o.AppPath = "/usr/bin/ryoni-app" })
	admin := dial(t, wire.SideAdmin)
	err := do(t, admin, wire.OpChatPermission, wire.ChatPermissionArgs{ID: "ask-1", Request: "p1", Option: "allow"}, nil)
	wantCode(t, err, wire.CodeDenied)
	if !strings.Contains(err.Error(), "Answer approvals in Oni or on the desktop.") {
		t.Fatalf("got %q", err)
	}
	var list wire.ChatListResult
	if err := do(t, admin, wire.OpChatList, wire.ChatListArgs{}, &list); err != nil || len(list.Sessions) != 0 {
		t.Fatalf("list %+v %v", list, err)
	}
	wantCode(t, do(t, admin, wire.OpChatPrompt, wire.ChatPromptArgs{ID: "ask-none", Text: "hi"}, nil), wire.CodeNotFound)
	wantCode(t, do(t, admin, wire.OpChatNew, wire.ChatNewArgs{Harness: "nobody"}, nil), wire.CodeNotFound)
	reply := rawDial(t, wire.SideAgent).request(t, wire.OpChatNew, `{}`, "")
	if reply.OK || reply.Error.Code != wire.CodeDenied {
		t.Fatalf("chat.new on the agent socket: %+v", reply)
	}
	r.shell.lifeline.Close()
}

func TestChatSettingsArePatchedAndRead(t *testing.T) {
	home(t, nil)
	start(t, nil)
	admin := dial(t, wire.SideAdmin)
	var got wire.SettingsGetResult
	if err := do(t, admin, wire.OpSettingsGet, wire.Empty{}, &got); err != nil || !got.ChatHistory || got.ChatIdleStopMinutes != 15 || got.Browser {
		t.Fatalf("defaults %+v %v", got, err)
	}
	if err := do(t, admin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingChatHistory, Value: json.RawMessage("false")}, &got); err != nil || got.ChatHistory {
		t.Fatalf("history off %+v %v", got, err)
	}
	if err := do(t, admin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingChatIdleStop, Value: json.RawMessage("0")}, &got); err != nil || got.ChatIdleStopMinutes != 0 {
		t.Fatalf("idle stop off %+v %v", got, err)
	}
	for _, bad := range []string{"-1", "1441", `"ten"`} {
		wantCode(t, do(t, admin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingChatIdleStop, Value: json.RawMessage(bad)}, nil), wire.CodeInvalid)
	}
}

// Tools treat the Ask chats' folders as Oni's own: hidden to everyone,
// but for a caller in a chat's session the other chats' only.
func TestToolsHideChatFolders(t *testing.T) {
	home(t, nil)
	mine, theirs := paths.ChatWork("ask-mine"), paths.ChatWork("ask-theirs")
	for _, dir := range []string{mine, theirs} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root := paths.ChatFolders()
	d := &daemon{known: map[string]assist.Session{
		"chat":  {ID: "chat", Harness: "omp", Workspace: mine},
		"other": {ID: "other", Harness: "omp", Workspace: t.TempDir()},
	}}
	if got := d.hiddenPaths(wire.Requester{Pid: 1}); !slices.Contains(got, root) {
		t.Fatalf("the person's tools see the chats' folders: %q", got)
	}
	if got := d.hiddenPaths(wire.Requester{Session: "other", Harness: "omp", Shielded: true}); !slices.Contains(got, root) {
		t.Fatalf("another session's tools see the chats' folders: %q", got)
	}
	got := d.hiddenPaths(wire.Requester{Session: "chat", Harness: "omp", Shielded: true})
	if slices.Contains(got, root) || slices.Contains(got, filepath.Dir(mine)) || !slices.Contains(got, filepath.Dir(theirs)) {
		t.Fatalf("a chat's tools: %q", got)
	}
}
