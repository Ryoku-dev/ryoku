package shield

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.Join(parts...)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func listen(t *testing.T, path string) {
	t.Helper()
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
}

// isolate keeps every test off the real XDG directories and the machine's
// daemon sockets, so the hidden list depends only on the fake home.
func isolate(t *testing.T) {
	t.Helper()
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, "")
	}
	saved := systemSockets
	systemSockets = nil
	t.Cleanup(func() { systemSockets = saved })
}

// fixture is a profile over a fake home, all under a private directory.
type fixture struct {
	root, home, work, run, sock, self string
	profile                           Profile
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	isolate(t)
	root := t.TempDir()
	f := fixture{root: root, home: mkdir(t, root, "home"), work: mkdir(t, root, "work"), run: mkdir(t, root, "run")}
	mkdir(t, f.home, ".ssh")
	writeFile(t, filepath.Join(f.home, ".netrc"), "machine x password y")
	mkdir(t, f.home, ".config", "ryoku", "oni")
	mkdir(t, f.home, ".claude")
	mkdir(t, f.home, ".codex")
	writeFile(t, filepath.Join(f.work, ".env"), "TOKEN=1")
	writeFile(t, filepath.Join(f.work, ".env.local"), "TOKEN=2")
	writeFile(t, filepath.Join(f.work, ".envrc"), "use nix")
	f.sock = filepath.Join(mkdir(t, f.run, "onid"), "onid.sock")
	listen(t, f.sock)
	f.self = filepath.Join(root, "bin", "onid")
	writeFile(t, f.self, "onid")
	f.profile = Profile{
		Home:       f.home,
		Workspace:  f.work,
		ReadWrite:  []string{filepath.Join(f.home, ".claude")},
		Hide:       []string{filepath.Join(f.home, ".codex"), filepath.Join(root, "missing")},
		Env:        []string{"PATH=/usr/bin:/bin", "ONI_SESSION=s1"},
		Sockets:    []string{f.sock},
		RuntimeDir: f.run,
	}
	return f
}

// fakeHost has a resolv.conf outside /run, so no run mounts appear.
func fakeHost(t *testing.T, root string) host {
	resolv := filepath.Join(root, "etc", "resolv.conf")
	writeFile(t, resolv, "nameserver 127.0.0.1\n")
	return host{resolv: resolv, run: "/run"}
}

var fullLevel = Level{Name: LevelFull, bwrap: "/usr/bin/bwrap", disableUserns: true}

func TestCommandArguments(t *testing.T) {
	f := newFixture(t)
	run, err := build(f.profile, f.self, []string{"claude", "-p", "hi"}, fullLevel, fakeHost(t, f.root))
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Notes) != 0 {
		t.Fatalf("a small workspace carries notes: %q", run.Notes)
	}
	cmd := run.Cmd
	h, w := f.home, f.work
	want := []string{
		"/usr/bin/bwrap",
		"--die-with-parent", "--new-session", "--unshare-pid", "--unshare-ipc", "--unshare-uts",
		"--unshare-cgroup-try", "--unshare-user", "--disable-userns",
		"--ro-bind", "/", "/", "--proc", "/proc", "--dev", "/dev",
		"--tmpfs", "/tmp", "--tmpfs", "/dev/shm", "--tmpfs", "/run",
		"--ro-bind", h, h,
		"--perms", "0700", "--tmpfs", f.run,
		"--bind", w, w,
		"--tmpfs", h + "/.ssh",
		"--dev-bind", "/dev/null", h + "/.netrc",
		"--tmpfs", h + "/.codex",
		"--dev-bind", "/dev/null", w + "/.env",
		"--dev-bind", "/dev/null", w + "/.env.local",
		"--bind", h + "/.claude", h + "/.claude",
		"--perms", "0700", "--dir", f.run + "/onid",
		"--ro-bind", f.self, f.self,
		"--bind", f.sock, f.sock,
		"--tmpfs", h + "/.config/ryoku/oni",
		"--chdir", w, "--", f.self, "shield-exec", "--", "claude", "-p", "hi",
	}
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("argv\n%q\nwant\n%q", cmd.Args, want)
	}
	if !slices.Equal(cmd.Env, f.profile.Env) {
		t.Fatalf("env = %q, want %q", cmd.Env, f.profile.Env)
	}
	for _, arg := range cmd.Args {
		if strings.Contains(arg, "ONI_SESSION") {
			t.Fatal("the environment leaked into the arguments, where any user can read it")
		}
	}
}

// A program already visible is not bound again, and a bubblewrap that
// cannot disable user namespaces is not asked to.
func TestCommandOnAPartialLevelWithAVisibleProgram(t *testing.T) {
	f := newFixture(t)
	self := "/usr/bin/env"
	if _, err := os.Stat(self); err != nil {
		t.Skip("no /usr/bin/env here")
	}
	level := Level{Name: LevelPartial, bwrap: "/usr/bin/bwrap", Reasons: []string{"x"}}
	run, err := build(f.profile, self, []string{"true"}, level, fakeHost(t, f.root))
	if err != nil {
		t.Fatal(err)
	}
	cmd := run.Cmd
	if slices.Contains(cmd.Args, "--disable-userns") {
		t.Fatal("asked bubblewrap for --disable-userns it cannot do")
	}
	if i := slices.Index(cmd.Args, self); i > 0 && cmd.Args[i-1] == self {
		t.Fatalf("bound a visible program again: %q", cmd.Args)
	}
}

func TestCommandRefusesWithoutAShield(t *testing.T) {
	f := newFixture(t)
	level := Level{Name: LevelNone, Reasons: []string{"Bubblewrap is not installed."}}
	_, err := build(f.profile, f.self, []string{"true"}, level, fakeHost(t, f.root))
	if err == nil || !strings.Contains(err.Error(), "Bubblewrap is not installed.") {
		t.Fatalf("err = %v", err)
	}
}

