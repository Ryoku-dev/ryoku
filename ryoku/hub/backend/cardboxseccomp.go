package main

import (
	"encoding/binary"
	"fmt"
)

// The locked box passes this deny list to bwrap with --seccomp. Everything not listed stays
// allowed, because Qt's JIT, llvmpipe and weston need a wide set. The namespaces and the empty
// filesystem do most of the work; this list closes the kernel doors a bug in the card's engine
// could use next. Numbers come from the kernel tables of each architecture.
type cardboxSyscall struct {
	name         string
	amd64, arm64 int
}

var cardboxDenied = []cardboxSyscall{
	{"ptrace", 101, 117}, {"process_vm_readv", 310, 270}, {"process_vm_writev", 311, 271}, {"kcmp", 312, 272},
	{"pidfd_getfd", 438, 438}, {"memfd_secret", 447, 447},
	{"io_uring_setup", 425, 425}, {"io_uring_enter", 426, 426}, {"io_uring_register", 427, 427},
	{"bpf", 321, 280}, {"userfaultfd", 323, 282}, {"perf_event_open", 298, 241},
	{"keyctl", 250, 219}, {"add_key", 248, 217}, {"request_key", 249, 218},
	{"unshare", 272, 97}, {"setns", 308, 268},
	{"mount", 165, 40}, {"umount2", 166, 39}, {"pivot_root", 155, 41}, {"chroot", 161, 51},
	{"mount_setattr", 442, 442}, {"open_tree", 428, 428}, {"move_mount", 429, 429},
	{"fsopen", 430, 430}, {"fsconfig", 431, 431}, {"fsmount", 432, 432}, {"fspick", 433, 433},
	{"open_by_handle_at", 304, 265}, {"name_to_handle_at", 303, 264}, {"fanotify_init", 300, 262},
	{"kexec_load", 246, 104}, {"kexec_file_load", 320, 294},
	{"init_module", 175, 105}, {"finit_module", 313, 273}, {"delete_module", 176, 106},
	{"reboot", 169, 142}, {"swapon", 167, 224}, {"swapoff", 168, 225}, {"acct", 163, 89},
	{"settimeofday", 164, 170}, {"clock_settime", 227, 112}, {"clock_adjtime", 305, 266}, {"adjtimex", 159, 171},
	{"lookup_dcookie", 212, 18}, {"quotactl", 179, 60}, {"syslog", 103, 116},
	{"iopl", 172, -1}, {"ioperm", 173, -1},
}

const (
	seccompEPERM  = 0x00050000 | 1
	seccompENOSYS = 0x00050000 | 38
	seccompAllow  = 0x7fff0000
	seccompKill   = 0x80000000
	// The namespace bits of clone's flags: new mount, cgroup, uts, ipc, user, pid and net.
	afUnix       = 1
	cloneNewMask = 0x00020000 | 0x02000000 | 0x04000000 | 0x08000000 | 0x10000000 | 0x20000000 | 0x40000000
)

type bpfInsn struct {
	op     uint16
	jt, jf uint8
	k      uint32
}

// cardboxSeccomp builds the classic BPF program for goarch ("amd64" or "arm64") in the byte
// layout bwrap reads from its --seccomp file descriptor. It fails on any other architecture,
// so a card is never drawn without the filter.
func cardboxSeccomp(goarch string) ([]byte, error) {
	var audit uint32
	pick := func(s cardboxSyscall) int { return s.amd64 }
	cloneNr, clone3Nr, socketNr := 56, 435, 41
	switch goarch {
	case "amd64":
		audit = 0xc000003e
	case "arm64":
		audit, cloneNr, socketNr = 0xc00000b7, 220, 198
		pick = func(s cardboxSyscall) int { return s.arm64 }
	default:
		return nil, fmt.Errorf("the locked box has no seccomp filter for %s", goarch)
	}
	const (
		ld, jeq, jset, ret = 0x20, 0x15, 0x45, 0x06
	)
	var denied []int
	for _, s := range cardboxDenied {
		if n := pick(s); n >= 0 {
			denied = append(denied, n)
		}
	}
	// Layout: header, the clone and socket jumps, one jump per number, allow, the clone check, the
	// socket check (only AF_UNIX, which Wayland needs), then the answers.
	head := 4
	if goarch == "amd64" {
		head = 5 // also refuse the x32 system call range
	}
	total := head + 3 + len(denied) + 1 + 3 + 3 + 4
	cloneAt := head + 3 + len(denied) + 1
	sockAt := cloneAt + 3
	eperm, enosys, kill := total-4, total-3, total-1
	rel := func(from, to int) uint8 {
		if d := to - from - 1; d >= 0 && d <= 255 {
			return uint8(d)
		}
		panic("seccomp jump out of range")
	}
	var p []bpfInsn
	add := func(i bpfInsn) { p = append(p, i) }
	add(bpfInsn{ld, 0, 0, 4})
	add(bpfInsn{jeq, 1, 0, audit})
	add(bpfInsn{ret, 0, 0, seccompKill})
	add(bpfInsn{ld, 0, 0, 0})
	if goarch == "amd64" {
		add(bpfInsn{jset, rel(len(p), kill), 0, 0x40000000})
	}
	add(bpfInsn{jeq, rel(len(p), cloneAt), 0, uint32(cloneNr)})
	add(bpfInsn{jeq, rel(len(p), enosys), 0, uint32(clone3Nr)})
	add(bpfInsn{jeq, rel(len(p), sockAt), 0, uint32(socketNr)})
	for _, n := range denied {
		add(bpfInsn{jeq, rel(len(p), eperm), 0, uint32(n)})
	}
	add(bpfInsn{ret, 0, 0, seccompAllow})
	add(bpfInsn{ld, 0, 0, 16})
	add(bpfInsn{jset, rel(len(p), eperm), 0, cloneNewMask})
	add(bpfInsn{ret, 0, 0, seccompAllow})
	add(bpfInsn{ld, 0, 0, 16})
	add(bpfInsn{jeq, 0, rel(len(p), eperm), afUnix})
	add(bpfInsn{ret, 0, 0, seccompAllow})
	add(bpfInsn{ret, 0, 0, seccompEPERM})
	add(bpfInsn{ret, 0, 0, seccompENOSYS})
	add(bpfInsn{ret, 0, 0, seccompAllow})
	add(bpfInsn{ret, 0, 0, seccompKill})
	if len(p) != total {
		panic("seccomp layout")
	}
	out := make([]byte, 0, 8*len(p))
	for _, i := range p {
		out = binary.LittleEndian.AppendUint16(out, i.op)
		out = append(out, i.jt, i.jf)
		out = binary.LittleEndian.AppendUint32(out, i.k)
	}
	return out, nil
}
