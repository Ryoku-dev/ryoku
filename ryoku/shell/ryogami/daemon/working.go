package main

import "os"

// ryogamiTemp makes one empty hidden file belonging to this run, in dir, named
// after ext. The name comes from a random tail, never from a person's file, so
// no link, folder or file of theirs can ever be a tool's target, and a long
// source name cannot make the temp unnameable. Mode 0644 where the drive
// stores modes, so a published picture keeps the permissions people expect.
func ryogamiTemp(dir, ext string) (string, error) {
	f, err := os.CreateTemp(dir, ".ryogami-*."+ext)
	if err != nil {
		return "", err
	}
	name := f.Name()
	_ = f.Chmod(0o644) // FAT, exFAT and some NTFS or network mounts refuse chmod; the file is still ours, and the job runs
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}
