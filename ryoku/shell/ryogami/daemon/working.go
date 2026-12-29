package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
)

// ryogamiTemp makes one empty hidden file belonging to this run, in dir, named
// after ext. The name comes from a random tail, never from a person's file, so
// no link, folder or file of theirs can ever be a tool's target, and a long
// source name cannot make the temp unnameable. Mode 0644 where the drive
// stores modes, so a published picture keeps the permissions people expect.
// The second result ends the working record: every caller defers or calls it
// when done with the file, whatever the outcome.
func ryogamiTemp(dir, ext string) (string, func(), error) {
	f, err := os.CreateTemp(dir, ".ryogami-*."+ext)
	if err != nil {
		return "", func() {}, err
	}
	name := f.Name()
	// Claim before the file is touched any further: on a slow stick a kill
	// between the create and the record left a hidden file no sweep knew.
	release, rerr := claimWorkingFile(name)
	if rerr != nil {
		// A job runs on without a record; its file then costs one sweep, not
		// the job.
		release = func() {}
	}
	_ = f.Chmod(0o644) // FAT, exFAT and some NTFS or network mounts refuse chmod; the file is still ours, and the job runs
	if err := f.Close(); err != nil {
		os.Remove(name)
		release()
		return "", func() {}, err
	}
	return name, release, nil
}

// workingRecordsDir holds one locked record per live working file.
func workingRecordsDir() string { return filepath.Join(stateHome(), "ryogami", "working") }

// claimWorkingFile records that path belongs to this job and keeps an
// exclusive flock on the record while the job works. A process the daemon
// SIGKILLs loses the lock with its descriptors, so a later sweep can take it
// and clear the file the kill left behind.
func claimWorkingFile(path string) (func(), error) {
	dir := workingRecordsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	rec, err := os.CreateTemp(dir, "job-*")
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(rec.Fd()), syscall.LOCK_EX); err != nil {
		name := rec.Name()
		rec.Close()
		os.Remove(name)
		return nil, err
	}
	if _, err := fmt.Fprintln(rec, path); err != nil {
		name := rec.Name()
		syscall.Flock(int(rec.Fd()), syscall.LOCK_UN)
		rec.Close()
		os.Remove(name)
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			name := rec.Name()
			syscall.Flock(int(rec.Fd()), syscall.LOCK_UN)
			rec.Close()
			os.Remove(name)
		})
	}, nil
}

// workingFileRe is the shape of a name ryogamiTemp can make.
var workingFileRe = regexp.MustCompile(`^\.ryogami-[0-9]+\.[a-z0-9]+$`)

// sweepWorkingFiles clears the files left by jobs that died mid-run. Only a
// record's named file is touched, and only when it is plainly ours: a name of
// that shape, an ordinary file, never a link. A record whose lock is held
// belongs to a live job and stays. Files under the old fixed names are not
// surely ours, so they stay too.
func sweepWorkingFiles() {
	dir := workingRecordsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		record := filepath.Join(dir, e.Name())
		f, err := os.Open(record)
		if err != nil {
			os.Remove(record)
			continue
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			f.Close()
			continue
		}
		b, rerr := io.ReadAll(f)
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
		path := strings.TrimSpace(string(b))
		if rerr == nil && workingFileRe.MatchString(filepath.Base(path)) {
			if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() {
				_ = os.Remove(path)
			}
		}
		os.Remove(record)
	}
}
