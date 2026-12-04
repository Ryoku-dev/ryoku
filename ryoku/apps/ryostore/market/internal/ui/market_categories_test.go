package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
)

func TestMarketProjectsPartsWithoutChangingParent(t *testing.T) {
	parent := ryostore.Item{ID: "shell", Category: "subshells", Source: "custom", Name: "Shell", Installed: true,
		InstalledParts: []string{"bar"}, Parts: map[string]ryostore.PartSummary{
			"bar": {Name: "Bar"}, "desktop": {}, "launcher/search": {Name: "Search"}, "colorscheme/blue": {Name: "Blue"},
		}}
	items := []ryostore.Item{parent}
	for category, key := range map[string]string{"bars": "bar", "launchers": "launcher/search", "colorschemes": "colorscheme/blue"} {
		rows := marketItems(items, category)
		if len(rows) != 1 || rows[0].MarketPart != key || rows[0].ID != parent.ID || rows[0].Category != parent.Category || rows[0].Source != parent.Source || rows[0].Installed != (key == "bar") {
			t.Fatalf("%s: %#v", category, rows)
		}
	}
	if items[0].Name != "Shell" || items[0].MarketPart != "" {
		t.Fatal("parent changed")
	}
	if len(marketItems(items, "subshells")) != 1 {
		t.Fatal("lost whole subshell")
	}
}

func TestMarketPartTransactionsNeverTargetWholeShell(t *testing.T) {
	dir := t.TempDir()
	program, args := filepath.Join(dir, "ryostore"), filepath.Join(dir, "args")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$STORE_TEST_ARGS\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STORE_TEST_ARGS", args)
	v := NewRyostoreView(ryostore.New(program), nil)
	item := ryostore.Item{ID: "shell", Category: "subshells", Source: "custom", MarketPart: "launcher/search"}
	for _, remove := range []bool{false, true} {
		if err := v.runInstall(context.Background(), item, remove, false); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(args)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(string(data), "subshells\nshell\n--source\ncustom\n--part\nlauncher/search\n") {
			t.Fatal(string(data))
		}
	}
	item.MarketReadOnly = true
	if v.runInstall(context.Background(), item, false, false) == nil {
		t.Fatal("accepted read-only component")
	}
}
