package main

import (
	"encoding/json"
	"log"
	"os/exec"
	"strings"
	"sync"
)

// Adding Ryoku's browser extension when Oni Helper is turned on, and taking it
// back when it is turned off. The work is `ryoku-host oni-helper install|remove`,
// run as the person: it writes the per-user files itself and asks polkit for
// the system part a browser needs (a Firefox policy), so a prompt appears only
// because the person just flipped the switch. The daemon acts on a flip it
// sees, never on the state it starts with, so a login never prompts; doctor
// repairs a box where the flip could not finish.

// browserHelperRun runs one ryoku-host oni-helper verb; tests replace it.
var browserHelperRun = func(verb string) error {
	out, err := exec.Command("ryoku-host", "oni-helper", verb).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			log.Printf("oni helper: browser extension %s: %s", verb, msg)
		}
	}
	return err
}

type browserInstallState struct {
	mu      sync.Mutex
	seen    bool // the first frame only records the state
	want    bool // the state last asked for
	done    bool // the state the last finished run reached
	running bool
	idle    *sync.Cond
}

var browserInstall = newBrowserInstallState()

func newBrowserInstallState() *browserInstallState {
	s := &browserInstallState{}
	s.idle = sync.NewCond(&s.mu)
	return s
}

// browserHelperWanted reads the switch from a settings frame: Oni on, Oni
// Helper on, and the automatic install not turned off.
func browserHelperWanted(frame []byte) bool {
	var doc struct {
		Oni struct {
			On     bool `json:"on"`
			Helper struct {
				On          bool  `json:"on"`
				BrowserAuto *bool `json:"browserAuto"`
			} `json:"helper"`
		} `json:"oni"`
	}
	if json.Unmarshal(frame, &doc) != nil {
		return false
	}
	auto := doc.Oni.Helper.BrowserAuto == nil || *doc.Oni.Helper.BrowserAuto
	return doc.Oni.On && doc.Oni.Helper.On && auto
}

// syncBrowserHelper is called with every settings frame, under the settings
// store's lock: it only notes the wanted state and starts the work in the
// background.
func (d *daemon) syncBrowserHelper(frame []byte) {
	browserInstall.note(browserHelperWanted(frame))
}

func (s *browserInstallState) note(want bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.seen {
		s.seen, s.want, s.done = true, want, want
		return
	}
	s.want = want
	if s.running || s.want == s.done {
		return
	}
	s.running = true
	go s.work()
}

// work runs until the reached state matches the latest wanted one, so a
// quick on-off-on ends on.
func (s *browserInstallState) work() {
	s.mu.Lock()
	for s.want != s.done {
		want := s.want
		s.mu.Unlock()
		verb := "remove"
		if want {
			verb = "install"
		}
		_ = browserHelperRun(verb) // a refusal is reported by helper.status
		s.mu.Lock()
		s.done = want
	}
	s.running = false
	s.idle.Broadcast()
	s.mu.Unlock()
}

// wait blocks until no run is going (tests).
func (s *browserInstallState) wait() {
	s.mu.Lock()
	for s.running {
		s.idle.Wait()
	}
	s.mu.Unlock()
}
