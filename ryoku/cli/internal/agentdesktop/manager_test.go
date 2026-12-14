package agentdesktop

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestManagerCommands(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	ops := map[string]operation{}
	for _, op := range catalog {
		if !strings.HasPrefix(op.ID, "manager.") {
			continue
		}
		if op.program != "ryoku-manager" || (op.Access == read) == op.slow || len(op.prefix) != 1 || op.available(wm.Caps{}) {
			t.Fatalf("invalid desktop operation %+v", op)
		}
		ops[op.ID] = op
	}
	if err := os.WriteFile(filepath.Join(bin, "ryoku-manager"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	book, err := readReference("../../../shell/quickshell/shell/modules/kit/sections/commands/catalog")
	if err != nil {
		t.Fatal(err)
	}
	for id, op := range ops {
		command := op.program + " " + op.prefix[0]
		for _, p := range op.Arguments {
			command += " <" + p.Name + ">"
		}
		if !op.available(wm.Caps{}) || !slices.ContainsFunc(book.Commands, func(c referenceCommand) bool {
			return c.Command == command && c.Requires == op.program && c.Danger == (op.Access == confirm)
		}) {
			t.Errorf("%s has no matching Kit command %q", id, command)
		}
	}
	for _, id := range []string{"end-process", "service", "app", "block-address"} {
		if ops["manager."+id].Access != confirm {
			t.Errorf("manager.%s must ask first", id)
		}
	}
	for _, id := range []string{"format", "resize", "create", "delete", "setup"} {
		if _, ok := ops["manager."+id]; ok {
			t.Errorf("manager.%s must stay in the app", id)
		}
	}
	for _, test := range []struct {
		id, params string
		valid      bool
	}{
		{"storage", "", true}, {"apps", "", true}, {"power", "", true}, {"activity", "", true},
		{"storage", "/home", false}, {"apps", "remove", false}, {"power", "set", false}, {"activity", "60", false},
		{"status", "", true}, {"version", "", true}, {"processes", "memory", true}, {"process", "29", true},
		{"history", "15m disk", true}, {"history-until", "30d memory 1764200000000", true}, {"at", "1764200000000", true},
		{"events", "3d", true}, {"startup", "", true}, {"services", "user", true}, {"check-update", "", true},
		{"process", "-1", false}, {"process", "4294967297", false}, {"at", "0", false}, {"at", "yesterday", false},
		{"drives", "", true}, {"connections", "", true}, {"drives", "sda", false}, {"end-process", "29", true}, {"end-process", "29 force", false},
		{"set-priority", "29 -5", true}, {"set-priority", "29 20", false}, {"service", "restart agent.service", true}, {"service", "enable agent.service", false},
		{"app", "remove aur:vesktop-bin", true}, {"app", "remove --all", false}, {"app", "purge firefox", false}, {"eject", "sda", true}, {"eject", "../sda", false},
		{"block-address", "203.0.113.9", true}, {"block-address", "2001:db8::1", true}, {"block-address", "a;b", false}, {"startup-entry", "off chat.desktop", true},
		{"startup-entry", "off ../chat.desktop", false}, {"charge-limit", "80", true}, {"set-profile", "turbo", false},
		{"history", "1d cpu", false}, {"history", "1h noise", false}, {"services", "restart", false}, {"events", "1h extra", false},
	} {
		op, ok := ops["manager."+test.id]
		if !ok {
			t.Fatalf("missing manager.%s", test.id)
		}
		args := strings.Fields(test.params)
		_, got, err := op.resolve(context.Background(), nil, args)
		if test.valid != (err == nil) || test.valid && !slices.Equal(got, args) {
			t.Errorf("%s %v: %v %v", op.ID, args, got, err)
		}
	}
}
