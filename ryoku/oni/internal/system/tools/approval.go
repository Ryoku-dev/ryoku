package tools

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"ryoku/oni/wire"
)

// Authorizer stands between a tool and the person at the desktop. Full access,
// per-class rules and remembered grants are its business, not this package's.
type Authorizer interface {
	// Authorize blocks until the user decided. A nil error means go ahead.
	Authorize(ctx context.Context, ask Ask) error
}

// Ask describes one operation that needs the user's yes.
type Ask struct {
	Class     string // apps, browser, exec, input, screenshot
	Title     string // one plain sentence: what Oni is about to do
	Subject   string // the exact command line or target, shell-quoted
	Detail    []string
	Risk      string // high when the program's name looks risky; a hint, not a verdict
	Key       string // stable hash of class and exact arguments, for session grants
	Requester wire.Requester
}

// Risk levels an Ask carries.
const (
	RiskNormal = "normal"
	RiskHigh   = "high"
)

// authorize asks before anything runs. Without an authorizer nobody can say
// yes, so the operation is refused.
func authorize(ctx context.Context, authorizer Authorizer, ask Ask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if authorizer == nil {
		return wire.NewError(wire.CodeUnavailable, "Oni cannot ask for approval right now, so it did not do this. Open Oni and try again.")
	}
	err := authorizer.Authorize(ctx, ask)
	if err == nil {
		return ctx.Err()
	}
	if ctx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		return ctx.Err()
	}
	if wire.CodeOf(err) != "" {
		return err
	}
	return wire.NewError(wire.CodeDenied, "The approval was not given: "+err.Error())
}

// approvalFor returns the question an operation must ask first, or false
// when it runs without asking. Unknown desktop operations ask, so a new
// operation can never slip through unapproved. shielded says the caller runs
// in a shield, which an approved program leaves.
func approvalFor(argv []string, cwd string, shielded bool) (Ask, bool) {
	if len(argv) < 2 {
		return Ask{}, false
	}
	ask := Ask{Risk: RiskNormal, Detail: []string{}, Subject: quote(append([]string{"ryoni", "tool"}, argv...))}
	switch argv[0] {
	case "exec":
		ask.Class = wire.ClassExec
		ask.Title = "Oni wants to run a program."
		ask.Subject = quote(argv[1:])
		dir := cwd
		if dir == "" {
			dir, _ = os.Getwd()
		}
		if shielded {
			ask.Detail = append(ask.Detail, "It runs outside the Shield, as you, in "+escapeControl(dir)+".")
		} else {
			ask.Detail = append(ask.Detail, "It runs as you, in "+escapeControl(dir)+".")
		}
		if reason := execRisk(argv[1], argv[2:], cwd); reason != "" {
			ask.Risk = RiskHigh
			ask.Detail = append(ask.Detail, "Looks risky: "+reason)
		}
		// A relative program or path names a different file in another
		// directory, so a grant for one directory must not cover the next.
		parts := []string{cwd}
		// A program the user can change is bound by its contents, so a grant
		// for ./build.sh stops matching once someone rewrites it.
		if path, sum, ok := userProgram(argv[1], cwd); ok {
			parts = append(parts, path, sum)
		}
		ask.Key = approvalKey(ask.Class, append(parts, argv...))
		return ask, true
	case "apps":
		switch argv[1] {
		case "open":
			ask.Class, ask.Title = wire.ClassApps, "Oni wants to open an app."
		case "close":
			ask.Class, ask.Title = wire.ClassApps, "Oni wants to close an app."
			ask.Detail = append(ask.Detail, "The app is asked to quit and may lose work that is not saved.")
		default:
			return Ask{}, false
		}
	case "browser":
		if argv[1] != "open" {
			return Ask{}, false
		}
		ask.Class, ask.Title = wire.ClassBrowser, "Oni wants to open a web page."
	case "desktop":
		if argv[1] == "tree" {
			// Accessible names of labels, rows, cells and tabs are the text on
			// screen, so reading a tree is reading the window. One answer
			// covers every window of that application, whatever the path.
			app := "an app"
			if len(argv) > 3 {
				app = argv[3]
			}
			ask.Class = wire.ClassScreenshot
			ask.Title = "Oni wants to read what is on screen in " + escapeControl(app) + "."
			ask.Detail = append(ask.Detail, "The text may be sent to the model.")
			ask.Key = approvalKey(ask.Class, []string{"desktop tree", app})
			return ask, true
		}
		if !desktopActionMutates(argv[1:]) {
			return Ask{}, false
		}
		ask.Class = wire.ClassInput
		switch argv[1] {
		case "screenshot":
			ask.Class, ask.Title = wire.ClassScreenshot, "Oni wants to take a picture of the whole screen."
			ask.Detail = append(ask.Detail, "The picture may be sent to the model.")
		case "type":
			ask.Title = "Oni wants to type text."
			ask.Detail = append(ask.Detail, "The text goes to the window that has focus.")
		case "key":
			ask.Title = "Oni wants to press a key."
			ask.Detail = append(ask.Detail, "The key goes to the window that has focus.")
		case "move":
			ask.Title = "Oni wants to move the pointer."
		case "click":
			ask.Title = "Oni wants to click."
			ask.Detail = append(ask.Detail, "The click lands wherever the pointer is.")
		case "scroll":
			ask.Title = "Oni wants to scroll."
		case "action":
			ask.Title = "Oni wants to use a control in an app."
		case "text":
			ask.Title = "Oni wants to replace the text in a field of an app."
		default:
			ask.Title = "Oni wants to control the desktop."
		}
	default:
		return Ask{}, false
	}
	ask.Key = approvalKey(ask.Class, argv)
	return ask, true
}

