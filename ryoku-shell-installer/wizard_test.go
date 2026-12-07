package main

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

func TestGuidedWizardReachesReviewWithoutStartingInstall(t *testing.T) {
	base := planModelForKeys()
	m := newTUIModel(false, "main", "", "", planOverrides{}, sourceEditionChoices("Arch"))
	m.state, m.f, m.p, m.items, m.sel, m.w, m.h = "plan", base.f, base.p, base.items, base.sel, 80, 24
	if !strings.Contains(m.View().Content, "A desktop that feels like yours") {
		t.Fatal("guided welcome missing")
	}
	for range 4 {
		next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
		m = next.(model)
		if m.state != "plan" || m.eng != nil {
			t.Fatal("installation started before review confirmation")
		}
	}
	if !strings.Contains(m.View().Content, "Review your choices") {
		t.Fatal("review missing")
	}
}

func TestGuidedReviewRequiresVisibleConfirmation(t *testing.T) {
	base := planModelForKeys()
	m := newTUIModel(true, "main", "", "", planOverrides{}, sourceEditionChoices("Arch"))
	m.state, m.f, m.p, m.items, m.sel, m.w, m.h = "plan", base.f, base.p, base.items, base.sel, 80, 24
	for range 5 {
		next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
		m = next.(model)
	}
	if !m.confirm || m.eng != nil {
		t.Fatal("review must ask before starting")
	}
	if screen := m.View().Content; !strings.Contains(screen, "Start the dry run?") {
		t.Fatalf("confirmation missing: %s", screen)
	}
	next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: 'n', Text: "n"}))
	m = next.(model)
	if m.confirm || m.eng != nil {
		t.Fatal("cancel should return to review")
	}
}

func TestDryRunCompletionCannotOfferOrTriggerReboot(t *testing.T) {
	m := newTUIModel(true, "hyperion", "", "", planOverrides{}, sourceEditionChoices("Arch"))
	m.state, m.w, m.h = "done", 80, 24
	screen := m.View().Content
	if !strings.Contains(screen, "Dry run complete") || strings.Contains(screen, "reboot now") || strings.Contains(screen, "desktop is installed") {
		t.Fatalf("misleading dry run completion: %s", screen)
	}
	next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: 'r', Text: "r"}))
	if next.(model).exitReboot {
		t.Fatal("dry run offered reboot")
	}
}

func TestGuidedWizardSelectsOptionalApps(t *testing.T) {
	base := planModelForKeys()
	m := newTUIModel(true, "hyperion", "", "", planOverrides{}, sourceEditionChoices("Arch"))
	m.state, m.f, m.p, m.items, m.w, m.h = "plan", base.f, base.p, base.items, 80, 24
	m.wizardPage = 2
	m.wizardSelectFirst()
	for _, name := range []string{"Ryoni", "Valen"} {
		found := false
		for range len(m.wizardGroups()) {
			for _, index := range m.wizardIndices() {
				if m.items[index].label == name {
					found = true
					m.sel = index
					next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeySpace}))
					m = next.(model)
					if !*m.items[index].on {
						t.Fatalf("%s was not selected", name)
					}
				}
			}
			if found {
				break
			}
			next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
			m = next.(model)
		}
		if !found {
			t.Fatalf("%s missing from guided apps", name)
		}
	}
	edition, selections := m.p.choiceEdition(), m.p.componentSelections()
	if downloads := strings.Join(edition.SelectedDownloads(selections), ","); downloads != "valen" {
		t.Fatalf("chosen downloads = %s", downloads)
	}
	if firstLogin := strings.Join(edition.SelectedFirstLogin(selections), ","); firstLogin != "ryoni" {
		t.Fatalf("chosen first-login components = %s", firstLogin)
	}
}
