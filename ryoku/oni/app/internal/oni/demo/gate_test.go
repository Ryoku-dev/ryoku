package demo

import (
	"testing"

	"ryoku/oni/wire"
)

// The demo lists what the Gate lists now: llama.cpp servers and endpoints
// the person added, OpenRouter's long listing paged without overlap, a
// class on every model, and routes that name only models it holds.
func TestGateListsServersAndEndpointsWithClasses(t *testing.T) {
	startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	var providers wire.GateProvidersResult
	if err := c.Call(bg, wire.OpGateProviders, wire.Empty{}, &providers); err != nil {
		t.Fatal(err)
	}
	kinds, listed := map[string]int{}, 0
	for _, p := range providers.Providers {
		kinds[p.Kind]++
		listed += p.Models
	}
	if kinds[wire.ProviderLocal] != 3 || kinds[wire.ProviderCustom] != 5 || len(kinds) != 2 {
		t.Fatalf("the providers are of kinds %v", kinds)
	}
	var all wire.GateModelsResult
	if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{Limit: 1}, &all); err != nil {
		t.Fatal(err)
	}
	if all.Total < 200 || all.Total != listed {
		t.Fatalf("the Gate holds %d models while the providers count %d", all.Total, listed)
	}
	seen := map[string]bool{}
	for offset := 0; offset < 150; offset += 50 {
		var page wire.GateModelsResult
		if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{Provider: "openrouter", Limit: 50, Offset: offset}, &page); err != nil {
			t.Fatal(err)
		}
		for _, m := range page.Models {
			if seen[m.ID] || m.Provider != "openrouter" || m.Class == "" || m.ClassBy == "" {
				t.Fatalf("page at %d repeats, strays or has no class: %+v", offset, m)
			}
			seen[m.ID] = true
		}
	}
	var strong wire.GateModelsResult
	if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{Abilities: []string{wire.ClassStrong, "local"}}, &strong); err != nil {
		t.Fatal(err)
	}
	if strong.Total == 0 {
		t.Fatal("no strong model on this machine")
	}
	for _, m := range strong.Models {
		if m.Class != wire.ClassStrong || !m.Local {
			t.Fatalf("%s is %s, local %v", m.ID, m.Class, m.Local)
		}
	}
	var routes wire.GateRoutesResult
	if err := c.Call(bg, wire.OpGateRoutes, wire.Empty{}, &routes); err != nil {
		t.Fatal(err)
	}
	for _, route := range routes.Routes {
		if len(route.Targets) == 0 {
			continue
		}
		var hit wire.GateModelsResult
		if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{IDs: route.Targets}, &hit); err != nil || hit.Total != len(route.Targets) {
			t.Fatalf("route %s names models the Gate does not hold: %v", route.ID, route.Targets)
		}
	}
}

// A class setting wins over size, and a tools test is read only where the
// listing says nothing.
func TestModelSettingsAndToolsTests(t *testing.T) {
	startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	var m wire.Model
	if err := c.Call(bg, wire.OpGateModelSet, wire.GateModelSetArgs{ID: "groq/qwen/qwen3-32b", Class: wire.ClassLight}, &m); err != nil {
		t.Fatal(err)
	}
	if m.Class != wire.ClassLight || m.ClassBy != "setting" {
		t.Fatalf("the setting did not take: %s by %s", m.Class, m.ClassBy)
	}
	if err := c.Call(bg, wire.OpGateModelSet, wire.GateModelSetArgs{ID: "groq/qwen/qwen3-32b"}, &m); err != nil || m.Class != wire.ClassStrong || m.ClassBy != "size" {
		t.Fatalf("a cleared setting left %s by %s, %v", m.Class, m.ClassBy, err)
	}
	var test wire.GateToolsTestResult
	if err := c.Call(bg, wire.OpGateModelTestTools, wire.GateModelTestToolsArgs{ID: "lab-box/gemma-3-27b"}, &test); err != nil || !test.Tested || test.At == 0 {
		t.Fatalf("the test did not run: %+v %v", test, err)
	}
	var got wire.GateModelsResult
	if err := c.Call(bg, wire.OpGateModels, wire.GateModelsArgs{IDs: []string{"lab-box/gemma-3-27b"}}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Models[0].ToolsBy != "test" || got.Models[0].Tools != test.Tools || got.Models[0].ToolsTested != test.At {
		t.Fatalf("the model does not read its test: %+v", got.Models[0])
	}
}

// A remote decider waits for consent, which holds only for its host.
func TestRemoteDeciderNeedsConsentForItsHost(t *testing.T) {
	startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	typesafe := wire.GateDeciderSettings{Kind: wire.DeciderSystemOne, Mode: "ambiguous", URL: "https://api.typesafe.ai", Model: "jev-latest"}
	var d wire.GateDecider
	if err := c.Call(bg, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: typesafe}, &d); err != nil {
		t.Fatal(err)
	}
	if d.Active || !d.Remote || d.Host != "api.typesafe.ai" || d.Runtime.Running {
		t.Fatalf("an unconfirmed remote decider is asked: %+v", d)
	}
	typesafe.RemoteConsent = true
	if err := c.Call(bg, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: typesafe}, &d); err != nil || !d.Active || !d.Settings.RemoteConsent {
		t.Fatalf("a confirmed decider is not asked: %+v %v", d, err)
	}
	typesafe.URL, typesafe.RemoteConsent = "https://other.example", false
	if err := c.Call(bg, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: typesafe}, &d); err != nil || d.Active {
		t.Fatalf("consent followed the decider to another host: %+v %v", d, err)
	}
	var judged wire.GateDeciderTestResult
	if err := c.Call(bg, wire.OpGateDeciderTest, wire.GateDeciderTestArgs{}, &judged); err != nil || judged.Decider != nil || judged.Error == "" || judged.Rules.Tier == "" {
		t.Fatalf("a test asked an unconfirmed decider: %+v %v", judged, err)
	}
}
