package shield

import (
	"errors"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// recorder stands in for the kernel and counts what shield-exec asked of it.
type recorder struct {
	abi                       int
	privsErr, restrictErr     error
	privs, restricted, execed int
	path                      string
	argv                      []string
}

func (r *recorder) role() execRole {
	return execRole{
		noNewPrivs:  func() error { r.privs++; return r.privsErr },
		landlockABI: func() int { return r.abi },
		restrict:    func() error { r.restricted++; return r.restrictErr },
		exec: func(path string, argv, _ []string) error {
			r.execed++
			r.path, r.argv = path, argv
			return errors.New("stand-in exec returned")
		},
	}
}

func TestShieldExecScopesBeforeItRuns(t *testing.T) {
	r := &recorder{abi: 6}
	if code := r.role().run([]string{"--", "/bin/true", "x"}); code != 126 {
		t.Fatalf("exit %d after a returning exec", code)
	}
	if r.privs != 1 || r.restricted != 1 || r.execed != 1 || r.path != "/bin/true" || !slices.Equal(r.argv, []string{"/bin/true", "x"}) {
		t.Fatalf("%+v", r)
	}
}

// A kernel that can scope but refuses runs nothing; so does one that
// refuses no new privileges.
func TestShieldExecRunsNothingItCannotRestrict(t *testing.T) {
	r := &recorder{abi: 6, restrictErr: syscall.EPERM}
	if code := r.role().run([]string{"--", "/bin/true"}); code != 126 || r.execed != 0 {
		t.Fatalf("refused scope: exit %d, ran %d", code, r.execed)
	}
	r = &recorder{abi: 6, privsErr: syscall.EINVAL}
	if code := r.role().run([]string{"--", "/bin/true"}); code != 126 || r.execed != 0 || r.restricted != 0 {
		t.Fatalf("refused no new privileges: exit %d, ran %d, restricted %d", code, r.execed, r.restricted)
	}
}

// A kernel without the scopes runs the program unscoped; Probe reports it
// as partial.
func TestShieldExecOnAnOldKernel(t *testing.T) {
	r := &recorder{abi: 5}
	r.role().run([]string{"--", "/bin/true"})
	if r.privs != 1 || r.restricted != 0 || r.execed != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestShieldExecFindsProgramsOnPath(t *testing.T) {
	bin := t.TempDir()
	prog := filepath.Join(bin, "harness")
	writeFile(t, prog, "#!/bin/sh\n")
	if err := syscall.Chmod(prog, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	r := &recorder{abi: 6}
	r.role().run([]string{"--", "harness", "-p"})
	if r.path != prog || !slices.Equal(r.argv, []string{"harness", "-p"}) {
		t.Fatalf("ran %s %q", r.path, r.argv)
	}
	r = &recorder{abi: 6}
	if code := r.role().run([]string{"--", "missing-harness"}); code != 127 || r.execed != 0 {
		t.Fatalf("a missing program: exit %d, ran %d", code, r.execed)
	}
}

func TestShieldExecUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"--"}, {"/bin/true"}, {"-x", "/bin/true"}} {
		r := &recorder{abi: 6}
		if code := r.role().run(args); code != 2 || r.execed != 0 || r.privs != 0 {
			t.Errorf("%q: exit %d, ran %d", args, code, r.execed)
		}
	}
}
