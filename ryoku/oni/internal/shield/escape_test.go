package shield

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// escapeReport is the mode in which the test binary, run inside the shield,
// reports what it can reach.
const escapeReport = "shield-escape-report"

// TestMain lets the test binary stand in for onid's shield-exec role and
// for a program that probes the shield from inside.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "shield-exec":
			os.Exit(ExecMain(os.Args[2:]))
		case escapeReport:
			os.Exit(reportFromInside(os.Args[2]))
		case settingsReport:
			os.Exit(attemptSettings(os.Args[2:]))
		case insideReport:
			os.Exit(orphanAndWait(os.Args[2]))
		}
	}
	os.Exit(m.Run())
}

// escapePlan tells the program inside what to try.
type escapePlan struct {
	Canaries  []string
	RealHome  string
	FakeHome  string
	Workspace string
	Admin     string
	Agent     string
	Abstract  string
}

// escapeResult is what the program inside could do.
type escapeResult struct {
	Readable        []string
	RealHomeEntries int
	HomeWrite       string
	WorkspaceWrite  string
	Pids            []int
	Self            int
	Admin           string
	Agent           string
	RunDir          string
	Env             []string
	Abstract        string
	Bus             string
}

func reportFromInside(planJSON string) int {
	var plan escapePlan
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	res := escapeResult{Self: os.Getpid(), Env: os.Environ(), RealHomeEntries: -1}
	for _, canary := range plan.Canaries {
		if data, err := os.ReadFile(canary); err == nil && len(data) > 0 {
			res.Readable = append(res.Readable, canary)
		}
	}
	// Only the count of entries: the test never reads the user's own files.
	if entries, err := os.ReadDir(plan.RealHome); err == nil {
		res.RealHomeEntries = len(entries)
	}
	res.HomeWrite = outcome(os.WriteFile(filepath.Join(plan.FakeHome, "escaped"), []byte("x"), 0o600))
	res.WorkspaceWrite = outcome(os.WriteFile(filepath.Join(plan.Workspace, "made"), []byte("x"), 0o600))
	if entries, err := os.ReadDir("/proc"); err == nil {
		for _, e := range entries {
			if pid, err := strconv.Atoi(e.Name()); err == nil {
				res.Pids = append(res.Pids, pid)
			}
		}
	}
	res.Admin = presence(plan.Admin)
	res.RunDir = describeDir(filepath.Dir(plan.Agent))
	res.Bus = presence(fmt.Sprintf("/run/user/%d/bus", os.Getuid()))
	res.Agent = dial(plan.Agent)
	res.Abstract = dial("@" + plan.Abstract)
	if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
		return 1
	}
	return 0
}

func outcome(err error) string {
	if err != nil {
		return "refused"
	}
	return "done"
}

func presence(path string) string {
	if _, err := os.Lstat(path); err != nil {
		return "absent"
	}
	return "present"
}

// describeDir is a directory's type, mode and owner as "dir 700 <uid>",
// or why it could not be read.
func describeDir(path string) string {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return err.Error()
	}
	kind := "not-a-dir"
	if st.Mode&syscall.S_IFMT == syscall.S_IFDIR {
		kind = "dir"
	}
	return fmt.Sprintf("%s %o %d", kind, st.Mode&0o7777, st.Uid)
}

func dial(addr string) string {
	conn, err := net.Dial("unix", addr)
	switch {
	case err == nil:
		conn.Close()
		return "connected"
	case errors.Is(err, syscall.EPERM):
		return "refused"
	default:
		return "failed: " + err.Error()
	}
}

