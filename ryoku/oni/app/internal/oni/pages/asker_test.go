package pages

import (
	"testing"

	"ryoku/oni/wire"
)

func TestAskerNamesTheHarnessBeforeTheProgram(t *testing.T) {
	names := HarnessNames([]wire.Harness{
		{HarnessRecord: wire.HarnessRecord{ID: "omp", Name: "Oh My Pi"}},
		{HarnessRecord: wire.HarnessRecord{ID: "claude", Name: "Claude Code"}},
		{HarnessRecord: wire.HarnessRecord{ID: "bare"}},
	})
	for _, tc := range []struct {
		name string
		who  wire.Requester
		want string
		raw  bool
	}{
		{"a session's harness", wire.Requester{Session: "s1", Harness: "claude", Exe: "claude", Pid: 7}, "Claude Code", false},
		{"the session wins over the parents", wire.Requester{Session: "s1", Harness: "claude", Via: "omp"}, "Claude Code", false},
		{"a program under a harness", wire.Requester{Exe: "/usr/bin/ryoni", Pid: 7, Via: "omp"}, "Oh My Pi", false},
		{"a harness with no name", wire.Requester{Exe: "/usr/bin/ryoni", Via: "bare"}, "bare", true},
		{"a program alone", wire.Requester{Exe: "/usr/bin/ryoni", Pid: 7}, "ryoni", true},
		{"the app", wire.Requester{Exe: "/usr/bin/ryoni-app", Pid: 7}, "The Oni app", false},
		{"only a pid", wire.Requester{Pid: 7}, "process 7", false},
		{"nothing", wire.Requester{}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, raw := Asker(tc.who, names); got != tc.want || raw != tc.raw {
				t.Fatalf("Asker = %q, %v; want %q, %v", got, raw, tc.want, tc.raw)
			}
		})
	}
	if got := AskerName(wire.Requester{}, names); got != "an unnamed program" {
		t.Fatalf("AskerName of nobody = %q", got)
	}
}
