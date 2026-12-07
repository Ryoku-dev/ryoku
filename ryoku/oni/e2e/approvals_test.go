package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// toolScript is a harness that asks Oni to run a program through ryoni
// tool, as many times as its first argument says, in one session. Asked
// for its version, as the registry does, it does nothing.
const toolScript = `#!/bin/sh
case "$1" in -*|"") exit 0 ;; esac
i=0
while [ $i -lt "$1" ]; do
	ryoni tool exec /bin/echo approved-e2e
	echo "tool_exit=$?"
	i=$((i + 1))
done
`

// TestApprovals sends tool calls that need approval from a shielded
// harness: they show on the link with the harness as requester, the shell's
// answer decides them, a session answer covers the session's next identical
// call, and nothing but the app may answer through the admin socket.
func TestApprovals(t *testing.T) {
	h := newHome(t, map[string]any{"on": true})
	sh := newShell(t, h)
	sh.startBroker()
	script := filepath.Join(h.dir, "tools", "toolsh.sh")
	must(t, os.MkdirAll(filepath.Dir(script), 0o700))
	must(t, os.WriteFile(script, []byte(toolScript), 0o700))
	if r := h.ryoni(runOpts{}, "harness", "register", "toolsh", script, "Tool Harness", "--driver=generic"); r.code != 0 {
		t.Fatalf("register: %s", r)
	}
	count := func(out string) (ok, failed int) {
		for _, line := range strings.Split(out, "\n") {
			switch {
			case line == "tool_exit=0":
				ok++
			case strings.HasPrefix(line, "tool_exit="):
				failed++
			}
		}
		return
	}
	checkShown := func(t *testing.T, a linkApproval) {
		t.Helper()
		if a.Kind != "tool" || a.Title != "Oni wants to run a program." || a.Subject != "/bin/echo approved-e2e" ||
			!strings.HasPrefix(a.Requester, "Tool Harness (") || !strings.HasSuffix(a.Requester, ", shielded") ||
			a.Expires < time.Now().Unix() {
			t.Errorf("the approval on the link: %+v", a)
		}
	}

	t.Run("a denied call does not run", func(t *testing.T) {
		sh.setAnswer(func(linkApproval) string { return "deny" })
		before := len(sh.shown())
		r := h.ryoni(runOpts{}, "harness", "run", "toolsh", "--", "1")
		shown := sh.shown()[before:]
		if ok, failed := count(r.stdout); ok != 0 || failed != 1 || len(shown) != 1 || strings.Contains(r.stdout, "approved-e2e") {
			t.Fatalf("denied: %d shown, %s", len(shown), r)
		}
		checkShown(t, shown[0])
	})

	t.Run("a session answer covers the next identical call of the session", func(t *testing.T) {
		sh.setAnswer(func(linkApproval) string { return "session" })
		before := len(sh.shown())
		r := h.ryoni(runOpts{}, "harness", "run", "toolsh", "--", "2")
		shown := sh.shown()[before:]
		if ok, _ := count(r.stdout); ok != 2 || len(shown) != 1 || strings.Count(r.stdout, "approved-e2e") != 2 {
			t.Fatalf("two calls after a session answer: %d shown, %s", len(shown), r)
		}
		checkShown(t, shown[0])
		sh.setAnswer(func(linkApproval) string { return "once" })
		before = len(sh.shown())
		r = h.ryoni(runOpts{}, "harness", "run", "toolsh", "--", "1")
		if ok, _ := count(r.stdout); ok != 1 || len(sh.shown())-before != 1 {
			t.Errorf("a new session was covered by the last one's grant: %s", r)
		}
	})

	t.Run("only the app or the shell answers", func(t *testing.T) {
		sh.setAnswer(nil)
		before := len(sh.shown())
		done := make(chan result, 1)
		go func() { done <- h.ryoni(runOpts{}, "harness", "run", "toolsh", "--", "1") }()
		waitFor(t, 30*time.Second, "the approval on the link", func() bool { return len(sh.shown()) > before })
		a := sh.shown()[before]
		admin := h.dial(t, wire.SideAdmin)
		var pending wire.ApprovalsListResult
		mustCall(t, admin, wire.OpApprovalsList, wire.Empty{}, &pending)
		if len(pending.Pending) != 1 || pending.Pending[0].ID != a.ID {
			t.Errorf("approvals.list: %+v", pending)
		}
		err := call(t, admin, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: a.ID, Verdict: wire.VerdictOnce}, nil)
		if wire.CodeOf(err) != wire.CodeDenied {
			t.Errorf("approvals.answer from a program that is not the app: %v", err)
		} else {
			t.Logf("approvals.answer from the test process: %v", err)
		}
		r := h.ryoni(runOpts{}, "approvals")
		if r.code != 0 || !strings.Contains(r.stdout, a.ID) {
			t.Errorf("ryoni approvals: %s", r)
		}
		select {
		case r := <-done:
			t.Fatalf("the call finished before anyone allowed answered: %s", r)
		case <-time.After(500 * time.Millisecond):
		}
		sh.reply(a.ID, "deny")
		r = <-done
		if ok, failed := count(r.stdout); ok != 0 || failed != 1 {
			t.Errorf("after the shell denied it: %s", r)
		}
	})
}
