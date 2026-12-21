package agentdesktop

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestSearchDesktopIntents(t *testing.T) {
	data, err := os.ReadFile("testdata/search-operation-ids.json")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := json.Unmarshal(data, &ids); err != nil {
		t.Fatal(err)
	}
	var operations []operation
	for _, id := range ids {
		i := slices.IndexFunc(catalog, func(op operation) bool { return op.ID == id })
		if i < 0 {
			t.Fatalf("manifest operation %q is missing from the catalog", id)
		}
		operations = append(operations, catalog[i])
	}
	apps := []desktopApp{{ID: "firefox.desktop", Name: "Firefox"}, {ID: "ryotunes.desktop", Name: "Ryotunes"}}

	for _, tc := range []struct {
		query     string
		want      string
		within    int
		avoid     string
		avoidTop  int
		wantOrder []string
	}{
		{query: "open firefox", want: "app.launch", within: 3},
		{query: "launch firefox", want: "app.launch", within: 3},
		{query: "start firefox", want: "app.launch", within: 3},
		{query: "firefox", want: "app.launch", within: 3},
		{query: "turn on dark mode", want: "appearance.", within: 3},
		{query: "switch to the light theme", want: "appearance.", within: 3},
		{query: "turn down system volume", want: "audio.", within: 1, avoid: "system.shutdown", avoidTop: 5},
		{query: "make it quieter", want: "audio.", within: 1, avoid: "system.shutdown", avoidTop: 5},
		{query: "check for updates", want: "system.status|manager.check-update", within: 3},
		{query: "free disk space", want: "manager.storage|system.status", within: 3, avoid: "ui.", avoidTop: 3},
		{query: "how much disk space", want: "manager.storage|system.status", within: 3, avoid: "ui.", avoidTop: 3},
		{query: "how much can you see on screen?", avoid: "ui.locate", avoidTop: 3},
		{query: "what is the box in the screenshot?", avoid: "ui.locate", avoidTop: 3},
		{query: "is there something on screen that looks like a folder?", avoid: "ui.locate", avoidTop: 3},
		{query: "find the output on screen", avoid: "screen.|pointer.|ui.|keyboard.", avoidTop: 3},
		{query: "keyboard layout", want: "keyboard.next", within: 3},
		{query: "switch keyboard layout", want: "keyboard.next", within: 1},
		{query: "type hello into the window", wantOrder: []string{
			"window.focus", "window.close", "window.fullscreen", "window.floating",
			"window.place", "window.move", "window.move-quiet", "terminal.type",
		}},
		{query: "shut down the machine", want: "system.shutdown", within: 1},
		{query: "open ryotunes and play Kanye West", want: "music.play", within: 1},
	} {
		t.Run(tc.query, func(t *testing.T) {
			var hits []string
			for _, op := range searchOperations(operations, tc.query, intentWords(tc.query), apps) {
				hits = append(hits, op.ID)
			}
			if tc.wantOrder != nil && !slices.Equal(hits, tc.wantOrder) {
				t.Errorf("want ordered matches %v, got %v", tc.wantOrder, hits)
			}
			if tc.want != "" && !searchHasID(hits[:min(tc.within, len(hits))], tc.want) {
				t.Errorf("want %s in top %d, got %v", tc.want, tc.within, hits)
			}
			if tc.avoid != "" && searchHasID(hits[:min(tc.avoidTop, len(hits))], tc.avoid) {
				t.Errorf("do not want %s in top %d, got %v", tc.avoid, tc.avoidTop, hits)
			}
		})
	}
}

func searchHasID(ids []string, pattern string) bool {
	for _, want := range strings.Split(pattern, "|") {
		for _, id := range ids {
			if id == want || strings.HasSuffix(want, ".") && strings.HasPrefix(id, want) {
				return true
			}
		}
	}
	return false
}
