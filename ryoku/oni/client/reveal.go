package client

import (
	"sync"
	"syscall"
)

// prctl options from prctl(2); the syscall package has no names for them.
const (
	prGetDumpable = 3
	prSetDumpable = 4
)

// reveal counts the dials that are proving which program this process is.
// PR_SET_DUMPABLE belongs to the whole process, so the first open reveal
// lifts it and the last one to close sets it back.
var reveal struct {
	sync.Mutex
	open int
	// lifted is true when an open reveal made an undumpable process
	// dumpable and must make it undumpable again.
	lifted bool
}

// Reveal lets the server this process dials read which program it runs,
// until the returned func is called; calling it again does nothing.
//
// Oni's servers name a peer by the link /proc/<pid>/exe, which the kernel
// hides from other processes once a process makes itself undumpable, as
// the Oni app does to keep secrets out of crash dumps. For the moment of a
// dial, from before the connect until the server's ready byte or refusal,
// such a process is dumpable again; the servers read all they need of it in
// that moment and nothing afterwards. A process that never made itself
// undumpable is left as it is.
//
// While a reveal is open, a crash may be dumped and, where ptrace is not
// restricted to ancestors, another program of this user may attach to the
// process. Dials are short, and a refused or failed dial closes its reveal
// at once.
func Reveal() (hide func()) {
	reveal.Lock()
	if reveal.open == 0 {
		dumpable, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0)
		if errno == 0 && dumpable == 0 {
			_, _, errno = syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 1, 0)
			reveal.lifted = errno == 0
		}
	}
	reveal.open++
	reveal.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			reveal.Lock()
			defer reveal.Unlock()
			reveal.open--
			if reveal.open == 0 && reveal.lifted {
				_, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0)
				reveal.lifted = false
			}
		})
	}
}
