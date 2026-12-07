package models

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// decider asks the daemon for the decider as it stands now.
func (s *stage) decider() wire.GateDecider {
	s.t.Helper()
	var got wire.GateDecider
	done := false
	conn.Call(s.store, wire.OpGateDecider, wire.Empty{}, func(d wire.GateDecider, err error) {
		if err != nil {
			s.t.Errorf("read the decider: %v", err)
		}
		got, done = d, true
	})
	s.await("the decider is read", func() bool { return done })
	return got
}

func TestTheAddFormSaysWhatItNeedsAndSendsOnlyWhenFilled(t *testing.T) {
	// a tall window: the form with every line it can say stands whole
	s := newStage(t, stageOptions{route: "providers/add", size: image.Pt(1100, 900)})
	f := &s.page.providers.form
	add := func(action, want string) {
		t.Helper()
		s.click(action, semantic.Button)
		if !s.shows(want) {
			t.Fatalf("pressing %s does not say %q; there is: %s", action, want, strings.Join(s.names(), " | "))
		}
	}
	add("Add provider", "Give the provider a name.")
	f.name.SetText("Ollama box")
	s.settle()
	add("Add provider", "Type the address of its API.")
	f.address.SetText("192.168.1.9:11434/v1")
	s.settle()
	add("Add provider", "The address must start with http:// or https:// and name a host.")
	f.address.SetText("http://192.168.1.9:11434/v1")
	s.settle()
	if f.key.Text() != "OLLAMA_BOX_API_KEY" || tiers[f.tier.Selected] != "free" {
		t.Fatalf("the form filled in %q and the tier %s", f.key.Text(), tiers[f.tier.Selected])
	}
	f.key.SetText("box key")
	s.settle()
	add("Add provider", "Name the Kura item that holds the key: capitals, digits and underscores, such as GROQ_API_KEY.")
	f.key.SetText("BOX_KEY")
	s.settle()
	add("Add provider", "That address is on this computer or a private network. Turn on Allow this address to let Oni reach it.")
	if s.provider("ollama-box").ID != "" {
		t.Fatal("a form that still needed something was sent")
	}
	f.private.Value = true
	s.settle()
	s.click("Add provider", semantic.Button)
	s.await("the endpoint is added", func() bool { return s.provider("ollama-box").ID != "" })
	if p := s.provider("ollama-box"); p.Tier != "free" || !p.AllowPrivate || p.Key != "BOX_KEY" || p.BaseURL != "http://192.168.1.9:11434/v1" || !p.Enabled {
		t.Fatalf("the endpoint was saved as %+v", p)
	}

	s.page.Route("providers/add")
	s.settle()
	f.kind.Selected = addServer
	s.settle()
	add("Add server", "Type the server's address, such as http://127.0.0.1:9931/v1.")
	f.address.SetText("http://127.0.0.1:8081/v1")
	s.settle()
	s.click("Add server", semantic.Button)
	s.await("the server is listed", func() bool { return s.provider("llamacpp-8081").Kind == wire.ProviderLocal })
}

func TestARemoteDeciderIsSavedOnlyAfterConsentNamingItsHost(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes/decider"})
	p := &s.page.routes.decider
	p.kind.Selected = 1
	s.settle()
	s.click("Use TypeSafe Jev", semantic.Button)
	s.click("Save decider", semantic.Button)
	q := s.question
	if q.Title != "Send messages to api.typesafe.ai?" || q.Action != "Send to api.typesafe.ai" || !strings.Contains(q.Body, "api.typesafe.ai") || !strings.Contains(q.Body, "4,000 characters") {
		t.Fatalf("the question does not name the host and what is sent: %+v", q)
	}
	if d := s.decider(); d.Settings.Kind != wire.DeciderLocal {
		t.Fatalf("the decider changed before the person confirmed: %+v", d.Settings)
	}
	s.click("Cancel", semantic.Button)
	if d := s.decider(); d.Settings.Kind != wire.DeciderLocal {
		t.Fatalf("a cancelled question saved the decider: %+v", d.Settings)
	}
	s.click("Save decider", semantic.Button)
	s.accept("Send to api.typesafe.ai")
	s.await("the decider is saved with consent", func() bool {
		d := s.decider()
		return d.Settings.Kind == wire.DeciderSystemOne && d.Settings.RemoteConsent && d.Active
	})

	// a decider on this computer is sent nothing off it, so nothing is asked
	s.question = pages.Confirm{}
	p.url.SetText("http://127.0.0.1:9931")
	s.settle()
	s.click("Save decider", semantic.Button)
	if s.question.Title != "" {
		t.Fatalf("a decider on this computer asked %q", s.question.Title)
	}
	s.await("the local address is saved", func() bool { return s.decider().Settings.URL == "http://127.0.0.1:9931" })
}

func TestTheTestBoxSaysWhatTheRulesAndTheDeciderSaid(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes/decider"})
	s.page.routes.decider.text.SetText("Compare two ways to store the settings and plan the move.")
	s.settle()
	s.click("Judge", semantic.Button)
	s.await("the judgement is shown", func() bool { return s.shows("Routing follows") })
	for _, words := range []string{"The rules", "The decider"} {
		if !s.shows(words) {
			t.Fatalf("the test box does not show %s; there is: %s", words, strings.Join(s.names(), " | "))
		}
	}
}
