package harden

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// The calls change the whole process and the core limit cannot be raised
// again, so the test runs them in a child copy of this test binary and leaves
// the binary that runs the other tests as it is.
const marker = "RYONI_HARDEN_CHILD"

const prGetDumpable = 3

func TestChild(t *testing.T) {
	mode := os.Getenv(marker)
	if mode == "" {
		t.Skip("runs only as the child of TestNoDumpsHoldsInAFreshProcess")
	}
	if mode == "apply" {
		if err := NoDumps(); err != nil {
			fmt.Printf("error=%v\n", err)
		}
	}
	dumpable, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0)
	if errno != 0 {
		fmt.Printf("error=%v\n", errno)
	}
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &limit); err != nil {
		fmt.Printf("error=%v\n", err)
	}
	fmt.Printf("facts dumpable=%d core=%d/%d\n", dumpable, limit.Cur, limit.Max)
}

func facts(t *testing.T, mode string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestChild$", "-test.v")
	cmd.Env = append(os.Environ(), marker+"="+mode)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child failed: %v\n%s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "error=") {
			t.Fatalf("the child reported %s", line)
		}
		if rest, ok := strings.CutPrefix(line, "facts "); ok {
			return rest
		}
	}
	t.Fatalf("the child printed no facts:\n%s", out)
	return ""
}

func TestNoDumpsHoldsInAFreshProcess(t *testing.T) {
	if got := facts(t, "apply"); got != "dumpable=0 core=0/0" {
		t.Fatalf("after NoDumps the process stands at %q", got)
	}
}

// Without the call the same child is dumpable, so the check above can fail.
func TestAFreshProcessIsDumpableWithoutIt(t *testing.T) {
	if got := facts(t, "control"); !strings.HasPrefix(got, "dumpable=1 ") {
		t.Fatalf("a process that did not call NoDumps stands at %q", got)
	}
}
