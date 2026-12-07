package host

import (
	"os"
	"testing"
	"time"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
)

// watched stands in for a page and counts the times it is told to go.
type watched struct {
	pages.Page
	left int
}

func (w *watched) Leave() { w.left++ }

// onDemo is an area on Oni's demo daemon, the link up.
func onDemo(t *testing.T) (*Area, *demo.Daemon, *conn.Store) {
	t.Helper()
	dir, err := os.MkdirTemp("", "oni-host-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	daemon, err := demo.Start(demo.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(daemon.Close)
	store := conn.New(conn.Options{})
	store.Start()
	t.Cleanup(store.Close)
	await(t, "the demo answers", func() bool { return store.Snapshot().Phase == conn.Ready })
	return New(store, nil), daemon, store
}

func await(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("never happened: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestAPageHearsLeaveEachTimeItStopsBeingShown(t *testing.T) {
	a, daemon, store := onDemo(t)
	kura := &watched{Page: a.pages[a.index(pages.Kura)]}
	a.pages[a.index(pages.Kura)] = kura
	expect := func(want int, when string) {
		t.Helper()
		if kura.left != want {
			t.Fatalf("%s: the page was told to go %d times, want %d", when, kura.left, want)
		}
	}
	a.Open(pages.Kura)
	a.Attend(true)
	expect(0, "while it is shown")
	a.Open(pages.Kura + "/logins")
	a.Attend(true)
	expect(0, "a place inside the same page")
	a.Open(pages.Models)
	a.Attend(true)
	expect(1, "another page chosen")
	a.Open(pages.Kura)
	a.Attend(true)
	a.Attend(false)
	expect(2, "the area left for another destination")
	a.Attend(false)
	expect(2, "still away")
	a.Attend(true)
	a.Hide()
	expect(3, "the window hidden")
	a.Attend(true)
	daemon.Crash()
	await(t, "the link is lost", func() bool { return store.Snapshot().Phase == conn.Lost })
	a.Attend(true)
	expect(4, "the link lost")
}

func TestLeavingPutsTheQuestionAndTheDialogsAway(t *testing.T) {
	a, _, _ := onDemo(t)
	a.Open(pages.Knowledge)
	a.Attend(true)
	a.question = pages.Confirm{Title: "Clear the asks?"}
	a.confirm.Dialog.Open = true
	a.Attend(false)
	if a.confirm.Dialog.Open || a.question.Title != "" {
		t.Fatal("a question asked on a page out of sight stays")
	}
}

func TestARouteTheAreaDoesNotHaveIsItsOverview(t *testing.T) {
	a, _, _ := onDemo(t)
	for route, want := range map[string]string{
		"kura": "kura", "/models/usage/": "models/usage", "widgets": "widgets", "nowhere/at/all": pages.Overview,
	} {
		a.Open(route)
		if got := a.Route(); got != want {
			t.Errorf("route %q shows %q, want %q", route, got, want)
		}
	}
	a.Open(pages.Kura)
	a.Open("")
	if got := a.Route(); got != pages.Kura {
		t.Fatalf("an empty route moved the area to %q", got)
	}
}
