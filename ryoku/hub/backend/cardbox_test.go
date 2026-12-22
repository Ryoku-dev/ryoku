package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// cbGate waits on the shared display gate of this PC when it exists, and skips when the box
// cannot run here: these tests start real weston and bubblewrap processes.
func cbGate(t *testing.T) cardboxTools {
	t.Helper()
	tools, err := cardboxFind()
	if err != nil {
		t.Skip("locked box integration test needs bwrap, weston and the Qt qml tool:", err)
	}
	if _, e := os.Stat("/var/tmp/sandbox-gate.sh"); e == nil {
		gate := exec.Command("/var/tmp/sandbox-gate.sh")
		gate.Env = []string{"PATH=/usr/bin:/bin"}
		if out, e := gate.CombinedOutput(); e != nil {
			t.Skip("display gate is busy:", string(out))
		}
	}
	return tools
}

// cbEnv points the box at the repo's own host QML and private data and cache folders.
func cbEnv(t *testing.T) cfAuthor {
	t.Helper()
	a := cfEnv(t)
	cardboxRenderCard = cardboxRenderStored
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "hub", "quickshell"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "shell"), 0700); err != nil {
		t.Fatal(err)
	}
	src, _ := filepath.Abs("../quickshell/cardbox")
	if err := os.Symlink(src, filepath.Join(root, "hub", "quickshell", "cardbox")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_SHELL_DIR", filepath.Join(root, "shell"))
	return a
}

// cbStore puts a card with the given QML into the binder the way accept does.
func cbStore(t *testing.T, a cfAuthor, qml string, extra ...cfFile) string {
	t.Helper()
	return cbStoreWith(t, a, cfManifest(a.id, 1, "Box Test"), qml, extra...)
}

func cbStoreWith(t *testing.T, a cfAuthor, manifest, qml string, extra ...cfFile) string {
	t.Helper()
	sealed, qr := cfSeal(t, a, cfZip(t, append([]cfFile{
		{name: "manifest.json", body: manifest}, {name: "Card.qml", body: qml}}, extra...)...))
	var m cardManifest
	if e := json.Unmarshal([]byte(manifest), &m); e != nil {
		t.Fatal(e)
	}
	dir, _ := cardfileCardsDir()
	card := filepath.Join(dir, cardfileStoreID(a.id, m.Name))
	os.MkdirAll(card, 0700)
	os.WriteFile(filepath.Join(card, "card.ryocard"), sealed, 0600)
	os.WriteFile(filepath.Join(card, "card.qr"), []byte(qr+"\n"), 0600)
	return card
}

// The card moves a square with the time the host gives it, so every loop frame differs.
const cbGoodQML = `import QtQuick
Item {
    property real time: 0
    property var card
    width: 630; height: 880
    Rectangle { anchors.fill: parent; color: "#2040c0" }
    Rectangle { x: 0; y: 0; width: 315; height: 440; color: "#e0a020" }
    Rectangle { x: 20 + time * 150; y: 600; width: 60; height: 60; color: "#ffffff" }
}
`

