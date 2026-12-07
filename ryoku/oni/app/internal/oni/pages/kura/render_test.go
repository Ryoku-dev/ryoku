package kura

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/demo"
)

// renderDir is where the pictures of the page's states go. Unset, the
// render tests do not run: they need a GPU the other tests do not.
const renderDirEnv = "KURA_RENDER_DIR"

// shot writes the stage's last frame as a PNG.
func (s *stage) shot(name string) {
	s.t.Helper()
	dir := os.Getenv(renderDirEnv)
	window, err := headless.NewWindow(s.size.X, s.size.Y)
	if err != nil {
		s.t.Fatalf("create the headless renderer: %v", err)
	}
	defer window.Release()
	s.frame()
	if err := window.Frame(&s.ops); err != nil {
		s.t.Fatalf("render the frame: %v", err)
	}
	picture := image.NewRGBA(image.Rectangle{Max: s.size})
	if err := window.Screenshot(picture); err != nil {
		s.t.Fatalf("capture the frame: %v", err)
	}
	file, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		s.t.Fatal(err)
	}
	if err := png.Encode(file, picture); err != nil {
		s.t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		s.t.Fatal(err)
	}
}

// looks are the two the brief wants every state in.
var looks = map[string]look.Choice{
	"lithic-dark":  {Mode: "dark", Design: "lithic", Colours: "ryoku"},
	"lithic-light": {Mode: "light", Design: "lithic", Colours: "ryoku"},
}

// others are the designs the main state is also drawn in.
var others = map[string]look.Choice{
	"material-dark-wallpaper": {Mode: "dark", Design: "material", Colours: "wallpaper"},
	"adwaita-dark-wallpaper":  {Mode: "dark", Design: "adwaita", Colours: "wallpaper"},
	"fluent-dark-wallpaper":   {Mode: "dark", Design: "fluent", Colours: "wallpaper"},
}

func needRenders(t *testing.T) {
	t.Helper()
	if os.Getenv(renderDirEnv) == "" {
		t.Skip("set " + renderDirEnv + " to draw the page's states")
	}
}

// openKey unlocks and selects the key the pictures show.
func (s *stage) openKey() {
	s.t.Helper()
	s.unlock()
	s.button("Keys")
	s.button("GITHUB_TOKEN")
}

func TestRenderStates(t *testing.T) {
	needRenders(t)
	for name, choice := range looks {
		t.Run(name, func(t *testing.T) {
			t.Run("setup", func(t *testing.T) {
				s := newStage(t, stageOptions{fresh: true, look: choice})
				s.shot("kura-setup-1-" + name)
				s.typeText("a long walk by the river")
				s.into("Type it again")
				s.typeText("a long walk by the river")
				s.press(key.NameReturn)
				s.await("the store is made", func() bool { return s.page.setup.step == stepCode })
				s.shot("kura-setup-2-" + name)
				s.click("I saved it somewhere safe", semantic.Switch)
				s.button("Continue")
				s.shot("kura-setup-3-" + name)
			})
			t.Run("locked", func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice})
				s.shot("kura-locked-" + name)
				s.typeText("not the passphrase")
				s.press(key.NameReturn)
				s.await("the keeper answers", func() bool { return !s.page.lock.busy })
				s.shot("kura-wrong-" + name)
			})
			t.Run("key", func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice})
				s.openKey()
				s.shot("kura-key-" + name)
				s.button("Reveal")
				s.shot("kura-reveal-dialog-" + name)
				s.typeText(demo.Passphrase)
				s.press(key.NameReturn)
				s.await("the value is shown", func() bool { return s.page.reveal.value() != "" })
				s.shot("kura-revealed-" + name)
				s.button("Seal it now")
				s.button("Add a place")
				s.shot("kura-binding-editor-" + name)
			})
			t.Run("login", func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice})
				s.unlock()
				s.button("Logins")
				s.button("GitHub")
				s.shot("kura-login-" + name)
			})
			t.Run("variables", func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice})
				s.unlock()
				s.shot("kura-variables-" + name)
			})
			t.Run("import", func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice})
				writeEnvFile(t)
				s.unlock()
				s.button("Kura itself")
				s.shot("kura-itself-" + name)
				s.scrollTo("Import a .env file")
				s.into("File")
				s.typeText("~/Work/site/.env")
				s.press(key.NameReturn)
				s.settle()
				s.shot("kura-import-preview-" + name)
			})
		})
	}
}

func TestRenderOtherDesigns(t *testing.T) {
	needRenders(t)
	for name, choice := range others {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, stageOptions{look: choice})
			s.shot("kura-locked-" + name)
			s.openKey()
			s.shot("kura-key-" + name)
		})
	}
	t.Run("medium", func(t *testing.T) {
		s := newStage(t, stageOptions{size: image.Pt(900, 640)})
		s.openKey()
		s.shot("kura-key-medium")
		s.button("Kura itself")
		s.shot("kura-itself-medium")
	})
	t.Run("small", func(t *testing.T) {
		s := newStage(t, stageOptions{size: image.Pt(760, 560)})
		s.shot("kura-locked-small")
		s.openKey()
		s.shot("kura-key-small")
		s.button("Keys")
		s.shot("kura-list-small")
	})
}