func TestCommandRefusesBadProfiles(t *testing.T) {
	f := newFixture(t)
	regular := filepath.Join(f.root, "plain")
	writeFile(t, regular, "")
	h := f.home
	cases := map[string]func(p *Profile, self *string, argv *[]string){
		"no program":                  func(p *Profile, _ *string, argv *[]string) { *argv = nil },
		"relative program":            func(_ *Profile, self *string, _ *[]string) { *self = "onid" },
		"missing program":             func(_ *Profile, self *string, _ *[]string) { *self = filepath.Join(f.root, "nope") },
		"relative home":               func(p *Profile, _ *string, _ *[]string) { p.Home = "home" },
		"root home":                   func(p *Profile, _ *string, _ *[]string) { p.Home = "/" },
		"relative workspace":          func(p *Profile, _ *string, _ *[]string) { p.Workspace = "work" },
		"unclean workspace":           func(p *Profile, _ *string, _ *[]string) { p.Workspace = f.work + "/../work" },
		"missing workspace":           func(p *Profile, _ *string, _ *[]string) { p.Workspace = filepath.Join(f.root, "gone") },
		"workspace is a file":         func(p *Profile, _ *string, _ *[]string) { p.Workspace = regular },
		"workspace is home":           func(p *Profile, _ *string, _ *[]string) { p.Workspace = h },
		"workspace holds home":        func(p *Profile, _ *string, _ *[]string) { p.Workspace = f.root },
		"workspace inside ssh":        func(p *Profile, _ *string, _ *[]string) { p.Workspace = mkdir(t, h, ".ssh", "keys") },
		"read-write root":             func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{"/"} },
		"read-write home":             func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{h} },
		"read-write parent of hidden": func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{filepath.Join(h, ".config")} },
		"read-write is hidden":        func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{filepath.Join(h, ".codex")} },
		"read-write holds the .env":   func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{f.work} },
		"read-write inside ssh":       func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{mkdir(t, h, ".ssh", "sub")} },
		"read-write missing":          func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{filepath.Join(h, "gone")} },
		"relative read-write":         func(p *Profile, _ *string, _ *[]string) { p.ReadWrite = []string{".claude"} },
		"relative hidden":             func(p *Profile, _ *string, _ *[]string) { p.Hide = []string{".codex"} },
		"env sets PWD":                func(p *Profile, _ *string, _ *[]string) { p.Env = []string{"PWD=/"} },
		"unclean hidden":              func(p *Profile, _ *string, _ *[]string) { p.Hide = []string{h + "/./.codex"} },
		"socket is a file":            func(p *Profile, _ *string, _ *[]string) { p.Sockets = []string{regular} },
		"missing socket":              func(p *Profile, _ *string, _ *[]string) { p.Sockets = []string{filepath.Join(f.run, "gone.sock")} },
		"relative runtime dir":        func(p *Profile, _ *string, _ *[]string) { p.RuntimeDir = "run" },
		"env without a value":         func(p *Profile, _ *string, _ *[]string) { p.Env = []string{"PATH"} },
		"env without a key":           func(p *Profile, _ *string, _ *[]string) { p.Env = []string{"=x"} },
		"env set twice":               func(p *Profile, _ *string, _ *[]string) { p.Env = []string{"A=1", "A=2"} },
	}
	host := fakeHost(t, f.root)
	for name, change := range cases {
		p := f.profile
		p.ReadWrite = slices.Clone(p.ReadWrite)
		self, argv := f.self, []string{"true"}
		change(&p, &self, &argv)
		if _, err := build(p, self, argv, fullLevel, host); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := build(f.profile, f.self, []string{"true"}, fullLevel, host); err != nil {
		t.Fatalf("the good profile was refused: %v", err)
	}
}

// The file resolv.conf leads to under the run dir shows again, each link of
// the way as a link, and so does each shown path that exists. Nothing
// outside the run dir is bound again.
func TestRunMountsFollowResolvConfIntoRun(t *testing.T) {
	root := t.TempDir()
	run := mkdir(t, root, "run")
	stub := filepath.Join(mkdir(t, run, "systemd", "resolve"), "stub-resolv.conf")
	writeFile(t, stub, "nameserver 127.0.0.53\n")
	middle := filepath.Join(mkdir(t, run, "resolvconf"), "resolv.conf")
	if err := os.Symlink("../systemd/resolve/stub-resolv.conf", middle); err != nil {
		t.Fatal(err)
	}
	resolv := filepath.Join(mkdir(t, root, "etc"), "resolv.conf")
	if err := os.Symlink(middle, resolv); err != nil {
		t.Fatal(err)
	}
	system := filepath.Join(run, "current-system")
	if err := os.Symlink("/nix/store/abc-system", system); err != nil {
		t.Fatal(err)
	}
	wrappers := mkdir(t, run, "wrappers")
	h := host{resolv: resolv, run: run, runShown: []string{system, wrappers, filepath.Join(run, "opengl-driver")}}
	var got []string
	for _, m := range h.runMounts() {
		got = append(got, strings.Join(m.args, " "))
	}
	want := []string{
		"--symlink ../systemd/resolve/stub-resolv.conf " + middle,
		"--ro-bind " + stub + " " + stub,
		"--symlink /nix/store/abc-system " + system,
		"--ro-bind " + wrappers + " " + wrappers,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("run mounts\n%q\nwant\n%q", got, want)
	}
	if plain := (host{resolv: stub, run: filepath.Join(root, "elsewhere")}).runMounts(); len(plain) != 0 {
		t.Fatalf("a resolv.conf outside the run dir was bound again: %v", plain)
	}
}
