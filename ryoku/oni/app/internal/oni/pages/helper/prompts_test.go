package helper

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/wire"
)

// The rules are typed, saved to the daemon, and a change can be thrown
// away before it is saved.
func TestRules(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 1400)})
	s.page.Route("prompts")
	s.settle()
	s.want("None yet")
	s.focus("What every answer should follow")
	s.typeText("Answer in British English.")
	s.click("Save rules", semantic.Button)
	s.await("the daemon holds the rules", func() bool { return s.settings().Rules == "Answer in British English." })
	s.await("the card says they are in use", func() bool { return s.shows("In use") })

	s.focus("What every answer should follow")
	s.typeText(" Use metric units.")
	s.want("Discard changes")
	s.click("Discard changes", semantic.Button)
	s.settle()
	if got := s.page.prompts.rules.Text(); got != "Answer in British English." {
		t.Fatalf("discard left %q", got)
	}
	if s.shows("Discard changes") {
		t.Fatal("a discarded change still offers to be discarded")
	}
	if got := s.settings().Rules; got != "Answer in British English." {
		t.Fatalf("discard reached the daemon: %q", got)
	}
}

// Rules over the limit are counted in red and not sent.
func TestRulesOverTheLimit(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 1400)})
	s.page.Route("prompts")
	s.settle()
	long := strings.Repeat("a", wire.HelperRulesMax+4)
	s.page.prompts.rules.SetText(long)
	s.settle()
	s.want("4100 of 4096 bytes")
	s.click("Save rules", semantic.Button)
	s.settle()
	if got := s.settings().Rules; got != "" {
		t.Fatalf("rules over the limit were sent: %d bytes", len(got))
	}
}

// A built-in action's prompt is rewritten in its dialog beside the default,
// shown as the person's own, and returned to the default with one press.
func TestPromptEditAndReset(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 1400)})
	s.page.Route("prompts")
	s.settle()
	s.want("Translate the text between the fences into {{lang}}.")
	if s.shows("Your version") {
		t.Fatal("a fresh menu shows a rewritten prompt")
	}
	s.clickFirst("Edit", semantic.Button)
	s.await("the dialog opens on Translate", func() bool { return s.shows("Prompt for Translate") })
	s.want("Default prompt")
	s.press(key.Name("A"), key.ModShortcut)
	s.press(key.NameDeleteBackward, 0)
	s.typeText("Put this into {{lang}}, plainly. {{content}}")
	s.click("Save prompt", semantic.Button)
	s.await("the daemon holds the rewrite", func() bool {
		return s.settings().Prompts[wire.HelperActionTranslate] == "Put this into {{lang}}, plainly. {{content}}"
	})
	s.await("the row says it is the person's own", func() bool { return s.shows("Your version") })
	s.want("Put this into {{lang}}, plainly.")

	s.clickFirst("Reset to default", semantic.Button)
	s.await("the rewrite is gone", func() bool { return len(s.settings().Prompts) == 0 })
	s.await("the row is the default again", func() bool { return !s.shows("Your version") })
}

// A blank prompt is not sent; the dialog says to write one or reset it.
func TestPromptNeedsWords(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 1400)})
	s.page.Route("prompts")
	s.settle()
	s.clickFirst("Edit", semantic.Button)
	s.await("the dialog opens", func() bool { return s.shows("Prompt for Translate") })
	s.press(key.Name("A"), key.ModShortcut)
	s.press(key.NameDeleteBackward, 0)
	s.click("Save prompt", semantic.Button)
	s.settle()
	if n := len(s.settings().Prompts); n != 0 {
		t.Fatalf("a blank prompt was kept: %v", s.settings().Prompts)
	}
	s.want("Prompt for Translate")
}

// A saved action's prompt is changed in its own editor, from the list of
// prompts as well, and keeps its id.
func TestSavedActionFromPrompts(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(1180, 1400)})
	s.page.Route("prompts")
	s.settle()
	s.use("Edit", semantic.Button)
	s.await("the action editor opens", func() bool { return s.shows("Change action") })
	s.focus("What it does with the text")
	s.typeText(" Plainly.")
	s.click("Save action", semantic.Button)
	s.await("the action changed in place", func() bool {
		list := s.daemon.HelperSaved()
		return len(list) == 1 && list[0].ID == "saved-1" && strings.Contains(list[0].Prompt, "Plainly.")
	})
}

// focus presses a field of several lines on its first line, where its
// editor stands however few lines it holds.
func (s *stage) focus(name string) {
	s.t.Helper()
	node, ok := s.control(name, semantic.Editor)
	if !ok {
		s.t.Fatalf("no field on screen is called %q; there is: %s", name, strings.Join(s.names(), " | "))
	}
	s.clickAt(node.Desc.Bounds.Min.Add(image.Pt(24, 8)))
}
