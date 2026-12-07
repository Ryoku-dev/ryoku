// Package harden keeps the app's memory out of crash dumps. The app shows
// revealed Kura values and may hold a remembered passphrase, so a crash or a
// stray signal must not write them into the system's dump storage.
package harden

import (
	"fmt"
	"strings"
	"syscall"
)

// prSetDumpable is PR_SET_DUMPABLE from prctl(2); the syscall package has no name for it.
const prSetDumpable = 4

// NoDumps turns core dumps off for this process: it can no longer be dumped
// or attached to by another user's tools, and its core size limit is zero for
// good. Both steps are tried even if the first fails. The error names every
// step that did not hold, in one line, for the caller to print.
//
// Oni's servers know the app by its /proc entry, which an undumpable
// process hides, so the client makes the app dumpable for each dial until
// the server has answered and hides it again (client.Reveal). NoDumps must
// run before the first dial, as main does.
func NoDumps() error {
	var failed []string
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 0, Max: 0}); err != nil {
		failed = append(failed, fmt.Sprintf("the core size limit stays (%v)", err))
	}
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); errno != 0 {
		failed = append(failed, fmt.Sprintf("the process stays dumpable (%v)", errno))
	}
	if len(failed) == 0 {
		return nil
	}
	return fmt.Errorf("Could not turn off crash dumps, so %s.", strings.Join(failed, " and "))
}