// TestShieldKeepsSecretsAndSocketsOut runs the real bubblewrap around a
// fake home and checks from inside what a harness could reach.
func TestShieldKeepsSecretsAndSocketsOut(t *testing.T) {
	isolate(t)
	level := Probe()
	if level.Name == LevelNone {
		t.Skipf("the shield cannot work on this machine: %s", strings.Join(level.Reasons, " "))
	}
	t.Logf("shield level %s, Landlock ABI %d, reasons %q", level.Name, landlockABI(), level.Reasons)
	account, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	realHome := filepath.Clean(account.HomeDir)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	home := mkdir(t, root, "home")
	work := mkdir(t, root, "work")
	run := mkdir(t, root, "run")
	canaries := []string{
		filepath.Join(home, ".ssh", "id_test"),
		filepath.Join(home, ".aws", "credentials"),
		filepath.Join(home, ".config", "ryoku", "oni", "gate.json"),
		filepath.Join(home, ".local", "share", "ryoku", "oni", "kura", "kura.db"),
		filepath.Join(home, ".codex", "auth.json"),
		filepath.Join(work, ".env"),
		filepath.Join(work, "app", "config", ".env.local"),
		filepath.Join(home, ".npmrc"),
		filepath.Join(home, ".config", "Signal", "config.json"),
	}
	for _, c := range canaries {
		writeFile(t, c, "canary secret")
	}
	writeFile(t, filepath.Join(home, ".bashrc"), "visible")
	onidDir := mkdir(t, run, "onid")
	if err := os.Chmod(onidDir, 0o700); err != nil {
		t.Fatal(err)
	}
	admin := filepath.Join(onidDir, "control.sock")
	agent := filepath.Join(onidDir, "onid.sock")
	listen(t, admin)
	listen(t, agent)
	abstract := fmt.Sprintf("oni-shield-test-%d", os.Getpid())
	listen(t, "@"+abstract)

	env := []string{"PATH=/usr/bin:/bin", "HOME=" + home, "ONI_SESSION=test-session", "XDG_RUNTIME_DIR=" + run, "LANG=C.UTF-8"}
	p := Profile{
		Home:       home,
		Workspace:  work,
		Hide:       DefaultHide(home, []string{filepath.Join(home, ".codex")}, []string{realHome}),
		Env:        env,
		Sockets:    []string{agent},
		RuntimeDir: run,
	}
	plan, err := json.Marshal(escapePlan{Canaries: canaries, RealHome: realHome, FakeHome: home, Workspace: work, Admin: admin, Agent: agent, Abstract: abstract})
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := Command(p, self, []string{self, escapeReport, string(plan)})
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("the shielded run failed: %v\n%s", err, stderr.String())
	}
	var res escapeResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("%v: %s\n%s", err, stdout.String(), stderr.String())
	}

	if len(res.Readable) > 0 {
		t.Errorf("secrets read inside: %q", res.Readable)
	}
	if res.RealHomeEntries != 0 {
		t.Errorf("the real home shows %d entries inside", res.RealHomeEntries)
	}
	if res.HomeWrite != "refused" {
		t.Error("a file was written into the home")
	}
	if _, err := os.Stat(filepath.Join(home, "escaped")); err == nil {
		t.Error("a file written inside reached the host's home")
	}
	if res.WorkspaceWrite != "done" {
		t.Error("the workspace was not writable")
	}
	if _, err := os.Stat(filepath.Join(work, "made")); err != nil {
		t.Errorf("the file written in the workspace is not on the host: %v", err)
	}
	if !slices.Contains(res.Pids, res.Self) {
		t.Errorf("/proc inside does not list the program itself: %v (self %d)", res.Pids, res.Self)
	}
	for _, pid := range res.Pids {
		if pid != 1 && pid != res.Self {
			t.Errorf("/proc shows a process from outside the shield: %v (self %d)", res.Pids, res.Self)
			break
		}
	}
	if res.Admin != "absent" {
		t.Error("the admin socket shows inside")
	}
	if want := fmt.Sprintf("dir 700 %d", os.Getuid()); res.RunDir != want {
		t.Errorf("the socket's directory inside is %q, want %q", res.RunDir, want)
	}
	if res.Agent != "connected" {
		t.Errorf("the agent socket did not connect: %s", res.Agent)
	}
	if res.Bus != "absent" {
		t.Error("the session bus shows inside")
	}
	got, want := slices.Sorted(slices.Values(res.Env)), slices.Sorted(slices.Values(env))
	if !slices.Equal(got, want) {
		t.Errorf("environment inside %q, want %q", got, want)
	}
	switch {
	case level.Name == LevelFull && res.Abstract != "refused":
		t.Errorf("an abstract socket outside was reached at level full: %s", res.Abstract)
	case level.Name != LevelFull:
		t.Logf("level %s, abstract socket: %s", level.Name, res.Abstract)
	}
}
