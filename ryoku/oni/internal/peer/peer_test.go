package peer

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
	chain := Ancestry(info.Pid, 3)
	if len(chain) < 2 || chain[0].Pid != info.Pid || chain[1].Pid != os.Getpid() || chain[1].Exe == "" {
		t.Fatalf("Ancestry = %+v", chain)
	}
	if !strings.HasSuffix(Label(chain[1]), "("+strconv.Itoa(os.Getpid())+")") {
		t.Fatalf("Label = %q", Label(chain[1]))
	}
	server.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the child did not see its parent on the socket: %v", err)
	}
	if info.Alive() {
		t.Fatal("an exited child still counts as alive")
	}
	if len(Ancestry(info.Pid, 3)) != 0 {
		t.Fatal("an exited process still has an ancestry")
	}
}

// A process that made itself undumpable hides its /proc entries from its
// own user, so Of cannot name it; Cred still says which process it is.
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
		if info, err := Of(server); err == nil {
			t.Fatalf("Of named an undumpable process: %+v", info)
		}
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
