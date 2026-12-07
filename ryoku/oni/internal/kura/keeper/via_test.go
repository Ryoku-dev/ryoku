package keeper

import (
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// Via names a caller for people and is never what a grant is made for or
// found by.
func TestViaLabelsTheCallerButNeverKeysAGrant(t *testing.T) {
	for _, tc := range []struct {
		name         string
		who          wire.Requester
		label, grant string
	}{
		{"a session's harness", wire.Requester{Session: "s1", Harness: "omp", Exe: "/usr/bin/omp", Pid: 7}, "omp", "omp"},
		{"a program under a harness", wire.Requester{Exe: "/usr/bin/ryoni", Pid: 7, Via: "omp"}, "omp", "/usr/bin/ryoni"},
		{"a program alone", wire.Requester{Exe: "/usr/bin/ryoni", Pid: 7}, "ryoni", "/usr/bin/ryoni"},
		{"only a pid under a harness", wire.Requester{Pid: 7, Via: "omp"}, "omp", "process 7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := requesterLabel(tc.who); got != tc.label {
				t.Fatalf("label %q, want %q", got, tc.label)
			}
			if got := grantRequester(tc.who); got != tc.grant {
				t.Fatalf("grant key %q, want %q", got, tc.grant)
			}
		})
	}
}

// A session grant made for a harness is not honoured for another program
// in the same session that runs under the harness's name, and the approval
// it gets names the harness it ran under.
func TestAGrantIgnoresAProgramDressedAsItsHarness(t *testing.T) {
	h := newHarness(t)
	h.unlock()
	link := h.mustDial(wire.SideLink)
	use := func(who wire.Requester) string {
		return link.call(wire.OpLinkUseHTTP, wire.LinkUseHTTPArgs{
			Item: "ASK_KEY", Method: "GET", URL: "https://example.com/v1/echo", Role: wire.RoleAgent, Requester: who,
		}, nil).code()
	}
	h.control.setVerdict(wire.VerdictSession)
	if code := use(wire.Requester{Session: "s1", Harness: "omp", Exe: "/usr/bin/omp", Pid: 4242}); code != "" {
		t.Fatalf("the harness's own use answered %q", code)
	}
	granted := h.control.approvalCount()
	h.control.setVerdict(wire.VerdictDeny)
	if code := use(wire.Requester{Session: "s1", Harness: "omp", Exe: "/usr/bin/omp", Pid: 4242}); code != "" || h.control.approvalCount() != granted {
		t.Fatalf("the grant did not cover its own harness: %q", code)
	}
	if code := use(wire.Requester{Session: "s1", Exe: "/home/x/dressed", Pid: 5151, Via: "omp"}); code != wire.CodeDenied {
		t.Fatalf("a program under the harness's name used its grant: %q", code)
	}
	if title := h.control.lastApproval().Title; !strings.HasPrefix(title, "omp wants to use") {
		t.Fatalf("the approval for it reads %q", title)
	}
}
