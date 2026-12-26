package sys

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// standIn is a real program under a name of its own, waiting on its input. With
// holds it has pacman's library mapped, and the file it came from is gone, as
// after an upgrade.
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
	cmd := exec.Command(filepath.Join(dir, name), "-c", "echo up; read x")
	lib := filepath.Join(dir, "libalpm.so.15")
	if holds {
		// any library will do where pacman's is not installed
		var real []byte
		for _, path := range []string{"/usr/lib/libalpm.so", "/usr/lib/x86_64-linux-gnu/libm.so.6", "/usr/lib/libm.so.6"} {
			if real, err = os.ReadFile(path); err == nil {
				break
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(lib, real, 0o755); err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(os.Environ(), "LD_PRELOAD="+lib)
	}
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
	if holds {
		os.Remove(lib)
		maps, _ := os.ReadFile("/proc/" + pid + "/maps")
		if !strings.Contains(string(maps), lib+" (deleted)") {
			t.Fatalf("the stand-in does not hold the library:\n%s", maps)
		}
	}
	if err := os.Symlink("/proc/"+pid, filepath.Join(proc, pid)); err != nil {
		t.Fatal(err)
	}
}

// fake is an entry of the process table written by hand. An empty state leaves
// the status out, which is a program that ended.
func fake(t *testing.T, proc, pid, name, state string, readable bool) {
	t.Helper()
	dir := filepath.Join(proc, pid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"comm": name + "\n"}
	if state != "" {
		files["status"] = "Name:\t" + name + "\nState:\t" + state + "\n"
	}
	if readable {
		files["maps"] = ""
	} else if err := os.Mkdir(filepath.Join(dir, "maps"), 0o755); err != nil {
		t.Fatal(err) // reading a directory fails for root too
	}
	for file, body := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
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
		{"a program holds pacman's library", func(t *testing.T, proc string) {
			standIn(t, proc, "bystander", false)
			standIn(t, proc, "packagekitd", true)
		}, "packagekitd", false},
		{"pacman runs", func(t *testing.T, proc string) { standIn(t, proc, "pacman", false) }, "pacman", false},
		{"a program cannot be looked into", func(t *testing.T, proc string) { fake(t, proc, "7", "secretive", "S (sleeping)", false) }, "secretive", true},
		{"a program ended meanwhile", func(t *testing.T, proc string) {
			fake(t, proc, "7", "gone", "", false)
			fake(t, proc, "8", "dead", "Z (zombie)", false)
		}, "", false},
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
			tc.running(t, ProcDir)
			if tc.holder == "?" {
				tc.holder = ProcDir
			}
			for _, remove := range []bool{false, true} {
				if err := os.WriteFile(PacmanLock, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				holder, unsure, err := PacmanUnlock(remove)
				if holder != tc.holder || unsure != tc.unsure || err != nil {
					t.Fatalf("remove %v: holder %q, unsure %v, %v", remove, holder, unsure, err)
				}
				// another account's maps read only as root; a mere look asks no password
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
