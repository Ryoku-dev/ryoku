package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const webDaemon = "ryogami-web"

type webSlot struct {
	output  string
	weID    string
	itemDir string
	url     string
	fit     string
	viewKey string
	viewCmd string
	props   string
}

type webHelper struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	out       chan string
	closeOnce sync.Once
	gen       int64
}

func (h *webHelper) startWriter() {
	h.out = make(chan string, 64)
	go func() {
		defer h.stdin.Close()
		for line := range h.out {
			if _, err := io.WriteString(h.stdin, line+"\n"); err != nil {
				return
			}
		}
	}()
}

func (h *webHelper) enqueue(line string, wait bool) bool {
	if h.out == nil {
		return false
	}
	if wait {
		timer := time.NewTimer(500 * time.Millisecond)
		defer timer.Stop()
		select {
		case h.out <- line:
			return true
		case <-timer.C:
			return false
		}
	}
	select {
	case h.out <- line:
		return true
	default:
		return false
	}
}

func (h *webHelper) closeInput() {
	h.closeOnce.Do(func() {
		if h.out != nil {
			close(h.out)
		} else if h.stdin != nil {
			_ = h.stdin.Close()
		}
	})
}

// webManager drives one ryogami-web WebKitGTK host for all outputs. The helper
// shares a single WebKitWebContext and WebKitNetworkProcess between outputs;
// each output still gets its own WebKitWebView/WebKitWebProcess and layer shell
// window inside that host.
type webManager struct {
	mu          sync.Mutex
	gen         int64
	helper      *webHelper
	slots       map[string]*webSlot
	deaths      int
	deathAt     time.Time
	paused      bool
	bin         string
	log         *os.File
	audioCancel context.CancelFunc
	reap        bool
}

func newWebManager() *webManager {
	return &webManager{
		slots: map[string]*webSlot{},
		bin:   webBinary(),
		reap:  true,
	}
}

func webBinary() string {
	if p := os.Getenv("RYOGAMI_WEB_BIN"); p != "" {
		return p
	}
	if p, err := exec.LookPath(webDaemon); err == nil {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), webDaemon); fileExists(p) {
			return p
		}
	}
	return webDaemon
}

func (w *webManager) logPath() string {
	return managedLogPath("web")
}

// outputLaunchInfo converts the compositor's physical output rect into GDK's
// logical monitor rect, carries the physical/logical scale so the page's
// devicePixelRatio can match the output instead of GTK's rounded integer scale,
// and carries the EDID model for exact monitor selection.
func outputLaunchInfo(name string) (x, y, width, height int, scale float64, model string) {
	for _, o := range outputs.list() {
		if o.Name != name {
			continue
		}
		scale = o.Scale
		if scale <= 0 {
			scale = 1
		}
		w := int(math.Round(float64(o.Width) / scale))
		h := int(math.Round(float64(o.Height) / scale))
		if w <= 0 || h <= 0 {
			w, h = o.Width, o.Height
		}
		return o.X, o.Y, w, h, scale, o.Model
	}
	return -1, -1, -1, -1, 0, ""
}

// webEntry validates a web project's entry file and returns its canonical
// project root and entry path relative to that root. The helper serves the
// project from a root-limited custom URI scheme rather than file://, so the
// page cannot read files outside the project directory.
func webEntry(itemDir, file string) (root, entry string, err error) {
	joined, ok := safeItemJoin(itemDir, file)
	if !ok || !fileExists(joined) {
		return "", "", fmt.Errorf("web entry file is missing or unsafe")
	}
	root, err = wkCanonPath(itemDir)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(root, joined)
	if err != nil {
		return "", "", err
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
		return "", "", fmt.Errorf("web entry file is missing or unsafe")
	}
	return root, rel, nil
}

func (m *webManager) targets(outputs []string) []string {
	if len(outputs) == 0 || contains(outputs, "*") {
		return liveSlots()
	}
	return append([]string(nil), outputs...)
}

// cleanField keeps tab-separated stdin frames unambiguous.
func cleanField(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return s
}

// viewCommand builds the helper command that creates or replaces an output's
// WebKitWebView and layer-shell window from an item root and relative entry.
func (m *webManager) viewCommand(output, root, entry, fit string) (cmd, key string) {
	x, y, width, height, scale, model := outputLaunchInfo(output)
	fields := []string{
		"V" + cleanField(output),
		cleanField(root),
		cleanField(entry),
		cleanField(fit),
		strconv.Itoa(x),
		strconv.Itoa(y),
		strconv.Itoa(width),
		strconv.Itoa(height),
		strconv.FormatFloat(scale, 'f', -1, 64),
		cleanField(model),
	}
	cmd = strings.Join(fields, "\t")
	return cmd, cmd
}

