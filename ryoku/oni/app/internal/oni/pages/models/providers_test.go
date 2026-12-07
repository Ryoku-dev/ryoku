package models

import (
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// provider asks the daemon for one provider as it stands now.
func (s *stage) provider(id string) wire.Provider {
	s.t.Helper()
	var got wire.GateProvidersResult
	done := false
	s.store.GateProviders(func(result wire.GateProvidersResult, err error) {
		if err != nil {
			s.t.Errorf("read the providers: %v", err)
		}
		got, done = result, true
	})
	s.await("the providers are read", func() bool { return done })
	for _, p := range got.Providers {
		if p.ID == id {
			return p
		}
	}
	return wire.Provider{}
}

func (s *stage) description(label string) string {
	s.t.Helper()
	for _, node := range s.nodes() {
		if node.Desc.Label == label && node.Desc.Description != "" {
			return node.Desc.Description
		}
	}
	s.t.Fatalf("nothing on screen is called %q; there is: %s", label, strings.Join(s.names(), " | "))
	return ""
}

func TestAKeyIsStoredWithKuraLockedByPointer(t *testing.T) {
	const secret = "msk-live-0123456789abcdef"
	s := newStage(t, stageOptions{})
	s.click("Mistral", semantic.Button)
	s.click("Add key", semantic.Button)
	if !s.shows("Kura is locked. Type its passphrase to unlock it, and then the key can be stored.") {
		t.Fatalf("with Kura locked the dialog does not ask to unlock first; there is: %s", strings.Join(s.names(), " | "))
	}
	if _, ok := s.control("Key", semantic.Editor); ok {
		t.Fatal("the key can be typed before Kura is unlocked")
	}
	s.write("not the passphrase")
	s.click("Unlock", semantic.Button)
	s.await("the wrong passphrase is refused", func() bool { return s.shows("The passphrase is not right.") })
	// the refused passphrase is selected whole, so deleting or typing starts it again
	if start, end := s.page.providers.key.pass.Selection(); start == end {
		t.Error("a wrong passphrase is not selected for retyping")
	}
	s.press(key.NameDeleteBackward, 0)
	s.write(demo.Passphrase)
	s.click("Unlock", semantic.Button)
	s.await("the key field is shown", func() bool { _, ok := s.control("Key", semantic.Editor); return ok })
	s.write(secret)
	s.click("Store key", semantic.Button)
	s.await("Mistral has its key", func() bool { return s.provider("mistral").KeyState == keyStored })
	if s.shows("Store key") {
		t.Error("the dialog stays open after the key was stored")
	}
	if got := s.must("Mistral", semantic.Button).Desc.Description; got != "Key in Kura" {
		t.Errorf("with its key stored, Mistral says %q", got)
	}
	for _, name := range s.names() {
		if strings.Contains(name, secret) {
			t.Fatalf("the key is on screen: %q", name)
		}
	}
	if text := s.page.providers.key.value.Text(); text != "" {
		t.Error("the dialog keeps the key after storing it")
	}
	if len(s.toasts) == 0 || !strings.Contains(s.toasts[len(s.toasts)-1], "Mistral") {
		t.Errorf("no word that the key was stored: %v", s.toasts)
	}
}

func TestEscapeLeavesTheKeyDialogWithNothingStored(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Mistral", semantic.Button)
	s.click("Add key", semantic.Button)
	s.write("half a passphrase")
	s.press(key.NameEscape, 0)
	if _, ok := s.control("Kura passphrase", semantic.Editor); ok {
		t.Fatal("Escape did not close the dialog")
	}
	if s.provider("mistral").KeyState != keyMissing {
		t.Error("a key appeared without being stored")
	}
}

func TestAProviderIsAddedByKeyboard(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.tabTo("the add button", &s.page.providers.add.Clickable)
	s.press(key.NameReturn, 0)
	s.write("Spare")
	s.press(key.NameTab, 0)
	s.write("https://spare.example/v1")
	s.press(key.NameReturn, 0)
	s.await("the provider exists", func() bool { return s.provider("spare").ID != "" })
	if s.shows("Add provider") {
		t.Error("the dialog stays open after the provider was added")
	}
}

func TestWithNoProviderOnTheHeadSaysWhatTheGateWouldAnswer(t *testing.T) {
	const words = "No model provider is switched on. Turn on one found on this machine, or add a key for a hosted one, in the list below."
	fresh := newStage(t, stageOptions{Options: demo.Options{Fresh: true}})
	if !fresh.shows(words) {
		t.Fatalf("with no provider on the head does not say so; there is: %s", strings.Join(fresh.names(), " | "))
	}
	s := newStage(t, stageOptions{})
	if s.shows(words) {
		t.Fatal("the sentence shows while providers are on")
	}
}
