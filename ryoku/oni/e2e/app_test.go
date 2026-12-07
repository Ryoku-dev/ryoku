package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// realApp is Ryoni, the app Oni's pages live in, built once per run from its own module; the
// prompt stand-in keeps the name ryoni-app in bin for every other scenario.
var realApp struct {
	once sync.Once
	path string
	skip string
	err  error
}

// buildApp builds the real ryoni-app. It needs cgo, so a machine without a
// C compiler skips the scenarios that run it, and says so.
func buildApp(t *testing.T) string {
	t.Helper()
	realApp.once.Do(func() {
		cc := os.Getenv("CC")
		if cc == "" {
			out, err := exec.Command("go", "env", "CC").Output()
			if err != nil {
				realApp.err = err
				return
			}
			cc = strings.TrimSpace(string(out))
		}
		compiler := "gcc"
		if fields := strings.Fields(cc); len(fields) > 0 {
			compiler = fields[0]
		}
		if _, err := exec.LookPath(compiler); err != nil {
			realApp.skip = "the Oni app needs cgo, and the C compiler " + compiler + " is not installed"
			return
		}
		module, err := filepath.Abs(filepath.Join("..", "app"))
		if err != nil {
			realApp.err = err
			return
		}
		path := filepath.Join(scratch, "app", "ryoni-app")
		cmd := exec.Command("go", "build", "-o", path, "./cmd/ryoni-app")
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			realApp.err = &buildError{err: err, out: string(out)}
			return
		}
		realApp.path = path
	})
	if realApp.skip != "" {
		t.Skip(realApp.skip)
	}
	if realApp.err != nil {
		t.Fatalf("could not build the Oni app: %v", realApp.err)
	}
	return realApp.path
}

type buildError struct {
	err error
	out string
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.out }

// TestRealAppReachesRealOnid runs the shipped app, which hides itself from
// other programs of its user, against the real onid: a headless render of
// its Oni area reaches Oni on its first dial and writes its picture, and the
// same render with Oni gone fails with what stopped it instead of picturing
// the wait.
func TestRealAppReachesRealOnid(t *testing.T) {
	needRun(t)
	app := buildApp(t)
	h := newHome(t, map[string]any{"on": true})
	// the app beside onid is what onid trusts as the app
	must(t, os.Remove(filepath.Join(h.bin, "ryoni-app")))
	must(t, os.Link(app, filepath.Join(h.bin, "ryoni-app")))
	sh := newShell(t, h)
	sh.startBroker()
	if r := h.ryoni(runOpts{}, "status"); r.code != 0 {
		t.Fatalf("ryoni status: %s", r)
	}
	daemon, _ := sh.running()
	if daemon == nil {
		t.Fatal("ryoni status did not start onid")
	}
	knocked := func() int {
		sh.mu.Lock()
		defer sh.mu.Unlock()
		return sh.knocks
	}
	before := knocked()
	render := func(name string) result {
		return h.run(runOpts{}, filepath.Join(h.bin, "ryoni-app"), "--png", filepath.Join(h.root, name), "--size", "960x640", "--route", "oni/overview")
	}

	t.Run("a render reaches the running onid", func(t *testing.T) {
		r := render("reached.png")
		if r.code != 0 {
			t.Fatalf("the app: %s", r)
		}
		if info, err := os.Stat(filepath.Join(h.root, "reached.png")); err != nil || info.Size() == 0 {
			t.Fatalf("no picture was written: %v", err)
		}
		// a dial onid drops sends the client to start.sock to start it
		if n := knocked() - before; n != 0 {
			t.Fatalf("the app knocked %d times on start.sock while onid ran", n)
		}
		if now, _ := sh.running(); now != daemon {
			t.Fatal("onid was restarted during the render")
		}
		if log := h.daemonLog.String(); strings.Contains(log, "refused process") {
			t.Fatalf("onid refused the app:\n%s", log)
		}
	})

	t.Run("a render with Oni gone fails and says why", func(t *testing.T) {
		sh.shutdown()
		r := render("unreached.png")
		want := "Oni was not reached, so no PNG was written. Oni could not be started: the Ryoku shell is not running."
		if r.code == 0 || !strings.Contains(r.stderr, want) {
			t.Fatalf("the app with Oni gone: %s", r)
		}
		if _, err := os.Stat(filepath.Join(h.root, "unreached.png")); err == nil {
			t.Fatal("a picture was written without Oni")
		}
	})
}
