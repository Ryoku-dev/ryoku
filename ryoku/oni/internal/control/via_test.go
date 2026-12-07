package control

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// viaRole is set when this test binary runs as one process of a tree that
// asks for a tool: "parent" starts the asker and waits for it, "asker"
// asks, with the session token in viaToken when there is one.
const (
	viaRole  = "ONID_CONTROL_TEST_VIA"
	viaToken = "ONID_CONTROL_TEST_VIA_TOKEN"
)

func viaChild(role string) int {
	switch role {
	case "parent":
		self, err := os.Executable()
		if err != nil {
			return 2
		}
		asker := exec.Command(self, "-test.run=^$")
		asker.Env = append(os.Environ(), viaRole+"=asker")
		if err := asker.Run(); err != nil {
			return 3
		}
		return 0
	case "asker":
		client.DaemonPath = os.Executable
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		c, err := client.Dial(ctx, wire.SideAgent)
		if err != nil {
			return 4
		}
		defer c.Close()
		if token := os.Getenv(viaToken); token != "" {
			c.SetSession(token)
		}
		_ = c.Call(ctx, wire.OpTool, wire.ToolArgs{Argv: []string{"exec", "/bin/true"}}, nil)
		return 0
	}
	return 5
}

// viaHome registers a harness whose command a process can run under by
// name, beside the claude harness the session helper opens.
func viaHome(t *testing.T) {
	home(t, map[string]any{"harnesses": []map[string]any{
		{"id": "claude", "name": "Claude Code", "command": "claude", "driver": "claude"},
		{"id": "fakeomp", "name": "Oh My Pi", "command": "/opt/fake/omp-fake", "driver": "omp"},
	}})
}

// A program's parents name the harness it works for in the log and on the
// approval, as a label: a parent running under a registered harness's name
// gives it, an unrelated parent gives none, and a session's harness wins.
func TestViaNamesTheHarnessAProgramRunsUnder(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program := "control.test"
	if info, err := os.Stat(self); err == nil {
		program = info.Name()
	}
	for _, tc := range []struct {
		name, parent                 string
		session                      bool
		label, invoker, via, harness string
	}{
		{name: "a parent running as a harness", parent: "omp-fake", label: "Oh My Pi", invoker: "fakeomp", via: "fakeomp"},
		{name: "an unrelated parent", parent: "plain-parent", label: program, invoker: program},
		{name: "a session wins over the parents", parent: "omp-fake", session: true, label: "Claude Code", invoker: "claude", harness: "claude"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viaHome(t)
			r := start(t, nil)
			admin := dial(t, wire.SideAdmin)
			env := append(os.Environ(), viaRole+"=parent")
			if tc.session {
				_, token := session(t, admin)
				env = append(env, viaToken+"="+token)
			}
			parent := &exec.Cmd{Path: self, Args: []string{tc.parent, "-test.run=^$"}, Env: env}
			if err := parent.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- parent.Wait() }()

			line := r.shell.next(t, "approval")
			label, _ := line["requester"].(string)
			// the asker is the parent's only child; its pid follows the name
			want := tc.label + " ("
			if len(label) < len(want) || label[:len(want)] != want {
				t.Fatalf("the approval names %q, want it to start %q", label, want)
			}
			if _, err := strconv.Atoi(label[len(want) : len(label)-1]); err != nil {
				t.Fatalf("the approval label %q carries no pid", label)
			}
			r.shell.send(t, map[string]string{"t": "answer", "id": line["id"].(string), "verdict": wire.VerdictDeny})
			if err := <-done; err != nil {
				t.Fatalf("the process tree failed: %v", err)
			}

			var tail wire.LogTailResult
			eventually(t, "the tool call was logged", func() bool {
				if err := do(t, admin, wire.OpLogTail, wire.LogTailArgs{N: 20}, &tail); err != nil {
					t.Fatal(err)
				}
				for _, ln := range tail.Lines {
					if ln.Command == wire.OpTool {
						return true
					}
				}
				return false
			})
			for _, ln := range tail.Lines {
				if ln.Command != wire.OpTool {
					continue
				}
				if ln.Invoker != tc.invoker || ln.Via != tc.via || ln.Harness != tc.harness {
					t.Fatalf("the log line has invoker %q, via %q and harness %q, want %q, %q and %q", ln.Invoker, ln.Via, ln.Harness, tc.invoker, tc.via, tc.harness)
				}
			}
		})
	}
}
