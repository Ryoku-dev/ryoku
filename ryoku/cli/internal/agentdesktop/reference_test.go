package agentdesktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCommandReferenceUsesBothKitSources(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"index.json":       `{"schema":1,"libraries":[{"id":"ryoku","groups":[{"id":"system","label":"System"},{"id":"audio","label":"Audio"}]}]}`,
		"ryoku-cli.json":   `{"schema":1,"library":"ryoku","commands":[{"id":"update","group":"system","title":"Update Ryoku","command":"ryoku update","privileged":true}]}`,
		"ryoku-tools.json": `{"schema":1,"library":"ryoku","commands":[{"id":"tunes","group":"audio","title":"Open music","command":"ryotunes"},{"id":"update","group":"system","title":"Duplicate","command":"ryoku update"}]}`,
	}
	for file, body := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	book, err := readReference(dir)
	if err != nil {
		t.Fatal(err)
	}
	if found := book.match("", true); found.Total != 2 {
		t.Fatalf("expected entries from both sources, got %d", found.Total)
	}
	found := book.match("system update", false)
	if found.Total != 1 || !found.Commands[0].Privileged || found.Commands[0].Command != "ryoku update" {
		t.Fatalf("unexpected result for system update: %+v", found)
	}
}

func TestMusicSearchPreservesTheProviderTrack(t *testing.T) {
	unrelated := json.RawMessage(`{"video_id":"first","title":"Another artist","artists":"Someone else"}`)
	matching := json.RawMessage(`{"video_id":"selected","title":"A song","artists":"Example artist","is_upload":true}`)
	selected, payload, err := chooseTrack([]json.RawMessage{unrelated, matching}, "Example artist", true)
	if err != nil || selected.VideoID != "selected" || string(payload) != string(matching) {
		t.Fatalf("selected %v, sent %s, error %v", selected, payload, err)
	}
	if _, _, err := chooseTrack([]json.RawMessage{unrelated}, "Unknown", true); err == nil {
		t.Fatal("an unrelated local track was selected")
	}
}

func TestMediaIntentFindsTheCompoundOperation(t *testing.T) {
	words := intentWords("open ryotunes and play Kanye West")
	ranked := rankMatches(catalog, func(op operation) int {
		return searchScore(words, op.ID+" "+op.Label+" "+op.program+" "+op.Hint)
	}, 3)
	if len(ranked) == 0 || ranked[0].ID != "music.play" {
		t.Fatalf("expected music.play first, got %+v", ranked)
	}
}
