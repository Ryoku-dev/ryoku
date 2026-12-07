package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/paths"
)

// Every operation handled here is sensitive and must be approved by the caller,
// including capture: the returned image can be sent to the harness model.
func desktopVisualHandles(args []string) bool {
	return len(args) > 0 && (args[0] == "screenshot" || args[0] == "type" || args[0] == "key" || args[0] == "move" || args[0] == "click" || args[0] == "scroll")
}

const desktopVisualImageLimit = 12 << 20

const desktopVisualFileLimit = 8

var desktopVisualCaptures struct {
	sync.Mutex
	dir   string
	paths []string
}

// CleanupCaptures removes the private screenshot directory. It must run after
// request dispatch has stopped and waits for any in-flight capture first.
func CleanupCaptures() error {
	desktopVisualCaptures.Lock()
	defer desktopVisualCaptures.Unlock()
	if desktopVisualCaptures.dir == "" {
		return nil
	}
	if err := os.RemoveAll(desktopVisualCaptures.dir); err != nil {
		return err
	}
	desktopVisualCaptures.dir = ""
	desktopVisualCaptures.paths = nil
	return nil
}

// captureDir prepares the runtime captures directory on first use. Whatever
// an earlier daemon left there after a crash is screen contents nobody can
// account for, so it is removed rather than kept.
func captureDir() (string, error) {
	if desktopVisualCaptures.dir != "" {
		return desktopVisualCaptures.dir, nil
	}
	dir, err := paths.Captures()
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("clear private screenshot directory: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", fmt.Errorf("create private screenshot directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", fmt.Errorf("create private screenshot directory: %w", err)
	}
	desktopVisualCaptures.dir = dir
	return dir, nil
}

// desktopVisualAction captures the entire visible desktop or sends keyboard
// input to the currently focused surface. It does not select or focus a window.
func desktopVisualAction(ctx context.Context, args []string) (any, error) {
	if !desktopVisualHandles(args) {
		return nil, invalid("unknown visual desktop operation")
	}
	var cmd *exec.Cmd
	timeout := 12 * time.Second
	if args[0] == "type" && len(args) == 2 && len(args[1]) <= 4096 {
		timeout += time.Duration(len(args[1])) * 4 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch args[0] {
	case "screenshot":
		if len(args) != 1 {
			return nil, invalid("usage: desktop screenshot")
		}
		desktopVisualCaptures.Lock()
		defer desktopVisualCaptures.Unlock()
		cmd = exec.CommandContext(ctx, "grim", "-c", "-t", "png", "-")
	case "type":
		if len(args) != 2 || args[1] == "" {
			return nil, invalid("usage: desktop type <text>")
		}
		if len(args[1]) > 4096 || strings.IndexByte(args[1], 0) >= 0 {
			return nil, invalid("text must be at most 4096 bytes without NUL")
		}
		// The text goes on stdin so it never shows in a process list.
		cmd = exec.CommandContext(ctx, helperPath("onid-keyboard"), "type", "-")
		cmd.Stdin = strings.NewReader(args[1])
	case "key":
		if len(args) < 2 || len(args) > 6 || !desktopVisualKeysym(args[1]) {
			return nil, invalid("usage: desktop key <keysym> [ctrl|alt|shift|logo ...]")
		}
		seen := make(map[string]bool)
		for _, mod := range args[2:] {
			if (mod != "ctrl" && mod != "alt" && mod != "shift" && mod != "logo") || seen[mod] {
				return nil, invalid(fmt.Sprintf("invalid or duplicate modifier %q", mod))
			}
			seen[mod] = true
		}
		cmd = exec.CommandContext(ctx, helperPath("onid-keyboard"), args...)
	case "move", "scroll":
		if len(args) != 3 {
			return nil, invalid(fmt.Sprintf("usage: desktop %s <%s> <%s>", args[0], map[bool]string{true: "dx", false: "dy"}[args[0] == "move"], map[bool]string{true: "dy", false: "dx"}[args[0] == "move"]))
		}
		first, err := strconv.Atoi(args[1])
		if err != nil || first < -4096 || first > 4096 {
			return nil, invalid("pointer delta must be an integer between -4096 and 4096")
		}
		second, err := strconv.Atoi(args[2])
		if err != nil || second < -4096 || second > 4096 {
			return nil, invalid("pointer delta must be an integer between -4096 and 4096")
		}
		if first == 0 && second == 0 {
			return nil, invalid("pointer deltas cannot both be zero")
		}
		cmd = exec.CommandContext(ctx, helperPath("onid-pointer"), args[0], args[1], args[2])
	case "click":
		if len(args) != 2 || (args[1] != "left" && args[1] != "middle" && args[1] != "right") {
			return nil, invalid("usage: desktop click <left|middle|right>")
		}
		cmd = exec.CommandContext(ctx, helperPath("onid-pointer"), "click", args[1])
	}
	cmd.Env = childEnv()
	var stderr limitedToolOutput
	cmd.Stderr = &stderr
	var output desktopVisualBuffer
	cmd.Stdout = &output
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if output.exceeded {
		return nil, tooLarge("desktop capture exceeded the 12 MiB limit")
	}
	if err != nil {
		fmt.Fprintf(diagnostics, "onid: tool desktop %s: %s (%v)\n", args[0], strings.TrimSpace(stderr.buf.String()), err)
		requirement := "onid-keyboard and virtual-keyboard"
		if args[0] == "screenshot" {
			requirement = "grim and wlr-screencopy"
		}
		if args[0] == "move" || args[0] == "click" || args[0] == "scroll" {
			requirement = "onid-pointer and wlr virtual-pointer"
		}
		return nil, unavailable(fmt.Sprintf("desktop %s failed; it requires %s compositor protocol support. The details are in Oni's own log.", args[0], requirement))
	}
	if args[0] != "screenshot" {
		return map[string]any{"submitted": true, "note": "Input was submitted to the compositor; delivery or application response is not verified."}, nil
	}
	config, err := png.DecodeConfig(bytes.NewReader(output.buf.Bytes()))
	if err != nil {
		return nil, fmt.Errorf("invalid screenshot: %w", err)
	}
	dir, err := captureDir()
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, "capture-*.png")
	if err != nil {
		return nil, fmt.Errorf("create private screenshot: %w", err)
	}
	path := f.Name()
	if _, err = f.Write(output.buf.Bytes()); err != nil {
		f.Close()
		os.Remove(path)
		return nil, fmt.Errorf("write screenshot: %w", err)
	}
	if err = f.Close(); err != nil {
		os.Remove(path)
		return nil, fmt.Errorf("close screenshot: %w", err)
	}
	desktopVisualCaptures.paths = append(desktopVisualCaptures.paths, path)
	if len(desktopVisualCaptures.paths) > desktopVisualFileLimit {
		old := desktopVisualCaptures.paths[0]
		if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
			os.Remove(path)
			desktopVisualCaptures.paths = desktopVisualCaptures.paths[:len(desktopVisualCaptures.paths)-1]
			return nil, fmt.Errorf("remove old screenshot: %w", err)
		}
		desktopVisualCaptures.paths = desktopVisualCaptures.paths[1:]
	}
	return map[string]any{"media_type": "image/png", "path": path, "width": config.Width, "height": config.Height, "scope": "entire visible desktop", "notice": "This image contains screen contents and may be sent to the harness model. The harness must be able to read this host path; a sandbox may not have access. Only the eight newest captures are kept and they are removed on graceful daemon shutdown."}, nil
}

func desktopVisualKeysym(s string) bool {
	if len(s) == 1 && s[0] >= 32 && s[0] <= 126 {
		return true
	}
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

type desktopVisualBuffer struct {
	buf      bytes.Buffer
	exceeded bool
}

func (b *desktopVisualBuffer) Write(p []byte) (int, error) {
	if len(p) > desktopVisualImageLimit-b.buf.Len() {
		b.exceeded = true
		return 0, errors.New("desktop capture exceeds limit")
	}
	return b.buf.Write(p)
}
