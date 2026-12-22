package agentdesktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	wm "ryoku-wm"
)

// A picture of a terminal is a poor witness: OCR missed the sudo prompt in 26
// of 72 of them. The terminal itself knows. A program that asks for a password
// turns echo off and keeps line input on, in every language.

const (
	typingOpen    = "open"    // what is typed shows, or a shell or editor draws it
	typingSecret  = "secret"  // something waits for a password
	typingUnknown = "unknown" // ssh, tmux and the like: what waits is out of sight
)

// These read keys raw and draw them, so no echo says nothing about them. File
// and process managers stay out: one letter deletes or kills there.
var (
	rawShells = []string{"bash", "zsh", "fish", "sh", "dash", "ksh", "nu", "elvish", "python", "python3", "ipython"}
	rawTools  = []string{"vim", "vi", "nvim", "nano", "micro", "hx", "helix", "emacs", "less", "man", "sqlite3"}
	takesFile = []string{"--rcfile", "--init-file", "--init-command", "-C"}
)

type process struct {
	pid, parent, group, tty, front int
	name                           string
}

func processes() []process {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	var all []process
	for _, path := range stats {
		body, _ := os.ReadFile(path)
		open, shut := bytes.IndexByte(body, '('), bytes.LastIndexByte(body, ')')
		if open < 0 || shut < open {
			continue
		}
		f := strings.Fields(string(body[shut+1:]))
		if len(f) < 6 {
			continue
		}
		n, err := atoiAll(f[1], f[2], f[4], f[5])
		if err != nil {
			continue
		}
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(path)))
		all = append(all, process{pid: pid, parent: n[0], group: n[1], tty: n[2], front: n[3], name: string(body[open+1 : shut])})
	}
	return all
}

// typingInto says what typed text would reach in the terminals a window's
// process holds, or "" when it holds none. One process can hold many tabs and
// windows, and which one has the keyboard is not known: the worst one counts.
func typingInto(pid int) string {
	if pid <= 0 {
		return ""
	}
	all := processes()
	return worstTyping(family(pid, all), all, 0)
}

// family is a process and its children of the same program: an Electron app
// and nvim hold their terminals in a child of their own.
func family(pid int, all []process) []int {
	exe, _ := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	pids := []int{pid}
	for i := 0; i < len(pids); i++ {
		for _, p := range all {
			if p.parent != pids[i] || exe == "" {
				continue
			}
			if own, _ := os.Readlink(fmt.Sprintf("/proc/%d/exe", p.pid)); own == exe {
				pids = append(pids, p.pid)
			}
		}
	}
	return pids
}

func worstTyping(pids []int, all []process, depth int) string {
	worst := ""
	for _, pid := range pids {
		ttys, err := terminalsOf(pid)
		if err != nil {
			return typingUnknown
		}
		for _, tty := range ttys {
			switch state := terminalState(tty, all, depth); {
			case state == typingSecret:
				return state
			case worst != typingUnknown:
				worst = state
			}
		}
	}
	return worst
}

// terminalsOf lists the /dev/pts numbers of the terminals a process runs.
func terminalsOf(pid int) ([]int, error) {
	infos, _ := filepath.Glob(fmt.Sprintf("/proc/%d/fdinfo/*", pid))
	var ttys []int
	for _, info := range infos {
		body, _ := os.ReadFile(info)
		if _, rest, ok := strings.Cut(string(body), "tty-index:"); ok {
			if n, err := strconv.Atoi(strings.Fields(rest + " x")[0]); err == nil && !slices.Contains(ttys, n) {
				ttys = append(ttys, n)
			}
		}
	}
	// the numbers of a container are not the numbers here
	var ours, theirs unix.Stat_t
	if len(ttys) > 0 && (unix.Stat("/dev/pts", &ours) != nil || unix.Stat(fmt.Sprintf("/proc/%d/root/dev/pts", pid), &theirs) != nil || ours.Dev != theirs.Dev) {
		return nil, errors.New("terminals of another container")
	}
	return ttys, nil
}

func terminalState(tty int, all []process, depth int) string {
	fd, err := unix.Open(fmt.Sprintf("/dev/pts/%d", tty), unix.O_RDONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return typingUnknown
	}
	defer unix.Close(fd)
	mode, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	var stat unix.Stat_t
	if err != nil || unix.Fstat(fd, &stat) != nil {
		return typingUnknown
	}
	if mode.Lflag&unix.ICANON != 0 {
		if mode.Lflag&unix.ECHO != 0 {
			return typingOpen
		}
		return typingSecret
	}
	// raw: whoever is in front reads the keys, and has to be one that shows them
	major, minor := int(unix.Major(uint64(stat.Rdev))), int(unix.Minor(uint64(stat.Rdev)))
	number, state := minor&0xff|major<<8|(minor&^0xff)<<12, typingUnknown
	for _, p := range all {
		// a helper without the terminal open reads no keys, such as the one
		// that builds fish's completions on its first start
		if p.tty != number || p.group != p.front || !hasOpen(p.pid, tty) {
			continue
		}
		if depth > 3 || !slices.Contains(rawTools, p.name) && !atPrompt(p) {
			return typingUnknown
		}
		state = typingOpen
		// an editor can have a terminal inside
		if inner := worstTyping(family(p.pid, all), all, depth+1); inner == typingSecret || inner == typingUnknown {
			return inner
		}
	}
	return state
}

func hasOpen(pid, tty int) bool {
	fds, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	if err != nil {
		return true // not ours to look into, as sudo: it counts
	}
	return slices.ContainsFunc(fds, func(fd os.DirEntry) bool {
		to, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", pid, fd.Name()))
		return to == "/dev/tty" || to == fmt.Sprintf("/dev/pts/%d", tty)
	})
}

// atPrompt says a shell takes commands: one that runs a script can ask for anything.
func atPrompt(p process) bool {
	if !slices.Contains(rawShells, p.name) {
		return false
	}
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", p.pid))
	if err != nil {
		return false
	}
	args := strings.Split(strings.TrimRight(string(body), "\x00"), "\x00")[1:]
	if slices.Contains(args, "-c") {
		return false
	}
	if slices.Contains(args, "-i") {
		return true
	}
	for i, arg := range args {
		if !strings.HasPrefix(arg, "-") && (i == 0 || !slices.Contains(takesFile, args[i-1])) {
			return false
		}
	}
	return true
}

var errWaitsForSecret = errors.New("this terminal waits for a password, or what runs in it cannot be seen. Passwords are the owner's to type: ask them to")

// refuseSecret is asked right before keys go out: a prompt can appear after
// the last look.
func refuseSecret(ctx context.Context) error {
	pid, err := frontPid(ctx)
	if err == nil && typingInto(pid) == typingSecret {
		return errWaitsForSecret
	}
	return err
}

// frontPid is the process of the window in front; tests swap it.
var frontPid = func(ctx context.Context) (int, error) {
	state, err := wm.Open().StateContext(ctx)
	if err != nil {
		return 0, err
	}
	for _, window := range state.Windows {
		if window.FocusOrder == 0 {
			return window.Pid, nil
		}
	}
	return 0, nil
}

// leavesPrompt says a chord only gives up on a prompt: the rest types, pastes
// or answers it.
func leavesPrompt(combo string) bool {
	mods, key, err := parseCombo(combo)
	return err == nil && (len(mods) == 0 && key == "Escape" || slices.Equal(mods, []string{"ctrl"}) && key == "c")
}
