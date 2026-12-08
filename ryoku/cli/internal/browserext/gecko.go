package browserext

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// GeckoBuild is what one Firefox-family install allows for add-ons, read
// from the AppConstants module inside its omni.ja. Builds differ: Arch's
// Firefox requires Mozilla's signature but loads unsigned add-ons from its
// own install directory; Zen requires no signature but loads nothing from
// its install directory.
type GeckoBuild struct {
	// RequireSigning is MOZ_REQUIRE_SIGNING: only Mozilla-signed add-ons
	// install, and no preference can turn that off.
	RequireSigning bool
	// UnsignedAppScope is MOZ_UNSIGNED_APP_SCOPE: add-ons in
	// <install>/browser/extensions load without a signature.
	UnsignedAppScope bool
	// AllowSideload is MOZ_ALLOW_ADDON_SIDELOAD: the browser picks up add-ons
	// placed outside a profile at all.
	AllowSideload bool
}

var appConstantRE = regexp.MustCompile(`(?m)^\s*(MOZ_REQUIRE_SIGNING|MOZ_UNSIGNED_APP_SCOPE|MOZ_ALLOW_ADDON_SIDELOAD):\s*(true|false)`)

// ReadGeckoBuild reads the add-on rules of the install at root.
func ReadGeckoBuild(root string) (GeckoBuild, error) {
	var b GeckoBuild
	f, err := os.Open(filepath.Join(root, "omni.ja"))
	if err != nil {
		return b, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return b, err
	}
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		return b, fmt.Errorf("read %s: %w", f.Name(), err)
	}
	for _, zf := range zr.File {
		if zf.Name != "modules/AppConstants.sys.mjs" && zf.Name != "modules/AppConstants.jsm" {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return b, err
		}
		body, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		rc.Close()
		if err != nil {
			return b, err
		}
		seen := 0
		for _, m := range appConstantRE.FindAllSubmatch(body, -1) {
			v := string(m[2]) == "true"
			switch string(m[1]) {
			case "MOZ_REQUIRE_SIGNING":
				b.RequireSigning = v
			case "MOZ_UNSIGNED_APP_SCOPE":
				b.UnsignedAppScope = v
			case "MOZ_ALLOW_ADDON_SIDELOAD":
				b.AllowSideload = v
			}
			seen++
		}
		if seen == 0 {
			return b, errors.New("AppConstants names no signing rule")
		}
		return b, nil
	}
	return b, errors.New("omni.ja has no AppConstants")
}

// Method is how the extension reaches one browser without the person's
// hands.
type Method int

const (
	// MethodNone: only by hand, in the browser's developer mode.
	MethodNone Method = iota
	// MethodExternal: a Chromium external-extension file naming the
	// packaged CRX (per user for Chromium, system-wide for Google Chrome).
	MethodExternal
	// MethodPolicy: an enterprise policy installs the Mozilla-signed xpi.
	MethodPolicy
	// MethodUnsigned: the build accepts unsigned add-ons once its signature
	// check is off, so the policy installs an xpi Ryoku packs from the
	// package files and turns that check off.
	MethodUnsigned
	// MethodAppScope: the build loads unsigned add-ons from its install
	// directory, so a pointer file there names the packaged extension.
	MethodAppScope
)

// SignaturePref is the preference MethodUnsigned turns off.
const SignaturePref = "xpinstall.signatures.required"

// Plan is how b gets the extension here, or why it cannot.
type Plan struct {
	Method Method
	// Reason says why Method is MethodNone.
	Reason string
	// Roots are the Gecko installs the method applies to.
	Roots []string
}

// Plan decides how b gets the extension on this machine.
func (e Env) Plan(b Browser) Plan {
	if !b.Gecko {
		if b.UserExternal == "" && b.SystemExternal == "" {
			return Plan{Reason: b.Name + " takes extensions from outside its web store only in developer mode."}
		}
		if !exists(e.CRX()) {
			return Plan{Reason: "This build of Ryoku has no signed Chromium extension to add."}
		}
		if _, err := CRXVersion(e.CRX()); err != nil {
			return Plan{Reason: "The packaged Chromium extension cannot be read (" + err.Error() + ")."}
		}
		return Plan{Method: MethodExternal}
	}
	roots := e.geckoRoots(b)
	if exists(e.XPI()) {
		if len(e.PolicyTargets(b)) == 0 {
			return Plan{Reason: "Ryoku cannot find where this " + b.Name + " is installed, so it cannot add a policy."}
		}
		return Plan{Method: MethodPolicy, Roots: roots}
	}
	if len(roots) == 0 {
		return Plan{Reason: "Ryoku cannot find where this " + b.Name + " is installed (no application.ini beside it)."}
	}
	if !exists(e.unsignedSource()) {
		return Plan{Reason: "This build of Ryoku has no Firefox extension files to add."}
	}
	build, err := ReadGeckoBuild(roots[0])
	switch {
	case err != nil:
		return Plan{Reason: "Ryoku cannot read how this " + b.Name + " treats add-ons (" + err.Error() + ")."}
	case !build.RequireSigning:
		return Plan{Method: MethodUnsigned, Roots: roots}
	case build.UnsignedAppScope && build.AllowSideload:
		return Plan{Method: MethodAppScope, Roots: roots}
	default:
		return Plan{Reason: b.Name + " only installs add-ons signed by Mozilla, and this build of Ryoku has no signed copy."}
	}
}