// approvalKey length-prefixes every part so that no two different argument
// lists can hash the same.
func approvalKey(class string, parts []string) string {
	h := sha256.New()
	var n [8]byte
	for _, part := range append([]string{class}, parts...) {
		binary.BigEndian.PutUint64(n[:], uint64(len(part)))
		h.Write(n[:])
		h.Write([]byte(part))
	}
	return hex.EncodeToString(h.Sum(nil))
}

var (
	riskShells = set("sh", "bash", "dash", "zsh", "fish", "ksh", "mksh", "oksh", "csh", "tcsh", "yash", "busybox", "nu", "xonsh", "elvish")
	// Interpreters and the short option letters that take a script inline.
	riskInterpreters = map[string]string{"perl": "eE", "ruby": "e", "node": "ep", "nodejs": "ep", "lua": "e", "luajit": "e", "php": "r"}
	riskPrivileged   = set("sudo", "pkexec", "doas", "su", "run0", "runuser", "sg", "newgrp")
	riskDestructive  = set("rm", "dd", "shred", "wipefs", "mkswap", "fdisk", "sfdisk", "cfdisk", "parted", "sgdisk", "gdisk", "blkdiscard", "cryptsetup")
	riskPackages     = set("pacman", "yay", "paru", "pikaur", "trizen", "makepkg", "apt", "apt-get", "aptitude", "dpkg", "dnf", "dnf5", "yum", "rpm", "zypper", "xbps-install", "xbps-remove", "xbps-reconfigure", "apk", "emerge", "nix", "nix-env", "flatpak", "snap", "pip", "pip3", "pipx", "uv", "npm", "npx", "pnpm", "yarn", "bun", "gem", "cargo", "brew")
	// Programs that run the rest of their argument list as another program.
	riskWrappers = set("env", "nohup", "setsid", "nice", "ionice", "stdbuf", "timeout", "time", "xargs", "chrt", "taskset", "flock", "unshare", "nsenter", "systemd-run", "script", "watch", "exec", "command", "builtin", "bwrap", "firejail", "strace", "ltrace", "gdb")
	// Programs whose path arguments are written to.
	riskWriters = set("cp", "mv", "install", "ln", "rsync", "tee", "touch", "mkdir", "rmdir", "unlink", "chmod", "chown", "chgrp", "truncate", "sed", "patch", "tar", "unzip", "mktemp")
)

