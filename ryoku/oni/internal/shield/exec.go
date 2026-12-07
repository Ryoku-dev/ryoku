package shield

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// scopeABI is the first Landlock ABI that scopes abstract unix sockets and
// signals (Linux 6.12).
const scopeABI = 6

// landlockABI is the kernel's Landlock ABI, 0 where Landlock is off or
// missing.
func landlockABI() int {
	abi, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 {
		return 0
	}
	return int(abi)
}

// restrictThread scopes the calling thread to a Landlock domain that
// handles no file or network access but keeps abstract unix sockets and
// signals inside it.
func restrictThread() error {
	attr := unix.LandlockRulesetAttr{Scoped: unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET | unix.LANDLOCK_SCOPE_SIGNAL}
	fd, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("the Landlock ruleset was refused: %w", errno)
	}
	defer unix.Close(int(fd))
	if _, _, errno := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0); errno != 0 {
		return fmt.Errorf("Landlock refused to restrict it: %w", errno)
	}
	return nil
}

// execRole is what ExecMain asks of the kernel; tests stand in for it.
type execRole struct {
	noNewPrivs  func() error
	landlockABI func() int
	restrict    func() error
	exec        func(path string, argv, env []string) error
}

var realExecRole = execRole{
	noNewPrivs:  func() error { return unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) },
	landlockABI: landlockABI,
	restrict:    restrictThread,
	exec:        syscall.Exec,
}

// ExecMain is `onid shield-exec -- argv...`, the first program inside the
// sandbox. It sets no new privileges, scopes abstract unix sockets and
// signals where the kernel can, then runs argv in its place with the
// environment it was given, less the PWD bubblewrap always adds, so the
// program sees exactly the profile's. It returns only when argv did not
// run.
func ExecMain(args []string) int {
	return realExecRole.run(args)
}

// run does all of it on one locked thread: Landlock and no new privileges
// belong to a thread, and exec from that thread hands them to the program.
func (r execRole) run(args []string) int {
	if len(args) < 2 || args[0] != "--" {
		fmt.Fprintln(os.Stderr, "onid shield-exec: usage: onid shield-exec -- <program> [arguments...]")
		return 2
	}
	path := args[1]
	if !strings.Contains(path, "/") {
		found, err := exec.LookPath(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "onid shield-exec: %s is not a program here.\n", path)
			return 127
		}
		path = found
	}
	runtime.LockOSThread()
	if err := r.noNewPrivs(); err != nil {
		fmt.Fprintf(os.Stderr, "onid shield-exec: %s did not run because no new privileges could not be set: %v.\n", args[1], err)
		return 126
	}
	if r.landlockABI() >= scopeABI {
		if err := r.restrict(); err != nil {
			fmt.Fprintf(os.Stderr, "onid shield-exec: %s did not run because %v.\n", args[1], err)
			return 126
		}
	}
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "PWD=") })
	err := r.exec(path, args[1:], env)
	fmt.Fprintf(os.Stderr, "onid shield-exec: %s did not run: %v.\n", args[1], err)
	return 126
}