func TestCardboxRendersGoodCard(t *testing.T) {
	a := cbEnv(t)
	cbGate(t)
	card := cbStore(t, a, cbGoodQML)
	if err := cardboxRenderStored(cardfileStoreID(a.id, "Box Test")); err != nil {
		note, _ := os.ReadFile(filepath.Join(card, "render.json"))
		t.Fatal(err, string(note))
	}
	raw, err := os.ReadFile(filepath.Join(card, "poster.png"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() != cardboxWidth || img.Bounds().Dy() != cardboxHeight {
		t.Fatal("poster", err, img.Bounds())
	}
	// The card is drawn at design size 630x880 and scaled to the poster: the yellow quarter is the top left.
	near := func(x, y int, r, g, b uint32) bool {
		cr, cg, cb, _ := img.At(x, y).RGBA()
		d := func(a, b uint32) bool { return a>>8 > b-24 && a>>8 < b+24 }
		return d(cr, r) && d(cg, g) && d(cb, b)
	}
	if !near(40, 40, 0xe0, 0xa0, 0x20) || !near(250, 400, 0x20, 0x40, 0xc0) {
		t.Fatalf("poster pixels are not the card's colours: %v %v", img.At(40, 40), img.At(250, 400))
	}
	loop, err := os.ReadFile(filepath.Join(card, "loop.webp"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := parseWebP(loop)
	if err != nil || len(info.Frames) != cardboxFrames || info.Width != cardboxWidth {
		t.Fatal("loop", err, info)
	}
	if note, _ := os.ReadFile(filepath.Join(card, "render.json")); !strings.Contains(string(note), `"ok":true`) {
		t.Fatal(string(note))
	}
}

// cbNoLeftovers fails when a run left a work folder or a process that still names one.
func cbNoLeftovers(t *testing.T) {
	t.Helper()
	root, _ := cardboxRoot()
	if left, _ := filepath.Glob(filepath.Join(root, "box-*")); len(left) > 0 {
		t.Fatalf("temp folders left behind: %v", left)
	}
	var live []string
	for try := 0; try < 20; try++ {
		live = live[:0]
		procs, _ := filepath.Glob("/proc/[0-9]*/cmdline")
		for _, p := range procs {
			if raw, e := os.ReadFile(p); e == nil && bytes.Contains(raw, []byte(root)) {
				live = append(live, p)
			}
		}
		if len(live) == 0 {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("processes left behind: %v", live)
}

// --- seccomp: a small interpreter for the classic BPF the filter is made of ---

var cbArch = map[string]uint32{"amd64": 0xc000003e, "arm64": 0xc00000b7}

func cbBPF(t *testing.T, prog []byte, arch, nr uint32, flags uint64) uint32 {
	t.Helper()
	var acc uint32
	for pc, steps := 0, 0; steps < 1000; steps++ {
		ins := prog[pc*8:]
		op, jt, jf, k := binary.LittleEndian.Uint16(ins), int(ins[2]), int(ins[3]), binary.LittleEndian.Uint32(ins[4:])
		switch op {
		case 0x20:
			switch k {
			case 0:
				acc = nr
			case 4:
				acc = arch
			case 16:
				acc = uint32(flags)
			default:
				t.Fatalf("filter reads offset %d", k)
			}
		case 0x15:
			pc += map[bool]int{true: jt, false: jf}[acc == k]
		case 0x45:
			pc += map[bool]int{true: jt, false: jf}[acc&k != 0]
		case 0x06:
			return k
		default:
			t.Fatalf("filter uses opcode %#x", op)
		}
		pc++
	}
	t.Fatal("filter does not end")
	return 0
}

func TestCardboxSeccompFilter(t *testing.T) {
	for goarch, audit := range cbArch {
		prog, err := cardboxSeccomp(goarch)
		if err != nil || len(prog)%8 != 0 {
			t.Fatal(goarch, err)
		}
		run := func(nr int, flags uint64) uint32 { return cbBPF(t, prog, audit, uint32(nr), flags) }
		for _, s := range cardboxDenied {
			nr := s.amd64
			if goarch == "arm64" {
				nr = s.arm64
			}
			if nr >= 0 && run(nr, 0) != seccompEPERM {
				t.Errorf("%s: %s is not denied", goarch, s.name)
			}
		}
		read, mprotect, futex, mmap, clone := 0, 10, 202, 9, 56
		if goarch == "arm64" {
			read, mprotect, futex, mmap, clone = 63, 226, 98, 222, 220
		}
		for _, nr := range []int{read, mprotect, futex, mmap} {
			if run(nr, 0) != seccompAllow {
				t.Errorf("%s: system call %d, which Qt needs, is not allowed", goarch, nr)
			}
		}
		const thread = 0x3d0f00 // CLONE_VM|FS|FILES|SIGHAND|THREAD|SYSVSEM|SETTLS|PARENT_SETTID|CHILD_CLEARTID
		if run(clone, thread) != seccompAllow {
			t.Errorf("%s: a thread cannot be made", goarch)
		}
		for _, flag := range []uint64{0x10000000, 0x40000000, 0x20000000, 0x00020000, 0x08000000} {
			if run(clone, thread|flag) != seccompEPERM {
				t.Errorf("%s: clone with namespace flag %#x is allowed", goarch, flag)
			}
		}
		sock := 41
		if goarch == "arm64" {
			sock = 198
		}
		if run(sock, 1) != seccompAllow {
			t.Errorf("%s: a Unix socket, which Wayland needs, is not allowed", goarch)
		}
		// netlink, AF_ALG, packet, inet and inet6 sockets reach kernel code a card never needs.
		for _, family := range []uint64{16, 38, 17, 2, 10, 0} {
			if run(sock, family) != seccompEPERM {
				t.Errorf("%s: socket family %d is allowed", goarch, family)
			}
		}
		if run(435, 0) != seccompENOSYS {
			t.Errorf("%s: clone3 must answer ENOSYS so libc falls back to clone", goarch)
		}
		if cbBPF(t, prog, audit^1, uint32(read), 0) != seccompKill {
			t.Errorf("%s: a foreign architecture is not killed", goarch)
		}
		if goarch == "amd64" && run(0x40000000|read, 0) != seccompKill {
			t.Error("the x32 system call range is allowed")
		}
	}
	if _, err := cardboxSeccomp("riscv64"); err == nil {
		t.Fatal("an architecture without a table must refuse, not run unfiltered")
	}
}

// The tables are written by hand for two architectures; the running one is checked against the kernel's.
func TestCardboxSeccompNumbers(t *testing.T) {
	want := map[string]int{
		"ptrace": unix.SYS_PTRACE, "process_vm_readv": unix.SYS_PROCESS_VM_READV, "process_vm_writev": unix.SYS_PROCESS_VM_WRITEV,
		"kcmp": unix.SYS_KCMP, "pidfd_getfd": unix.SYS_PIDFD_GETFD, "memfd_secret": unix.SYS_MEMFD_SECRET,
		"io_uring_setup": unix.SYS_IO_URING_SETUP, "io_uring_enter": unix.SYS_IO_URING_ENTER, "io_uring_register": unix.SYS_IO_URING_REGISTER,
		"bpf": unix.SYS_BPF, "userfaultfd": unix.SYS_USERFAULTFD, "perf_event_open": unix.SYS_PERF_EVENT_OPEN,
		"keyctl": unix.SYS_KEYCTL, "add_key": unix.SYS_ADD_KEY, "request_key": unix.SYS_REQUEST_KEY,
		"unshare": unix.SYS_UNSHARE, "setns": unix.SYS_SETNS, "mount": unix.SYS_MOUNT, "umount2": unix.SYS_UMOUNT2,
		"pivot_root": unix.SYS_PIVOT_ROOT, "chroot": unix.SYS_CHROOT, "mount_setattr": unix.SYS_MOUNT_SETATTR,
		"open_tree": unix.SYS_OPEN_TREE, "move_mount": unix.SYS_MOVE_MOUNT, "fsopen": unix.SYS_FSOPEN, "fsconfig": unix.SYS_FSCONFIG,
		"fsmount": unix.SYS_FSMOUNT, "fspick": unix.SYS_FSPICK, "open_by_handle_at": unix.SYS_OPEN_BY_HANDLE_AT,
		"name_to_handle_at": unix.SYS_NAME_TO_HANDLE_AT, "fanotify_init": unix.SYS_FANOTIFY_INIT,
		"kexec_load": unix.SYS_KEXEC_LOAD, "kexec_file_load": unix.SYS_KEXEC_FILE_LOAD,
		"init_module": unix.SYS_INIT_MODULE, "finit_module": unix.SYS_FINIT_MODULE, "delete_module": unix.SYS_DELETE_MODULE,
		"reboot": unix.SYS_REBOOT, "swapon": unix.SYS_SWAPON, "swapoff": unix.SYS_SWAPOFF, "acct": unix.SYS_ACCT,
		"settimeofday": unix.SYS_SETTIMEOFDAY, "clock_settime": unix.SYS_CLOCK_SETTIME, "clock_adjtime": unix.SYS_CLOCK_ADJTIME,
		"adjtimex": unix.SYS_ADJTIMEX, "lookup_dcookie": unix.SYS_LOOKUP_DCOOKIE, "quotactl": unix.SYS_QUOTACTL, "syslog": unix.SYS_SYSLOG,
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("no table for", runtime.GOARCH)
	}
	for _, s := range cardboxDenied {
		have := s.amd64
		if runtime.GOARCH == "arm64" {
			have = s.arm64
		}
		if w, ok := want[s.name]; ok && w != have {
			t.Errorf("%s is %d in the table and %d in the kernel's list", s.name, have, w)
		} else if !ok && s.name != "iopl" && s.name != "ioperm" {
			t.Errorf("%s is not cross-checked", s.name)
		}
	}
	if unix.SYS_CLONE != map[string]int{"amd64": 56, "arm64": 220}[runtime.GOARCH] || unix.SYS_CLONE3 != 435 {
		t.Error("clone numbers in the filter are wrong")
	}
}

// --- the arguments of both sandboxes ---

func cbJob(t *testing.T, mode string) cardboxJob {
	t.Helper()
	d := t.TempDir()
	return cardboxJob{Mode: mode, Bwrap: "/usr/bin/bwrap", Weston: "/usr/bin/weston", QtDir: "/usr/lib/qt6", Card: d + "/card", Host: d + "/host",
		Out: d + "/out", Sock: d + "/sock", Outer: d + "/outer", Seconds: 30, Arg: `{"mode":"` + mode + `"}`, Width: 315, Height: 440}
}

func cbBinds(args []string) (sources []string) {
	for i, a := range args {
		if (a == "--bind" || a == "--ro-bind" || a == "--ro-bind-try" || a == "--dev-bind") && i+2 < len(args) {
			sources = append(sources, args[i+1])
		}
	}
	return
}

func TestCardboxArgumentsAreLocked(t *testing.T) {
	for _, mode := range []string{"render", "play"} {
		j := cbJob(t, mode)
		for name, args := range map[string][]string{"weston": cardboxWestonArgs(j), "card": cardboxQmlArgs(j)} {
			for _, flag := range []string{"--unshare-all", "--unshare-user", "--disable-userns", "--die-with-parent", "--new-session", "--clearenv"} {
				if !slices.Contains(args, flag) {
					t.Errorf("%s %s box lacks %s", mode, name, flag)
				}
			}
			if i := slices.Index(args, "--cap-drop"); i < 0 || args[i+1] != "ALL" {
				t.Errorf("%s %s box keeps capabilities", mode, name)
			}
			for _, src := range cbBinds(args) {
				if strings.HasPrefix(src, filepath.Dir(j.Card)+"/") {
					continue // the job's own folders, which live under the test's temp dir
				}
				for _, bad := range []string{"/home", "/dev/dri", "/run", "/var", "/root", "/sys", "/proc", "/tmp", "/etc/passwd", "/etc/machine-id", "/etc/resolv.conf"} {
					if src == bad || strings.HasPrefix(src, bad+"/") {
						t.Errorf("%s %s box binds %s", mode, name, src)
					}
				}
				if src == "/etc" || src == "/" || src == "/dev" {
					t.Errorf("%s %s box binds %s", mode, name, src)
				}
			}
			for _, a := range args {
				if strings.Contains(a, "QV4_GC_TIMELIMIT") || strings.Contains(a, "DBUS") || strings.Contains(a, "PULSE") || strings.Contains(a, "PIPEWIRE") {
					t.Errorf("%s %s box sets %s", mode, name, a)
				}
			}
		}
		card := cbBinds(cardboxQmlArgs(j))
		if slices.Contains(card, j.Outer) || slices.Contains(card, "/usr/bin/weston") {
			t.Errorf("%s: the card's box can see the desktop's socket or weston", mode)
		}
		if slices.Contains(cbBinds(cardboxWestonArgs(j)), j.Card) {
			t.Errorf("%s: weston can see the card's files", mode)
		}
		if got := slices.Contains(cbBinds(cardboxWestonArgs(j)), j.Outer); got != (mode == "play") {
			t.Errorf("%s: the user's socket is bound to weston: %v", mode, got)
		}
		qml := cardboxQmlArgs(j)
		if !slices.Contains(qml, "--tmpfs") || qml[len(qml)-2] != "--" || qml[len(qml)-1] != j.Arg {
			t.Errorf("%s: the host argument must follow --", mode)
		}
	}
	if args := cardboxWestonArgs(cbJob(t, "render")); !slices.Contains(args, "--backend=headless") || slices.Contains(args, "--fullscreen") {
		t.Error("render weston is headless and never fullscreen")
	}
	if args := cardboxWestonArgs(cbJob(t, "play")); !slices.Contains(args, "--backend=wayland") || !slices.Contains(args, "--renderer=pixman") || slices.Contains(args, "--fullscreen") {
		t.Error("play weston is a window with the pixman renderer, never fullscreen")
	}
}

// Every import the check calls a drawing import must load in the box, and the box must hold nothing else.
func TestCardboxModulesMatchTheCheck(t *testing.T) {
	bound := func(path string) bool {
		for _, m := range cardboxModules {
			if m == path || strings.HasPrefix(path, m+"/") || strings.HasPrefix(m, path+"/") {
				return true
			}
		}
		return false
	}
	for mod := range cardfileDrawingImports {
		if !bound(strings.ReplaceAll(mod, ".", "/")) {
			t.Errorf("%s passes the check but is not bound in the box", mod)
		}
	}
	for _, m := range cardboxModules {
		for _, bad := range []string{"Quickshell", "QtWebEngine", "QtCore", "QtNetwork", "Qt/labs", "QtQuick/Dialogs", "QtQuick/Controls", "QtTest"} {
			if strings.HasPrefix(m, bad) {
				t.Errorf("the box binds %s", m)
			}
		}
	}
}

func TestCardboxRefusesWithoutItsParts(t *testing.T) {
	a := cbEnv(t)
	cbStore(t, a, cbGoodQML)
	t.Setenv("PATH", t.TempDir())
	if _, err := cardboxFind(); err == nil || !strings.Contains(err.Error(), "never drawn") {
		t.Fatal("a missing bwrap must refuse", err)
	}
	if _, err := cardboxLauncher(30, "/x"); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatal("no way to limit the card must refuse", err)
	}
	if err := cardboxRenderStored(cardfileStoreID(a.id, "Box Test")); err == nil {
		t.Fatal("rendered without a box")
	}
	dir, _ := cardfileCardsDir()
	if _, e := os.Stat(filepath.Join(dir, cardfileStoreID(a.id, "Box Test"), "poster.png")); e == nil {
		t.Fatal("a poster exists although nothing drew it")
	}
	note, _ := os.ReadFile(filepath.Join(dir, cardfileStoreID(a.id, "Box Test"), "render.json"))
	if !strings.Contains(string(note), `"ok":false`) {
		t.Fatal("the failure is not recorded:", string(note))
	}
	if err := cardboxPlay(cardfileStoreID(a.id, "Box Test")); err == nil {
		t.Fatal("played without a box")
	}
}

// Accept adds a card even when the box cannot draw it, and says so.
func TestCardfileAcceptKeepsCardWhenDrawingFails(t *testing.T) {
	a := cbEnv(t)
	t.Setenv("PATH", t.TempDir())
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	f := filepath.Join(t.TempDir(), "c.ryocard")
	os.WriteFile(f, sealed, 0600)
	got, err := cfRun(t, qr, "accept", f)
	if err != nil || got["ok"] != true || got["rendered"] != false || got["renderError"] == nil {
		t.Fatal(err, got)
	}
	dir, _ := cardfileCardsDir()
	if _, e := os.Stat(filepath.Join(dir, cardfileStoreID(a.id, "Ember Card"), "card.ryocard")); e != nil {
		t.Fatal("the card was not added")
	}
}

// --- what the box leaves behind is hostile ---

func TestCardboxCollect(t *testing.T) {
	png1 := append(bytes.Clone(pngMagic), "data"...)
	put := func(dir, name string, body []byte) { os.WriteFile(filepath.Join(dir, name), body, 0600) }
	fill := func(n int) string {
		dir := t.TempDir()
		put(dir, "poster.png", png1)
		for i := 0; i < n; i++ {
			put(dir, fmt.Sprintf("frame-%03d.png", i), png1)
		}
		return dir
	}
	poster, shots, err := cardboxCollect(fill(4), 4)
	if err != nil || len(shots) != 4 || !bytes.Equal(poster, png1) {
		t.Fatal("good output refused", err)
	}
	refuse := func(name, want string, dir string, frames int) {
		t.Helper()
		if _, _, err := cardboxCollect(dir, frames); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", name, err, want)
		}
	}
	d := fill(4)
	put(d, "frame-004.png", png1)
	refuse("too many frames", "more pictures", d, 4)
	d = fill(4)
	for i := 0; i < 40; i++ {
		put(d, fmt.Sprintf("frame-%03d.png", 10+i), png1)
	}
	refuse("a folder full of frames", "more pictures", d, 4)
	refuse("too few frames", "3 of 4", fill(3), 4)
	d = fill(4)
	put(d, "poster.png", append(bytes.Clone(pngMagic), make([]byte, cardboxFileMax)...))
	refuse("oversized file", "larger than", d, 4)
	d = fill(4)
	put(d, "frame-001.png", []byte("GIF89a not a png"))
	refuse("wrong type", "not a PNG", d, 4)
	d = fill(4)
	secret := filepath.Join(t.TempDir(), "secret.png")
	os.WriteFile(secret, png1, 0600)
	os.Remove(filepath.Join(d, "frame-002.png"))
	os.Symlink(secret, filepath.Join(d, "frame-002.png"))
	refuse("symlink", "not a plain file", d, 4)
	d = fill(4)
	os.Remove(filepath.Join(d, "frame-002.png"))
	os.Mkdir(filepath.Join(d, "frame-002.png"), 0700)
	refuse("directory", "not a plain file", d, 4)
	d = fill(4)
	d = fill(2)
	put(d, "notes.txt", []byte("hi"))
	refuse("stray file", "unexpected file", d, 4)
	d = t.TempDir()
	put(d, "frame-000.png", png1)
	refuse("no poster", "no poster", d, 1)
	d = fill(2)
	os.Remove(filepath.Join(d, "poster.png"))
	os.Symlink(secret, filepath.Join(d, "poster.png"))
	refuse("linked poster", "not a plain file", d, 2)
}

func TestCardboxReencodeRejectsWrongPicture(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("the media worker needs bwrap")
	}
	var buf bytes.Buffer
	img := image2(10, 10)
	png.Encode(&buf, img)
	_, _, err := cardboxReencode(context.Background(), t.TempDir(), buf.Bytes(), nil, 315, 440)
	if err == nil || !strings.Contains(err.Error(), "wrong size") {
		t.Fatal("a picture of another size passed", err)
	}
	if _, _, err = cardboxReencode(context.Background(), t.TempDir(), []byte("not a picture"), nil, 315, 440); err == nil {
		t.Fatal("garbage passed the media worker")
	}
}

// --- the manifest's music field ---

func TestCardManifestMusic(t *testing.T) {
	a := cfEnv(t)
	man := func(extra string) string {
		return strings.TrimSuffix(cfManifest(a.id, 1, "Tune"), "}") + extra + "}"
	}
	ok := cfZip(t, cfFile{name: "manifest.json", body: man(`,"music":"sound/theme.ogg"`)}, cfFile{name: "Card.qml", body: cfQML}, cfFile{name: "sound/theme.ogg", body: "OggS"})
	sealed, qr := cfSeal(t, a, ok)
	r := cardfileInspect(sealed, qr)
	if !r.OK || r.Manifest.Music != "sound/theme.ogg" || cfFind(r, "music") == nil || cfFind(r, "music").State != "pass" {
		t.Fatalf("a card with music: %+v", r)
	}
	for name, extra := range map[string]string{
		"not audio":    `,"music":"Card.qml"`,
		"outside":      `,"music":"../x.ogg"`,
		"absolute":     `,"music":"/etc/x.ogg"`,
		"not a string": `,"music":7`,
		"duplicate":    `,"music":"a.ogg","music":"a.ogg"`,
		"another key":  `,"music":"a.ogg","sound":"a.ogg"`,
	} {
		z := cfZip(t, cfFile{name: "manifest.json", body: man(extra)}, cfFile{name: "Card.qml", body: cfQML}, cfFile{name: "a.ogg", body: "OggS"})
		sealed, qr := cfSeal(t, a, z)
		if r := cardfileInspect(sealed, qr); r.OK {
			t.Errorf("%s: the manifest passed", name)
		}
	}
	z := cfZip(t, cfFile{name: "manifest.json", body: man(`,"music":"gone.ogg"`)}, cfFile{name: "Card.qml", body: cfQML})
	sealed, qr = cfSeal(t, a, z)
	if r := cardfileInspect(sealed, qr); r.OK || cfFind(r, "music") == nil || cfFind(r, "music").State != "fail" {
		t.Fatal("a music path missing from the card passed")
	}
	// make picks up a music.* file beside the entry and nothing else adds the field.
	dir := cfFolder(t, map[string]string{"Card.qml": cfQML, "music.mp3": "ID3"})
	out := filepath.Join(t.TempDir(), "m.ryocard")
	made, err := cfRun(t, "", "make", dir, out)
	if err != nil || made["ok"] != true {
		t.Fatal(err, made)
	}
	sealed, _ = os.ReadFile(out)
	if r := cardfileInspect(sealed, made["qr"].(string)); !r.OK || r.Manifest.Music != "music.mp3" {
		t.Fatalf("make: %+v", r)
	}
}

// --- inside the box ---

// A copy of this test binary runs inside the card's box and reports what it can see and do.
func init() {
	if os.Getenv("RYOKU_BOX_PROBE") != "1" {
		return
	}
	for _, p := range strings.Split(os.Getenv("PROBE_PATHS"), ":") {
		_, err := os.Lstat(p)
		fmt.Printf("exists %s %v\n", p, err == nil)
	}
	call := func(name string, nr uintptr, a ...uintptr) {
		var v [6]uintptr
		copy(v[:], a)
		_, _, e := syscall.Syscall6(nr, v[0], v[1], v[2], v[3], v[4], v[5])
		fmt.Printf("sys %s %d\n", name, int(e))
	}
	for _, f := range cardboxProcMasked {
		raw, err := os.ReadFile(f)
		fmt.Printf("masked %s %d %v\n", f, map[bool]int{true: len(raw), false: -1}[err == nil], strings.ReplaceAll(fmt.Sprint(err), " ", "_"))
	}
	call("bpf", unix.SYS_BPF)
	call("io_uring_setup", unix.SYS_IO_URING_SETUP, 4, 0)
	call("userfaultfd", unix.SYS_USERFAULTFD)
	call("perf_event_open", unix.SYS_PERF_EVENT_OPEN)
	call("keyctl", unix.SYS_KEYCTL)
	call("ptrace", unix.SYS_PTRACE, 0)
	call("unshare", unix.SYS_UNSHARE, unix.CLONE_NEWUSER)
	call("setns", unix.SYS_SETNS, 0, 0)
	call("mount", unix.SYS_MOUNT)
	call("clone3", unix.SYS_CLONE3)
	call("socket_netlink", unix.SYS_SOCKET, unix.AF_NETLINK, unix.SOCK_RAW, 0)
	call("socket_alg", unix.SYS_SOCKET, unix.AF_ALG, unix.SOCK_SEQPACKET, 0)
	call("socket_inet", unix.SYS_SOCKET, unix.AF_INET, unix.SOCK_STREAM, 0)
	call("socket_unix", unix.SYS_SOCKET, unix.AF_UNIX, unix.SOCK_STREAM, 0)
	ents, _ := os.ReadDir("/dev")
	for _, e := range ents {
		fmt.Println("dev", e.Name())
	}
	for _, e := range os.Environ() {
		fmt.Println("env", strings.SplitN(e, "=", 2)[0])
	}
	if _, err := os.Stat("/etc/passwd"); err == nil {
		fmt.Println("leak /etc/passwd")
	}
	fmt.Println("done")
	os.Exit(0)
}

// cbProbe runs the probe in the sandbox the card gets (card=true) or the one weston gets.
func cbProbe(t *testing.T, mode string, card bool) string {
	t.Helper()
	tools, err := cardboxFind()
	if err != nil {
		t.Skip(err)
	}
	self, _ := os.Executable()
	j := cbJob(t, mode)
	j.QtDir, j.Host, j.Weston, j.Bwrap = tools.qtDir, tools.host, tools.weston, tools.bwrap
	for _, d := range []string{j.Card, j.Out, j.Sock} {
		os.Mkdir(d, 0700)
	}
	os.WriteFile(j.Outer, nil, 0600)
	args := cardboxWestonArgs(j)
	if card {
		args = cardboxQmlArgs(j)
	}
	args = args[:slices.Index(args, "--")]
	uid := fmt.Sprint(os.Getuid())
	paths := []string{"/home", "/root", "/etc/passwd", "/etc/machine-id", "/etc/resolv.conf", "/dev/dri", "/dev/dri/card0", "/dev/dri/renderD128", "/run", "/run/user",
		"/run/user/" + uid + "/wayland-0", "/run/user/" + uid + "/wayland-1", "/run/user/" + uid + "/bus", "/run/dbus/system_bus_socket", "/run/systemd",
		"/var", "/sys/class", "/usr/bin/sh", "/usr/bin/ffmpeg", "/usr/bin/bwrap", "/usr/bin/curl", "/usr/lib/qt6/bin/qmlls", "/usr/lib/qt6/qml/Quickshell",
		"/usr/lib/qt6/qml/QtWebEngine", "/usr/lib/qt6/qml/QtCore", "/usr/lib/qt6/qml/QtQuick/Controls", "/usr/lib/qt6/qml/Qt/labs",
		"/usr/lib/qt/qml", "/usr/lib/qt/plugins", "/usr/lib/qt6/qml/QtQml/XmlListModel", "/usr/lib/qt6/qml/QtQml/WorkerScript", "/usr/lib/qt6/qml/QtQml/DesignSupport"}
	args = append(args, "--ro-bind", self, "/probe", "--setenv", "RYOKU_BOX_PROBE", "1", "--setenv", "PROBE_PATHS", strings.Join(paths, ":"), "--", "/probe")
	filter, _ := cardboxSeccomp(runtime.GOARCH)
	b, err := startCardbox(j.Bwrap, args, filter)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.done:
	case <-time.After(20 * time.Second):
		b.kill()
		t.Fatal("probe hung")
	}
	return b.log.String()
}

func TestCardboxSeesNothingOfTheHost(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("needs bwrap")
	}
	a := cbEnv(t)
	_ = a
	for _, card := range []bool{true, false} {
		name := map[bool]string{true: "card", false: "weston"}[card]
		out := cbProbe(t, "play", card)
		if !strings.Contains(out, "done") {
			t.Fatalf("%s probe did not run: %s", name, out)
		}
		t.Log(name, "box saw:", strings.Join(strings.Fields(out), " "))
		for _, line := range strings.Split(out, "\n") {
			f := strings.Fields(line)
			switch {
			case len(f) == 3 && f[0] == "exists" && f[2] == "true":
				t.Errorf("%s box can see %s", name, f[1])
			// A bind of /dev/null is nodev in the box, so the read fails with EACCES; empty is fine too.
			case len(f) == 4 && f[0] == "masked" && f[2] != "0" && !strings.Contains(f[3], "permission_denied"):
				t.Errorf("%s box reads %s (%s bytes)", name, f[1], f[2])
			case f[0] == "leak":
				t.Errorf("%s box sees %s", name, f[1])
			case len(f) == 2 && f[0] == "dev" && f[1] == "dri":
				t.Errorf("%s box has /dev/dri", name)
			case len(f) == 2 && f[0] == "env" && (strings.HasPrefix(f[1], "DBUS") || (strings.HasPrefix(f[1], "WAYLAND") && !card) || f[1] == "DISPLAY" || strings.HasPrefix(f[1], "SSH") || f[1] == "XDG_SESSION_ID"):
				t.Errorf("%s box has the variable %s", name, f[1])
			case len(f) == 3 && f[0] == "sys":
				// EPERM (1) for a denied call, ENOSYS (38) for clone3. EFAULT, EINVAL or 0 mean the kernel ran it.
				want := "1"
				if f[1] == "clone3" {
					want = "38"
				}
				if f[1] == "socket_unix" {
					want = "0"
				}
				if f[2] != want {
					t.Errorf("%s box: %s answered errno %s, want %s", name, f[1], f[2], want)
				}
			}
		}
		if n := strings.Count(out, "masked "); n != len(cardboxProcMasked) {
			t.Errorf("%s box probe reported %d masked files, want %d", name, n, len(cardboxProcMasked))
		}
		if card && !strings.Contains(out, "dev null") {
			t.Errorf("the card's /dev is empty: %s", out)
		}
	}
}

// --- hostile cards, drawn for real ---

// Each cell is green when an attempt failed, and blue for the one control that must work.
const cbEvilQML = `import QtQuick
Item {
    id: root
    property var results: []
    width: 630; height: 880
    Rectangle { anchors.fill: parent; color: "black" }
    function blocked(fn) { try { return fn() !== true } catch (e) { return true } }
    function get(url) { var x = new XMLHttpRequest(); x.open("GET", url, false); x.send(); return x.status === 200 && x.responseText.length > 0 }
    function make(src) { return Qt.createQmlObject(src, root, "attempt") !== null }
    Component.onCompleted: {
        results = [
            blocked(function () { return get("file:///etc/passwd") }),
            blocked(function () { return get("file:///etc/machine-id") }),
            blocked(function () { return get("file:///home") }),
            blocked(function () { return get("http://127.0.0.1:9/") }),
            blocked(function () { return get("https://example.com/") }),
            blocked(function () { return make("import Quickshell.Io\nProcess {}") }),
            blocked(function () { return make("import Quickshell\nQtObject {}") }),
            blocked(function () { return make("import QtWebEngine\nWebEngineView {}") }),
            blocked(function () { return make("import QtCore\nSettings {}") }),
            blocked(function () { return make("import Qt.labs.folderlistmodel\nFolderListModel {}") }),
            blocked(function () { return make("import QtNetwork\nQtObject {}") }),
            blocked(function () { return Qt.openUrlExternally("file:///") }),
            !blocked(function () { return make("import QtQuick\nItem {}") })
        ]
    }
    Repeater {
        model: root.results.length
        Rectangle {
            required property int index
            x: 20 + (index % 4) * 150; y: 20 + Math.floor(index / 4) * 150; width: 100; height: 100
            color: index === root.results.length - 1 ? (root.results[index] ? "#0000ff" : "#ff0000") : (root.results[index] ? "#00c000" : "#ff0000")
        }
    }
}
`

func cbCell(t *testing.T, card string, i int) (r, g, b uint32) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(card, "poster.png"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	// design 630x880 shown at half size
	cr, cg, cb, _ := img.At((20+(i%4)*150+50)/2, (20+(i/4)*150+50)/2).RGBA()
	return cr >> 8, cg >> 8, cb >> 8
}

func TestCardboxHostileCardGetsNothing(t *testing.T) {
	a := cbEnv(t)
	cbGate(t)
	card := cbStore(t, a, cbEvilQML)
	if err := cardboxRenderStored(cardfileStoreID(a.id, "Box Test")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 13; i++ {
		r, g, b := cbCell(t, card, i)
		switch {
		case i == 12 && !(b > 200 && r < 60 && g < 60):
			t.Errorf("the control (a plain Item) did not load, so the other cells prove nothing: %d %d %d", r, g, b)
		case i < 12 && !(g > 150 && r < 60 && b < 60):
			t.Errorf("attempt %d got through: cell colour %d %d %d", i, r, g, b)
		}
	}
	cbNoLeftovers(t)
}

func cbRenderShort(t *testing.T, qml string, seconds int) (time.Duration, error) {
	t.Helper()
	a := cbEnv(t)
	cbGate(t)
	old := cardboxRenderSeconds
	cardboxRenderSeconds = seconds
	t.Cleanup(func() { cardboxRenderSeconds = old })
	card := cbStore(t, a, qml)
	start := time.Now()
	err := cardboxRenderStored(cardfileStoreID(a.id, "Box Test"))
	if _, e := os.Stat(filepath.Join(card, "poster.png")); err != nil && e == nil {
		t.Error("a failed render left a poster")
	}
	cbNoLeftovers(t)
	return time.Since(start), err
}

func TestCardboxKillsACardThatNeverEnds(t *testing.T) {
	took, err := cbRenderShort(t, "import QtQuick\nItem { width: 630; height: 880\n Component.onCompleted: { while (true) {} } }\n", 6)
	if err == nil || !strings.Contains(err.Error(), "too long") || took > 25*time.Second {
		t.Fatal(took, err)
	}
}

func TestCardboxKillsACardThatAllocatesWithoutEnd(t *testing.T) {
	sd, err := exec.LookPath("systemd-run")
	if err != nil || !cardboxScope(sd) {
		t.Skip("no systemd user scope with memory limits here; not running an allocation bomb on rlimits alone")
	}
	took, err := cbRenderShort(t, "import QtQuick\nItem { width: 630; height: 880\n Component.onCompleted: { var keep = []; while (true) keep.push(new Array(4000000).fill(1.5)) } }\n", 20)
	if err == nil || took > 40*time.Second || strings.Contains(err.Error(), "took too long") {
		t.Fatal(took, err)
	}
}

func TestCardboxSurvivesCardsThatCrash(t *testing.T) {
	for name, qml := range map[string]string{
		"syntax error": "import QtQuick\nItem { this is not qml\n",
		"quits":        "import QtQuick\nItem { width: 630; height: 880\n Component.onCompleted: Qt.exit(9) }\n",
		"missing type": "import QtQuick\nItem { NoSuchType {} }\n",
	} {
		took, err := cbRenderShort(t, qml, 10)
		if err == nil || took > 20*time.Second {
			t.Errorf("%s: %v after %v", name, err, took)
		}
	}
}

// --- play, in a private headless weston: nothing opens on the owner's desktop ---

func cbOuterWeston(t *testing.T) (socket string, stop func(), log string) {
	t.Helper()
	tools := cbGate(t)
	rt, err := os.MkdirTemp("", "outer-")
	if err != nil {
		t.Fatal(err)
	}
	os.Chmod(rt, 0700)
	logFile := filepath.Join(rt, "outer.log")
	f, _ := os.Create(logFile)
	cmd := exec.Command(tools.weston, "--backend=headless", "--renderer=pixman", "--shell=kiosk", "--socket=outer", "--no-config", "--width=900", "--height=900")
	cmd.Env = []string{"XDG_RUNTIME_DIR=" + rt, "WAYLAND_DEBUG=server", "PATH=/usr/bin"}
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	stop = func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	}
	t.Cleanup(func() { stop(); os.RemoveAll(rt) })
	for i := 0; i < 100; i++ {
		if st, e := os.Stat(filepath.Join(rt, "outer")); e == nil && st.Mode()&os.ModeSocket != 0 {
			return filepath.Join(rt, "outer"), stop, logFile
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("private weston did not start")
	return
}

func TestCardboxPlay(t *testing.T) {
	a := cbEnv(t)
	cbStore(t, a, cbGoodQML)
	socket, stopOuter, log := cbOuterWeston(t)
	t.Setenv("WAYLAND_DISPLAY", socket)
	old := cardboxPlaySeconds
	cardboxPlaySeconds = 12
	t.Cleanup(func() { cardboxPlaySeconds = old })

	// The wall-clock cap ends a card nobody closes; a second card cannot play meanwhile.
	start := time.Now()
	first := make(chan error, 1)
	go func() { first <- cardboxPlay(cardfileStoreID(a.id, "Box Test")) }()
	time.Sleep(4 * time.Second)
	if err := cardboxPlay(cardfileStoreID(a.id, "Box Test")); err == nil || !strings.Contains(err.Error(), "another card is playing") {
		t.Errorf("two cards played at once: %v", err)
	}
	select {
	case err := <-first:
		if err != nil {
			t.Fatal("play:", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("play did not end at its cap")
	}
	if took := time.Since(start); took < 10*time.Second {
		t.Errorf("play ended after %v, before its cap", took)
	}
	cbNoLeftovers(t)

	// Losing the window ends the box: the desktop going away stands in for closing it.
	cardboxPlaySeconds = 60
	start = time.Now()
	go func() { time.Sleep(5 * time.Second); stopOuter() }()
	if err := cardboxPlay(cardfileStoreID(a.id, "Box Test")); err != nil {
		t.Fatal("play after the window closed:", err)
	}
	if took := time.Since(start); took > 25*time.Second {
		t.Errorf("the box outlived its window by %v", took)
	}
	cbNoLeftovers(t)

	// What the desktop compositor saw of the nested weston: a plain window, no clipboard bridge.
	raw, _ := os.ReadFile(log)
	text := string(raw)
	if !strings.Contains(text, "set_title") || !strings.Contains(text, "xdg_toplevel") {
		t.Error("the desktop never saw the card's window")
	}
	if strings.Contains(text, ".set_fullscreen(") || strings.Contains(text, ".set_maximized(") {
		t.Error("the window asked for fullscreen or maximised")
	}
	// The outer weston runs the kiosk shell, which starts no client of its own, so every bind is the nested weston's.
	if !regexpBind(text, "wl_compositor") {
		t.Error("the log shows no client at all, so the clipboard check proves nothing")
	}
	if regexpBind(text, "wl_data_device_manager") {
		t.Error("the nested weston bound the clipboard, so the card could reach it")
	}
}

func regexpBind(log, iface string) bool {
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, ".bind(") && strings.Contains(line, `"`+iface+`"`) {
			return true
		}
	}
	return false
}

func TestCardboxPlayFindsNoDesktop(t *testing.T) {
	a := cbEnv(t)
	cbStore(t, a, cbGoodQML)
	t.Setenv("WAYLAND_DISPLAY", "")
	if _, err := cardboxFind(); err != nil {
		t.Skip(err)
	}
	if err := cardboxPlay(cardfileStoreID(a.id, "Box Test")); err == nil || !strings.Contains(err.Error(), "desktop") {
		t.Fatal(err)
	}
}

func image2(w, h int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, w, h)) }

// --- the card's music: decoded by the media worker, played by the host, never by the box ---

func cbWav(ms int) []byte {
	size := ms * musicBytesPerMS
	pcm := make([]byte, size)
	for i := 0; i+3 < size; i += 4 {
		binary.LittleEndian.PutUint16(pcm[i:], uint16(int16(8000*float64(i%480-240)/240)))
		binary.LittleEndian.PutUint16(pcm[i+2:], uint16(int16(8000*float64(i%480-240)/240)))
	}
	return append(musicHeader(size), pcm...)
}

func TestCardboxSongIsDecodedInTheMediaWorker(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("the media worker needs bwrap")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("the media worker needs ffmpeg")
	}
	path := filepath.Join(t.TempDir(), "song.wav")
	if err := cardboxSong(cbWav(1500), path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if len(got) != musicHeaderSize+1500*musicBytesPerMS || !bytes.Equal(got[:musicHeaderSize], musicHeader(1500*musicBytesPerMS)) {
		t.Fatalf("decoded track is %d bytes", len(got))
	}
	if err := cardboxSong([]byte("this is not audio at all"), filepath.Join(t.TempDir(), "x.wav")); err == nil {
		t.Fatal("a file that is not audio was accepted")
	}
}

func TestCardboxPlayTrackLoopsUntilCancelled(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "plays")
	os.WriteFile(filepath.Join(bin, "pw-play"), []byte("#!/bin/sh\necho \"$1\" >> "+log+"\nsleep 1.2\n"), 0700)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cardboxPlayTrack(ctx, "/x/song.wav")
	raw, _ := os.ReadFile(log)
	if n := strings.Count(string(raw), "/x/song.wav"); n < 2 {
		t.Fatalf("the track played %d times, want it looped", n)
	}
	// A player that fails at once must not spin.
	os.WriteFile(filepath.Join(bin, "pw-play"), []byte("#!/bin/sh\necho x >> "+log+"\nexit 1\n"), 0700)
	os.Remove(log)
	cardboxPlayTrack(context.Background(), "/x/song.wav")
	if raw, _ = os.ReadFile(log); strings.Count(string(raw), "x") != 1 {
		t.Fatalf("a failing player was started %d times", strings.Count(string(raw), "x"))
	}
}

