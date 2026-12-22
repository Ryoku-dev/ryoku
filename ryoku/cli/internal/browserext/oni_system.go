// The system Firefox and Zen installs belong to the distribution, so only the
// root helper may add the Ryoku policy to them. This is that typed API: fixed
// browsers, an XPI from the packaged Ryoni bundle, and no admin policy edit.
package browserext

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const oniPackages = "/opt/ryoni/oni-helper/browser/packages"

// OniRecord is where the root half notes the policies it added, so a later
// removal takes back exactly those and nothing an administrator set.
const OniRecord = "/var/lib/ryoku/oni-browser.json"
const retiredPaletteXPI = "file:///usr/share/ryoku/browser/ryoku-theme.xpi"
const oniUsage = "usage: ryoku browser status|install|remove firefox|zen"

// oniHostProgram is the packaged helper. pkexec resolves a bare name through the
// caller's PATH, and the polkit rule for this action matches only this file.
const oniHostProgram = "/usr/bin/ryoku-host"

// oniEscalate asks polkit for the root half of an install or a removal.
func oniEscalate(verb, id string) *exec.Cmd {
	return exec.Command("pkexec", oniHostProgram, "browser", verb, id)
}

var oniPackageName = regexp.MustCompile(`^ryoku-[0-9]+\.[0-9]+\.[0-9]+\.xpi$`)

func validOniArgs(verb, id string) bool {
	return (verb == "status" || verb == "install" || verb == "remove") && (id == "firefox" || id == "zen")
}

// OniPackage is the versioned signed add-on inside the system Ryoni package.
// A person's own bundle is never a source for a browser other accounts use.
func (e Env) OniPackage() string {
	e = e.Defaults()
	dir := e.Sys(oniPackages)
	if err := e.trustedPath(dir, true, false); err != nil {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var xpi string
	for _, entry := range entries {
		if !oniPackageName.MatchString(entry.Name()) {
			continue
		}
		if xpi != "" {
			return "" // two packages: the browser could pick either
		}
		xpi = filepath.Join(oniPackages, entry.Name())
		if e.trustedPath(e.Sys(xpi), false, false) != nil {
			return ""
		}
	}
	return xpi
}

// trustedPath takes a chain the person cannot redirect: root owns every part of
// it and no part is writable by group or other. Distro paths resolve first,
// because a release ships some of the tree as a symlink (/usr/lib64 -> lib). A
// file that is still to be written is judged from its nearest existing parent.
func (e Env) trustedPath(path string, dir, optional bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("invalid system browser path")
	}
	target, exists := path, true
	for {
		_, err := os.Lstat(target)
		if err == nil || !os.IsNotExist(err) {
			if err != nil && (!optional || dir) {
				return err
			}
			break
		}
		if !optional || dir {
			return err
		}
		if parent := filepath.Dir(target); parent != target {
			target, exists = parent, false
			continue
		}
		return err
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return err
	}
	if err := e.trustedChain(resolved); err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if info, err := os.Stat(resolved); err != nil || (dir && !info.IsDir()) || (!dir && !info.Mode().IsRegular()) {
		return fmt.Errorf("refusing an untrusted browser path: %s", path)
	}
	return nil
}

// trustedChain walks from a resolved path up to the environment root: every part
// belongs to root, takes no group or other write bit, and stays inside the root
// so a symlink in a system directory cannot point the write elsewhere.
func (e Env) trustedChain(path string) error {
	base := e.Root
	if base == "" {
		base = "/"
	}
	if base != "/" && path != base && !strings.HasPrefix(path, base+string(filepath.Separator)) {
		return fmt.Errorf("refusing an untrusted browser path: %s", path)
	}
	for p := path; p != base && p != filepath.Dir(p); p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o022 != 0 || !e.RootOwned(p) {
			return fmt.Errorf("refusing an untrusted browser path: %s", p)
		}
	}
	return nil
}

