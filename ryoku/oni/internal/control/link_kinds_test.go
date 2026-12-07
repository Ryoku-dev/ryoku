package control

import (
	"bufio"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/system/tools"
	"ryoku/oni/wire"
)

// shown is what the shell hears when l.Show(a) runs on a link.
func shown(t *testing.T, a wire.Approval) linkApproval {
	t.Helper()
	near, far := net.Pipe()
	defer near.Close()
	defer far.Close()
	l := newLink(nil, near)
	done := make(chan error, 1)
	go func() { done <- l.Show(a) }()
	line, err := bufio.NewReader(far).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var out linkApproval
	if err := json.Unmarshal(line, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestShowKeepsTheKindTheShellDraws(t *testing.T) {
	all := []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny}
	askDeny := []string{wire.VerdictOnce, wire.VerdictDeny}
	for name, c := range map[string]struct {
		a    wire.Approval
		want string
	}{
		"a harness permission stays agent":                 {wire.Approval{Kind: approve.KindAgent, Title: "omp wants to run a command.", Options: []string{wire.VerdictOnce, wire.VerdictAlways, wire.VerdictDeny}}, "agent"},
		"a harness permission of once or deny stays agent": {wire.Approval{Kind: approve.KindAgent, Title: "omp wants to run a command.", Options: askDeny}, "agent"},
		"an exec tool stays tool":                          {wire.Approval{Kind: approve.KindTool, Class: wire.ClassExec, Title: "Oni wants to run a program.", Options: all}, "tool"},
		"a browser page open stays tool":                   {wire.Approval{Kind: approve.KindTool, Class: wire.ClassBrowser, Title: "Oni wants to open a web page in your browser.", Subject: "ryoni tool browser show https://x.test", Options: all}, "tool"},
		"a stored item use stays use":                      {wire.Approval{Kind: approve.KindUse, Title: "Use it?", Options: askDeny}, "use"},
		"a browser site is a site":                         {wire.Approval{Kind: approve.KindTool, Class: wire.ClassBrowser, Title: tools.SiteTitlePrefix + "github.com in its own browser.", Subject: "github.com", Options: all}, "site"},
		"an acting plan is a plan":                         {wire.Approval{Kind: approve.KindTool, Class: wire.ClassInput, Title: "Oni wants to run a plan of 2 steps in gedit.", Subject: tools.PlanSubjectPrefix + "2 steps, 0a1b2c3d)", Options: all}, "plan"},
		"a reading plan is a plan":                         {wire.Approval{Kind: approve.KindTool, Class: wire.ClassScreenshot, Title: "Oni wants to run a plan of 1 steps in gedit.", Subject: tools.PlanSubjectPrefix + "1 steps, 0a1b2c3d)", Options: all}, "plan"},
		"an override only the person may give":             {wire.Approval{Kind: approve.KindTool, Class: wire.ClassInput, Title: "Oni wants to press a system shortcut, Super+L.", Subject: "ryoni tool desktop key", Options: askDeny}, "explicit"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := shown(t, c.a).Kind; got != c.want {
				t.Fatalf("the shell is told %q, want %q", got, c.want)
			}
		})
	}
}

func TestShowKeepsEveryStepOfAPlan(t *testing.T) {
	steps := make([]string, 33)
	for i := range steps {
		steps[i] = strings.Repeat("x", 40)
	}
	plan := wire.Approval{Kind: approve.KindTool, Class: wire.ClassInput, Title: "Oni wants to run a plan of 32 steps in gedit.",
		Subject: tools.PlanSubjectPrefix + "32 steps, 0a1b2c3d)", Detail: steps, Options: []string{wire.VerdictOnce, wire.VerdictDeny}}
	if got := shown(t, plan).Detail; len(got) != 33 {
		t.Fatalf("the shell is told %d of 33 lines of the plan", len(got))
	}
	plan.Class, plan.Subject = wire.ClassExec, "ls"
	if got := shown(t, plan).Detail; len(got) != approvalDetails {
		t.Fatalf("another approval carries %d lines", len(got))
	}
}