// TestRenderMore draws the states the brief does not name but a person
// meets: the wait after three wrong tries, Kura open to programs only, the
// seal half way, a draft, a one-time code, the passphrase dialogs and an
// empty store.
func TestRenderMore(t *testing.T) {
	needRenders(t)
	for name, choice := range looks {
		t.Run("held-"+name, func(t *testing.T) {
			s := newStage(t, stageOptions{look: choice})
			// the third wrong try starts the wait; the next try is told so
			for range 4 {
				s.typeText("not the passphrase")
				s.press(key.NameReturn)
				s.await("the keeper answers", func() bool { return !s.page.lock.busy })
			}
			s.shot("kura-held-" + name)
		})
		for _, start := range []string{demo.KuraBackup, demo.KuraOther, demo.KuraOlder} {
			t.Run("file-"+start+"-"+name, func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice, start: start})
				s.shot("kura-file-" + start + "-" + name)
			})
		}
		t.Run("itself-backup-"+name, func(t *testing.T) {
			s := newStage(t, stageOptions{look: choice, start: demo.KuraBackup})
			s.unlock()
			s.button("Kura itself")
			s.shot("kura-itself-backup-" + name)
		})
	}
	t.Run("elsewhere", func(t *testing.T) {
		s := newStage(t, stageOptions{})
		s.daemon.KuraUnlockElsewhere()
		s.await("the keeper says it is unlocked", func() bool { return !s.store.Snapshot().Kura.Locked })
		s.shot("kura-open-elsewhere-lithic-dark")
	})
	t.Run("seal", func(t *testing.T) {
		s := newStage(t, stageOptions{motion: true})
		s.typeText(demo.Passphrase)
		s.press(key.NameReturn)
		s.await("the lists are read", func() bool { return s.store.Snapshot().KuraOpen && s.page.d.loaded })
		// the press is queued by hand: the stage's own click waits for rest, and rest is after the motion
		node, ok := s.control("Lock Kura now", semantic.Button)
		if !ok {
			t.Fatal("no lock control")
		}
		bounds := node.Desc.Bounds
		position := f32.Pt(float32(bounds.Min.X+bounds.Max.X)/2, float32(bounds.Min.Y+bounds.Max.Y)/2)
		s.queue(
			pointer.Event{Kind: pointer.Move, Position: position},
			pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: position},
			pointer.Event{Kind: pointer.Release, Position: position},
		)
		for range 4000 {
			if !s.page.d.open {
				break
			}
			time.Sleep(time.Millisecond)
			s.frame()
		}
		for range 9 {
			s.frame()
		}
		s.shot("kura-seal-closing-lithic-dark")
	})
	t.Run("draft", func(t *testing.T) {
		s := newStage(t, stageOptions{})
		s.unlock()
		s.button("Logins")
		s.button("Add a login")
		s.typeText("Forgejo")
		s.shot("kura-draft-login-lithic-dark")
	})
	t.Run("code", func(t *testing.T) {
		s := newStage(t, stageOptions{})
		s.unlock()
		s.button("Logins")
		s.button("GitHub")
		s.button("Show the code")
		s.typeText(demo.Passphrase)
		s.press(key.NameReturn)
		s.await("the code is shown", func() bool { return s.page.reveal.value() != "" })
		s.pass(6 * time.Second)
		s.shot("kura-login-code-lithic-dark")
	})
	t.Run("passphrase", func(t *testing.T) {
		s := newStage(t, stageOptions{})
		s.unlock()
		s.button("Kura itself")
		s.button("Change")
		s.shot("kura-change-passphrase-lithic-dark")
		s.press(key.NameEscape)
		s.button("Unlock when I log in")
		s.shot("kura-unlock-at-login-lithic-dark")
		s.press(key.NameEscape)
		s.button("Make a new code")
		s.typeText(demo.Passphrase)
		s.press(key.NameReturn)
		s.await("the new code is shown", func() bool { return s.page.fresh.dialog.Open })
		s.shot("kura-new-recovery-code-lithic-dark")
	})
	t.Run("protects", func(t *testing.T) {
		s := newStage(t, stageOptions{})
		s.unlock()
		s.button("Kura itself")
		s.scrollTo("Standing permissions")
		s.shot("kura-protects-lithic-dark")
	})
	t.Run("uses", func(t *testing.T) {
		s := newStage(t, stageOptions{})
		s.openKey()
		s.scrollTo("Details")
		s.shot("kura-key-details-uses-lithic-dark")
	})
	t.Run("empty", func(t *testing.T) {
		s := newStage(t, stageOptions{fresh: true})
		s.typeText("a long walk by the river")
		s.into("Type it again")
		s.typeText("a long walk by the river")
		s.press(key.NameReturn)
		s.await("the store is made", func() bool { return s.page.setup.step == stepCode })
		s.click("I saved it somewhere safe", semantic.Switch)
		s.button("Continue")
		s.button("Open Kura")
		s.await("the lists are read", func() bool { return s.page.d.loaded })
		s.shot("kura-empty-lithic-dark")
	})
}

// writeEnvFile puts a .env file in the test's home folder, where the
// import's path points.
func writeEnvFile(t *testing.T) {
	t.Helper()
	dir := filepath.Join(os.Getenv("HOME"), "Work", "site")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	text := "# site\nexport STRIPE_SECRET_KEY=sk_test_one\nUMAMI_TOKEN='two words'\nPLAUSIBLE_KEY=three\n" +
		"RESEND_API_KEY=\"four\\nlines\"\nPUBLIC_SITE_URL=https://example.org # the address\nTURNSTILE_SECRET=six\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