type oniSystemStatus struct {
	Available bool `json:"available"`
	Installed bool `json:"installed"`
	// Held says Ryoku recorded a Ryoku entry for this browser, at any packaged
	// version. That is the question a removal asks: only a recorded entry is one the
	// revert takes back, and an entry the browser offers from an older bundle is
	// still Ryoku's.
	Held bool `json:"held"`
	// Foreign names the policy file that holds a Ryoku entry Ryoku never wrote. The
	// revert leaves it byte for byte, so a password changes nothing: only the
	// administrator can remove it, and the app says so instead of offering a button.
	Foreign string `json:"foreign,omitempty"`
}

// oniSystem reports or does the root half for one system Gecko browser.
func (e Env) oniSystem(verb, id string) (oniSystemStatus, error) {
	var result oniSystemStatus
	if !validOniArgs(verb, id) {
		return result, errors.New(oniUsage)
	}
	e = e.Defaults()
	e.Home, e.ConfigHome, e.DataHome = "", "", ""
	e.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	e.Record = OniRecord
	b, _ := ByID(id)
	b.ThemePolicy = false
	if e.signedXPI = e.OniPackage(); e.signedXPI == "" && verb == "install" {
		return result, nil
	}
	roots := e.geckoRoots(b)
	if len(roots) == 0 {
		// The browser can be gone with the record still noting what was added to it.
		// That note is the only proof there is something to clear, so the read says
		// it holds one and the removal reaches the root half to drop it.
		result.Held = len(e.oniRecorded(id)) > 0
		if verb == "remove" && result.Held {
			if err := e.trustedPath(e.Sys(e.Record), false, true); err != nil {
				return oniSystemStatus{}, err
			}
			if err := e.RemoveSystem(b); err != nil {
				return oniSystemStatus{}, err
			}
			result.Held = len(e.oniRecorded(id)) > 0
		}
		return result, nil
	}
	if e.signedXPI != "" {
		if plan := e.Plan(b); plan.Method != MethodPolicy || len(plan.Roots) == 0 {
			return result, nil
		}
	}
	for _, root := range roots {
		if err := e.trustedPath(filepath.Join(root, "application.ini"), false, false); err != nil {
			return result, err
		}
	}
	installed, held, foreign, err := e.oniSeen(b, id)
	if err != nil {
		return oniSystemStatus{}, err
	}
	result = oniSystemStatus{Available: true, Installed: installed, Held: held, Foreign: foreign}
	if verb == "status" || result.Installed && verb == "install" {
		return result, nil
	}
	if err := e.trustedPath(e.Sys(e.Record), false, true); err != nil {
		return oniSystemStatus{}, err
	}
	if verb == "remove" {
		// Ryoni can be gone with its package while its root-owned policy stays.
		// The revert works from the record, so it runs whatever the package does;
		// it still only touches the paths that record notes.
		if result.Held {
			if err := e.RemoveSystem(b); err != nil {
				return oniSystemStatus{}, err
			}
			if installed, held, foreign, err = e.oniSeen(b, id); err != nil {
				return oniSystemStatus{}, err
			}
		}
		return oniSystemStatus{Available: true, Installed: installed, Held: held, Foreign: foreign}, nil
	}
	if err := e.InstallSystem(b); err != nil {
		return oniSystemStatus{}, err
	}
	result.Installed = true
	return result, nil
}

// oniSeen reads what the policy files and the record hold for b: installed when
// every policy target names this packaged add-on, held when Ryoku recorded one, at
// any version, and foreign with the path of a file that keeps a Ryoku entry Ryoku
// never wrote.
func (e Env) oniSeen(b Browser, id string) (installed, held bool, foreign string, err error) {
	targets := e.PolicyTargets(b)
	notes := e.oniRecorded(id)
	held = len(notes) > 0
	installed = len(targets) > 0 && e.signedXPI != ""
	for _, path := range targets {
		if err = e.trustedPath(path, false, true); err != nil {
			return
		}
		body, rerr := os.ReadFile(path)
		if rerr != nil && !os.IsNotExist(rerr) {
			return false, false, "", rerr
		}
		var entry string
		if entry, err = oniPolicyEntry(body); err != nil {
			return false, false, "", err
		}
		if entry != "" && !notes[filepath.Clean(path)] && foreign == "" {
			foreign = path
		}
		installed = installed && entry == e.xpiURL()
	}
	return installed, held, foreign, nil
}