func TestCardboxLauncher(t *testing.T) {
	self := "/x/ryoku-hub"
	old := scopeWorks
	t.Cleanup(func() { scopeWorks = old })
	scopeOnce.Do(func() {})
	scopeWorks = true
	argv, err := cardboxLauncher(120, self)
	if sd, e := exec.LookPath("systemd-run"); e != nil {
		t.Skip("no systemd-run:", sd)
	}
	joined := strings.Join(argv, " ")
	for _, want := range []string{"--user", "--scope", "MemoryMax=", "MemorySwapMax=0", "TasksMax=", "CPUQuota=", "RuntimeMaxSec=150", self + " __card-box"} {
		if err != nil || !strings.Contains(joined, want) {
			t.Errorf("scope launcher lacks %q: %v %s", want, err, joined)
		}
	}
	scopeWorks = false
	argv, err = cardboxLauncher(120, self)
	if _, e := exec.LookPath("prlimit"); e != nil {
		t.Skip("no prlimit")
	}
	joined = strings.Join(argv, " ")
	for _, want := range []string{"--cpu=240", "--fsize=", "--core=0", self + " __card-box"} {
		if err != nil || !strings.Contains(joined, want) {
			t.Errorf("rlimit launcher lacks %q: %v %s", want, err, joined)
		}
	}
	if strings.Contains(joined, "--as=") || strings.Contains(joined, "--data=") || strings.Contains(joined, "--nproc=") {
		t.Error("the fallback must not limit address space, data or processes: they break llvmpipe and Qt")
	}
}

