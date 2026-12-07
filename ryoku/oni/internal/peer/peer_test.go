package peer

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
)

const (
	helperEnv = "ONI_PEER_TEST_SOCKET"
	sealedEnv = "ONI_PEER_TEST_UNDUMPABLE"
)

// TestMain lets the test binary act as a child that dials the parent's
// socket and checks, from its own side, that the listener is its parent.
func TestMain(m *testing.M) {
	if path := os.Getenv(helperEnv); path != "" {
		os.Exit(child(path))
	}
	os.Exit(m.Run())
}

func child(path string) int {
	if os.Getenv(sealedEnv) != "" {
		// PR_SET_DUMPABLE 0, as the keeper does to itself
		if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, 4, 0, 0); errno != 0 {
			return 4
		}
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return 2
	}
	defer conn.Close()
	info, err := Of(conn)
	if err != nil || !info.IsParent() || !info.SameUser() {
		return 3
	}
	// wait for the parent to finish reading this process before exiting
	buf := make([]byte, 1)
	_, _ = conn.Read(buf)
	return 0
}

func listen(t *testing.T) (*net.UnixListener, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "peer.sock")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, path
}

func TestOfNamesTheProcessOnTheOtherEnd(t *testing.T) {
	l, path := listen(t)
	client, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	info, err := Of(server)
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	self, _ = filepath.EvalSymlinks(self)
	if info.Pid != os.Getpid() || info.Uid != os.Getuid() || info.Gid != os.Getgid() || info.Exe != self || info.Start == 0 {
		t.Fatalf("Of = %+v, want pid %d uid %d exe %s", info, os.Getpid(), os.Getuid(), self)
	}
	if !info.SameUser() || !info.Alive() || info.IsParent() {
		t.Fatalf("SameUser %v Alive %v IsParent %v", info.SameUser(), info.Alive(), info.IsParent())
	}
	if label := Label(info); label != filepath.Base(self)+" ("+strconv.Itoa(os.Getpid())+")" {
		t.Fatalf("Label = %q", label)
	}
	stale := info
	stale.Start++
	if stale.Alive() {
		t.Fatal("a process with another start time counts as alive")
	}
}

func TestAChildSeesItsParentAndTheParentSeesItsChild(t *testing.T) {
	l, path := listen(t)
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), helperEnv+"="+path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	info, err := Of(server)
	if err != nil {
		t.Fatal(err)
	}
	if info.Pid != cmd.Process.Pid || info.IsParent() {
		t.Fatalf("Of = %+v, child pid %d", info, cmd.Process.Pid)
	}
	chain := Lineage(info.Pid, 3)
	if len(chain) < 2 || chain[0] != info.Pid || chain[1] != os.Getpid() {
		t.Fatalf("Lineage = %v", chain)
	}
	server.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the child did not see its parent on the socket: %v", err)
	}
	if info.Alive() {
		t.Fatal("an exited child still counts as alive")
	}
	if len(Lineage(info.Pid, 3)) != 0 {
		t.Fatal("an exited process still has a lineage")
	}
}

// A process that made itself undumpable hides its executable from its own
// user, so Of refuses it with ErrHidden while still naming the process, and
// its lineage stays readable; Cred also says which process it is.
func TestCredNamesAProcessThatCannotBeInspected(t *testing.T) {
	l, path := listen(t)
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), helperEnv+"="+path, sealedEnv+"=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		info, err := Of(server)
		if !errors.Is(err, ErrHidden) || info.Pid != cmd.Process.Pid || !info.SameUser() || info.Exe != "" || !info.Alive() {
			t.Fatalf("Of = %+v, %v for an undumpable child %d", info, err, cmd.Process.Pid)
		}
	}
	if chain := Lineage(cmd.Process.Pid, 2); len(chain) != 2 || chain[1] != os.Getpid() {
		t.Fatalf("Lineage of an undumpable child = %v", chain)
	}
	pid, uid, err := Cred(server)
	if err != nil || pid != cmd.Process.Pid || uid != os.Getuid() {
		t.Fatalf("Cred = %d, %d, %v; child pid %d", pid, uid, err, cmd.Process.Pid)
	}
	server.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the child: %v", err)
	}
}

// Runs compares the program file, not its name, and keeps a program that
// was replaced on disk after it started as the path it ran from.
func TestRunsComparesTheProgramFile(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(self, link); err != nil {
		t.Fatal(err)
	}
	twin := filepath.Join(dir, "twin")
	if err := os.WriteFile(twin, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	// a copy that runs as a child and is then replaced, as an upgrade does
	upgraded := filepath.Join(dir, "upgraded")
	if err := os.WriteFile(upgraded, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	l, path := listen(t)
	cmd := exec.Command(upgraded, "-test.run=^$")
	cmd.Env = append(os.Environ(), helperEnv+"="+path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(upgraded); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upgraded, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	replaced, err := Of(child)
	if err != nil {
		t.Fatal(err)
	}
	client, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	own, err := Of(server)
	if err != nil {
		t.Fatal(err)
	}
	if own.Replaced || !replaced.Replaced || replaced.Exe != upgraded {
		t.Fatalf("own %+v, replaced %+v", own, replaced)
	}
	for _, tc := range []struct {
		name string
		info Info
		path string
		want bool
	}{
		{"its own file", own, self, true},
		{"its file through a symlink", own, link, true},
		{"a same-content file elsewhere", own, twin, false},
		{"a path with no file", own, filepath.Join(dir, "missing"), false},
		{"a replaced program at its old path", replaced, upgraded, true},
		{"a replaced program at another path", replaced, self, false},
		{"a process Of did not read", Info{Pid: os.Getpid()}, self, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.info.Runs(tc.path); got != tc.want {
				t.Fatalf("Runs(%s) = %v", tc.path, got)
			}
		})
	}
	child.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the child: %v", err)
	}
}

// Names reads a script the way a person calls it: the interpreter and the
// script's name as well as the program and its comm.
func TestNamesReadTheProgramCommAndArguments(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	l, path := listen(t)
	cmd := &exec.Cmd{Path: self, Args: []string{"node", "/usr/lib/node_modules/pi"}, Env: append(os.Environ(), helperEnv+"="+path)}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	server, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	names := Names(cmd.Process.Pid)
	server.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the child: %v", err)
	}
	program := filepath.Base(self)
	comm := program[:min(len(program), 15)]
	for _, want := range []string{program, comm, "node", "pi"} {
		if !slices.Contains(names, want) {
			t.Fatalf("Names = %v, want %q among them", names, want)
		}
	}
	if got := Names(cmd.Process.Pid); got != nil {
		t.Fatalf("an exited process still has names %v", got)
	}
}
