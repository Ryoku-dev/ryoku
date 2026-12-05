package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type machineContext struct {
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

// Resolve through the existing wm seam; its instance distinguishes a live
// session from a merely configured provider.
func detectCompositor(parent context.Context) (string, string) {
	ctx, cancel := context.WithTimeout(parent, 200*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ryoku", "wm", "caps")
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

func machineIdentity(osRelease, ryokuRelease, kernel string, getenv func(string) string) machineContext {
	m := machineContext{Architecture: runtime.GOARCH, Kernel: strings.TrimSpace(kernel), SessionType: getenv("XDG_SESSION_TYPE"), Desktop: getenv("XDG_CURRENT_DESKTOP")}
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

func localContext(ctx context.Context, text string) (contextResult, error) {
	if err := ctx.Err(); err != nil {
		return contextResult{}, err
	}
	machine := machineIdentity(identityFile("/etc/os-release"), identityFile("/etc/ryoku-release"), identityFile("/proc/sys/kernel/osrelease"), os.Getenv)
	machine.Compositor, machine.CompositorStatus = detectCompositor(ctx)
	hits, err := searchKnowledge(text)
	knowledgeStatus := "available"
	if err != nil {
		knowledgeStatus = "unavailable"
		hits = []knowledgeHit{}
	}
	if err := ctx.Err(); err != nil {
		return contextResult{}, err
	}
	return contextResult{
		ClassificationStatus: "not_requested",
		KnowledgeStatus:      knowledgeStatus,
		Machine:              machine,
		Knowledge:            hits,
		Guidance: []string{
			"Desktop is the session's advertised XDG_CURRENT_DESKTOP, not proof of the active compositor. Use ryoku wm status for the detected provider and ryoku wm caps for its capabilities.",
			"Use ryoku-oni tool apps inspect to discover an application's companion commands, and exec to use supported CLIs or ryoku wm caps/state/act for windows and workspaces. Continue until the requested outcome is verified; launching alone is not completion.",
			"For apps without a usable CLI, desktop list/tree/action/text use accessibility, and desktop screenshot/type/key/move/click/scroll offer visual and input fallback. Screen captures may be sent to the harness model. Screenshot and input require approval unless full access is on; focus the target and verify the result.",
			"Use ryoku --help and ryoku wm to discover Ryoku commands. Use ryoku doctor for diagnostics; do not assume a particular init system or package manager.",
		},
	}, nil
}
