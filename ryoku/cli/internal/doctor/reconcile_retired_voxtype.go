package doctor

import (
	"os"
	"os/exec"
	"path/filepath"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// ---- reconciler: retired Voxtype service ------------------------------------
//
// Before ryoku-dictation, the Hub ran `voxtype setup systemd` at every login and
// added a drop-in that restarts voxtype.service forever. Upgraded boxes still
// run that daemon beside ryoku-dictation, and once voxtype-bin is removed the
// drop-in makes the dead unit retry every two seconds. The drop-in is Ryoku's
// own file, so it is the evidence: no drop-in, nothing to do.

func retiredVoxtypeDropIn() string {
	return filepath.Join(sys.ConfigHome(), "systemd", "user", "voxtype.service.d", "ryoku-resilient.conf")
}

func reconcileRetiredVoxtype(checkOnly bool) recResult {
	dropIn := retiredVoxtypeDropIn()
	if !sys.Exists(dropIn) {
		return okRes(i18n.T("no retired Voxtype service"))
	}
	if checkOnly {
		return wouldRes(i18n.T("the retired Voxtype service is still set up to run beside Ryoku dictation")).
			withFix(i18n.T("ryoku doctor removes Ryoku's restart drop-in, and turns voxtype.service off once its binary is gone"))
	}

	// The drop-in is ours, so it always goes. The service is only turned off
	// when the voxtype binary is gone: then the unit is dead and would restart
	// forever. Someone who kept using Voxtype keeps it, minus our restart rule.
	_, binErr := exec.LookPath("voxtype")
	binGone := binErr != nil
	if binGone && (doctorService("--user", "is-enabled", "voxtype.service") == host.ExitOK ||
		doctorService("--user", "is-active", "voxtype.service") == host.ExitOK) {
		if doctorService("--user", "disable", "--now", "voxtype.service") != host.ExitOK {
			return failRes(i18n.T("could not turn off voxtype.service")).
				withFix(i18n.T("systemctl --user disable --now voxtype.service"))
		}
	}
	if err := os.Remove(dropIn); err != nil && !os.IsNotExist(err) {
		return failRes(i18n.T("could not remove %s: %v"), tildeOf(dropIn), err)
	}
	_ = os.Remove(filepath.Dir(dropIn)) // only when empty
	if binGone {
		// the unit lives in the user's config, not the package, so it survives
		// the uninstall and is dead weight once the binary is gone
		_ = os.Remove(filepath.Join(sys.ConfigHome(), "systemd", "user", "voxtype.service"))
	}
	_ = doctorService("--user", "daemon-reload")

	if !binGone {
		return fixedRes(i18n.T("removed Ryoku's restart drop-in from voxtype.service; Voxtype keeps running, but Ryoku dictation replaces it, so the voxtype-bin package can be removed"))
	}
	return fixedRes(i18n.T("turned off the retired Voxtype service and removed its leftover unit and restart drop-in"))
}