func propsCommand(output, propsJSON string) string {
	return "P" + output + "\t" + propsJSON
}

func (m *webManager) spawnHelperLocked(gen int64) *webHelper {
	cmd := exec.Command(m.bin)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	logPath := m.logPath()
	var logFile *os.File
	if logPath != "" {
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			cmd.Stdout = f
			cmd.Stderr = f
			logFile = f
		}
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		fmt.Fprintf(os.Stderr, "ryogami: %s stdin: %v\n", webDaemon, err)
		return nil
	}
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		fmt.Fprintf(os.Stderr, "ryogami: launch %s: %v\n", webDaemon, err)
		return nil
	}
	if logFile != nil {
		_ = logFile.Close()
	}
	h := &webHelper{cmd: cmd, stdin: stdin, gen: gen}
	h.startWriter()
	if m.paused {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGSTOP)
	}
	go m.watch(h)
	return h
}

func (m *webManager) sortedSlotOutputsLocked() []string {
	outs := make([]string, 0, len(m.slots))
	for output := range m.slots {
		outs = append(outs, output)
	}
	sort.Strings(outs)
	return outs
}

func (m *webManager) sendAllSlotsLocked(h *webHelper) bool {
	for _, output := range m.sortedSlotOutputsLocked() {
		slot := m.slots[output]
		if !h.enqueue(slot.viewCmd, true) {
			return false
		}
		if slot.props != "" && !h.enqueue(propsCommand(output, slot.props), true) {
			return false
		}
	}
	return true
}

func (m *webManager) startHelperLocked(gen int64) error {
	if len(m.slots) == 0 {
		return nil
	}
	h := m.spawnHelperLocked(gen)
	if h == nil {
		return fmt.Errorf("%s could not start", webDaemon)
	}
	m.helper = h
	if !m.sendAllSlotsLocked(h) {
		m.helper = nil
		m.killHelperLocked(h)
		m.stopAudioLocked()
		return fmt.Errorf("%s stopped accepting commands", webDaemon)
	}
	m.ensureAudioLocked()
	return nil
}

func (m *webManager) killHelperLocked(h *webHelper) {
	if h == nil {
		return
	}
	h.closeInput()
	if h.cmd != nil && h.cmd.Process != nil {
		_ = syscall.Kill(-h.cmd.Process.Pid, syscall.SIGKILL)
	}
}

func (m *webManager) restartHelperLocked(gen int64) error {
	if h := m.helper; h != nil {
		m.helper = nil
		m.killHelperLocked(h)
	}
	m.stopAudioLocked()
	return m.startHelperLocked(gen)
}

func (m *webManager) watch(h *webHelper) {
	err := h.cmd.Wait()
	m.mu.Lock()
	tracked := m.helper == h
	var gen int64
	if tracked {
		gen = h.gen
		m.helper = nil
		m.stopAudioLocked()
	}
	m.mu.Unlock()
	h.closeInput()
	if !tracked {
		return
	}
	fmt.Fprintf(os.Stderr, "ryogami: %s exited unexpectedly: %v\n", webDaemon, err)
	m.respawn(gen)
}

func (m *webManager) respawn(gen int64) {
	m.mu.Lock()
	now := time.Now()
	if now.Sub(m.deathAt) > time.Minute {
		m.deaths = 0
	}
	m.deaths++
	m.deathAt = now
	n := m.deaths
	pending := len(m.slots) > 0
	m.mu.Unlock()
	if !pending {
		return
	}
	if n > 5 {
		fmt.Fprintf(os.Stderr, "ryogami: %s keeps dying; leaving the preview still\n", webDaemon)
		return
	}
	delay := time.Second << (n - 1)
	if delay > 8*time.Second {
		delay = 8 * time.Second
	}
	time.Sleep(delay)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gen != gen || m.helper != nil || len(m.slots) == 0 {
		return
	}
	if err := m.startHelperLocked(gen); err != nil {
		fmt.Fprintf(os.Stderr, "ryogami: respawn %s: %v\n", webDaemon, err)
	}
}

