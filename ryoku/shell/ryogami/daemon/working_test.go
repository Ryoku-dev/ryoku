package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// makeWorkingFile is the helper's file plus its live claim; release ends it.
func makeWorkingFile(t *testing.T, dir, ext string) (string, func()) {
	t.Helper()
	path, release, err := ryogamiTemp(dir, ext)
	if err != nil {
		t.Fatal(err)
	}
	return path, release
}

// writeRecord plants a record naming path, unlocked, as a dead job left it.
func writeRecord(t *testing.T, path string) string {
	t.Helper()
	dir := workingRecordsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(dir, "job-"+filepath.Base(path))
	if err := os.WriteFile(rec, []byte(path+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return rec
}

func workingRecords(t *testing.T) []string {
	t.Helper()
	names, err := os.ReadDir(workingRecordsDir())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(names))
	for _, e := range names {
		out = append(out, e.Name())
	}
	return out
}

// A file a killed job left must go at the next sweep, and only that file.
func TestSweepClearsAKilledJobsFile(t *testing.T) {
	root := isolateRyogami(t)
	dir := filepath.Join(root, "wall")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "person.png")
	if err := os.WriteFile(keep, []byte("PERSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, release := makeWorkingFile(t, dir, "png")
	other := filepath.Join(dir, ".ryogami-999999.png") // no record: nobody's to delete
	if err := os.WriteFile(other, []byte("STRANGER"), 0o644); err != nil {
		t.Fatal(err)
	}
	release() // the lock dies here, the file does not: as a SIGKILL leaves it
	writeRecord(t, path)
	sweepWorkingFiles()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("the killed job's file stayed: %v", err)
	}
	if _, err := os.Lstat(other); err != nil {
		t.Fatalf("a file no record named was swept away: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("the person's file: %v", err)
	}
	if left := workingRecords(t); len(left) != 0 {
		t.Fatalf("records left: %v", left)
	}
}

// A record whose lock is held names a live job; neither it nor its file moves.
func TestSweepLeavesALockedJobAlone(t *testing.T) {
	root := isolateRyogami(t)
	dir := filepath.Join(root, "wall")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path, release := makeWorkingFile(t, dir, "webp")
	defer release()
	sweepWorkingFiles()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("a live job's file was swept: %v", err)
	}
	if len(workingRecords(t)) != 1 {
		t.Fatalf("a live job's record moved: %v", workingRecords(t))
	}
}

// A record naming a person's file, a link or a folder loses the record only.
func TestSweepNeverTouchesWhatARecordOnlyNames(t *testing.T) {
	root := isolateRyogami(t)
	victim := filepath.Join(root, "keep.png")
	if err := os.WriteFile(victim, []byte("PERSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".ryogami-1.mp4")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, ".ryogami-2.mp4")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(folder, "life.png")
	if err := os.WriteFile(inside, []byte("LIFE"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeRecord(t, victim)
	writeRecord(t, link)
	writeRecord(t, folder)
	bad := filepath.Join(workingRecordsDir(), "junk")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	sweepWorkingFiles()
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("a person's file was deleted through a record: %v", err)
	}
	if _, err := os.Stat(link); err != nil {
		t.Fatalf("a link was deleted through a record: %v", err)
	}
	if _, err := os.Stat(inside); err != nil {
		t.Fatalf("a folder's content was swept through a record: %v", err)
	}
	if got := len(workingRecords(t)); got != 1 { // only the junk folder stays: records are files
		t.Fatalf("records left: %d, want 1", got)
	}
}

// A dead job's record written by hand (no readable content) goes; a hidden
// file with no record at all stays untouched.
func TestSweepDropsUnreadableRecords(t *testing.T) {
	root := isolateRyogami(t)
	dir := filepath.Join(root, "wall")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(dir, ".ryogami-777.png")
	if err := os.WriteFile(orphan, []byte("OLD"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workingRecordsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(workingRecordsDir(), "job-empty")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sweepWorkingFiles()
	if _, err := os.Stat(orphan); err != nil {
		t.Fatalf("a file without a record was deleted: %v", err)
	}
	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Fatalf("the unreadable record stayed: %v", err)
	}
}

// A real worker process, killed mid-copy: its file is gone at the next sweep.
func TestSweepClearsWhatAKilledProcessLeft(t *testing.T) {
	if os.Getenv("RYOGAMI_SWEEP_HOLDER") != "" {
		os.Setenv("XDG_STATE_HOME", os.Getenv("RYOGAMI_SWEEP_STATE"))
		dir := os.Getenv("RYOGAMI_SWEEP_DIR")
		path, _, err := ryogamiTemp(dir, "mp4")
		if err != nil {
			os.Exit(1)
		}
		os.Stdout.WriteString(path + "\n")
		os.Stdout.Sync()
		select {} // die with the lock held by a live fd
	}
	root := isolateRyogami(t)
	dir := filepath.Join(root, "videos")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "xdg_state_home")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSweepClearsWhatAKilledProcessLeft$")
	cmd.Env = append(os.Environ(), "RYOGAMI_SWEEP_HOLDER=1", "RYOGAMI_SWEEP_DIR="+dir,
		"RYOGAMI_SWEEP_STATE="+state, "XDG_STATE_HOME="+state)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		cmd.Process.Kill()
		t.Fatalf("the holder never named its file: %v", err)
	}
	path := strings.TrimSpace(line)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the killed worker's file: %v", err)
	}
	if len(workingRecords(t)) != 1 {
		t.Fatalf("records after the kill: %v", workingRecords(t))
	}
	sweepWorkingFiles()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("a killed worker's file stayed through the sweep: %v", err)
	}
	if left := workingRecords(t); len(left) != 0 {
		t.Fatalf("records left: %v", left)
	}
}

// A finished job leaves no record behind, and so does one whose tool failed.
func TestWorkingRecordsEndWithTheJob(t *testing.T) {
	for _, mode := range []string{"ok", "fail"} {
		t.Run(mode, func(t *testing.T) {
			root := isolateRyogami(t)
			dir := filepath.Join(root, "wall")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			script := "#!/bin/sh\nexit 1\n"
			if mode == "ok" {
				script = "#!/bin/sh\nout=\nprev=\nfor a in \"$@\"; do\n" +
					"\tif [ \"$prev\" = -o ]; then out=\"$a\"; fi\n\tprev=\"$a\"\ndone\nprintf SHARP > \"$out\"\n"
			}
			if err := os.WriteFile(filepath.Join(bin, "waifu2x-ncnn-vulkan"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			f := filepath.Join(dir, "art.png")
			if err := os.WriteFile(f, []byte("PERSON"), 0o644); err != nil {
				t.Fatal(err)
			}
			u := mockUpscaler(t, map[string]bool{"waifu2x-ncnn-vulkan": true}, clipProbes)
			v := u.enhanceImage(context.Background(), f, 2)
			b, rerr := os.ReadFile(f)
			if rerr != nil {
				t.Fatal(rerr)
			}
			if mode == "ok" {
				if v["result"] != "done" || string(b) != "SHARP" {
					t.Fatalf("ok run: verdict %v, picture %q, want done and SHARP", v["result"], b)
				}
			} else if v["result"] != "error" || string(b) != "PERSON" {
				t.Fatalf("fail run: verdict %v, picture %q, want error and PERSON", v["result"], b)
			}
			if left := workingRecords(t); len(left) != 0 {
				t.Fatalf("records after a finished job: %v", left)
			}
			if got := folderLists(t, dir); got != "art.png" {
				t.Fatalf("left behind: %s", got)
			}
		})
	}
}
