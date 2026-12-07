package e2e

import (
	"encoding/json"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The desktop scenario runs a real GTK app on a real compositor: headless
// weston hosting a nested niri, a private D-Bus session and accessibility
// bus, and the app with its window floating, so the window-manager seam
// (`ryoku wm state`) knows where it is. onid reads it through AT-SPI, acts
// through AT-SPI, its virtual pointer and keyboard and the clipboard, and
// the app logs what reached it. Nothing touches the person's own desktop.

const desktopApp = `
import sys, gi
gi.require_version('Gtk', '3.0')
from gi.repository import Gtk, GLib
GLib.set_prgname('oni-e2e')
log = open(sys.argv[1], 'a', buffering=1)
w = Gtk.Window(title='Oni Probe')
w.set_default_size(480, 360)
box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
w.add(box)
label = Gtk.Label(label='Clicks: 0')
entry = Gtk.Entry()
entry.set_placeholder_text('Name')
secret = Gtk.Entry()
secret.set_visibility(False)
secret.set_text('hunter2')
button = Gtk.Button(label='Count')
count = [0]
def clicked(_):
    count[0] += 1
    label.set_text('Clicks: %d' % count[0])
    log.write('clicked %d\n' % count[0])
button.connect('clicked', clicked)
zone = Gtk.EventBox()
zone.set_size_request(240, 90)
zone.add(Gtk.Label(label='Pointer zone'))
def pressed(_w, ev):
    log.write('press %d %d %d\n' % (ev.button, int(ev.x), int(ev.y)))
zone.connect('button-press-event', pressed)
def keyed(_w, ev):
    log.write('key %s\n' % Gtk.accelerator_name(ev.keyval, ev.state))
w.connect('key-press-event', keyed)
for widget in (label, entry, secret, button, Gtk.CheckButton(label='Agree'), zone):
    box.pack_start(widget, False, False, 0)
w.connect('destroy', Gtk.main_quit)
w.show_all()
Gtk.main()
`

const desktopNiri = `input {
    keyboard {
        xkb {
            layout "us"
        }
    }
}
hotkey-overlay {
    skip-at-startup
}
animations {
    off
}
window-rule {
    match title="^Oni Probe$"
    open-floating true
}
`

// desktopLab is the compositor, buses and app of one scenario.
type desktopLab struct {
	t       *testing.T
	dir     string
	runtime string
	env     []string
	appLog  string
	pids    []int
}

func (l *desktopLab) start(name string, env []string, argv ...string) int {
	l.t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = env
	out, err := os.Create(filepath.Join(l.dir, name+".log"))
	must(l.t, err)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	must(l.t, cmd.Start())
	out.Close()
	l.pids = append(l.pids, cmd.Process.Pid)
	go cmd.Wait()
	return cmd.Process.Pid
}

// stop ends exactly the processes the lab started, last first.
func (l *desktopLab) stop() {
	for i := len(l.pids) - 1; i >= 0; i-- {
		_ = syscall.Kill(l.pids[i], syscall.SIGTERM)
	}
	time.Sleep(300 * time.Millisecond)
	for _, pid := range l.pids {
		if procStart(pid) != "" {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

func waitPath(t *testing.T, path string) {
	t.Helper()
	waitFor(t, 15*time.Second, path, func() bool {
		_, err := os.Stat(path)
		return err == nil
	})
}

func newDesktopLab(t *testing.T, h *home) *desktopLab {
	t.Helper()
	for _, program := range []string{"weston", "niri", "dbus-daemon", "wl-copy", "wl-paste", "grim"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skipf("the desktop scenario needs %s", program)
		}
	}
	registryd := "/usr/lib/at-spi2-registryd"
	if _, err := os.Stat(registryd); err != nil {
		t.Skip("the desktop scenario needs at-spi2-registryd")
	}
	if exec.Command("python3", "-c", "import gi; gi.require_version('Gtk','3.0'); gi.require_version('Atspi','2.0'); from gi.repository import Gtk, Atspi").Run() != nil {
		t.Skip("the desktop scenario needs Python with GTK 3 and AT-SPI")
	}
	seam := map[string]string{}
	for _, program := range []string{"ryoku", "ryoku-wm-niri"} {
		path, err := exec.LookPath(program)
		if err != nil {
			path = filepath.Join(os.Getenv("HOME"), ".local", "bin", program)
			if _, statErr := os.Stat(path); statErr != nil {
				t.Skipf("the desktop scenario needs %s for the window-manager seam", program)
			}
		}
		seam[program] = path
	}
	for _, helper := range []string{"onid-pointer", "onid-keyboard"} {
		if _, err := os.Stat(filepath.Join(h.bin, helper)); err != nil {
			t.Skipf("the desktop scenario needs %s, which was not built", helper)
		}
	}
	l := &desktopLab{t: t, dir: filepath.Join(h.root, "lab")}
	l.runtime = filepath.Join(l.dir, "rt")
	must(t, os.MkdirAll(l.runtime, 0o700))
	seamBin := filepath.Join(l.dir, "bin")
	must(t, os.MkdirAll(seamBin, 0o700))
	for name, path := range seam {
		must(t, os.Symlink(path, filepath.Join(seamBin, name)))
	}
	t.Cleanup(l.stop)
	base := []string{"HOME=" + h.dir, "PATH=/usr/bin:/bin", "XDG_RUNTIME_DIR=" + l.runtime, "LANG=C.UTF-8"}
	l.start("weston", base, "weston", "--backend=headless", "--renderer=pixman", "--width=1600", "--height=1000",
		"--socket=wayland-host", "--idle-time=0", "--shell=kiosk-shell.so")
	waitPath(t, filepath.Join(l.runtime, "wayland-host"))
	config := filepath.Join(l.dir, "niri.kdl")
	must(t, os.WriteFile(config, []byte(desktopNiri), 0o600))
	niri := l.start("niri", append(base, "WAYLAND_DISPLAY=wayland-host"), "niri", "-c", config)
	niriSocket := filepath.Join(l.runtime, "niri.wayland-1."+strconv.Itoa(niri)+".sock")
	waitPath(t, niriSocket)
	waitPath(t, filepath.Join(l.runtime, "wayland-1"))
	session := filepath.Join(l.runtime, "bus")
	a11y := filepath.Join(l.runtime, "a11y")
	l.start("dbus", base, "dbus-daemon", "--session", "--nofork", "--address=unix:path="+session)
	l.start("a11y", base, "dbus-daemon", "--config-file=/usr/share/defaults/at-spi2/accessibility.conf", "--nofork", "--address=unix:path="+a11y)
	waitPath(t, session)
	waitPath(t, a11y)
	l.env = []string{
		"WAYLAND_DISPLAY=" + filepath.Join(l.runtime, "wayland-1"),
		"NIRI_SOCKET=" + niriSocket,
		"DBUS_SESSION_BUS_ADDRESS=unix:path=" + session,
		"AT_SPI_BUS_ADDRESS=unix:path=" + a11y,
		"XDG_CURRENT_DESKTOP=niri",
		"XDG_SESSION_TYPE=wayland",
	}
	appEnv := append(append(append([]string(nil), base...), l.env...), "GDK_BACKEND=wayland", "NO_AT_BRIDGE=0")
	l.start("registryd", appEnv, registryd)
	time.Sleep(300 * time.Millisecond)
	script := filepath.Join(l.dir, "app.py")
	must(t, os.WriteFile(script, []byte(desktopApp), 0o600))
	l.appLog = filepath.Join(l.dir, "events")
	l.start("app", appEnv, "python3", script, l.appLog)
	h.extraEnv = append(h.extraEnv, l.env...)
	h.extraEnv = append(h.extraEnv, "PATH="+h.bin+":"+seamBin+":/usr/bin:/bin")
	return l
}

func (l *desktopLab) events() string {
	data, _ := os.ReadFile(l.appLog)
	return string(data)
}

// clipboard runs wl-copy or wl-paste on the lab's display.
func (l *desktopLab) clipboard(t *testing.T, stdin string, argv ...string) string {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "XDG_RUNTIME_DIR=" + l.runtime}, l.env...)
	cmd.Stdin = strings.NewReader(stdin)
	if argv[0] == "wl-copy" {
		// Its server stays behind holding any pipe it was given.
		must(t, cmd.Run())
		return ""
	}
	cmd.WaitDelay = time.Second
	out, _ := cmd.Output()
	return string(out)
}

type desktopReply struct {
	OK    bool `json:"ok"`
	Error *struct {
		Code string   `json:"code"`
		Next []string `json:"next"`
	} `json:"error"`
	Action *struct {
		Path         string            `json:"path"`
		ActionName   string            `json:"actionName"`
		Delivery     string            `json:"delivery"`
		Verification map[string]string `json:"verification"`
	} `json:"action"`
	State *struct {
		Tree    string `json:"tree"`
		Changes bool   `json:"changes"`
		Window  struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"window"`
	} `json:"state"`
	Picture *struct {
		Path  string  `json:"path"`
		Width int     `json:"width"`
		Scale float64 `json:"scale"`
		Marks int     `json:"marks"`
	} `json:"picture"`
	Steps     []map[string]any `json:"steps"`
	StoppedAt int              `json:"stoppedAt"`
}

func desktopTool(t *testing.T, h *home, opts runOpts, args ...string) desktopReply {
	t.Helper()
	r := h.ryoni(opts, append([]string{"tool"}, args...)...)
	if r.code != 0 {
		t.Fatalf("ryoni tool %s: %s", strings.Join(args, " "), r)
	}
	var reply desktopReply
	if err := json.Unmarshal([]byte(r.stdout), &reply); err != nil {
		t.Fatalf("ryoni tool %s: %v\n%s", strings.Join(args, " "), err, r.stdout)
	}
	return reply
}

// index finds the index of the first tree line that matches pattern.
func index(t *testing.T, tree, pattern string) int {
	t.Helper()
	m := regexp.MustCompile(`(?m)^\t*(\d+) ` + pattern).FindStringSubmatch(tree)
	if m == nil {
		t.Fatalf("no line matches %q in:\n%s", pattern, tree)
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func TestDesktopUseOnARealApp(t *testing.T) {
	h := newHome(t, map[string]any{"on": true, "fullAccess": true})
	lab := newDesktopLab(t, h)
	sh := newShell(t, h)
	sh.startBroker()
	sh.setAnswer(func(linkApproval) string { return "deny" })

	// The window opens tiled and then floats; work starts once the window
	// manager has placed it.
	waitFor(t, 20*time.Second, "the app's window placed", func() bool {
		r := h.ryoni(runOpts{}, "tool", "desktop", "windows", "--app", "oni-e2e")
		return r.code == 0 && strings.Contains(r.stdout, `"placed":true`)
	})
	var tree string
	waitFor(t, 20*time.Second, "the app in the accessibility tree", func() bool {
		r := h.ryoni(runOpts{}, "tool", "desktop", "state", "--app", "oni-e2e", "--frames")
		var reply desktopReply
		if r.code == 0 && json.Unmarshal([]byte(r.stdout), &reply) == nil && reply.OK && strings.Contains(reply.State.Tree, "Count") {
			tree = reply.State.Tree
			return true
		}
		return false
	})
	if !strings.Contains(tree, "[redacted]") || strings.Contains(tree, "hunter2") {
		t.Fatalf("the password field was not redacted:\n%s", tree)
	}

	count := index(t, tree, `(?:push )?button Count`)
	reply := desktopTool(t, h, runOpts{}, "desktop", "click", "--app", "oni-e2e", "--element", strconv.Itoa(count))
	if !reply.OK || reply.Action.Path != "accessibility" || reply.Action.Delivery != "background" || !strings.Contains(lab.events(), "clicked 1") {
		t.Fatalf("click by element: %+v, events %q", reply, lab.events())
	}
	if !strings.Contains(reply.State.Tree, "Clicks: 1") {
		t.Fatalf("the state after the click: %s", reply.State.Tree)
	}

	entry := index(t, tree, `text \(.*editable.*\)`)
	reply = desktopTool(t, h, runOpts{}, "desktop", "set-value", "--app", "oni-e2e", "--element", strconv.Itoa(entry), "--", "hello")
	if !reply.OK || reply.Action.Verification["state"] != "verified" {
		t.Fatalf("set-value: %+v", reply)
	}
	reply = desktopTool(t, h, runOpts{}, "desktop", "type", "--app", "oni-e2e", "--element", strconv.Itoa(entry), "--", " world")
	if !reply.OK || reply.Action.Verification["state"] != "verified" || !strings.Contains(reply.State.Tree, "hello world") {
		t.Fatalf("type --element: %+v", reply)
	}

	// The pointer: the middle of the pointer zone, from its frame.
	zone := regexp.MustCompile(`(?m)label Pointer zone @(-?\d+),(-?\d+) (\d+)x(\d+)`).FindStringSubmatch(tree)
	if zone == nil {
		t.Fatalf("no frame for the pointer zone:\n%s", tree)
	}
	x, _ := strconv.Atoi(zone[1])
	y, _ := strconv.Atoi(zone[2])
	w, _ := strconv.Atoi(zone[3])
	hgt, _ := strconv.Atoi(zone[4])
	reply = desktopTool(t, h, runOpts{}, "desktop", "click", "--app", "oni-e2e", "--x", strconv.Itoa(x+w/2), "--y", strconv.Itoa(y+hgt/2), "--button", "right")
	if !reply.OK || reply.Action.Path != "pointer" {
		t.Fatalf("pointer click: %+v", reply)
	}
	waitFor(t, 5*time.Second, "the pointer click in the app", func() bool {
		return regexp.MustCompile(`press 3 \d+ \d+`).MatchString(lab.events())
	})
	press := regexp.MustCompile(`press 3 (\d+) (\d+)`).FindStringSubmatch(lab.events())
	px, _ := strconv.Atoi(press[1])
	py, _ := strconv.Atoi(press[2])
	if px < w/2-2 || px > w/2+2 || py < hgt/2-2 || py > hgt/2+2 {
		t.Fatalf("the click landed at %d,%d in a %dx%d zone, not its middle", px, py, w, hgt)
	}

	reply = desktopTool(t, h, runOpts{}, "desktop", "wait", "--app", "oni-e2e", "--text", "clicks: 1", "--timeout", "3000")
	if !reply.OK {
		t.Fatalf("wait: %+v", reply)
	}

	// Paste goes into the focused entry and gives the clipboard back.
	lab.clipboard(t, "before", "wl-copy")
	desktopTool(t, h, runOpts{}, "desktop", "click", "--app", "oni-e2e", "--element", strconv.Itoa(entry))
	reply = desktopTool(t, h, runOpts{}, "desktop", "paste", "--app", "oni-e2e", "--", " pasted")
	if !reply.OK || reply.Action.Path != "clipboard" {
		t.Fatalf("paste: %+v", reply)
	}
	waitFor(t, 5*time.Second, "the pasted text in the entry", func() bool {
		s := desktopTool(t, h, runOpts{}, "desktop", "state", "--app", "oni-e2e", "--query", "pasted")
		return s.OK && strings.Contains(s.State.Tree, "pasted")
	})
	if got := lab.clipboard(t, "", "wl-paste", "--no-newline"); got != "before" {
		t.Fatalf("the clipboard holds %q after the paste", got)
	}

	reply = desktopTool(t, h, runOpts{}, "desktop", "key", "--app", "oni-e2e", "ctrl+shift+k")
	if !reply.OK || reply.Action.Path != "keyboard" {
		t.Fatalf("key: %+v", reply)
	}
	waitFor(t, 5*time.Second, "the key in the app", func() bool { return strings.Contains(lab.events(), "key <Primary><Shift>k") })

	// A blocked shortcut asks the person even with full access on; a no
	// presses nothing.
	before := len(sh.shown())
	if r := h.ryoni(runOpts{}, "tool", "desktop", "key", "--app", "oni-e2e", "ctrl+q"); r.code == 0 {
		t.Fatalf("a refused system shortcut ran: %s", r)
	}
	if shown := sh.shown()[before:]; len(shown) != 1 || !strings.Contains(shown[0].Title, "system shortcut") {
		t.Fatalf("the shortcut was not asked about: %+v", shown)
	}
	if strings.Contains(lab.events(), "<Primary>q") {
		t.Fatal("a refused shortcut reached the app")
	}

	reply = desktopTool(t, h, runOpts{}, "desktop", "screenshot", "--app", "oni-e2e", "--annotate")
	if !reply.OK || reply.Picture.Marks == 0 || reply.Picture.Width <= 0 {
		t.Fatalf("screenshot: %+v", reply)
	}
	picture, err := os.ReadFile(reply.Picture.Path)
	must(t, err)
	_, err = png.DecodeConfig(strings.NewReader(string(picture)))
	must(t, err)
	// Kept beside the lab for a person to look at: onid removes its own copy.
	must(t, os.WriteFile(filepath.Join(lab.dir, "annotated.png"), picture, 0o600))

	reply = desktopTool(t, h, runOpts{}, "desktop", "click", "--app", "oni-e2e", "--element", "999")
	if reply.OK || reply.Error.Code != "element_not_found" || reply.State == nil {
		t.Fatalf("a stale index: %+v", reply)
	}

	plan := `[{"op":"click","target":{"app":"oni-e2e","element":` + strconv.Itoa(count) + `}},` +
		`{"op":"click","target":{"app":"oni-e2e","element":` + strconv.Itoa(count) + `},"expect":{"text":"Clicks: 3"}}]`
	reply = desktopTool(t, h, runOpts{stdin: plan}, "plan")
	if !reply.OK || len(reply.Steps) != 2 || !strings.Contains(reply.State.Tree, "Clicks: 3") {
		t.Fatalf("plan: %+v", reply)
	}
}