// oniRecorded lists the policy paths the root record notes for one browser, by the
// path it wrote. An entry found in a file outside that list is the administrator's,
// and the revert leaves it as it is.
func (e Env) oniRecorded(id string) map[string]bool {
	out := map[string]bool{}
	rec, err := readRecord(e.Sys(e.Record))
	if err != nil {
		return out
	}
	for _, ent := range rec.Entries {
		if ent.Browser == id {
			out[filepath.Clean(ent.Path)] = true
		}
	}
	return out
}

// oniPolicyEntry is the install_url of the Ryoku entry an admin left, or "" when
// the browser holds none. Anything else about that id is the admin's business.
func oniPolicyEntry(body []byte) (string, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return "", nil
	}
	var doc struct {
		Policies struct {
			Extensions map[string]map[string]any `json:"ExtensionSettings"`
		} `json:"policies"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", errors.New("could not read the browser's existing policy")
	}
	entries := doc.Policies.Extensions
	if entry, present := entries[FirefoxExtID]; present {
		url, _ := entry["install_url"].(string)
		name := strings.TrimPrefix(url, "file://"+oniPackages+"/")
		if len(entry) == 2 && entry["installation_mode"] == "normal_installed" &&
			(url == retiredPaletteXPI || oniPackageName.MatchString(name)) {
			return url, nil
		}
		return "", errors.New("the administrator already manages the Ryoku extension in this browser")
	}
	if entries["*"]["installation_mode"] == "blocked" {
		return "", errors.New("the administrator blocks new extensions in this browser")
	}
	return "", nil
}

// OniZenPolicyUpgrade migrates the desktop's old palette-only policy entry to
// the packaged Oni add-on. It adds nothing to a browser that never had it.
func OniZenPolicyUpgrade(current []byte, xpi string) []byte {
	if entry, err := oniPolicyEntry(current); err == nil && entry == retiredPaletteXPI && xpi != "" {
		return policyOverlay("file://"+xpi, false)
	}
	return nil
}

func OnSystemBrowser(args []string, out io.Writer, privileged bool) error {
	return oniSystemBrowser(Env{}.Defaults(), args, out, privileged)
}

// oniAnswersAlone is the verb the person's half settles with a read, so it never
// opens a password prompt: an install the browser already carries, or a removal
// with no Ryoku entry of ours to take back.
func oniAnswersAlone(verb string, status oniSystemStatus) bool {
	return verb == "install" && status.Installed || verb == "remove" && !status.Held
}

// The person's half never writes a system file: an install or a removal goes
// through the polkit action, while a status read answers on its own.
func oniSystemBrowser(e Env, args []string, out io.Writer, privileged bool) error {
	if len(args) != 2 || (privileged && os.Geteuid() != 0) || !validOniArgs(args[0], args[1]) {
		return errors.New(oniUsage)
	}
	verb, id := args[0], args[1]
	if !privileged && verb != "status" {
		status, err := e.oniSystem("status", id)
		if err != nil {
			return err
		}
		if oniAnswersAlone(verb, status) {
			return json.NewEncoder(out).Encode(status)
		}
		cmd := oniEscalate(verb, id)
		cmd.Stdout, cmd.Stderr = out, os.Stderr
		return cmd.Run()
	}
	status, err := e.oniSystem(verb, id)
	if err != nil {
		return err
	}
	if verb == "install" && !status.Installed {
		return errors.New("no system browser or bundled signed Ryoku extension was found")
	}
	return json.NewEncoder(out).Encode(status)
}
