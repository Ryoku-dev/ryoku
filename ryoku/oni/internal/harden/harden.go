// Package harden makes a process a poor place to read secrets from: no core
// dumps, no ptrace by other processes of the same user, no privilege gain
// through exec, and memory kept out of swap where the limits allow it.
package harden

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Report says which protections hold, read back from the kernel after they
// were set, and in Notes why any of them does not.
type Report struct {
	NotDumpable  bool
	NoCoreDumps  bool
	NoNewPrivs   bool
	MemoryLocked bool
	Notes        []string
}

// Held reports whether every protection holds.
func (r Report) Held() bool {
	return r.NotDumpable && r.NoCoreDumps && r.NoNewPrivs && r.MemoryLocked
}

// Keeper applies every protection to the calling process and reports what
// holds. It never fails: a protection that cannot be had is named in Notes.
func Keeper() Report {
	var r Report
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		r.Notes = append(r.Notes, "Could not mark the process as not dumpable: "+err.Error()+".")
	}
	if v, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0); err == nil && v == 0 {
		r.NotDumpable = true
	}

	zero := unix.Rlimit{}
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &zero); err != nil {
		r.Notes = append(r.Notes, "Could not turn off core dumps: "+err.Error()+".")
	}
	var core unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &core); err == nil && core.Cur == 0 && core.Max == 0 {
		r.NoCoreDumps = true
	}

	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		r.Notes = append(r.Notes, "Could not stop privilege gain through exec: "+err.Error()+".")
	}
	if v, err := unix.PrctlRetInt(unix.PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0); err == nil && v == 1 {
		r.NoNewPrivs = true
	}

	if err := lockMemory(); err != nil {
		r.Notes = append(r.Notes, err.Error())
	} else {
		r.MemoryLocked = true
	}
	return r
}

// lockMemory locks every page now and later. The Go runtime maps memory as
// the heap grows, and with MCL_FUTURE a mapping past RLIMIT_MEMLOCK fails and
// the runtime dies, so the lock is taken only when the limit is unlimited.
// MCL_ONFAULT locks pages as they are touched instead of filling every
// reserved arena at once.
func lockMemory() error {
	var lim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_MEMLOCK, &lim); err != nil {
		return errors.New("Could not read the memory lock limit: " + err.Error() + ".")
	}
	if lim.Cur != unix.RLIM_INFINITY && lim.Max == unix.RLIM_INFINITY {
		lim.Cur = unix.RLIM_INFINITY
		if unix.Setrlimit(unix.RLIMIT_MEMLOCK, &lim) != nil {
			lim.Cur = 0
		}
	}
	if lim.Cur != unix.RLIM_INFINITY {
		return errors.New("Memory is not locked because the memory lock limit is finite, so stored values could reach swap.")
	}
	err := unix.Mlockall(unix.MCL_CURRENT | unix.MCL_FUTURE | unix.MCL_ONFAULT)
	if errors.Is(err, unix.EINVAL) {
		err = unix.Mlockall(unix.MCL_CURRENT | unix.MCL_FUTURE)
	}
	if err != nil {
		return errors.New("Could not lock memory: " + err.Error() + ".")
	}
	return nil
}

// CleanEnv removes every environment variable except the named ones, so
// nothing the parent set (a preload, a proxy, a token) reaches this process's
// children or its own lookups.
func CleanEnv(keep ...string) {
	kept := make(map[string]string, len(keep))
	for _, name := range keep {
		if v, ok := os.LookupEnv(name); ok {
			kept[name] = v
		}
	}
	os.Clearenv()
	for name, v := range kept {
		_ = os.Setenv(name, v)
	}
}

// Zero overwrites b, for a buffer that held a secret.
func Zero(b []byte) {
	clear(b)
}
