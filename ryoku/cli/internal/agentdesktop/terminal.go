package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// kitty draws its own text, so the accessibility tree has nothing in it. Its
// remote control can read and type, but anything that reaches the socket can,
// so it is an opt-in: terminals writes ryoku-agent.conf, which the shipped
// kitty.conf includes. The socket is a file in the 0700 runtime directory and
// socket-only refuses requests sent through the terminal itself, such as
// escape codes from an SSH session. kitty reads it when a window opens.
const terminalsConf = `# Written by ` + "`ryoku agent config set terminals true`" + `; false removes it.
allow_remote_control socket-only
listen_on unix:${XDG_RUNTIME_DIR}/kitty-{kitty_pid}.sock
`

func terminalsConfPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "kitty", "ryoku-agent.conf")
}

func terminalsReadable() bool {
	_, err := os.Stat(terminalsConfPath())
	return err == nil
}

func setTerminalsReadable(on bool) error {
	path := terminalsConfPath()
	if !on {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(terminalsConf), 0o644)
}

func kittySockets() []string {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "kitty-*.sock"))
	return files
}

// kittyAt runs one remote-control command against the kitty listening on sock.
func kittyAt(ctx context.Context, sock string, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "kitty", append([]string{"@", "--to", "unix:" + sock}, args...)...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.Output()
	if failure, ok := err.(*exec.ExitError); ok && len(failure.Stderr) > 0 {
		err = fmt.Errorf("kitty: %s", strings.TrimSpace(string(failure.Stderr)))
	}
	return string(out), err
}

type terminalWindow struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Focused bool   `json:"focused"`
	Program string `json:"program,omitempty"`
}

func listTerminals(ctx context.Context, _ []string) (string, error) {
	socks := kittySockets()
	if len(socks) == 0 {
		return "", errors.New("no kitty window is listening. Turn on `ryoku agent config set terminals true` (Settings › Voice and agents › Computer use › More options), then open a new kitty window")
	}
	list := []terminalWindow{}
	for _, sock := range socks {
		out, err := kittyAt(ctx, sock, "", "ls")
		if err != nil {
			continue // a socket left by a kitty that has quit
		}
		var osWindows []struct {
			Tabs []struct {
				Windows []struct {
					ID                  int    `json:"id"`
					Title               string `json:"title"`
					IsFocused           bool   `json:"is_focused"`
					ForegroundProcesses []struct {
						Cmdline []string `json:"cmdline"`
					} `json:"foreground_processes"`
				} `json:"windows"`
			} `json:"tabs"`
		}
		if json.Unmarshal([]byte(out), &osWindows) != nil {
			continue
		}
		pid := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(sock), "kitty-"), ".sock")
		for _, osw := range osWindows {
			for _, tab := range osw.Tabs {
				for _, w := range tab.Windows {
					t := terminalWindow{ID: fmt.Sprintf("%s-%d", pid, w.ID), Title: w.Title, Focused: w.IsFocused}
					if procs := w.ForegroundProcesses; len(procs) > 0 && len(procs[len(procs)-1].Cmdline) > 0 {
						t.Program = filepath.Base(procs[len(procs)-1].Cmdline[0])
					}
					list = append(list, t)
				}
			}
		}
	}
	body, err := json.Marshal(list)
	return string(body), err
}

// terminalTarget turns "<kitty pid>-<window id>" into its socket and match.
func terminalTarget(id string) (string, string, error) {
	pid, window, ok := strings.Cut(id, "-")
	sock := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "kitty-"+pid+".sock")
	if _, err := os.Stat(sock); !ok || err != nil {
		return "", "", fmt.Errorf("no kitty window %q: take an id from terminal.list", id)
	}
	return sock, "id:" + window, nil
}

func readTerminal(ctx context.Context, args []string) (string, error) {
	sock, match, err := terminalTarget(args[0])
	if err != nil {
		return "", err
	}
	out, err := kittyAt(ctx, sock, "", "get-text", "--match", match, "--extent", "screen")
	return strings.TrimRight(out, "\n "), err
}

func typeInTerminal(ctx context.Context, args []string) (string, error) {
	sock, match, err := terminalTarget(args[0])
	if err != nil {
		return "", err
	}
	if err := inputStopped(); err != nil {
		return "", err
	}
	pid, _, _ := strings.Cut(args[0], "-")
	if n, err := strconv.Atoi(pid); err != nil || slices.Contains([]string{typingSecret, typingUnknown}, typingInto(n)) {
		return "", errWaitsForSecret
	}
	// arguments carry no control characters, so Enter is its own choice
	text := args[1]
	if args[2] == "enter" {
		text += "\r"
	}
	_, err = kittyAt(ctx, sock, text, "send-text", "--match", match, "--stdin")
	return "typed", err
}
