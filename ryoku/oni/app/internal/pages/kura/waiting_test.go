package kura

import (
	"testing"

	"gioui.org/io/semantic"
)

func TestPressingCreateKuraBeforeItIsReadyGoesToWhatIsMissing(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	s.button("Create Kura")
	s.want("Type a passphrase of at least 8 characters first.")
	s.typeText("a long walk by the river")
	if got := s.page.setup.entry.first.Text(); got != "a long walk by the river" {
		t.Fatalf("the first field holds %q", got)
	}

	s.button("Create Kura")
	s.want("Type the same passphrase again first.")
	// the focus went to the field that needs input, so what is typed lands there
	s.typeText("a long walk by the river")
	if got := s.page.setup.entry.again.Text(); got != "a long walk by the river" {
		t.Fatalf("the second field holds %q", got)
	}
	s.button("Create Kura")
	s.await("the store is made", func() bool { return s.page.setup.step == stepCode })
	s.wantNot("Type the same passphrase again first.")
}

func TestPressingContinueBeforeTheCodeIsSavedSaysSo(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	s.typeText("a long walk by the river")
	s.into("Type it again")
	s.typeText("a long walk by the river")
	s.button("Create Kura")
	s.await("the store is made", func() bool { return s.page.setup.step == stepCode })
	s.button("Continue")
	s.want("Tick that you saved the code first.")
	if s.page.setup.step != stepCode {
		t.Fatal("Continue moved on before the code was saved")
	}
	s.click("I saved it somewhere safe", semantic.Switch)
	s.button("Continue")
	s.wantNot("Tick that you saved the code first.")
	if s.page.setup.step != stepDone {
		t.Fatal("Continue did not move on once the code was saved")
	}
}

func TestPressingReplaceWithNothingTypedTakesYouToTheField(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.openKey()
	s.button("Replace")
	s.want("Type or paste the new one first.")
	s.typeText("a-new-token")
	s.button("Replace")
	s.await("the keeper stores it", func() bool { return s.item(kindKey, "GITHUB_TOKEN").Size == len("a-new-token") })
	s.wantNot("Type or paste the new one first.")
}
