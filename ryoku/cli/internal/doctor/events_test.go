package doctor

import (
	"bytes"
	"encoding/json"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"ryoku-cli/internal/findings"
)

func TestCheckIDsAreUniqueAndStable(t *testing.T) {
	seen := map[string]string{}
	for _, r := range reconcilers() {
		id := r.id()
		if !regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(id) || strings.Contains(id, "func") {
			t.Errorf("%q has id %q", r.name, id)
		}
		if other, dup := seen[id]; dup {
			t.Errorf("%q and %q share id %q", r.name, other, id)
		}
		seen[id] = r.name
	}
	if seen["limine-kernel-images"] == "" {
		t.Fatalf("ids moved: %v", seen)
	}
}

// A repair that leaves the problem in place is a warning, not a fix.
func TestRepairIsProvenByTheCheck(t *testing.T) {
	dismissalTestHome(t)
	stuck := true
	doctorReconcilers = func() []reconciler {
		return []reconciler{{"boot image", func(check bool) recResult {
			if check {
				if stuck {
					return wouldRes("image is stale").withFix("rebuild it")
				}
				return okRes("current")
			}
			return fixedRes("rebuilt the image")
		}}, {"quiet", func(bool) recResult { return okRes("fine") }}}
	}
	if got := runReconcilers(false)[0].res; got.status != recWarn || !strings.Contains(got.detail, "image is stale") || got.remedy != "rebuild it" {
		t.Fatalf("stuck repair = %+v", got)
	}
	if _, err := captureDoctor(t); err != nil {
		t.Fatal(err)
	}
	if run, err := findings.Load(); err != nil || len(run.Findings) != 2 || len(run.Open()) != 1 {
		t.Fatalf("saved run = %+v %v", run, err)
	}
	stuck = false
	// One check again: only its own line changes in the saved run.
	if _, err := captureDoctor(t, "--only", "boot-image"); err != nil {
		t.Fatal(err)
	}
	if run, _ := findings.Load(); len(run.Findings) != 2 || run.Findings[0].Status != "fixed" || len(run.Open()) != 0 {
		t.Fatalf("merged run = %+v", run)
	}
	if _, err := captureDoctor(t, "--only", "missing"); err == nil {
		t.Fatal("accepted an unknown check")
	}
}

// A label saved by an older release still hides its finding, and restores.
func TestDismissalSavedByLabelStillCounts(t *testing.T) {
	dismissalTestHome(t)
	doctorReconcilers = func() []reconciler {
		return []reconciler{{"two words", func(bool) recResult { return warnRes("x") }}}
	}
	if err := saveDismissals(dismissals{"two words": dismissalFor(warnRes("x"))}); err != nil {
		t.Fatal(err)
	}
	if got := runReconcilers(true)[0].res.status; got != recDismissed {
		t.Fatal(got.label())
	}
	if _, err := captureDoctor(t, "--restore", "two-words"); err != nil {
		t.Fatal(err)
	}
	if got := runReconcilers(true)[0].res.status; got != recWarn {
		t.Fatal(got.label())
	}
}

func runHosted(t *testing.T, script string, in io.Reader) ([]event, string) {
	t.Helper()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- hostRun(exec.Command("bash", "-c", script), in, &out) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the hosted run never ended")
	}
	var events []event
	for dec := json.NewDecoder(strings.NewReader(out.String())); dec.More(); {
		var e event
		if err := dec.Decode(&e); err != nil {
			t.Fatal(err)
		}
		events = append(events, e)
	}
	return events, out.String()
}

// The asker stands in for sudo: it reads from the terminal with echo off.
const asker = `for i in 1 2 3; do printf 'Password: ' >/dev/tty; IFS= read -rs p </dev/tty || { echo declined; exit 1; }
	echo >/dev/tty; [ "$p" = right-one ] && { echo "let in"; echo "bad $p"; echo '{"event":"finding","finding":{"id":"a","status":"fixed"}}' >&3; exit 0; }
	echo 'Sorry, try again.'; sleep 0.5; done; exit 1`

func TestHostedRunAsksForThePassword(t *testing.T) {
	in, answers := io.Pipe()
	go func() { _, _ = io.WriteString(answers, "wrong\nright-one\n") }()
	events, raw := runHosted(t, asker, in)
	asked, fixed := 0, false
	for _, e := range events {
		if e.Event == "password" {
			if e.Again != (asked > 0) {
				t.Errorf("request %d again=%t", asked, e.Again)
			}
			asked++
		}
		fixed = fixed || e.Finding != nil && e.Finding.Status == "fixed"
	}
	last := events[len(events)-1]
	if asked != 2 || !fixed || last.Event != "done" || !last.OK || !strings.Contains(raw, "let in") {
		t.Fatalf("asked=%d fixed=%t\n%s", asked, fixed, raw)
	}
	if strings.Contains(raw, "right-one") {
		t.Fatalf("the password is in the stream:\n%s", raw)
	}
}

func TestHostedRunEndsWhenTheWindowIsGone(t *testing.T) {
	events, raw := runHosted(t, asker, strings.NewReader(""))
	if last := events[len(events)-1]; last.Event != "done" || last.OK || !strings.Contains(raw, "declined") {
		t.Fatal(raw)
	}
}