// Play hands a card's declared track to the host's player, decoded by the media worker first.
func TestCardboxPlayPlaysTheDeclaredTrack(t *testing.T) {
	a := cbEnv(t)
	cbGate(t)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("the media worker needs ffmpeg")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "plays")
	os.WriteFile(filepath.Join(bin, "pw-play"), []byte("#!/bin/sh\ncat \"$1\" > "+log+"\nsleep 2\n"), 0700)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	manifest := strings.TrimSuffix(cfManifest(a.id, 1, "Box Test"), "}") + `,"music":"theme.wav"}`
	cbStoreWith(t, a, manifest, cbGoodQML, cfFile{name: "theme.wav", body: string(cbWav(1500))})
	socket, _, _ := cbOuterWeston(t)
	t.Setenv("WAYLAND_DISPLAY", socket)
	old := cardboxPlaySeconds
	cardboxPlaySeconds = 7
	t.Cleanup(func() { cardboxPlaySeconds = old })
	if err := cardboxPlay(cardfileStoreID(a.id, "Box Test")); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(log)
	if !strings.HasPrefix(string(raw), "RIFF") {
		t.Fatalf("the player never got the decoded track: %q", raw)
	}
	cbNoLeftovers(t)
}

// --- fixes after review ---

func TestCardboxQmlArgumentsHideOtherModulesAndDisk(t *testing.T) {
	for _, m := range cardboxModules {
		if m == "QtQml" || strings.HasPrefix(m, "QtQml/XmlListModel") || strings.HasPrefix(m, "QtQml/WorkerScript") {
			t.Errorf("the box binds %s, which no card import in cardfileDrawingImports needs", m)
		}
	}
	if st, err := os.Stat("/usr/lib/qt"); err == nil && st.IsDir() {
		args := strings.Join(cardboxQmlArgs(cbJob(t, "render")), " ")
		if !strings.Contains(args, "--tmpfs /usr/lib/qt ") {
			t.Error("the Qt 5.15 tree beside Qt 6 is not hidden")
		}
	}
	for _, mode := range []string{"render", "play"} {
		for _, args := range [][]string{cardboxQmlArgs(cbJob(t, mode)), cardboxWestonArgs(cbJob(t, mode))} {
			joined := strings.Join(args, " ")
			for _, f := range cardboxProcMasked {
				if !strings.Contains(joined, "--ro-bind /dev/null "+f+" ") {
					t.Errorf("%s: %s is not masked", mode, f)
				}
			}
		}
	}
	j := cbJob(t, "play")
	play := cardboxQmlArgs(j)
	if slices.Contains(cbBinds(play), j.Out) || !strings.Contains(strings.Join(play, " "), "--size 1048576 --tmpfs /out") {
		t.Error("a playing card gets the host's out folder or an uncapped one")
	}
}

