package kura

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"ryoku/oni/app/internal/oni/demo"
)

func TestTheLockPaneOpensKuraWithThePassphraseByKeyboard(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.want("Kura is locked")
	s.typeText(demo.Passphrase)
	s.press(key.NameReturn)
	s.await("Kura opens", func() bool { return s.store.Snapshot().KuraOpen })
	s.await("the lists are read", func() bool { return s.page.d.loaded })
	s.wantNot("Kura is locked")
	s.want("DATABASE_URL")
}

func TestTheLockPaneOpensKuraByPointer(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.into("Passphrase")
	s.typeText(demo.Passphrase)
	s.button("Unlock")
	s.await("Kura opens", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })
	s.want("Kura itself")
}

func TestAWrongPassphraseIsSaidAndWrongTriesMakeKuraWait(t *testing.T) {
	s := newStage(t, stageOptions{})
	try := func(passphrase string) {
		t.Helper()
		s.typeText(passphrase)
		s.press(key.NameReturn)
		s.await("the keeper answers", func() bool { return !s.page.lock.busy })
	}
	try("not the passphrase")
	s.want("The passphrase is not right.")
	if s.store.Snapshot().KuraOpen {
		t.Fatal("a wrong passphrase opened Kura")
	}
	try("not the passphrase")
	try("not the passphrase")
	// the third wrong try starts the wait; the keeper says so to the next one, right or wrong
	try(demo.Passphrase)
	s.want("Too many wrong tries. Kura takes no passphrase for another 30\u00a0s. Each further wrong try doubles the wait.")
	if s.store.Snapshot().KuraOpen {
		t.Fatal("Kura opened while the keeper was making passphrases wait")
	}
	// nothing typed during the wait reaches the keeper
	s.typeText(demo.Passphrase)
	s.press(key.NameReturn)
	s.settle()
	if s.store.Snapshot().KuraOpen {
		t.Fatal("Kura opened while the keeper was making passphrases wait")
	}
	s.pass(31 * time.Second)
	s.await("the wait is over", func() bool { held, _ := s.page.guard.held(s.now); return !held })
	s.wantNot("Too many wrong tries.")

	// the count stayed, so one more wrong try waits twice as long
	try("not the passphrase")
	try(demo.Passphrase)
	s.want("another 60\u00a0s.")
	s.pass(61 * time.Second)
	s.await("the second wait is over", func() bool { held, _ := s.page.guard.held(s.now); return !held })
	s.unlock()
	s.want("Kura itself")
}

func TestTheLockPaneSaysWhyItAsksWhenKuraIsNotTheOneLastOpened(t *testing.T) {
	for _, test := range []struct {
		start string
		want  string
	}{
		{demo.KuraOther, "This is not the Kura this machine last opened. Type your passphrase to open it."},
		{demo.KuraOlder, "Kura's file is older than the one this machine last saved. Changes made since then are missing. Type your passphrase to open it."},
		{demo.KuraBackup, "Kura's main file could not be read, so Oni will open its backup copy."},
	} {
		t.Run(test.start, func(t *testing.T) {
			s := newStage(t, stageOptions{start: test.start})
			s.want(test.want)
			s.unlock()
			s.wantNot("Type your passphrase to open it.")
		})
	}
}

func TestKuraItselfSaysItOpenedItsBackupCopy(t *testing.T) {
	s := newStage(t, stageOptions{start: demo.KuraBackup})
	s.unlock()
	s.button("Kura itself")
	s.want("Kura's main file could not be read, so Oni opened its backup copy.")
}

func TestAPlainKuraSaysNothingAboutItsFile(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.wantNot("backup copy")
	s.wantNot("last opened")
	s.unlock()
	s.button("Kura itself")
	s.wantNot("backup copy")
}

func TestTheRecoveryCodeOpensKura(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.button("Use the recovery code")
	s.want("Recovery code")
	s.typeText("KURA-DEMO-7Q2M-XH4B-9RTV-C6NP-W3ZK-LD5F")
	s.press(key.NameReturn)
	s.await("Kura opens", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })
	s.want("Kura itself")
}

func TestKuraOpenToProgramsStillAsksThisWindow(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.daemon.KuraUnlockElsewhere()
	s.await("the keeper says it is unlocked", func() bool { return !s.store.Snapshot().Kura.Locked })
	s.want("Kura is open to your programs")
	s.wantNot("DATABASE_URL")
	s.typeText(demo.Passphrase)
	s.button("Open it here")
	s.await("Kura opens here", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })
	s.want("DATABASE_URL")
}

func TestLockNowSealsThePageAndForgetsWhatItRead(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.unlock()
	s.button("Lock Kura now")
	s.await("Kura locks", func() bool { return s.store.Snapshot().Kura.Locked })
	s.want("Kura is locked")
	s.wantNot("DATABASE_URL")
	if s.page.d.loaded || len(s.page.d.items) != 0 {
		t.Fatal("the page kept Kura's lists after it locked")
	}
}

func TestTheSealMovesOnceAndThenTheLockPaneIsStill(t *testing.T) {
	s := newStage(t, stageOptions{motion: true})
	s.unlock()
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("the open page asked for %d frames in thirty seconds at rest", frames)
	}
	s.button("Lock Kura now")
	s.await("Kura locks", func() bool { return s.store.Snapshot().Kura.Locked })
	if frames := s.idleFrames(3*time.Second, 30*time.Second); frames != 0 {
		t.Errorf("the lock pane asked for %d frames in thirty seconds at rest", frames)
	}
}
