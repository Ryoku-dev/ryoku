package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/wire"
)

func TestRunRelaysStreamsAndExitStatus(t *testing.T) {
	isolate(t)
	t.Setenv("RYONI_TEST_MARK", "1")
	refs := "API=oni://set/proj/API\n"
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte(refs), 0o600); err != nil {
		t.Fatal(err)
	}
	inputs := make(chan []byte, 1)
	f := newFakeOni(t, func(_ wire.Side, req *wire.Request, c *wire.Conn) (any, error) {
		in, err := readInput(c)
		if err != nil {
			return nil, err
		}
		inputs <- in
		if err := c.WriteChunk(wire.FrameOutput, append([]byte("program read: "), in...)); err != nil {
			return nil, err
		}
		if err := c.WriteChunk(wire.FrameError, []byte("a warning\n")); err != nil {
			return nil, err
		}
		return wire.UseRunResult{Exit: 3}, nil
	})
	code, stdout, stderr := ryoni(t, "piped data", "run", "--env", "GH_TOKEN", "--env", "API=OPENAI_KEY", "--env-set", "proj", "--env-file", envFile, "--", "deploy", "--to", "prod")
	if code != 3 {
		t.Fatalf("exit %d, want the program's 3 (stderr %q)", code, stderr)
	}
	if input := <-inputs; stdout != "program read: piped data" || stderr != "a warning\n" || string(input) != "piped data" {
		t.Fatalf("streams: stdout %q, stderr %q, program stdin %q", stdout, stderr, input)
	}
	seen := f.seen()
	if len(seen) != 1 || seen[0].side != wire.SideAgent || seen[0].req.Op != wire.OpUseRun {
		t.Fatalf("sent %+v", seen)
	}
	want := wire.UseRunArgs{
		Env:     []wire.EnvRef{{Name: "GH_TOKEN", Item: "GH_TOKEN"}, {Name: "API", Item: "OPENAI_KEY"}},
		Set:     "proj",
		EnvText: refs,
		Argv:    []string{"deploy", "--to", "prod"},
	}
	if !sameJSON(t, seen[0].req.Args, want) {
		t.Fatalf("use.run args %s, want %+v", seen[0].req.Args, want)
	}
	if meta := seen[0].req.Meta; meta == nil || !slices.Contains(meta.Env, "RYONI_TEST_MARK=1") || meta.TTY != nil {
		t.Fatalf("use.run meta %+v must carry the caller's environment for the keeper to filter", meta)
	}
}

