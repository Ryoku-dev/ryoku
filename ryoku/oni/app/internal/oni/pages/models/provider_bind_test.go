package models

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// now runs one call on the daemon and waits for its answer.
func now[R any](s *stage, op string, args any, kura bool) R {
	s.t.Helper()
	var got R
	var failed error
	done := false
	answer := func(result R, err error) { got, failed, done = result, err, true }
	if kura {
		conn.KuraCall(s.store, op, args, answer)
	} else {
		conn.Call(s.store, op, args, answer)
	}
	s.await(op+" answers", func() bool { return done })
	if failed != nil {
		s.t.Fatalf("%s: %v", op, failed)
	}
	return got
}

// heldItem is the item Kura holds under name, read over the app's own
// Kura connection.
func (s *stage) heldItem(name string) wire.Item {
	s.t.Helper()
	items := now[wire.KuraItemsResult](s, wire.OpKuraItems, wire.KuraItemsArgs{}, true)
	for _, it := range items.Items {
		if it.Name == name {
			return it
		}
	}
	s.t.Fatalf("Kura holds no %s", name)
	return wire.Item{}
}

// unboundVariable stores name as a variable bound nowhere, the way the
// owner's FREE_AI and TYPESAFE_JEV were. With here, Kura is proven in this
// window; without, another window unlocked it and stored the item, and this
// one still has to prove the passphrase.
func (s *stage) unboundVariable(name string, here bool) {
	s.t.Helper()
	store := s.store
	if !here {
		store = conn.New(conn.Options{Invalidate: func() {}, TurnOn: s.daemon.TurnOn, TurnOff: s.daemon.TurnOff})
		store.Start()
		s.t.Cleanup(store.Close)
		s.await("the other window reaches Oni", func() bool { store.Drain(); return store.Snapshot().Loaded })
	}
	proved := false
	store.KuraUnlock(demo.Passphrase, "", func(err error) {
		if err != nil {
			s.t.Errorf("unlock: %v", err)
		}
		proved = true
	})
	s.await("Kura opens", func() bool { store.Drain(); return proved })
	value := "fa-0123456789abcdef0123456789"
	put := false
	store.KuraItemPut(wire.ItemInput{Kind: "variable", Name: name, Value: &value}, func(_ wire.Item, err error) {
		if err != nil {
			s.t.Errorf("put %s: %v", name, err)
		}
		put = true
	})
	s.await("the item is stored", func() bool { store.Drain(); return put })
}

func TestAProviderKeyNotBoundToItsHostIsBoundWithThePassphraseByOnePress(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unboundVariable("FREE_AI", false)
	now[wire.Provider](s, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{
		Name: "Free AI", BaseURL: "https://api.free.ai/v1", Protocol: "chat", Auth: "bearer", Tier: "free", Key: "FREE_AI", Enabled: true}}, false)
	if p := s.provider("free-ai"); p.KeyState != keyUnbound || p.Health != healthUnbound {
		t.Fatalf("a provider whose key is bound nowhere is %+v", p)
	}
	s.page.data.providers.stale = true
	s.settle()

	offer := "Let the Gate use FREE_AI for api.free.ai"
	if !s.shows("Key not bound to api.free.ai") && !s.showsPart("Key not bound to api.free.ai") {
		t.Fatalf("the row does not say the key is unbound; there is: %s", strings.Join(s.names(), " | "))
	}
	s.click(offer, semantic.Button)
	if !s.shows("Only you can let the Gate send FREE_AI to api.free.ai. Type Kura's passphrase so this window may add the binding.") {
		t.Fatalf("with Kura locked the press does not ask for the passphrase; there is: %s", strings.Join(s.names(), " | "))
	}
	s.write(demo.Passphrase)
	s.click("Unlock and bind", semantic.Button)
	s.await("the press says what it did", func() bool { return len(s.toasts) > 0 })
	bound := s.heldItem("FREE_AI").Bindings[0]
	if bound.Kind != "host" || bound.Host != "api.free.ai" || bound.Attach.Type != "bearer" || bound.Mode != wire.ModeAsk || bound.PathPrefix != "" {
		t.Fatalf("the binding is %+v", bound)
	}
	if !slices.ContainsFunc(s.toasts, func(toast string) bool { return toast == "The Gate may now send FREE_AI to api.free.ai." }) {
		t.Fatalf("nothing said what the press did: %q", s.toasts)
	}
	if p := s.provider("free-ai"); p.KeyState != keyStored {
		t.Fatalf("after the press the provider is %+v", p)
	}
	if s.page.providers.bind.dialog.Open {
		t.Fatal("the passphrase question stayed open after the bind")
	}
}

func TestTheDecidersKeyIsBoundByOnePressWhenKuraIsOpenHere(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes/decider"})
	s.unboundVariable("TYPESAFE_JEV", true)
	now[wire.GateDecider](s, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: wire.GateDeciderSettings{
		Kind: wire.DeciderSystemOne, Mode: "ambiguous", URL: "https://api.typesafe.ai", Key: "TYPESAFE_JEV", RemoteConsent: true}}, false)
	if d := s.decider(); d.KeyState != keyUnbound {
		t.Fatalf("the decider's key state is %q", d.KeyState)
	}
	p := &s.page.routes.decider
	p.seen = ""
	s.settle()
	s.click("Let the Gate use TYPESAFE_JEV for api.typesafe.ai", semantic.Button)
	s.await("the key is bound", func() bool { return len(s.heldItem("TYPESAFE_JEV").Bindings) == 1 })
	if p.bind.dialog.Open {
		t.Fatal("a window already proven to Kura was asked for the passphrase")
	}
	if bound := s.heldItem("TYPESAFE_JEV").Bindings[0]; bound.Host != "api.typesafe.ai" || bound.Attach.Type != "bearer" {
		t.Fatalf("the binding is %+v", bound)
	}
	if d := s.decider(); d.KeyState != keyStored {
		t.Fatalf("after the press the decider's key state is %q", d.KeyState)
	}
}
