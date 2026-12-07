package env

import (
	"reflect"
	"slices"
	"testing"

	"ryoku-i18n"

	"ryoku/oni/app/internal/protocol"
)

func offeredModels() (protocol.ModelsResult, []protocol.ProviderInfo) {
	models := protocol.ModelsResult{
		Routes: []protocol.Choice{{ID: protocol.RouteAuto, Name: "Auto"}, {ID: protocol.RouteFast, Name: "Fast"}, {ID: protocol.RouteSmart, Name: "Smart"}},
		// the model router's ids already carry the provider, as models.list sends them
		Models: []protocol.ModelInfo{
			{ID: "openai/gpt", Provider: "openai", Name: "GPT", Tier: protocol.TierPaid, Available: true},
			{ID: "anthropic/claude", Provider: "anthropic", Name: "Claude", Tier: protocol.TierPaid},
			{ID: "openai/cooling", Provider: "openai", Name: "Cooling", Tier: protocol.TierPaid},
			{ID: "ollama-local/llama", Provider: "ollama-local", Name: "Llama", Tier: protocol.TierLocal, Available: true},
			{ID: "kilo/b", Provider: "kilo", Name: "Beta", Tier: protocol.TierFree, Available: true},
			{ID: "kilo/a", Provider: "kilo", Name: "Alpha", Tier: protocol.TierFree, Available: true},
			{ID: "openrouter/x", Provider: "openrouter", Name: "Router", Tier: protocol.TierCredits, Available: true},
			{ID: "groq/y", Provider: "groq", Name: "Groq", Tier: protocol.TierFree},
		},
	}
	providers := []protocol.ProviderInfo{
		{ID: "kilo", Keyless: true},
		{ID: "openrouter", Configured: true},
		{ID: "groq"},
		{ID: "openai", Configured: true},
		{ID: "anthropic"},
		{ID: "ollama-local", Keyless: true},
	}
	return models, providers
}

func TestAskModelsAreGroupedLocalFreePaid(t *testing.T) {
	models, providers := offeredModels()
	options, ids := modelRows(models, providers, "", false)
	want := []string{
		protocol.RouteAuto, protocol.RouteFast, protocol.RouteSmart,
		"ollama-local/llama",
		"kilo/a", "kilo/b", "openrouter/x",
		"openai/gpt", "anthropic/claude",
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("listed %v, want %v", ids, want)
	}
	local, free, paid := i18n.T("On this computer"), i18n.T("Free"), i18n.T("Paid")
	groups := []string{"", "", "", local, free, free, free, paid, paid}
	for index, option := range options {
		if option.Group != groups[index] {
			t.Errorf("%s is in group %q, want %q", ids[index], option.Group, groups[index])
		}
		if wantDisabled := ids[index] == "anthropic/claude"; option.Disabled != wantDisabled {
			t.Errorf("%s disabled = %v, want %v", ids[index], option.Disabled, wantDisabled)
		}
	}
	if keyless := options[len(options)-1]; keyless.Detail != i18n.T("Add its key in Kura") {
		t.Fatalf("a paid model without a key says %q", keyless.Detail)
	}
}

// A provider's own listing joins its group: a free one that answers can be picked, and says when its
// tool support is unknown; what a key would open is too long a list, so only Ryoni's picks stand for it.
func TestAskModelsCarryTheListedModels(t *testing.T) {
	models, providers := offeredModels()
	models.Models = append(models.Models,
		protocol.ModelInfo{ID: "kilo/listed:free", Provider: "kilo", Name: "Listed", Tier: protocol.TierFree, Available: true, Listed: true, ToolsKnown: true},
		protocol.ModelInfo{ID: "kilo/mystery:free", Provider: "kilo", Name: "Mystery", Tier: protocol.TierFree, Available: true, Listed: true},
		protocol.ModelInfo{ID: "anthropic/listed", Provider: "anthropic", Name: "Listed Claude", Tier: protocol.TierPaid, Listed: true, ToolsKnown: true},
	)
	options, ids := modelRows(models, providers, "", false)
	if slices.Contains(ids, "anthropic/listed") {
		t.Fatal("a listed model of a provider without a key was offered")
	}
	for index, id := range ids {
		switch id {
		case "kilo/listed:free":
			if options[index].Group != i18n.T("Free") || options[index].Detail != id {
				t.Fatalf("listed free model = %#v", options[index])
			}
		case "kilo/mystery:free":
			if options[index].Detail != i18n.Tf("%s, tools unknown", id) {
				t.Fatalf("unknown tools model = %#v", options[index])
			}
		}
	}
	if !slices.Contains(ids, "kilo/listed:free") || !slices.Contains(ids, "kilo/mystery:free") {
		t.Fatalf("listed models missing: %v", ids)
	}
}

func TestAskModelsKeepAPinTheyNoLongerOffer(t *testing.T) {
	models, providers := offeredModels()
	for _, test := range []struct {
		pin, group string
		at         int
	}{
		// a free model whose provider stopped answering stays in its own group
		{pin: "groq/y", group: i18n.T("Free"), at: 7},
		{pin: "gone/model", group: i18n.T("Unavailable"), at: 9},
	} {
		options, ids := modelRows(models, providers, test.pin, false)
		at := slices.Index(ids, test.pin)
		if at != test.at {
			t.Fatalf("pin %s listed at %d in %v, want %d", test.pin, at, ids, test.at)
		}
		if !options[at].Disabled || options[at].Group != test.group {
			t.Fatalf("pin %s shown as %+v, want it unpickable in %q", test.pin, options[at], test.group)
		}
	}
	if _, ids := modelRows(models, providers, "kilo/a", false); len(ids) != 9 {
		t.Fatalf("a pin the list offers was added again: %v", ids)
	}
}

func TestAskModelsStartFromTheSettingsModel(t *testing.T) {
	models, providers := offeredModels()
	menu := ModelMenu{models: models, providers: providers, loaded: true}
	options, ids, selected := menu.Choices("kilo/b")
	if ids[selected] != "kilo/b" || options[selected].Label != "Beta" {
		t.Fatalf("the select shows %q for the model Settings names", ids[selected])
	}
	// Settings and Ask share the menu, so a model gone from every provider still reads as itself, never as Auto
	options, ids, selected = menu.Choices("gone/model")
	if ids[selected] != "gone/model" || !options[selected].Disabled {
		t.Fatalf("a pinned model nothing offers shows as %q", ids[selected])
	}
}
