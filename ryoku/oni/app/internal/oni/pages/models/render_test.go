package models

import (
	"image"
	"os"
	"testing"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/demo"
)

// TestRenders draws the page's states into ONI_MODELS_RENDERS, reaching
// each one the way a person does. It is how the states only a hand reaches
// (a drag in progress, a token on show, an unlocked Kura) get looked at;
// without the variable it is skipped.
func TestRenders(t *testing.T) {
	if os.Getenv("ONI_MODELS_RENDERS") == "" {
		t.Skip("set ONI_MODELS_RENDERS to a directory to draw the page's states into it")
	}
	looks := map[string]look.Choice{
		"lithic-dark":  {Mode: "dark", Design: "lithic", Colours: "ryoku"},
		"lithic-light": {Mode: "light", Design: "lithic", Colours: "ryoku"},
	}
	for name, choice := range looks {
		t.Run(name, func(t *testing.T) {
			for _, tab := range tabIDs {
				s := newStage(t, stageOptions{look: choice, route: tab})
				s.png("models-page-" + tab + "-" + name)
			}

			s := newStage(t, stageOptions{look: choice, route: "providers/add"})
			s.png("models-page-provider-add-" + name)

			s = newStage(t, stageOptions{look: choice, route: "providers/mistral/key"})
			s.png("models-page-key-locked-" + name)
			s.write(demo.Passphrase)
			s.click("Unlock", semantic.Button)
			s.await("Kura opens to the window", func() bool { return s.store.Snapshot().KuraOpen })
			s.png("models-page-key-entry-" + name)

			s = newStage(t, stageOptions{look: choice, route: "providers"})
			unlock(t, s)
			s.png("models-page-providers-unlocked-" + name)
			s.click("Anthropic", semantic.Button)
			s.png("models-page-provider-anthropic-" + name)
			s.click("OpenRouter", semantic.Button)
			s.png("models-page-provider-openrouter-" + name)

			s = newStage(t, stageOptions{look: choice, route: "routes/smart"})
			handle := centre(s.must("Move Claude Sonnet 4.5", semantic.Button))
			s.hold(handle, handle.Add(image.Pt(0, 52)))
			s.png("models-page-route-reorder-" + name)
			s.release(handle.Add(image.Pt(0, 52)))

			s = newStage(t, stageOptions{look: choice, route: "routes/review"})
			s.png("models-page-route-own-" + name)

			s = newStage(t, stageOptions{look: choice, route: "clients/new"})
			s.write("Backup script")
			s.click("Make client", semantic.Button)
			s.await("the token is shown", func() bool { return s.shows("Copy token") })
			s.png("models-page-client-token-" + name)

			s = newStage(t, stageOptions{look: choice, route: "clients/claude"})
			s.png("models-page-client-claude-" + name)

			s = newStage(t, stageOptions{look: choice, route: "providers", Options: demo.Options{Fresh: true}})
			s.png("models-page-first-run-" + name)
			s.click("Cerebras", semantic.Button)
			s.png("models-page-first-run-keyed-" + name)

			s = newStage(t, stageOptions{look: choice, route: "providers", size: image.Pt(700, 504)})
			s.png("models-page-compact-" + name)
		})
	}
}

// unlock opens Kura with the demo's passphrase through the daemon, as the
// desktop's own prompt would.
func unlock(t *testing.T, s *stage) {
	t.Helper()
	done := false
	s.store.KuraUnlock(demo.Passphrase, "", func(err error) {
		if err != nil {
			t.Errorf("unlock Kura: %v", err)
		}
		done = true
	})
	s.await("Kura unlocks", func() bool { return done && !s.store.Snapshot().Gate.KuraLocked })
}