// execRisk returns why running program with args looks risky, or "" when
// nothing about its name says so. It is a hint read from program names: a
// program it does not know gets no label, so "normal" promises nothing. A
// shell always looks risky, which is also what covers downloads piped into
// a shell: without a shell there is no pipe.
func execRisk(program string, args []string, cwd string) string {
	name := filepath.Base(program)
	switch {
	case riskShells[name]:
		return "it starts a shell, which can run anything."
	case riskPrivileged[name]:
		return "it runs a program with more privileges than yours."
	case riskDestructive[name] || strings.HasPrefix(name, "mkfs"):
		return "it can delete files or erase a disk."
	case riskPackages[name]:
		return "it can install, remove or change software."
	case inlineScript(name, args):
		return "it runs a script given inline."
	case riskWrappers[name]:
		for i, arg := range args {
			if strings.HasPrefix(arg, "-") || strings.Contains(arg, "=") {
				continue
			}
			if reason := execRisk(arg, args[i+1:], cwd); reason != "" {
				return reason
			}
		}
	case riskWriters[name]:
		if writesOutsideHome(name, args, cwd) {
			return "it writes outside your home folder."
		}
	}
	return ""
}

// inlineScript reports an interpreter told to run code from its arguments.
// Only options before the script path count; later ones belong to the script.
func inlineScript(name string, args []string) bool {
	letters, ok := riskInterpreters[name]
	if !ok && strings.HasPrefix(name, "python") {
		letters, ok = "c", true
	}
	if !ok {
		return false
	}
	for _, arg := range args {
		if arg == "--" || !strings.HasPrefix(arg, "-") {
			return false
		}
		if arg == "--eval" || arg == "--print" || arg == "--command" {
			return true
		}
		if strings.HasPrefix(arg, "--") {
			continue
		}
		if strings.ContainsAny(arg[1:], letters) {
			return true
		}
	}
	return false
}

func writesOutsideHome(name string, args []string, cwd string) bool {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return true
	}
	home = filepath.Clean(home)
	var targets []string
	switch name {
	case "cp", "mv", "install", "ln", "rsync":
		// Only the destination is written; sources are read.
		var operands []string
		for i, arg := range args {
			switch {
			case arg == "-t" || arg == "--target-directory":
				if i+1 < len(args) {
					return outside(home, cwd, args[i+1])
				}
			case strings.HasPrefix(arg, "--target-directory="):
				return outside(home, cwd, strings.TrimPrefix(arg, "--target-directory="))
			case strings.HasPrefix(arg, "-"):
			default:
				operands = append(operands, arg)
			}
		}
		if len(operands) > 0 {
			targets = operands[len(operands)-1:]
		}
	case "sed":
		// Only an in-place edit writes, and then only to the files after the
		// script, which is the first operand unless -e or -f gave it.
		inPlace, scripted, skip := false, false, false
		var operands []string
		for _, arg := range args {
			switch {
			case skip:
				skip = false
			case arg == "-e" || arg == "-f" || arg == "--expression" || arg == "--file":
				scripted, skip = true, true
			case strings.HasPrefix(arg, "--expression=") || strings.HasPrefix(arg, "--file="):
				scripted = true
			case arg == "--in-place" || strings.HasPrefix(arg, "--in-place="):
				inPlace = true
			case strings.HasPrefix(arg, "--"):
			case strings.HasPrefix(arg, "-") && len(arg) > 1:
				inPlace = inPlace || strings.Contains(arg, "i")
				if last := arg[len(arg)-1]; last == 'e' || last == 'f' {
					scripted, skip = true, true
				}
			default:
				operands = append(operands, arg)
			}
		}
		if !inPlace {
			return false
		}
		if !scripted && len(operands) > 0 {
			operands = operands[1:]
		}
		targets = operands
	case "tar", "unzip":
		// They write into the working directory or the one named by -C/-d.
		targets = []string{"."}
		for i, arg := range args {
			if (arg == "-C" || arg == "--directory" || arg == "-d") && i+1 < len(args) {
				targets = []string{args[i+1]}
			}
		}
	default:
		for _, arg := range args {
			if !strings.HasPrefix(arg, "-") {
				targets = append(targets, arg)
			}
		}
	}
	for _, target := range targets {
		if outside(home, cwd, target) {
			return true
		}
	}
	return false
}