// unsignedSource is the packaged, unpacked Firefox extension.
func (e Env) unsignedSource() string {
	return e.Sys(filepath.Join(e.Share, "dist", "firefox"))
}

// unsignedSourceURL is the same directory as the browser sees it.
func (e Env) unsignedSourceURL() string {
	return filepath.Join(e.Share, "dist", "firefox")
}

// appScopePath is the pointer file a build with an unsigned app scope reads:
// a file named for the add-on id whose content is the extension directory.
func appScopePath(root string) string {
	return filepath.Join(root, "browser", "extensions", FirefoxExtID)
}

func (e Env) appScopeCurrent(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.TrimSpace(string(b)) == e.unsignedSourceURL()
}

// SourceVersion reads the version of the packaged Firefox extension.
func (e Env) SourceVersion() (string, error) {
	b, err := os.ReadFile(filepath.Join(e.unsignedSource(), "manifest.json"))
	if err != nil {
		return "", err
	}
	var m struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return "", err
	}
	if m.Version == "" || strings.ContainsAny(m.Version, "/\\ ") {
		return "", errors.New("the Firefox extension manifest has no usable version")
	}
	return m.Version, nil
}

// UnsignedXPI is where Ryoku keeps the xpi it packs for b: in the person's
// data directory when every policy it lands in is theirs (a browser unpacked
// into their home), otherwise in a root-owned directory, so a same-user
// process cannot swap what a system browser installs. The version is in the
// name, so a new package changes the policy's URL and the browser updates.
// The path is the one the browser reads; xpiFile maps it for writing.
func (e Env) UnsignedXPI(b Browser) (string, error) {
	v, err := e.SourceVersion()
	if err != nil {
		return "", err
	}
	name := "ryoku-theme-" + v + "-unsigned.xpi"
	if e.allPersonal(e.PolicyTargets(b)) {
		return filepath.Join(e.DataHome, "ryoku", "browser", name), nil
	}
	return filepath.Join(e.UnsignedDir, name), nil
}

// xpiFile is where the xpi named by its browser-visible path is written:
// a person's path as it is, a system path under the environment's root.
func (e Env) xpiFile(p string) string {
	if e.DataHome != "" && strings.HasPrefix(p, e.DataHome+string(filepath.Separator)) {
		return p
	}
	return e.Sys(p)
}

// packXPI builds the unsigned xpi from the package's extension directory:
// sorted entries and fixed times, so the same files give the same bytes and
// a second run is a no-op.
func (e Env) packXPI() ([]byte, error) {
	src := e.unsignedSource()
	var files []string
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	stamp := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, p := range files {
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return nil, err
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate, Modified: stamp})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(body); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ensureXPI writes the packed xpi at path when it is missing or differs, and
// reports whether it wrote it.
func (e Env) ensureXPI(path string) (bool, error) {
	body, err := e.packXPI()
	if err != nil {
		return false, fmt.Errorf("pack the Firefox extension: %w", err)
	}
	if cur, err := os.ReadFile(path); err == nil && bytes.Equal(cur, body) {
		return false, nil
	}
	return true, writeFile(path, body, 0o644)
}

// xpiCurrent reports whether path holds the xpi the package gives now.
func (e Env) xpiCurrent(path string) bool {
	cur, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	body, err := e.packXPI()
	return err == nil && bytes.Equal(cur, body)
}

// pruneXPIs removes older packed xpis beside keep.
func pruneXPIs(keep string) {
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(keep), "ryoku-theme-*-unsigned.xpi"))
	for _, m := range matches {
		if m != keep {
			_ = os.Remove(m)
		}
	}
}
