package control

import (
	"os"
	"path/filepath"
	"strconv"

	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// personOps are answered only for the person at the desktop: the shell over
// the supervisor link, or the Oni app as the kernel names its program. A
// harness, a script or ryoni must not approve its own requests or widen
// what Oni may do. This keeps out programs Oni runs, inside or outside the
// Shield; a program the user starts outside the Shield can still drive the
// desktop or the app as the user, which no check here can tell apart.
var personOps = map[string]bool{
	wire.OpApprovalsAnswer:      true,
	wire.OpApprovalsGrantRevoke: true,
	wire.OpRulesSet:             true,
}

// personSettings are the settings.patch keys only the person may change.
var personSettings = map[string]bool{
	wire.SettingFullAccess: true,
	wire.SettingShield:     true,
}

// forPerson reports whether req may come only from the person.
func forPerson(req *wire.Request) bool {
	if personOps[req.Op] {
		return true
	}
	if req.Op != wire.OpSettingsPatch {
		return false
	}
	var args wire.SettingsPatchArgs
	if wire.DecodeArgs(req.Args, &args) != nil {
		return false
	}
	return personSettings[args.Key]
}

func notForPerson() error {
	return wire.NewError(wire.CodeDenied, "Answer approvals in Oni or on the desktop.")
}

// admitPerson refuses req unless the peer runs the Oni app shipped beside
// this onid, and refuses an answer from the process that asked for the
// approval, from one it started, or from one its parent started.
//
// What still passes by design: a program running outside the Shield as
// the user can start the real app on its own and drive it, or connect and
// then exec the app so the app's file is what the kernel names; and an
// answer from a process unrelated to the asker's family is taken. The
// checks keep a harness from approving its own requests in the ordinary
// way; they do not stand against everything that runs as the user.
func (m *mux) admitPerson(c *conn, req *wire.Request) error {
	if !forPerson(req) {
		return nil
	}
	if c.isolated || !isApp(c.peer.Pid, m.d.opts.AppPath) {
		return notForPerson()
	}
	if req.Op != wire.OpApprovalsAnswer {
		return nil
	}
	var args wire.ApprovalsAnswerArgs
	if wire.DecodeArgs(req.Args, &args) != nil {
		return nil
	}
	asker, ok := m.d.broker.RequesterPid(args.ID)
	if !ok || asker <= 0 {
		return nil
	}
	family := map[int]bool{asker: true}
	// The asker's parent counts too, unless it is init or the shell daemon
	// that started onid, which start the desktop and the app as well.
	if line := peer.Ancestry(asker, 2); len(line) == 2 && line[1].Pid > 1 && line[1].Pid != os.Getppid() {
		family[line[1].Pid] = true
	}
	for _, p := range peer.Ancestry(c.peer.Pid, 64) {
		if family[p.Pid] {
			return wire.NewError(wire.CodeDenied, "A program cannot answer an approval it asked for.")
		}
	}
	return nil
}

// isApp reports whether process pid runs the app's file, compared by file
// identity with symlinks on the app's path resolved. An app replaced on
// disk by an update while it runs still counts: its link names the app's
// path marked deleted, which only a process started from that file shows.
func isApp(pid int, appPath string) bool {
	want, err := filepath.EvalSymlinks(appPath)
	if err != nil {
		return false
	}
	exe := filepath.Join("/proc", strconv.Itoa(pid), "exe")
	link, err := os.Readlink(exe)
	if err != nil {
		return false
	}
	if link == want+" (deleted)" {
		return true
	}
	wantInfo, err := os.Stat(want)
	if err != nil {
		return false
	}
	gotInfo, err := os.Stat(exe)
	return err == nil && os.SameFile(gotInfo, wantInfo)
}