// outside reports whether path, read from cwd, leaves home. A relative path
// with no known working directory is treated as outside.
func outside(home, cwd, path string) bool {
	if !filepath.IsAbs(path) {
		if cwd == "" {
			return true
		}
		path = filepath.Join(cwd, path)
	}
	path = filepath.Clean(path)
	return path != home && !strings.HasPrefix(path, home+string(filepath.Separator))
}

// quote writes argv as a shell would read it back. Control characters are
// escaped so that an argument cannot fake extra lines in an approval.
func quote(argv []string) string {
	words := make([]string, len(argv))
	for i, arg := range argv {
		words[i] = quoteWord(arg)
	}
	return strings.Join(words, " ")
}

func quoteWord(s string) string {
	if s == "" {
		return "''"
	}
	plain, control := true, false
	for _, r := range s {
		if controlRune(r) {
			control = true
		}
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_@%+=:,./-", r)) {
			plain = false
		}
	}
	if plain {
		return s
	}
	if !control {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	var b strings.Builder
	b.WriteString("$'")
	for _, r := range s {
		if r == '\\' || r == '\'' {
			b.WriteByte('\\')
		}
		writeEscaped(&b, r)
	}
	b.WriteByte('\'')
	return b.String()
}

// escapeControl spells out control characters so that text from the caller
// cannot break a title into extra lines.
func escapeControl(s string) string {
	var b strings.Builder
	for _, r := range s {
		writeEscaped(&b, r)
	}
	return b.String()
}

func controlRune(r rune) bool {
	return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == '\u2028' || r == '\u2029'
}

func writeEscaped(b *strings.Builder, r rune) {
	switch {
	case r == '\n':
		b.WriteString(`\n`)
	case r == '\t':
		b.WriteString(`\t`)
	case r == '\r':
		b.WriteString(`\r`)
	case r < 0x20 || r == 0x7f:
		b.WriteString(`\x`)
		b.WriteString(hex.EncodeToString([]byte{byte(r)}))
	case controlRune(r):
		b.WriteString(`\u`)
		b.WriteString(hex.EncodeToString([]byte{byte(r >> 8), byte(r)}))
	default:
		b.WriteRune(r)
	}
}

// userProgram resolves program the way the child will and, when the user can
// change that file (it is writable, its directory is, or it sits in home or
// the workspace), returns its absolute path and the SHA-256 of its contents.
// Programs in system directories are not bound to their bytes.
func userProgram(program, cwd string) (path, sum string, ok bool) {
	switch {
	case !strings.Contains(program, "/"):
		found, err := exec.LookPath(program)
		if err != nil {
			return "", "", false
		}
		path = found
	case filepath.IsAbs(program):
		path = program
	case cwd != "":
		path = filepath.Join(cwd, program)
	default:
		abs, err := filepath.Abs(program)
		if err != nil {
			return "", "", false
		}
		path = abs
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", "", false
	}
	const wOK = 2 // W_OK
	home, _ := os.UserHomeDir()
	inside := func(dir string) bool {
		return filepath.IsAbs(dir) && !outside(filepath.Clean(dir), "", path)
	}
	if syscall.Access(path, wOK) != nil && syscall.Access(filepath.Dir(path), wOK) != nil && !inside(home) && !inside(cwd) {
		return "", "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", "", false
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", "", false
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", "", false
	}
	return path, hex.EncodeToString(h.Sum(nil)), true
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
