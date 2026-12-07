package logbook

import (
	"testing"

	"ryoku/oni/wire"
)

// A line says who it was work for in one word, and keeps the session's
// harness and the harness the program ran under apart; the timeline entry
// carries both and is found by either.
func TestALineNamesTheHarnessItWasWorkFor(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		who                   wire.Requester
		invoker, harness, via string
	}{
		{"a session's harness", wire.Requester{Session: "s1", Harness: "claude", Exe: "claude", Pid: 7}, "claude", "claude", ""},
		{"a program under a harness", wire.Requester{Exe: "ryoni", Pid: 7, Via: "omp"}, "omp", "", "omp"},
		{"a program alone", wire.Requester{Exe: "ryoni", Pid: 7}, "ryoni", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := openLog(t, Options{})
			l.Record(Record{Time: epoch, Op: wire.OpTool, Args: wire.ToolArgs{Argv: []string{"apps", "list"}}, Requester: tc.who, Harness: tc.who.Harness, OK: true})
			ln := onlyLine(t, l)
			if ln.Invoker != tc.invoker || ln.Harness != tc.harness || ln.Via != tc.via {
				t.Fatalf("line invoker %q harness %q via %q", ln.Invoker, ln.Harness, ln.Via)
			}
			if tail := l.Tail(1)[0]; tail.Invoker != tc.invoker || tail.Harness != tc.harness || tail.Via != tc.via {
				t.Fatalf("tail %+v", tail)
			}
			entries, _ := l.Activity(wire.ActivityListArgs{})
			if len(entries) != 1 || entries[0].Requester != tc.who {
				t.Fatalf("entries %+v", entries)
			}
			if q := tc.harness + tc.via; q != "" {
				if found, _ := l.Activity(wire.ActivityListArgs{Query: q}); len(found) != 1 {
					t.Fatalf("a search for %q found %d entries", q, len(found))
				}
			}
		})
	}
}
