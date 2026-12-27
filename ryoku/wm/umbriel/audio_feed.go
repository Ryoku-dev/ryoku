package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The Audio border draws a spectrum something else has to publish. This runs
// the community analyser for it, only while that border is selected. The
// provider starts and stops it itself, so it works the same under systemd and
// runit.
const audioFeedName = "audio-analyzer.py"

func audioFeedWanted(store map[string]any, installed bool) bool {
	border, _ := storeGet(store, effectKeyPrefix+"border")
	return installed && border == "audio"
}

func audioFeedStorePath() string {
	return filepath.Join(filepath.Dir(umbrielConfigDir()), "ryoku", "desktop.json")
}

func syncAudioFeed(store map[string]any) error {
	if !alive(socketPath()) {
		return nil
	}
	st, err := os.Stat(audioFeedPath(userEffectsDir()))
	return audioFeedControl(audioFeedWanted(store, err == nil && st.Mode().IsRegular()))
}

// audioFeedPids lists the analysers running from the user's effects folder.
func audioFeedPids() []int {
	entries, _ := os.ReadDir("/proc")
	want := audioFeedPath(userEffectsDir())
	var pids []int
	for _, d := range entries {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		if audioFeedProcess(pid, want) {
			pids = append(pids, pid)
		}
	}
	return pids
}

// audioFeedProcess reports the analyser the provider starts: Python running
// that script. An editor or a pager opened on the same file is a different
// program, and stopping the feed must leave it alone.
func audioFeedProcess(pid int, want string) bool {
	proc := filepath.Join("/proc", strconv.Itoa(pid))
	exe, err := os.Readlink(filepath.Join(proc, "exe"))
	if err != nil || !strings.HasPrefix(filepath.Base(exe), "python") {
		return false
	}
	cmd, err := os.ReadFile(filepath.Join(proc, "cmdline"))
	if err != nil {
		return false
	}
	args := strings.Split(strings.TrimRight(string(cmd), "\x00"), "\x00")
	for _, arg := range args[1:] {
		if arg == "-c" || arg == "-m" {
			return false
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		return arg == want
	}
	return false
}

func audioFeedControl(start bool) error {
	running := audioFeedPids()
	if !start {
		for _, pid := range running {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
		// Earlier versions ran the feed as a systemd user service.
		if cfg, err := os.UserConfigDir(); err == nil {
			unit := filepath.Join(cfg, "systemd/user", "ryoku-umbriel-audio-feed.service")
			if _, err := os.Stat(unit); err == nil {
				_ = exec.Command("systemctl", "--user", "disable", "--now", "ryoku-umbriel-audio-feed.service").Run()
				_ = os.Remove(unit)
			}
		}
		return nil
	}
	if len(running) > 0 {
		return nil
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		return fmt.Errorf("the audio feed needs Python 3.11 or newer")
	}
	if _, err := exec.LookPath("pw-record"); err != nil {
		return fmt.Errorf("the audio feed needs PipeWire's pw-record")
	}
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return fmt.Errorf("the audio feed needs XDG_RUNTIME_DIR")
	}
	// The runtime folder is the user's own; the shared temp folder is not.
	log, err := os.OpenFile(filepath.Join(runtime, "ryoku-umbriel-audio-feed.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	// Its own session, so it outlives the provider call that started it; it
	// ends with the compositor's PipeWire stream or when the border changes.
	cmd := exec.Command(python, audioFeedPath(userEffectsDir()))
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start audio feed: %w", err)
	}
	// An analyser that cannot run, for a missing module say, exits at once.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return fmt.Errorf("the audio feed stopped right after starting (%v); see %s", err, log.Name())
	case <-time.After(500 * time.Millisecond):
		return nil
	}
}

func audioFeedRunning() bool {
	return len(audioFeedPids()) > 0
}

func audioFeedPath(dir string) string { return filepath.Join(dir, "audio-feed", audioFeedName) }
