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

// The community analyser keeps recording when Umbriel's socket is gone.
// This watcher runs it and stops it once that socket no longer answers.
const audioFeedWatchName = "audio-feed-watch.py"

const audioFeedWatch = `import signal, socket, subprocess, sys, time

script = sys.argv[1]
path = sys.argv[sys.argv.index("--socket") + 1]
stopping = False

def stop(*_):
    global stopping
    stopping = True

signal.signal(signal.SIGTERM, stop)
signal.signal(signal.SIGINT, stop)
child = subprocess.Popen([sys.executable, script, "--socket", path])

def answering():
    sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    try:
        sock.settimeout(0.2)
        sock.connect(path)
        return True
    except OSError:
        return False
    finally:
        sock.close()

while not stopping and child.poll() is None and answering():
    time.sleep(0.5)
if child.poll() is None:
    child.terminate()
child.wait()
`

func audioFeedWanted(store map[string]any, installed bool) bool {
	border, _ := storeGet(store, effectKeyPrefix+"border")
	return installed && border == "audio"
}

func audioFeedStorePath() string {
	return filepath.Join(filepath.Dir(umbrielConfigDir()), "ryoku", "desktop.json")
}

func syncAudioFeed(store map[string]any) error {
	st, err := os.Stat(audioFeedPath(userEffectsDir()))
	want := audioFeedWanted(store, err == nil && st.Mode().IsRegular()) && alive(socketPath())
	return audioFeedControl(want)
}

// audioFeedPids lists the feed the provider started. The watcher is that
// process. An analyser left from an earlier version is listed only when no
// watcher is running, so stopping the feed still ends it.
func audioFeedPids() []int {
	entries, _ := os.ReadDir("/proc")
	watch, script := audioFeedWatchPath(userEffectsDir()), audioFeedPath(userEffectsDir())
	var watchers, analysers []int
	for _, d := range entries {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		if audioFeedProcess(pid, watch) {
			watchers = append(watchers, pid)
		} else if audioFeedProcess(pid, script) {
			analysers = append(analysers, pid)
		}
	}
	if len(watchers) > 0 {
		return watchers
	}
	return analysers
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
		stopAudioFeeds()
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
		if audioFeedOnSocket(running, socketPath()) {
			return nil
		}
		// A feed left from an earlier Umbriel still records playback, and it
		// talks to a socket that is gone, so the border stays still.
		if err := audioFeedControl(false); err != nil {
			return err
		}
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
	socket := socketPath()
	if socket == "" || !alive(socket) {
		return fmt.Errorf("the audio feed needs a running Umbriel")
	}
	if err := writeAudioFeedWatch(); err != nil {
		return err
	}
	// The runtime folder is the user's own; the shared temp folder is not.
	log, err := os.OpenFile(filepath.Join(runtime, "ryoku-umbriel-audio-feed.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	// Its own session, so it outlives the provider call that started it.
	// The watcher ends the analyser when that Umbriel socket stops answering.
	cmd := exec.Command(python, audioFeedWatchPath(userEffectsDir()), audioFeedPath(userEffectsDir()), "--socket", socket)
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

func stopAudioFeeds() {
	kill := func() {
		for _, pid := range audioFeedPids() {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
		// The watcher owns the analyser. An analyser whose watcher already
		// exited is stopped here as well.
		for _, pid := range audioAnalyserPids() {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
	kill()
	for range 40 {
		if len(audioFeedPids()) == 0 && len(audioAnalyserPids()) == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	kill()
}

func audioAnalyserPids() []int {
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

func writeAudioFeedWatch() error {
	path := audioFeedWatchPath(userEffectsDir())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(audioFeedWatch), 0o644)
}

func audioFeedRunning() bool {
	return len(audioFeedPids()) > 0
}

// Only reuse a watched feed; an analyser left by an older provider will not
// stop when the compositor exits, even if it uses this socket.
func audioFeedOnSocket(pids []int, socket string) bool {
	return socket != "" && len(pids) == 1 &&
		audioFeedProcess(pids[0], audioFeedWatchPath(userEffectsDir())) && audioFeedSocket(pids[0]) == socket
}

func audioFeedSocket(pid int) string {
	cmd, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return ""
	}
	args := strings.Split(strings.TrimRight(string(cmd), "\x00"), "\x00")
	for i, arg := range args {
		if arg == "--socket" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func audioFeedPath(dir string) string { return filepath.Join(dir, "audio-feed", audioFeedName) }

func audioFeedWatchPath(dir string) string {
	return filepath.Join(dir, "audio-feed", audioFeedWatchName)
}