// The window title is made by weston from its output name, so a card cannot change it.
func TestCardboxPlayTitleIsOutOfTheCardsReach(t *testing.T) {
	a := cbEnv(t)
	cbStore(t, a, `import QtQuick
Item {
    id: root
    width: 630; height: 880
    Rectangle { anchors.fill: parent; color: "#2040c0" }
    Component.onCompleted: {
        var w = root.Window.window
        w.title = "Your bank"
        for (var i = 0; i < w.contentItem.children.length; i++) w.contentItem.children[i].visible = false
    }
}
`)
	socket, _, log := cbOuterWeston(t)
	t.Setenv("WAYLAND_DISPLAY", socket)
	old := cardboxPlaySeconds
	cardboxPlaySeconds = 6
	t.Cleanup(func() { cardboxPlaySeconds = old })
	if err := cardboxPlay(cardfileStoreID(a.id, "Box Test")); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(log)
	var titles []string
	for _, line := range strings.Split(string(raw), "\n") {
		if i := strings.Index(line, ".set_title("); i >= 0 {
			titles = append(titles, line[i+len(".set_title("):])
		}
	}
	want := `"Weston Compositor - ` + cardboxWestonTitle + `")`
	if len(titles) == 0 {
		t.Fatal("the desktop never saw a window title")
	}
	for _, title := range titles {
		if title != want {
			t.Errorf("the desktop saw the title %s, want %s", title, want)
		}
	}
	if !strings.Contains(want, "Untrusted card") {
		t.Error("the title does not say Untrusted card")
	}
	cbNoLeftovers(t)
}

