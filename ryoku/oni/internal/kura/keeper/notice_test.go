package keeper

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

func (f *fakeControl) noticeList() []wire.NotifyArgs {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.notices)
}

// checkNotices fails when any notice carries a stored value or the
// passphrase.
func checkNotices(t *testing.T, notices []wire.NotifyArgs) {
	t.Helper()
	for _, n := range notices {
		for _, s := range append(secrets, fixture.recovery) {
			if strings.Contains(n.Title, s) || strings.Contains(n.Body, s) {
				t.Fatalf("a notice carried a stored value or the passphrase: %+v", n)
			}
		}
		if n.Level != "warn" {
			t.Fatalf("a notice has level %q", n.Level)
		}
	}
}

func TestATracerIsToldOncePerProcess(t *testing.T) {
	h := newHarness(t)
	link := h.mustDial(wire.SideLink)
	steps := []struct {
		pid     int32
		notices int
	}{
		{4242, 1}, // first refusal: one notice with the pid
		{4242, 1}, // the same tracer again: none
		{-1, 2},   // the status cannot be read: one, without a pid
		{5151, 3}, // another tracer: one more
	}
	for _, step := range steps {
		h.tracer.Store(step.pid)
		if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied {
			t.Fatalf("a traced unlock answered %q", code)
		}
		// each later step waits for its own notice, so a notice the step
		// before should not have sent would be counted by now
		h.waitFor("the notices", func() bool { return len(h.control.noticeList()) >= step.notices })
	}
	notices := h.control.noticeList()
	if len(notices) != 3 {
		t.Fatalf("%d notices were sent: %+v", len(notices), notices)
	}
	want := []wire.NotifyArgs{
		{Level: "warn", Title: "Kura did not unlock.", Body: "Process 4242 is tracing Oni's keeper, and a tracer can read its memory. Close the debugger or tracer and try again."},
		{Level: "warn", Title: "Kura did not unlock.", Body: "Oni cannot tell whether another program is tracing its keeper, so Kura stays locked."},
		{Level: "warn", Title: "Kura did not unlock.", Body: "Process 5151 is tracing Oni's keeper, and a tracer can read its memory. Close the debugger or tracer and try again."},
	}
	if !slices.Equal(notices, want) {
		t.Fatalf("the notices are %+v", notices)
	}
	checkNotices(t, notices)
}

func TestANoticeNeverHoldsUpTheUse(t *testing.T) {
	h := newHarness(t)
	h.control.mu.Lock()
	h.control.swallowNotify = true
	h.control.mu.Unlock()
	link := h.mustDial(wire.SideLink)
	h.tracer.Store(4242)
	start := time.Now()
	a := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1")
	if a.code() != wire.CodeDenied || !strings.Contains(a.reply.Error.Message, "tracing") {
		t.Fatalf("the traced use answered %+v", a.reply.Error)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the refusal waited %v on a notice control never answered", took)
	}
	h.waitFor("the notice", func() bool { return len(h.control.noticeList()) == 1 })
}

// startOnBackup makes the main file unreadable and leaves a good backup,
// before the keeper starts.
func startOnBackup(t *testing.T) harnessOption {
	return func(*config) {
		raw, err := os.ReadFile(paths.KuraDB())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(paths.KuraDB()+".bak", raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(paths.KuraDB(), []byte("not a store"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestABackupCopyIsToldOnce(t *testing.T) {
	h := newHarness(t, startOnBackup(t))
	h.waitFor("the backup notice", func() bool { return len(h.control.noticeList()) == 1 })
	admin := h.unlock()
	var st wire.KuraState
	admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &st)
	// the main file goes bad again, and the next unlock reads the backup
	if err := os.WriteFile(paths.KuraDB(), []byte("not a store"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.unlock()
	admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(t, &st)
	// a later notice of another cause orders everything sent before it
	h.tracer.Store(4242)
	h.httpUse(h.mustDial(wire.SideLink), "API_KEY", wire.RoleAgent, "s1")
	h.waitFor("the tracer notice", func() bool { return len(h.control.noticeList()) >= 2 })
	notices := h.control.noticeList()
	if len(notices) != 2 || notices[0] != (wire.NotifyArgs{Level: "warn", Title: "Kura opened its backup copy.",
		Body: "Kura's main file could not be read. What you saved last may be missing, and the next save writes a fresh main file."}) {
		t.Fatalf("the notices are %+v", notices)
	}
	checkNotices(t, notices)
}

func TestTheUnlockPromptSaysWhyThePassphraseIsAsked(t *testing.T) {
	cases := []struct {
		name  string
		opts  []harnessOption
		setup func(h *harness)
		want  string
	}{
		{name: "normal"},
		{name: "backup", opts: []harnessOption{startOnBackup(t)},
			want: "Kura's main file could not be read, so this is its backup copy."},
		{name: "other", setup: func(h *harness) {
			admin := h.unlock()
			admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(h.t, &wire.KuraState{})
			other := h.dir + "/other.db"
			v, _, err := store.Create(other, "", []byte(testPassphrase))
			if err != nil {
				h.t.Fatal(err)
			}
			v.Lock()
			raw, err := os.ReadFile(other)
			if err != nil {
				h.t.Fatal(err)
			}
			if err := os.WriteFile(paths.KuraDB(), raw, 0o600); err != nil {
				h.t.Fatal(err)
			}
		}, want: "This is not the Kura this computer last opened, so it opens only with your passphrase."},
		{name: "older", setup: func(h *harness) {
			admin := h.unlock()
			earlier, err := os.ReadFile(paths.KuraDB())
			if err != nil {
				h.t.Fatal(err)
			}
			put := wire.ItemInput{Kind: "key", Name: "LATER_KEY", Value: new("later-value-0042")}
			admin.call(wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: put}, nil).decode(h.t, &wire.Item{})
			admin.call(wire.OpKuraLock, wire.Empty{}, nil).decode(h.t, &wire.KuraState{})
			if err := os.WriteFile(paths.KuraDB(), earlier, 0o600); err != nil {
				h.t.Fatal(err)
			}
		}, want: "This Kura is older than the one this computer last saved, so it opens only with your passphrase."},
	}
	reasons := []string{
		"Kura's main file could not be read, so this is its backup copy.",
		"This is not the Kura this computer last opened, so it opens only with your passphrase.",
		"This Kura is older than the one this computer last saved, so it opens only with your passphrase.",
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, c.opts...)
			if c.setup != nil {
				c.setup(h)
			}
			h.setPrompt(scriptAnswer{Cancel: true})
			link := h.mustDial(wire.SideLink)
			if code := h.httpUse(link, "API_KEY", wire.RoleAgent, "s1").code(); code != wire.CodeDenied {
				t.Fatalf("the cancelled unlock answered %q", code)
			}
			prompts := h.prompts()
			if len(prompts) != 1 || len(prompts[0].Asks) != 1 {
				t.Fatalf("the prompt ran as %+v", prompts)
			}
			lines := prompts[0].Asks[0].Lines
			found := slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return !slices.Contains(reasons, l) })
			switch {
			case c.want == "" && len(found) != 0:
				t.Fatalf("a normal store added %q", found)
			case c.want != "" && !slices.Equal(found, []string{c.want}):
				t.Fatalf("the prompt's lines are %q", lines)
			}
		})
	}
}
