package updater

import (
	"os/exec"
	"sync"

	"ryoku-cli/internal/host"

	i18n "ryoku-i18n"
)

// sleepHoldUnit keeps the lid and suspend off, on a desktop that came out of an
// update with nothing able to lock it before sleep, until log out or until the
// shell daemon can lock again.
// Named without .service, as host transient units are.
const sleepHoldUnit = "ryoku-sleep-hold"

// sleepOwners is the run's debt to the lock before sleep: down while the idle
// and lid owners it stopped are not back. The stop handler runs beside the
// update, so one lock covers the whole stop and the whole restore, and the
// second caller waits for the first instead of exiting past it.
type sleepOwners struct {
	sync.Mutex
	down    bool
	restore func() bool
}

// stop runs prepare, which stops the owners; owed says they must come back. A
// run that is being stopped leaves them alone, as its handler may be done.
func (o *sleepOwners) stop(owed bool, prepare func() error) error {
	o.Lock()
	defer o.Unlock()
	if stopping.Load() {
		return errStopped
	}
	o.down = owed
	return prepare()
}

// back records that the reload brought them back.
func (o *sleepOwners) back() {
	o.Lock()
	defer o.Unlock()
	o.down = false
	releaseSleepHold()
}

// giveBack restores what is still owed and reports whether something can lock.
func (o *sleepOwners) giveBack() bool {
	o.Lock()
	defer o.Unlock()
	if !o.down {
		return true
	}
	o.down = false
	return o.restore()
}

// restoreSleepOwners gives back the idle and lid owners an update stopped. Both
// lock through the shell daemon, so when that will not answer, the lid and
// suspend are held instead and it reports false.
func restoreSleepOwners() bool {
	err := restartShellDaemon()
	if err == nil {
		releaseSleepHold()
		// the daemon locks before sleep by itself, so these failing holds nothing
		if err := activatePowerPolicy(); err != nil {
			progress.logf(i18n.Tf("could not bring back the idle and lid policy: %v", err))
		}
		return true
	}
	progress.logf(i18n.Tf("could not restore the lock before sleep: %v", err))
	app := host.Default()
	if app.Transient([]string{"is-active", sleepHoldUnit}) == host.ExitOK {
		return false // an earlier run's hold is still up
	}
	wait := "until " + pkgBin("ryoku-shell") + " sleep-ready >/dev/null 2>&1; do sleep 5; done"
	if code := app.Transient([]string{
		"start", sleepHoldUnit, "--",
		"ryoku-host", "inhibit", "--what=sleep:handle-lid-switch", "--mode=block",
		"--who=ryoku-sleep-hold", "--why=nothing can lock the screen before sleep",
		"/bin/sh", "-c", wait,
	}); code != host.ExitOK {
		progress.logf(i18n.Tf("could not hold the lid and sleep: host transient exit %d", code))
	}
	return false
}

func restartShellDaemon() error {
	// a daemon that is up, or still coming up, is left alone and waited for
	if exec.Command(pkgBin("ryoku-shell"), "ping").Run() != nil {
		if err := startShell(); err != nil {
			return err
		}
	}
	_, err := waitForShellReady(true)
	return err
}

// releaseSleepHold lets go of an earlier run's hold once something can lock.
func releaseSleepHold() {
	app := host.Default()
	if app.Transient([]string{"is-active", sleepHoldUnit}) == host.ExitOK {
		_ = app.Transient([]string{"stop", sleepHoldUnit})
	}
}
