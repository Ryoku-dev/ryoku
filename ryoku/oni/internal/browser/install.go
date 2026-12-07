package browser

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"ryoku/oni/wire"
)

// Fixed sentences for the person's install and remove ops.
var (
	errNoPin        = wire.NewError(wire.CodeUnsupported, "There is no pinned build of this for this machine.")
	errBadDownload  = wire.NewError(wire.CodeUnavailable, "The download did not match the pinned SHA-256, so Oni deleted it and installed nothing.")
	errFetch        = wire.NewError(wire.CodeUnavailable, "The download could not be completed. Check the network and try again.")
	errBadArchive   = wire.NewError(wire.CodeUnavailable, "The downloaded archive holds files Oni does not expect, so Oni installed nothing.")
	errChanged      = wire.NewError(wire.CodeDenied, "The browser files Oni downloaded no longer match their pinned SHA-256, so Oni will not run them. Remove them and install them again in Oni's settings.")
	errNotInstalled = wire.NewError(wire.CodeUnavailable, "agent-browser is not installed. The person can install it in Oni's settings.")
	errWhat         = wire.NewError(wire.CodeInvalid, "Name agent-browser, chrome or all.")
)

// layout is where browser use keeps its files. dir is Oni's data folder for
// the browser; run is a private runtime folder.
type layout struct{ dir, run string }

func (l layout) agent() string     { return filepath.Join(l.dir, "agent-browser") }
func (l layout) chromeDir() string { return filepath.Join(l.dir, "chrome") }
func (l layout) profile() string   { return filepath.Join(l.dir, "profile") }
func (l layout) home() string      { return filepath.Join(l.dir, "home") }
func (l layout) config() string    { return filepath.Join(l.dir, "agent-browser.json") }
func (l layout) downloads() string { return filepath.Join(l.dir, "downloads") }
func (l layout) shots() string     { return filepath.Join(l.run, "shots") }

// maxSocketPath is the longest socket path agent-browser accepts.
const maxSocketPath = 103

// sockets is where agent-browser keeps its socket and pid file: in the
// runtime folder, or in a private folder in /tmp when that path would be
// too long for a socket.
func (l layout) sockets() string {
	dir := filepath.Join(l.run, "s")
	if len(filepath.Join(dir, session+".sock")) <= maxSocketPath {
		return dir
	}
	return filepath.Join("/tmp", "onid-browser-"+strconv.Itoa(os.Getuid()))
}

// privateDir makes dir a folder only this user can use, refusing one that
// is a link, someone else's or open to others.
func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || st.Uid != uint32(os.Getuid()) || info.Mode().Perm() != 0o700 {
		return fmt.Errorf("%s is not a private folder of this user", dir)
	}
	return nil
}

func (l layout) chromeExe(pin ChromeArtifact) string {
	return filepath.Join(l.chromeDir(), pin.Dir, pin.Exe)
}

// fileSHA256 hashes the file at p. A missing file is os.ErrNotExist.
func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// checkFile reports whether p exists and whether it is a regular file with
// the pinned hash.
func checkFile(p, sum string) (installed, verified bool) {
	info, err := os.Lstat(p)
	if err != nil {
		return false, false
	}
	if !info.Mode().IsRegular() {
		return true, false
	}
	got, err := fileSHA256(p)
	return true, err == nil && got == sum
}

// download fetches art into a new file in dir, refusing anything that is not
// exactly the pinned size and hash. It returns the temporary file's path;
// the caller renames it into place or removes it.
func download(ctx context.Context, client *http.Client, art Artifact, dir string, progress func(done, total int64), logf func(string, ...any)) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, art.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		logf("could not download %s: %v", art.URL, err)
		return "", errFetch
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		logf("could not download %s: status %s", art.URL, resp.Status)
		return "", errFetch
	}
	if resp.ContentLength >= 0 && resp.ContentLength != art.Size {
		return "", errBadDownload
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	keep := false
	defer func() {
		tmp.Close()
		if !keep {
			os.Remove(name)
		}
	}()
	h := sha256.New()
	w := io.MultiWriter(tmp, h)
	var done int64
	buf := make([]byte, 256<<10)
	body := io.LimitReader(resp.Body, art.Size+1)
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				return "", err
			}
			done += int64(n)
			if done > art.Size {
				return "", errBadDownload
			}
			if progress != nil {
				progress(done, art.Size)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			logf("could not download %s: %v", art.URL, rerr)
			return "", errFetch
		}
	}
	if done != art.Size || hex.EncodeToString(h.Sum(nil)) != art.SHA256 {
		return "", errBadDownload
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	keep = true
	return name, nil
}

// installAgent downloads the pinned agent-browser and puts it in place.
func installAgent(ctx context.Context, client *http.Client, lay layout, pin Artifact, progress func(done, total int64), logf func(string, ...any)) error {
	tmp, err := download(ctx, client, pin, lay.dir, progress, logf)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, lay.agent())
}

// installChrome downloads the pinned Chrome for Testing zip, unpacks it
// into a staging folder, checks the program's own pinned hash and only then
// replaces any earlier copy.
func installChrome(ctx context.Context, client *http.Client, lay layout, pin ChromeArtifact, progress func(done, total int64), logf func(string, ...any)) error {
	tmp, err := download(ctx, client, pin.Artifact, lay.dir, progress, logf)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	staging, err := os.MkdirTemp(lay.dir, ".chrome-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := unzip(ctx, tmp, staging, pin, logf); err != nil {
		return err
	}
	if _, ok := checkFile(filepath.Join(staging, pin.Dir, pin.Exe), pin.ExeSHA256); !ok {
		return errBadDownload
	}
	old := lay.chromeDir()
	trash := old + ".old"
	os.RemoveAll(trash)
	if err := os.Rename(old, trash); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staging, old); err != nil {
		os.Rename(trash, old)
		return err
	}
	return os.RemoveAll(trash)
}

// unzip writes the zip's regular files under dst. Every entry must sit in
// pin.Dir, be a plain file or folder with a clean relative name, and the
// whole must stay under pin.Unpacked bytes.
func unzip(ctx context.Context, src, dst string, pin ChromeArtifact, logf func(string, ...any)) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		logf("could not open the Chrome for Testing archive: %v", err)
		return errBadArchive
	}
	defer zr.Close()
	var total uint64
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := strings.TrimSuffix(f.Name, "/")
		if name == "" || strings.Contains(name, "\\") || path.IsAbs(name) || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") {
			return errBadArchive
		}
		if name != pin.Dir && !strings.HasPrefix(name, pin.Dir+"/") {
			return errBadArchive
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		mode := f.Mode()
		if mode.IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !mode.IsRegular() {
			return errBadArchive
		}
		total += f.UncompressedSize64
		if total > uint64(pin.Unpacked) {
			return errBadArchive
		}
		perm := os.FileMode(0o644)
		if mode.Perm()&0o111 != 0 {
			perm = 0o755
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := extract(f, target, perm, logf); err != nil {
			return err
		}
	}
	return nil
}

func extract(f *zip.File, target string, perm os.FileMode, logf func(string, ...any)) error {
	r, err := f.Open()
	if err != nil {
		logf("could not read %s from the archive: %v", f.Name, err)
		return errBadArchive
	}
	defer r.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(r, int64(f.UncompressedSize64)+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		logf("could not unpack %s: %v", f.Name, err)
		return errBadArchive
	}
	if uint64(n) != f.UncompressedSize64 {
		return errBadArchive
	}
	return nil
}
