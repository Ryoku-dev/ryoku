package keeper

import (
	"context"
	"strconv"
	"time"

	"ryoku/oni/wire"
)

// noticeWait bounds how long one notice waits for control.
const noticeWait = 2 * time.Second

// The notices the keeper sends. They hold no value, name, path or
// passphrase: only what the person needs to act.
const (
	noticeTracerTitle   = "Kura did not unlock."
	noticeTracerUnknown = "Oni cannot tell whether another program is tracing its keeper, so Kura stays locked."
	noticeBackupTitle   = "Kura opened its backup copy."
	// the next save writes the main file afresh from what was read (the
	// store's persist writes kura.db new and keeps the copy it read as the
	// backup), so the last clause holds
	noticeBackupBody = "Kura's main file could not be read. What you saved last may be missing, and the next save writes a fresh main file."
)

func noticeTracerBody(pid int) string {
	return "Process " + strconv.Itoa(pid) + " is tracing Oni's keeper, and a tracer can read its memory. Close the debugger or tracer and try again."
}

// notice asks control to show the person a warning, once per cause in
// this keeper process. It never waits on the caller's path: the call runs
// on its own goroutine with its own short deadline, and a channel that is
// gone or a control that does not answer only drops the notice.
func (k *Keeper) notice(cause, title, body string) {
	k.mu.Lock()
	if k.noticed[cause] {
		k.mu.Unlock()
		return
	}
	k.noticed[cause] = true
	k.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), noticeWait)
		defer cancel()
		_ = k.control.call(ctx, wire.OpNotify, wire.NotifyArgs{Level: "warn", Title: title, Body: body}, nil)
	}()
}

// noticeTracer tells the person once per tracer that an unlock was
// refused; pid below zero means the status could not be read.
func (k *Keeper) noticeTracer(pid int) {
	if pid > 0 {
		k.notice("tracer "+strconv.Itoa(pid), noticeTracerTitle, noticeTracerBody(pid))
		return
	}
	k.notice("tracer unknown", noticeTracerTitle, noticeTracerUnknown)
}

// noticeBackup tells the person once that the store was read from its
// backup copy.
func (k *Keeper) noticeBackup() {
	k.notice("backup", noticeBackupTitle, noticeBackupBody)
}

// unlockReason is the line the unlock prompt adds when the passphrase is
// asked for although unlocking at login may be on: the file is another
// store, an earlier save, or the backup copy. It is empty otherwise.
func unlockReason(changed string, fromBackup bool) string {
	switch {
	case changed == wire.KuraChangedOther:
		return "This is not the Kura this computer last opened, so it opens only with your passphrase."
	case changed == wire.KuraChangedOlder:
		return "This Kura is older than the one this computer last saved, so it opens only with your passphrase."
	case fromBackup:
		return "Kura's main file could not be read, so this is its backup copy."
	}
	return ""
}