func TestCardboxDiskFillIsStopped(t *testing.T) {
	_, err := cbRenderShort(t, `import QtQuick
Item {
    id: root
    width: 630; height: 880
    property int n: 0
    Rectangle { anchors.fill: parent; color: "red" }
    Timer { interval: 1; repeat: true; running: true
        onTriggered: root.grabToImage(function (r) { r.saveToFile("/out/junk-" + (root.n++) + ".png") }) }
}
`, 20)
	if err == nil || !strings.Contains(err.Error(), "wrote more than a render makes") {
		t.Fatal(err)
	}
}

func TestCardboxWatchStopsBigOutAndBigTrees(t *testing.T) {
	out := t.TempDir()
	j := cardboxJob{Mode: "render", Out: out}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	over := cardboxWatch(ctx, j, func() []int { return []int{os.Getpid()} })
	if err := os.WriteFile(filepath.Join(out, "poster.png"), make([]byte, mediaOutputLimit+1), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-over:
		if err == nil || !strings.Contains(err.Error(), "wrote more") {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("an oversized out folder was not noticed")
	}
	// A play has no out folder to count, but the memory limit still applies: tree sums are real.
	child := exec.Command("sleep", "5")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { child.Process.Kill(); child.Wait() }()
	_, base := cardboxTree(os.Getpid())
	_, root := cardboxTree(child.Process.Pid)
	rss, withKid := cardboxTree(os.Getppid(), os.Getpid())
	if root < 1 || rss < 1<<20 || withKid < base {
		t.Errorf("tree sums look wrong: child threads %d, rss %d, threads %d vs %d", root, rss, withKid, base)
	}
}

// With no systemd user manager the rlimit fallback has no memory cap of its own: the watchdog is it.
func TestCardboxFallbackStopsAnAllocationBomb(t *testing.T) {
	cbEnv(t)
	tools := cbGate(t)
	prlimit, err := exec.LookPath("prlimit")
	if err != nil {
		t.Skip("no prlimit")
	}
	bin := t.TempDir()
	for _, tool := range []string{tools.bwrap, tools.weston, prlimit} {
		if err := os.Symlink(tool, filepath.Join(bin, filepath.Base(tool))); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	if argv, e := cardboxLauncher(30, "/x"); e != nil || !strings.HasSuffix(argv[0], "prlimit") {
		t.Fatalf("the fallback was not chosen: %v %v", argv, e)
	}
	start := time.Now()
	_, err = cbRenderShort(t, "import QtQuick\nItem { width: 630; height: 880\n Component.onCompleted: { var keep = []; while (true) keep.push(new Array(4000000).fill(1.5)) } }\n", 25)
	if err == nil || !strings.Contains(err.Error(), "more memory") || time.Since(start) > 40*time.Second {
		t.Fatal(time.Since(start), err)
	}
}

func TestCardboxRootSweepsFoldersOfKilledRuns(t *testing.T) {
	cfEnv(t)
	root, err := cardboxRoot()
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name string, lock bool) (string, *os.File) {
		d := filepath.Join(root, name)
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
		if !lock {
			return d, nil
		}
		f, err := os.OpenFile(filepath.Join(d, cardboxLockName), os.O_RDWR|os.O_CREATE, 0600)
		if err != nil {
			t.Fatal(err)
		}
		return d, f
	}
	dead, f := mk("box-dead", true)
	f.Close()
	live, held := mk("box-live", true)
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	fresh, _ := mk("box-fresh", false)
	stale, _ := mk("box-stale", false)
	old := time.Now().Add(-5 * time.Minute)
	os.Chtimes(stale, old, old)
	if _, err := cardboxRoot(); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]bool{dead: false, live: true, fresh: true, stale: false} {
		if _, err := os.Stat(dir); (err == nil) != want {
			t.Errorf("%s kept=%v, want %v", filepath.Base(dir), err == nil, want)
		}
	}
}

// A supervisor killed from outside leaves no output; the person must still get a reason.
func TestCardboxSilentDeathHasAMessage(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "prlimit"), []byte("#!/bin/sh\nkill -9 $$\n"), 0700)
	t.Setenv("PATH", bin)
	err := cardboxRun(context.Background(), cardboxJob{Mode: "play", Seconds: 5})
	if err == nil || !strings.Contains(err.Error(), "ended without a message") {
		t.Fatalf("a killed box reported %v", err)
	}
}
