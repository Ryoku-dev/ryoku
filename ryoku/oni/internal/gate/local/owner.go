package local

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"ryoku/oni/internal/shield"
)

// systemUIDs are the accounts below this, root and the service users a
// package installs (such as ollama); a model server running as one was set
// up by the system, not started by a program of the user's.
const systemUIDs = 1000

// What the listener check reads, replaced by tests.
var (
	procDir      = "/proc"
	ownUID       = os.Getuid
	insideShield = shield.Inside
)

// RefusedError is a local address where something other than the user's
// model server listens. Nothing is ever sent there.
type RefusedError struct {
	Address string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("Something other than your model server is listening at %s, so Oni will not send it anything.", e.Address)
}

// checkListener decides, before a byte is written, whether the process
// listening at a loopback address may be sent prompts: a system account may,
// and so may this user's own program unless it runs inside an Oni shield,
// where an agent could have started it. Anything that cannot be told is
// refused. An address of another machine cannot be checked from here; it is
// reached only because the user typed it.
func checkListener(addr netip.AddrPort) error {
	ip := addr.Addr().Unmap()
	if !ip.IsLoopback() {
		return nil
	}
	refused := &RefusedError{Address: netip.AddrPortFrom(ip, addr.Port()).String()}
	listeners, err := findListeners(ip, addr.Port())
	if err != nil || len(listeners) == 0 {
		return refused
	}
	for _, l := range listeners {
		switch {
		case l.uid < systemUIDs:
		case l.uid != ownUID():
			return refused
		default:
			pids := holders(l.inode)
			if len(pids) == 0 {
				return refused
			}
			for _, pid := range pids {
				if insideShield(pid) {
					return refused
				}
			}
		}
	}
	return nil
}

// listener is one listening socket from /proc/net/tcp or tcp6.
type listener struct {
	uid   int
	inode uint64
}

// findListeners are the sockets listening on port that take connections
// for ip: bound to it, or to every address of its family. An IPv6 socket
// bound to every address takes IPv4 connections too.
func findListeners(ip netip.Addr, port uint16) ([]listener, error) {
	var found []listener
	var firstErr error
	for _, table := range []string{"tcp", "tcp6"} {
		got, err := readListeners(procDir+"/net/"+table, func(bound netip.Addr) bool {
			bound = bound.Unmap()
			return bound == ip || bound.IsUnspecified()
		}, port)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		found = append(found, got...)
	}
	if len(found) == 0 {
		return nil, firstErr
	}
	return found, nil
}

// tcpListen is the state of a listening socket in /proc/net/tcp.
const tcpListen = "0A"

func readListeners(path string, takes func(netip.Addr) bool, port uint16) ([]listener, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var found []listener
	lines := bufio.NewScanner(f)
	lines.Scan() // the heading
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) < 10 || fields[3] != tcpListen {
			continue
		}
		bound, ok := parseProcAddr(fields[1])
		if !ok || bound.Port() != port || !takes(bound.Addr()) {
			continue
		}
		uid, err1 := strconv.Atoi(fields[7])
		inode, err2 := strconv.ParseUint(fields[9], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		found = append(found, listener{uid: uid, inode: inode})
	}
	return found, lines.Err()
}

// parseProcAddr reads an address as /proc/net/tcp writes it: the address in
// hex as 32-bit words in host order, a colon, the port in hex.
func parseProcAddr(s string) (netip.AddrPort, bool) {
	hexAddr, hexPort, ok := strings.Cut(s, ":")
	if !ok {
		return netip.AddrPort{}, false
	}
	raw, err := hex.DecodeString(hexAddr)
	if err != nil || (len(raw) != 4 && len(raw) != 16) {
		return netip.AddrPort{}, false
	}
	port, err := strconv.ParseUint(hexPort, 16, 16)
	if err != nil {
		return netip.AddrPort{}, false
	}
	for i := 0; i < len(raw); i += 4 {
		binary.NativeEndian.PutUint32(raw[i:], binary.BigEndian.Uint32(raw[i:]))
	}
	addr, ok := netip.AddrFromSlice(raw)
	return netip.AddrPortFrom(addr, uint16(port)), ok
}

// holders are the processes of this user that hold the socket with inode
// open; another user's are never readable, and are never this user's.
func holders(inode uint64) []int {
	target := "socket:[" + strconv.FormatUint(inode, 10) + "]"
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		fdDir := procDir + "/" + e.Name() + "/fd"
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			if link, err := os.Readlink(fdDir + "/" + fd.Name()); err == nil && link == target {
				pids = append(pids, pid)
				break
			}
		}
	}
	return pids
}