// Show starts or updates web wallpaper views for the addressed outputs. All
// outputs share one helper process.
func (m *webManager) Show(weID, itemDir, entry string, outputs []string, propsJSON, fit string) error {
	targets := m.targets(outputs)
	if len(targets) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.TrimSpace(propsJSON) == "" {
		propsJSON = `{"properties":{},"general":{}}`
	}
	m.gen++
	gen := m.gen
	m.deaths = 0
	m.deathAt = time.Time{}

	type slotChange struct {
		output       string
		viewChanged  bool
		propsChanged bool
	}
	var changes []slotChange
	for _, output := range targets {
		if output == "" {
			continue
		}
		viewCmd, viewKey := m.viewCommand(output, itemDir, entry, fit)
		old := m.slots[output]
		slot := &webSlot{
			output:  output,
			weID:    weID,
			itemDir: itemDir,
			url:     entry,
			fit:     fit,
			viewKey: viewKey,
			viewCmd: viewCmd,
			props:   propsJSON,
		}
		m.slots[output] = slot
		if old != nil && old.viewKey == viewKey {
			propsChanged := old.weID != weID || old.itemDir != itemDir || old.props != propsJSON
			if propsChanged {
				changes = append(changes, slotChange{output: output, propsChanged: true})
			}
			continue
		}
		changes = append(changes, slotChange{output: output, viewChanged: true, propsChanged: true})
	}

	if len(m.slots) == 0 {
		return nil
	}
	if m.helper == nil {
		return m.startHelperLocked(gen)
	}
	m.helper.gen = gen
	for _, change := range changes {
		slot := m.slots[change.output]
		if change.viewChanged {
			if !m.helper.enqueue(slot.viewCmd, true) {
				return m.restartHelperLocked(gen)
			}
		}
		if change.propsChanged {
			if !m.helper.enqueue(propsCommand(change.output, slot.props), true) {
				return m.restartHelperLocked(gen)
			}
		}
	}
	m.ensureAudioLocked()
	return nil
}

// StopOutputs tears down web views on the named outputs (empty or "*" means all).
func (m *webManager) StopOutputs(want []string) {
	all := len(want) == 0 || contains(want, "*")
	m.mu.Lock()
	m.gen++
	gen := m.gen
	if all {
		m.slots = map[string]*webSlot{}
		h := m.helper
		m.helper = nil
		m.stopAudioLocked()
		if h != nil {
			m.killHelperLocked(h)
		}
		m.mu.Unlock()
		m.reapOrphans()
		return
	}
	var removed []string
	for _, output := range want {
		if _, ok := m.slots[output]; ok {
			delete(m.slots, output)
			removed = append(removed, output)
		}
	}
	if len(m.slots) == 0 {
		h := m.helper
		m.helper = nil
		m.stopAudioLocked()
		if h != nil {
			m.killHelperLocked(h)
		}
		m.mu.Unlock()
		return
	}
	if m.helper == nil {
		m.mu.Unlock()
		return
	}
	m.helper.gen = gen
	for _, output := range removed {
		if !m.helper.enqueue("R"+output, true) {
			if err := m.restartHelperLocked(gen); err != nil {
				fmt.Fprintf(os.Stderr, "ryogami: restart %s: %v\n", webDaemon, err)
			}
			m.mu.Unlock()
			return
		}
	}
	m.ensureAudioLocked()
	m.mu.Unlock()
}

func (m *webManager) reapOrphans() {
	if !m.reap {
		return
	}
	// Reap only helpers left behind by a dead daemon. A live ryogami daemon's
	// helper (for example the user's service while tests start a test daemon)
	// has a parent named ryogami and must survive.
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 || pid == os.Getpid() {
			continue
		}
		comm, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
		if err != nil || strings.TrimSpace(string(comm)) != webDaemon {
			continue
		}
		status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		if err != nil {
			continue
		}
		ppid := 0
		for _, line := range strings.Split(string(status), "\n") {
			if strings.HasPrefix(line, "PPid:") {
				_, _ = fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "PPid:")), "%d", &ppid)
				break
			}
		}
		if ppid > 1 {
			parentComm, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", ppid))
			if strings.HasPrefix(strings.TrimSpace(string(parentComm)), "ryogami") {
				continue
			}
		}
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
}

// Stop kills the helper and any orphan from an earlier daemon instance.
func (m *webManager) Stop() {
	m.mu.Lock()
	m.gen++
	m.slots = map[string]*webSlot{}
	h := m.helper
	m.helper = nil
	m.stopAudioLocked()
	if h != nil {
		m.killHelperLocked(h)
	}
	m.mu.Unlock()
	m.reapOrphans()
}

// Pause halts the helper process group in place, matching the video player.
func (m *webManager) Pause(paused bool) {
	sig := syscall.SIGCONT
	if paused {
		sig = syscall.SIGSTOP
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paused == paused {
		return
	}
	m.paused = paused
	if m.helper != nil && m.helper.cmd != nil && m.helper.cmd.Process != nil {
		_ = syscall.Kill(-m.helper.cmd.Process.Pid, sig)
	}
}

// Playing reports whether a web host is running.
func (m *webManager) Playing() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.helper != nil && len(m.slots) > 0
}
