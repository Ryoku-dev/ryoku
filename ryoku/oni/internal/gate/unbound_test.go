package gate

import (
	"slices"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// A key Kura holds but has not bound to the provider's host is reported as
// unbound, for the provider and for the decider, so the app can offer the
// binding; Kura is asked about the address the Gate would send to.
func TestAKeyNotBoundToItsHostIsReportedUnbound(t *testing.T) {
	e := newEnv(t, func(c *config) {
		c.Decider = deciderConfig{Kind: wire.DeciderOpenAI, URL: "https://api.typesafe.ai/v1", Key: "TYPESAFE_JEV", Model: "jev"}
	})
	e.kura.mu.Lock()
	e.kura.states["UP_KEYED_API_KEY"] = "unbound"
	e.kura.states["TYPESAFE_JEV"] = "unbound"
	e.kura.mu.Unlock()
	r := registrar{}
	Register(r, e.g, Deps{})

	got, err := r.call(t, wire.OpGateProviders, wire.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	providers := got.(wire.GateProvidersResult).Providers
	i := slices.IndexFunc(providers, func(p wire.Provider) bool { return p.ID == "up-keyed" })
	if i < 0 || providers[i].KeyState != "unbound" || providers[i].Health != "unbound" {
		t.Fatalf("up-keyed is %+v", providers[i])
	}
	e.kura.mu.Lock()
	asked := e.kura.asked["UP_KEYED_API_KEY"]
	e.kura.mu.Unlock()
	if asked != e.up.srv.URL {
		t.Fatalf("Kura was asked about UP_KEYED_API_KEY for %q, not the provider's address %q", asked, e.up.srv.URL)
	}

	got, err = r.call(t, wire.OpGateDecider, wire.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if d := got.(wire.GateDecider); d.KeyState != "unbound" {
		t.Fatalf("the decider's key state is %q", d.KeyState)
	}

	// routing passes an unbound provider over and says why
	got, err = r.call(t, wire.OpGateModels, wire.GateModelsArgs{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got.(wire.GateModelsResult).Models {
		if m.Provider == "up-keyed" && !strings.Contains(m.Reason, "not bound to its host") {
			t.Fatalf("an unbound provider's model is %+v", m)
		}
	}
}
