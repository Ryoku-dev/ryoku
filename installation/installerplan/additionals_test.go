package installerplan

import (
	"reflect"
	"testing"
)

func TestOptionalDownloadsAreOffAndSelectionsArePreserved(t *testing.T) {
	p := ResolveSource("arch")
	ids := []string{"hyakki", "valen", "omp", "claude-code", "codex", "pi", "opencode"}
	selected := p.DefaultComponents()
	for _, id := range ids {
		item, ok := p.Component(id)
		if !ok || !item.Available || selected[id] || !item.Component.NeedsNetwork {
			t.Fatalf("%s must be available, network-dependent and off by default: %+v", id, item)
		}
		selected[id] = true
	}
	if got := p.SelectedDownloads(selected); !reflect.DeepEqual(got, ids) {
		t.Fatalf("downloads = %v, want %v", got, ids)
	}
}
