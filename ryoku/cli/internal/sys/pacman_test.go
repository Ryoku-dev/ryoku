package sys

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// standIn is a real program under a name of its own, waiting on its input. With
// holds it has the lock file open, as pacman's library does while it works.
func standIn(t *testing.T, proc, name string, holds bool) {
	t.Helper()
	dir := t.TempDir()
	body, err := os.ReadFile("/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "echo up; read x"
	if holds {
		script = "exec 3>>'" + PacmanLock + "'; " + script
	}
	cmd := exec.Command(filepath.Join(dir, name), "-c", script)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	pid := strconv.Itoa(cmd.Process.Pid)
	if err := os.Symlink("/proc/"+pid, filepath.Join(proc, pid)); err != nil {
		t.Fatal(err)
	}
}

// entry is a line of the process table written by hand: a program with the
// library loaded, and with fd files that nobody may read, or none at all.
func entry(t *testing.T, proc, pid, name string, secret bool) {
	t.Helper()
	dir := filepath.Join(proc, pid)
	err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "comm"), []byte(name+"\n"), 0o644),
		os.WriteFile(filepath.Join(dir, "maps"), []byte("7f00-7f01 r-xp 00000000 00:00 1 /usr/lib/libalpm.so.15.0.0\n"), 0o644))
	if secret {
		err = errors.Join(err, os.Mkdir(filepath.Join(dir, "fd"), 0))
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestPacmanUnlock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		running func(t *testing.T, proc string)
		holder  string
		unsure  bool
	}{
		{"truly left behind", func(t *testing.T, proc string) { standIn(t, proc, "bystander", false) }, "", false},
		{"a program is at work", func(t *testing.T, proc string) {
			standIn(t, proc, "bystander", false)
			standIn(t, proc, "packagekitd", true)
		}, "packagekitd", false},
		{"one that only has pacman's library loaded", func(t *testing.T, proc string) { entry(t, proc, "7", "packagekitd", false) }, "", false},
		{"pacman runs", func(t *testing.T, proc string) { standIn(t, proc, "pacman", false) }, "pacman", false},
		// Arch's script makes the file and does not keep it open
		{"the database is upgraded", func(t *testing.T, proc string) { standIn(t, proc, "pacman-db-upgrade", false) }, "pacman-db-upgra", false},
		{"a program cannot be looked into", func(t *testing.T, proc string) {
			if os.Geteuid() == 0 {
				t.Skip("root may look into everything")
			}
			entry(t, proc, "7", "secretive", true)
		}, "secretive", true},
		{"another one is at work beside it", func(t *testing.T, proc string) {
			entry(t, proc, "7", "secretive", true)
			standIn(t, proc, "packagekitd", true)
		}, "packagekitd", false},
		{"a new lock is made while it looks", func(t *testing.T, proc string) {
			standIn(t, proc, "bystander", false)
			find := "#!/bin/sh\nmv '" + PacmanLock + "' '" + PacmanLock + ".old'; : >'" + PacmanLock + "'\nexec /usr/bin/find \"$@\"\n"
			if err := os.WriteFile(filepath.Join(filepath.Dir(PacmanLock), "find"), []byte(find), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "new", true},
		{"no process table", func(*testing.T, string) {}, "?", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			oldLock, oldProc := PacmanLock, ProcDir
			t.Cleanup(func() { PacmanLock, ProcDir = oldLock, oldProc })
			PacmanLock, ProcDir = filepath.Join(dir, "db.lck"), filepath.Join(dir, "proc")
			// sudo stands in for itself: the box is the test's own
			if err := os.WriteFile(filepath.Join(dir, "sudo"), []byte("#!/bin/sh\ntouch "+filepath.Join(dir, "asked")+"\nexec \"$@\"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+":/usr/bin:/bin")
			if err := os.Mkdir(ProcDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(PacmanLock, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			tc.running(t, ProcDir)
			for _, remove := range []bool{false, true} {
				if err := os.WriteFile(PacmanLock, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				holder, unsure, err := PacmanUnlock(remove)
				switch tc.holder {
				case "?":
					tc.holder = ProcDir
				case "new":
					if !remove {
						continue
					}
					tc.holder = PacmanLock
				}
				if holder != tc.holder || unsure != tc.unsure || err != nil {
					t.Fatalf("remove %v: holder %q, unsure %v, %v", remove, holder, unsure, err)
				}
				// another account's open files show only to root; a mere look asks no password
				if asked := Exists(filepath.Join(dir, "asked")); asked != (remove && os.Geteuid() != 0) {
					t.Fatalf("remove %v: asked for root %v", remove, asked)
				}
				if kept := Exists(PacmanLock); kept != (!remove || tc.holder != "") {
					t.Fatalf("remove %v: lock kept %v", remove, kept)
				}
			}
		})
	}
}