func TestRunWithoutDashDashStartsAtTheProgram(t *testing.T) {
	isolate(t)
	f := newFakeOni(t, func(_ wire.Side, _ *wire.Request, c *wire.Conn) (any, error) {
		if _, err := readInput(c); err != nil {
			return nil, err
		}
		return wire.UseRunResult{}, nil
	})
	if code, _, stderr := ryoni(t, "", "run", "--tty", "make", "-j4"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !sameJSON(t, f.seen()[0].req.Args, wire.UseRunArgs{Argv: []string{"make", "-j4"}, TTY: true}) {
		t.Fatalf("args %s", f.seen()[0].req.Args)
	}
}

func TestHTTPPrintsBodyAndStatusAndExitsLikeCurl(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   int
		line   string
	}{
		{200, 0, "HTTP 200 OK\n"},
		{302, 0, "HTTP 302 Found\n"},
		{404, 22, "HTTP 404 Not Found\n"},
		{500, 22, "HTTP 500 Internal Server Error\n"},
	} {
		t.Run(tc.line, func(t *testing.T) {
			isolate(t)
			f := newFakeOni(t, func(_ wire.Side, req *wire.Request, c *wire.Conn) (any, error) {
				head, _ := wire.NewEvent(req.ID, wire.EventHead, wire.HeadEvent{Status: tc.status})
				if err := c.WriteMessage(head); err != nil {
					return nil, err
				}
				if err := c.WriteChunk(wire.FrameOutput, []byte(`{"login":"ryoku"}`)); err != nil {
					return nil, err
				}
				return wire.UseHTTPResult{Status: tc.status, Bytes: 17}, nil
			})
			code, stdout, stderr := ryoni(t, "", "http", "--auth", "GH_TOKEN", "https://api.github.com/user")
			if code != tc.code || stdout != `{"login":"ryoku"}` || stderr != tc.line {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			want := wire.UseHTTPArgs{Item: "GH_TOKEN", Method: "GET", URL: "https://api.github.com/user"}
			if got := f.seen()[0]; got.side != wire.SideAgent || got.req.Op != wire.OpUseHTTP || !sameJSON(t, got.req.Args, want) {
				t.Fatalf("sent %s %s", got.req.Op, got.req.Args)
			}
		})
	}
}

func TestHTTPSendsTheBodyAsInput(t *testing.T) {
	file := filepath.Join(t.TempDir(), "body.json")
	if err := os.WriteFile(file, []byte(`{"from":"file"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		data, stdin, want string
	}{
		{"-", "from stdin", "from stdin"},
		{"@" + file, "", `{"from":"file"}`},
		{"inline=1", "", "inline=1"},
	} {
		t.Run(tc.data, func(t *testing.T) {
			isolate(t)
			bodies := make(chan []byte, 1)
			f := newFakeOni(t, func(_ wire.Side, _ *wire.Request, c *wire.Conn) (any, error) {
				in, err := readInput(c)
				bodies <- in
				return wire.UseHTTPResult{Status: 201}, err
			})
			code, _, stderr := ryoni(t, tc.stdin, "http", "-H", "content-type: application/json", "--data", tc.data, "https://example.com/v1")
			if body := <-bodies; code != 0 || string(body) != tc.want || stderr != "HTTP 201 Created\n" {
				t.Fatalf("exit %d, body %q, stderr %q", code, body, stderr)
			}
			want := wire.UseHTTPArgs{Method: "POST", URL: "https://example.com/v1", Header: map[string][]string{"Content-Type": {"application/json"}}, Body: true}
			if !sameJSON(t, f.seen()[0].req.Args, want) {
				t.Fatalf("args %s", f.seen()[0].req.Args)
			}
		})
	}
}

func TestHarnessRunSendsThisTerminalAndClosesTheSession(t *testing.T) {
	isolate(t)
	cwd := t.TempDir()
	t.Chdir(cwd)
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("PROJECT_FLAG", "on")
	f := newFakeOni(t, func(_ wire.Side, req *wire.Request, _ *wire.Conn) (any, error) {
		switch req.Op {
		case wire.OpHarnessList:
			return wire.HarnessListResult{Harnesses: []wire.Harness{
				{HarnessRecord: wire.HarnessRecord{ID: "pi", Command: "pi"}},
				{HarnessRecord: wire.HarnessRecord{ID: "omp", Command: "/opt/omp/bin/omp"}},
			}}, nil
		case wire.OpSessionOpen:
			return wire.SessionOpenResult{
				Session:  "s-1",
				Argv:     []string{"/bin/sh", "-c", `printf %s "$GREETING"; exit 5`},
				Env:      []string{"GREETING=hello from the session", "PATH=/usr/bin:/bin"},
				Shielded: false,
			}, nil
		}
		return wire.Empty{}, nil
	})
	code, stdout, stderr := ryoni(t, "", "harness", "run", "omp", "--unshielded", "--", "--resume", "last")
	if code != 5 || stdout != "hello from the session" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	seen := f.seen()
	if len(seen) != 3 || seen[1].req.Op != wire.OpSessionOpen || seen[2].req.Op != wire.OpSessionClose {
		t.Fatalf("sent %+v", seen)
	}
	open := seen[1].req
	if !sameJSON(t, open.Args, wire.SessionOpenArgs{Harness: "omp", Unshielded: true, Argv: []string{"/opt/omp/bin/omp", "--resume", "last"}}) {
		t.Fatalf("session.open args %s: the command line must start with the harness's program", open.Args)
	}
	if open.Meta == nil || open.Meta.Cwd != cwd || !slices.Contains(open.Meta.Env, "TERM=xterm-kitty") || !slices.Contains(open.Meta.Env, "PROJECT_FLAG=on") {
		t.Fatalf("session.open meta %+v must carry this terminal's directory and environment", open.Meta)
	}
	if seen[0].req.Meta.Env != nil || seen[2].req.Meta.Env != nil {
		t.Fatal("the environment travelled on a request other than session.open")
	}
	if !sameJSON(t, seen[2].req.Args, wire.SessionCloseArgs{Session: "s-1"}) {
		t.Fatalf("session.close %s", seen[2].req.Args)
	}
}

func TestHarnessRunWithoutArgumentsLeavesTheCommandToOni(t *testing.T) {
	isolate(t)
	f := newFakeOni(t, func(_ wire.Side, req *wire.Request, _ *wire.Conn) (any, error) {
		if req.Op == wire.OpSessionOpen {
			return wire.SessionOpenResult{Session: "s-2", Argv: []string{"/bin/true"}}, nil
		}
		return wire.Empty{}, nil
	})
	if code, _, stderr := ryoni(t, "", "harness", "run", "omp"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	seen := f.seen()
	if len(seen) != 2 || seen[0].req.Op != wire.OpSessionOpen || !sameJSON(t, seen[0].req.Args, wire.SessionOpenArgs{Harness: "omp"}) || len(seen[0].req.Meta.Env) == 0 {
		t.Fatalf("sent %s %s with meta %+v", seen[0].req.Op, seen[0].req.Args, seen[0].req.Meta)
	}
}

func TestHarnessRunOfAnUnknownHarnessIsASentence(t *testing.T) {
	isolate(t)
	newFakeOni(t, answer(map[string]any{wire.OpHarnessList: wire.HarnessListResult{Harnesses: []wire.Harness{}}}))
	code, _, stderr := ryoni(t, "", "harness", "run", "ghost", "--", "-x")
	if code != 1 || stderr != "ryoni: There is no harness named \"ghost\".\n" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestAppStartsTheAppWhileOniIsOff(t *testing.T) {
	runtime := isolate(t)
	bin := t.TempDir()
	mark := filepath.Join(t.TempDir(), "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$RYONI_APP_MARK.tmp\"\nmv \"$RYONI_APP_MARK.tmp\" \"$RYONI_APP_MARK\"\n"
	if err := os.WriteFile(filepath.Join(bin, appName), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("RYONI_APP_MARK", mark)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"app", "kura"}, "--open\nkura\n"},
		{[]string{"app"}, "\n"},
	} {
		_ = os.Remove(mark)
		if code, _, stderr := ryoni(t, "", tc.args...); code != 0 {
			t.Fatalf("%v: exit %d: %s", tc.args, code, stderr)
		}
		var got []byte
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if b, err := os.ReadFile(mark); err == nil {
				got = b
				break
			}
		}
		if string(got) != tc.want {
			t.Fatalf("%v started the app with %q, want %q", tc.args, got, tc.want)
		}
	}
	noDaemonTouched(t, runtime)
}

func TestAppNotInstalledIsASentence(t *testing.T) {
	isolate(t)
	t.Setenv("PATH", t.TempDir())
	code, _, stderr := ryoni(t, "", "app")
	if code != 1 || !strings.HasPrefix(stderr, "ryoni: The Oni app is not installed.") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}
