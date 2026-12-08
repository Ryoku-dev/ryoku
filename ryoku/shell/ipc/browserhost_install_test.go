package main

import (
	"reflect"
	"sync"
	"testing"
)

func TestBrowserHelperInstallFollowsFlipsOnly(t *testing.T) {
	var mu sync.Mutex
	var runs []string
	orig, origState := browserHelperRun, browserInstall
	browserHelperRun = func(verb string) error {
		mu.Lock()
		runs = append(runs, verb)
		mu.Unlock()
		return nil
	}
	browserInstall = newBrowserInstallState()
	t.Cleanup(func() { browserHelperRun, browserInstall = orig, origState })
	d := &daemon{}
	on := []byte(`{"oni":{"on":true,"helper":{"on":true}}}`)
	off := []byte(`{"oni":{"on":true,"helper":{"on":false}}}`)

	// The state the daemon starts with is only recorded: a login never prompts.
	d.syncBrowserHelper(on)
	browserInstall.wait()
	d.syncBrowserHelper(on)
	browserInstall.wait()
	if len(runs) != 0 {
		t.Fatalf("startup state acted on: %v", runs)
	}

	d.syncBrowserHelper(off)
	browserInstall.wait()
	d.syncBrowserHelper([]byte(`{"oni":{"on":false,"helper":{"on":true}}}`)) // still off: Oni itself is off
	browserInstall.wait()
	d.syncBrowserHelper([]byte(`{"oni":{"on":true,"helper":{"on":true,"browserAuto":false}}}`)) // automatic install turned off
	browserInstall.wait()
	d.syncBrowserHelper(on)
	browserInstall.wait()
	if want := []string{"remove", "install"}; !reflect.DeepEqual(runs, want) {
		t.Fatalf("runs = %v, want %v", runs, want)
	}
}

func TestBrowserHelperInstallSettlesOnTheLastState(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var runs []string
	orig, origState := browserHelperRun, browserInstall
	browserHelperRun = func(verb string) error {
		mu.Lock()
		runs = append(runs, verb)
		first := len(runs) == 1
		mu.Unlock()
		if first {
			close(started)
			<-release
		}
		return nil
	}
	browserInstall = newBrowserInstallState()
	t.Cleanup(func() { browserHelperRun, browserInstall = orig, origState })
	s := browserInstall
	s.note(false)
	s.note(true) // starts install, held
	<-started
	s.note(false)
	s.note(true)
	s.note(false) // ends off
	close(release)
	s.wait()
	if want := []string{"install", "remove"}; !reflect.DeepEqual(runs, want) {
		t.Fatalf("runs = %v, want %v", runs, want)
	}
}
