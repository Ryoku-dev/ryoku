package knowledge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ryoku/oni/internal/system/tools"
)

// Machine is the observed identity of this machine and session.
type Machine struct {
	OSName           string `json:"os_name,omitempty"`
	OSID             string `json:"os_id,omitempty"`
	OSVersion        string `json:"os_version,omitempty"`
	RyokuRelease     string `json:"ryoku_release,omitempty"`
	RyokuName        string `json:"ryoku_name,omitempty"`
	RyokuChannel     string `json:"ryoku_channel,omitempty"`
	Kernel           string `json:"kernel,omitempty"`
	Architecture     string `json:"architecture"`
	SessionType      string `json:"session_type,omitempty"`
	Desktop          string `json:"desktop,omitempty"`
	Compositor       string `json:"compositor,omitempty"`
	CompositorStatus string `json:"compositor_status"`
}

// Result is the local context Oni hands a harness before it answers: what the
// machine is, what the shipped wiki says about the request, and guidance.
type Result struct {
	ClassificationStatus string   `json:"classification_status"`
	KnowledgeStatus      string   `json:"knowledge_status"`
	Machine              Machine  `json:"machine"`
	Knowledge            []Hit    `json:"knowledge"`
	Guidance             []string `json:"guidance"`
}

// The compositor probe prints a short JSON object; anything longer is not caps.
const probeLimit = 256 << 10

type limitedBuffer struct {
	bytes.Buffer
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > probeLimit-b.Len() {
		b.overflow = true
		return 0, errors.New("output limit exceeded")
	}
	return b.Buffer.Write(p)
}

// Resolve through the existing wm seam; its instance distinguishes a live
// session from a merely configured provider.
func detectCompositor(parent context.Context) (string, string) {
	ctx, cancel := context.WithTimeout(parent, 200*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ryoku", "wm", "caps")
	cmd.Env = tools.CleanEnv(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 100 * time.Millisecond
	var output limitedBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", "timeout"
		}
		return "", "unavailable"
	}
	var caps struct {
		Name     string `json:"name"`
		Instance string `json:"instance"`
	}
	if output.overflow || json.Unmarshal(output.Bytes(), &caps) != nil || caps.Name == "" || caps.Instance == "" {
		return "", "unavailable"
	}
	return caps.Name, "live"
}

// These are public system identity files, not the user's files or environment.
func identityFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(b) > 16384 {
		return ""
	}
	return string(b)
}

func machineIdentity(osRelease, ryokuRelease, kernel string, getenv func(string) string) Machine {
	m := Machine{Architecture: runtime.GOARCH, Kernel: strings.TrimSpace(kernel), SessionType: getenv("XDG_SESSION_TYPE"), Desktop: getenv("XDG_CURRENT_DESKTOP")}
	s := bufio.NewScanner(strings.NewReader(osRelease))
	for s.Scan() {
		key, value, ok := strings.Cut(s.Text(), "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(value, "\"") {
			unquoted, err := strconv.Unquote(value)
			if err != nil {
				continue
			}
			value = unquoted
		} else {
			value = strings.Trim(value, "'")
		}
		switch key {
		case "PRETTY_NAME":
			m.OSName = value
		case "ID":
			m.OSID = value
		case "VERSION_ID":
			m.OSVersion = value
		}
	}
	// The release marker is key/value text; do not expose arbitrary fields.
	s = bufio.NewScanner(strings.NewReader(ryokuRelease))
	for s.Scan() {
		key, value, ok := strings.Cut(s.Text(), "=")
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), "\"'")
		switch strings.TrimSpace(key) {
		case "RELEASE":
			m.RyokuRelease = value
		case "NAME":
			m.RyokuName = value
		case "CHANNEL":
			m.RyokuChannel = value
		}
	}
	return m
}

// Local gathers the machine identity and the shipped wiki passages relevant to
// text. It reads only public identity files, the session's desktop variables
// and the shipped wiki, never the user's files.
func Local(ctx context.Context, text string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	machine := machineIdentity(identityFile("/etc/os-release"), identityFile("/etc/ryoku-release"), identityFile("/proc/sys/kernel/osrelease"), os.Getenv)
	machine.Compositor, machine.CompositorStatus = detectCompositor(ctx)
	hits, err := searchKnowledge(text)
	knowledgeStatus := "available"
	if err != nil {
		knowledgeStatus = "unavailable"
		hits = []Hit{}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return Result{
		ClassificationStatus: "not_requested",
		KnowledgeStatus:      knowledgeStatus,
		Machine:              machine,
		Knowledge:            hits,
		Guidance: []string{
			"Desktop is the session's advertised XDG_CURRENT_DESKTOP, not proof of the active compositor. Use ryoku wm status for the detected provider and ryoku wm caps for its capabilities.",
			"Use ryoni tool apps inspect to discover an application's companion commands, and exec to use supported CLIs or ryoku wm caps/state/act for windows and workspaces. Continue until the requested outcome is verified; launching alone is not completion.",
			"For an HTTP(S) URL, ryoni tool browser open <url> uses the user's default browser; don't search for a browser or guess its ID. Use --browser only when a specific browser is requested. To open the default browser without a URL, query it with ryoni tool exec xdg-mime query default x-scheme-handler/https, then use ryoni tool apps open <desktop-id>; if no default is returned, ask rather than guessing. For page interaction, use an available browser tool only in an authorized session, or identify the browser with ryoni tool desktop list and inspect it with desktop tree. Use accessible actions or text, then focused keyboard, pointer and screenshot fallback if needed. Opening a URL alone does not verify the page; observe the result. Do not enable remote debugging or change browser settings without permission.",
			"For apps without a usable CLI, ryoni tool desktop list and desktop tree <app-index> <app-name> [path] use accessibility. Use desktop action <app-index> <app-name> <path> <role> <name> <action-name> or desktop text <app-index> <app-name> <path> <role> <name> <text>. Desktop screenshot/type/key/move/click/scroll offer visual and input fallback. Screen captures and accessibility trees may be sent to the harness model. Reading a tree, screenshots and input require approval unless full access is on; focus the target and verify the result.",
			"Use ryoku --help and ryoku wm to discover Ryoku commands. Use ryoku doctor for diagnostics; do not assume a particular init system or package manager.",
		},
	}, nil
}
