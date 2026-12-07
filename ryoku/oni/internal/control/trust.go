package control

import (
	"os"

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
	wire.OpChatPermission:       true,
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

// hiddenSentence answers a program whose file Oni cannot read: one that
// made itself undumpable and dialled without client.Reveal, so nothing
// says which program it is.
const hiddenSentence = "Oni cannot tell which program this is, because the program has made itself unreadable to other programs, so it refused the connection."

// admitPerson refuses req unless the peer ran the Oni app shipped beside
// this onid when it connected and is still that process, and refuses an
// answer from the process that asked for the approval, from one it
// started, or from one its parent started.
//
// The app keeps its /proc entry unreadable except while it dials, so which
// program it runs is read once, at accept, before the ready byte, and kept
// on the connection; later checks read only /proc/<pid>/stat, whose start
// time proves the pid still names the process that connected.
//
// What still passes by design: a program running outside the Shield as
// the user can start the real app on its own and drive it, or connect and
// then exec the app so the app's file is what the kernel names at accept;
// and an answer from a process unrelated to the asker's family is taken.
// While the app dials it is readable, so where ptrace is not limited to
// ancestors another program of the user may attach to it in that moment
// and act as it, as it could have at any moment before the app hid itself.
// A connection the app made is not handed on with its standing: a process
// that took it over by inheritance or descriptor passing is refused once
// the app exits, and taking it from the running app needs the ptrace
// access the app denies except while it dials. The checks keep a harness
// from approving its own requests in the ordinary way; they do not stand
// against everything that runs as the user.
func (m *mux) admitPerson(c *conn, req *wire.Request) error {
	if !forPerson(req) {
		return nil
	}
	if c.isolated || !c.app || !c.peer.Alive() {
		return notForPerson()
	}
	var approval string
	switch req.Op {
	case wire.OpApprovalsAnswer:
		var args wire.ApprovalsAnswerArgs
		if wire.DecodeArgs(req.Args, &args) != nil {
			return nil
		}
		approval = args.ID
	case wire.OpChatPermission:
		// a chat's question is an approval the chat's harness asked for
		var args wire.ChatPermissionArgs
		if wire.DecodeArgs(req.Args, &args) != nil {
			return nil
		}
		approval, _ = m.d.chats.ApprovalOf(args.ID, args.Request)
	default:
		return nil
	}
	asker, ok := m.d.broker.RequesterPid(approval)
	if !ok || asker <= 0 {
		return nil
	}
	family := map[int]bool{asker: true}
	// The asker's parent counts too, unless it is init or the shell daemon
	// that started onid, which start the desktop and the app as well.
	if line := peer.Lineage(asker, 2); len(line) == 2 && line[1] > 1 && line[1] != os.Getppid() {
		family[line[1]] = true
	}
	for _, pid := range peer.Lineage(c.peer.Pid, 64) {
		if family[pid] {
			return wire.NewError(wire.CodeDenied, "A program cannot answer an approval it asked for.")
		}
	}
	return nil
}
