package keeper

import (
	"bufio"
	"bytes"
	"os"
	"strconv"
	"time"

	"ryoku/oni/wire"
)

// longestWait caps the wait between passphrase tries after repeated
// failures.
const longestWait = 15 * time.Minute

// guarded runs one check of a passphrase or a recovery code under the
// keeper's one failure counter, which every admin connection and the
// prompt window share, so opening another connection buys no more tries.
// After three failures in a row every check waits: the refusal time
// first, doubling with each further failure up to longestWait. A success
// resets the counter. The count and the end of the wait are kept in a
// file, so a keeper that exited when idle, or was killed, starts again
// where it stopped.
func (k *Keeper) guarded(check func() (bool, error)) (bool, error) {
	if err := k.passphraseWait(); err != nil {
		return false, err
	}
	ok, err := check()
	if err != nil {
		return false, err
	}
	k.mu.Lock()
	changed := ok && k.failures > 0
	if ok {
		k.failures, k.waitUntil = 0, time.Time{}
	} else {
		changed = true
		k.failures++
		if k.failures >= maxAttempts {
			wait := k.cfg.refusal
			for i := maxAttempts; i < k.failures && wait < longestWait; i++ {
				wait *= 2
			}
			k.waitUntil = k.cfg.now().Add(min(wait, longestWait))
		}
	}
	k.mu.Unlock()
	if changed {
		k.persistWait()
	}
	return ok, nil
}

// passphraseWait refuses a check while the keeper waits out failures, and
// says how long is left.
func (k *Keeper) passphraseWait() error {
	k.mu.Lock()
	left := k.waitUntil.Sub(k.cfg.now())
	k.mu.Unlock()
	if left <= 0 {
		return nil
	}
	seconds := int((left + time.Second - 1) / time.Second)
	return &wire.Error{
		Code:    wire.CodeDenied,
		Message: "The passphrase was wrong too many times. Kura takes no passphrase for another " + strconv.Itoa(seconds) + " seconds.",
		Wait:    seconds,
	}
}

// mayUnlock refuses an unlock while another program traces the keeper,
// since a tracer reads its memory, and logs each tracer once.
func (k *Keeper) mayUnlock() error {
	pid := k.cfg.tracer()
	k.mu.Lock()
	first := pid != 0 && pid != k.tracerLogged
	k.tracerLogged = pid
	k.mu.Unlock()
	if pid == 0 {
		return nil
	}
	if first && pid > 0 {
		k.logf("Process %d is tracing the keeper, so Kura will not unlock.", pid)
	} else if first {
		k.logf("The keeper cannot read whether it is traced, so Kura will not unlock.")
	}
	if first {
		k.noticeTracer(pid)
	}
	return denied("Kura will not unlock while another program is tracing it. Close the debugger or tracer and try again.")
}

// tracerPid reads which process traces this one; 0 means none. A status
// that cannot be read counts as traced, since then nothing can tell.
func tracerPid() int {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return -1
	}
	sc := bufio.NewScanner(bytes.NewReader(status))
	for sc.Scan() {
		if rest, ok := bytes.CutPrefix(sc.Bytes(), []byte("TracerPid:")); ok {
			pid, err := strconv.Atoi(string(bytes.TrimSpace(rest)))
			if err != nil {
				return -1
			}
			return pid
		}
	}
	return -1
}
