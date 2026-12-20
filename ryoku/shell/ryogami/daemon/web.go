package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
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

const (
	webDaemon             = "ryogami-web"
	webPausedLoadTimeout  = 5 * time.Second
	webPausedPropertyHold = 300 * time.Millisecond
)

type webSlot struct {
	output  string
	weID    string
	itemDir string
	url     string
	fit     string
	viewKey string
	viewCmd string
	viewGen int64
	props   string
	mute    bool
	volume  int
	live    bool
}

type webOutputWriter struct {
	mu     sync.Mutex
	buf    []byte
	log    *os.File
	onLine func(string)
}

func (w *webOutputWriter) emitLocked(line string) {
	if w.log != nil {
		_, _ = io.WriteString(w.log, line+"\n")
	}
	if line != "" && w.onLine != nil {
		w.onLine(line)
	}
}

func (w *webOutputWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSuffix(string(w.buf[:i]), "\r")
		w.buf = w.buf[i+1:]
		w.emitLocked(line)
	}
	return len(p), nil
}

func (w *webOutputWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		line := strings.TrimSuffix(string(w.buf), "\r")
		w.buf = nil
		w.emitLocked(line)
	}
}

type webHelper struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	out       chan string
	closeOnce sync.Once
	logFile   *os.File
	outWriter *webOutputWriter
	loading   map[string]bool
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
	helper      *webHelper
	slots       map[string]*webSlot
	viewSeq     int64
	deaths      int
	deathAt     time.Time
	paused      bool
	loadSeq     uint64
	pauseTimer  *time.Timer
	onViewLive  func(output, weID string, live bool)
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

// outputLaunchInfo carries GDK's logical monitor rect from the compositor
// state (Output.Width and Height are already logical), the physical/logical
// scale for the page's devicePixelRatio instead of GTK's rounded integer scale,
// and the EDID model for exact monitor selection.
func outputLaunchInfo(name string) (x, y, width, height int, scale float64, model string) {
	for _, o := range outputs.list() {
		if o.Name != name {
			continue
		}
		scale = o.Scale
		if scale <= 0 {
			scale = 1
		}
		return o.X, o.Y, o.Width, o.Height, scale, o.Model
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
// The view generation lets the helper tag READY and LOST messages so late
// messages from a replaced view cannot change its successor.
func (m *webManager) viewCommand(output, root, entry, fit string, viewGen int64, muted bool, volume int) (cmd, key string) {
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
	key = strings.Join(fields, "\t")
	muteFlag := "0"
	if muted {
		muteFlag = "1"
	}
	fields = append(fields, muteFlag, strconv.Itoa(clampVolume(volume)), strconv.FormatInt(viewGen, 10))
	cmd = strings.Join(fields, "\t")
	return cmd, key
}

func propsCommand(output, propsJSON string) string {
	return "P" + output + "\t" + propsJSON
}

func audioCommand(output string, muted bool, volume int) string {
	muteFlag := "0"
	if muted {
		muteFlag = "1"
	}
	return "S" + cleanField(output) + "\t" + muteFlag + "\t" + strconv.Itoa(clampVolume(volume))
}

func webOutputAudio(output string, mute map[string]bool, volume map[string]int, def wallAudio) (bool, int) {
	muted := def.mute
	if v, ok := mute[output]; ok {
		muted = v
	} else if v, ok := mute["*"]; ok {
		muted = v
	}
	vol := def.volume
	if v, ok := volume[output]; ok {
		vol = clampVolume(v)
	} else if v, ok := volume["*"]; ok {
		vol = clampVolume(v)
	}
	return muted, vol
}

func (m *webManager) spawnHelperLocked() *webHelper {
	cmd := exec.Command(m.bin)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	logPath := m.logPath()
	var logFile *os.File
	if logPath != "" {
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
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
	h := &webHelper{cmd: cmd, stdin: stdin, logFile: logFile}
	writer := &webOutputWriter{log: logFile}
	writer.onLine = func(line string) { m.handleHelperLine(h, line) }
	h.outWriter = writer
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		fmt.Fprintf(os.Stderr, "ryogami: launch %s: %v\n", webDaemon, err)
		return nil
	}
	h.startWriter()
	go m.watch(h)
	return h
}

func (m *webManager) signalHelperLocked(h *webHelper, sig syscall.Signal) {
	if h != nil && h.cmd != nil && h.cmd.Process != nil {
		_ = syscall.Kill(-h.cmd.Process.Pid, sig)
	}
}

func (m *webManager) stopPauseTimerLocked() {
	m.loadSeq++
	if m.pauseTimer != nil {
		m.pauseTimer.Stop()
		m.pauseTimer = nil
	}
}

func (m *webManager) armPausedLoadLocked(h *webHelper, outputs []string) {
	if !m.paused || h == nil {
		return
	}
	if h.loading == nil {
		h.loading = map[string]bool{}
	}
	added := false
	for _, output := range outputs {
		if output != "" {
			h.loading[output] = true
			added = true
		}
	}
	if !added {
		return
	}
	m.stopPauseTimerLocked()
	seq := m.loadSeq
	m.pauseTimer = time.AfterFunc(webPausedLoadTimeout, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.loadSeq != seq || !m.paused || m.helper != h || len(h.loading) == 0 {
			return
		}
		m.pauseTimer = nil
		h.loading = nil
		m.signalHelperLocked(h, syscall.SIGSTOP)
	})
	m.signalHelperLocked(h, syscall.SIGCONT)
}

// armPausedUpdateLocked briefly resumes a stopped helper so property or audio
// edits reach the loaded document before it freezes again.
func (m *webManager) armPausedUpdateLocked(h *webHelper) {
	if !m.paused || h == nil {
		return
	}
	if len(h.loading) > 0 {
		m.signalHelperLocked(h, syscall.SIGCONT)
		return
	}
	m.stopPauseTimerLocked()
	seq := m.loadSeq
	m.pauseTimer = time.AfterFunc(webPausedPropertyHold, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.loadSeq != seq || !m.paused || m.helper != h || len(h.loading) > 0 {
			return
		}
		m.pauseTimer = nil
		m.signalHelperLocked(h, syscall.SIGSTOP)
	})
	m.signalHelperLocked(h, syscall.SIGCONT)
}

func (m *webManager) finishPausedLoadLocked(h *webHelper) {
	if h == nil || !m.paused || h.loading == nil || len(h.loading) > 0 {
		return
	}
	h.loading = nil
	m.stopPauseTimerLocked()
	m.signalHelperLocked(h, syscall.SIGSTOP)
}

func helperViewState(line, prefix string) (output string, viewGen int64, ok bool) {
	fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(line, prefix)))
	if len(fields) != 2 {
		return "", 0, false
	}
	viewGen, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return "", 0, false
	}
	return fields[0], viewGen, true
}

func (m *webManager) handleHelperLine(h *webHelper, line string) {
	switch {
	case strings.HasPrefix(line, "READY "):
		if output, viewGen, ok := helperViewState(line, "READY "); ok {
			m.markViewState(h, output, viewGen, true)
		}
	case strings.HasPrefix(line, "LOST "):
		if output, viewGen, ok := helperViewState(line, "LOST "); ok {
			m.markViewState(h, output, viewGen, false)
		}
	}
}

func (m *webManager) markViewState(h *webHelper, output string, viewGen int64, live bool) {
	if output == "" {
		return
	}
	m.mu.Lock()
	if m.helper != h {
		m.mu.Unlock()
		return
	}
	slot := m.slots[output]
	if slot == nil || slot.viewGen != viewGen {
		m.mu.Unlock()
		return
	}
	slot.live = live
	if h.loading != nil {
		delete(h.loading, output)
		m.finishPausedLoadLocked(h)
	}
	weID := slot.weID
	callback := m.onViewLive
	m.mu.Unlock()
	if callback != nil {
		callback(output, weID, live)
	}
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

func (m *webManager) startHelperLocked() error {
	if len(m.slots) == 0 {
		return nil
	}
	h := m.spawnHelperLocked()
	if h == nil {
		return fmt.Errorf("%s could not start", webDaemon)
	}
	m.helper = h
	if m.paused {
		m.signalHelperLocked(h, syscall.SIGCONT)
	}
	if !m.sendAllSlotsLocked(h) {
		m.helper = nil
		m.killHelperLocked(h)
		m.stopAudioLocked()
		return fmt.Errorf("%s stopped accepting commands", webDaemon)
	}
	m.ensureAudioLocked()
	if m.paused {
		m.armPausedLoadLocked(h, m.sortedSlotOutputsLocked())
	}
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

func (m *webManager) restartHelperLocked() error {
	if h := m.helper; h != nil {
		m.helper = nil
		m.killHelperLocked(h)
	}
	m.stopAudioLocked()
	m.stopPauseTimerLocked()
	var lost []struct{ output, weID string }
	for _, output := range m.sortedSlotOutputsLocked() {
		slot := m.slots[output]
		if !slot.live {
			continue
		}
		slot.live = false
		lost = append(lost, struct{ output, weID string }{output, slot.weID})
	}
	for _, item := range lost {
		if m.onViewLive != nil {
			m.onViewLive(item.output, item.weID, false)
		}
	}
	return m.startHelperLocked()
}

func (m *webManager) watch(h *webHelper) {
	err := h.cmd.Wait()
	if h.outWriter != nil {
		h.outWriter.flush()
	}
	if h.logFile != nil {
		_ = h.logFile.Close()
	}
	m.mu.Lock()
	tracked := m.helper == h
	var lost []struct{ output, weID string }
	if tracked {
		m.helper = nil
		m.stopAudioLocked()
		m.stopPauseTimerLocked()
		h.loading = nil
		for output, slot := range m.slots {
			slot.live = false
			lost = append(lost, struct{ output, weID string }{output, slot.weID})
		}
	}
	m.mu.Unlock()
	h.closeInput()
	if !tracked {
		return
	}
	for _, item := range lost {
		if m.onViewLive != nil {
			m.onViewLive(item.output, item.weID, false)
		}
	}
	fmt.Fprintf(os.Stderr, "ryogami: %s exited unexpectedly: %v\n", webDaemon, err)
	m.respawn()
}

func (m *webManager) respawn() {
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
	if m.helper != nil || len(m.slots) == 0 {
		return
	}
	if err := m.startHelperLocked(); err != nil {
		fmt.Fprintf(os.Stderr, "ryogami: respawn %s: %v\n", webDaemon, err)
	}
}

// Show starts or updates web wallpaper views for the addressed outputs. All
// outputs share one helper process. It returns the resolved outputs and whether
// any view was created or replaced, so the caller can publish a still without
// resetting live views on property-only updates.
func (m *webManager) Show(weID, itemDir, entry string, outputs []string, propsJSON, fit string) ([]string, bool, error) {
	return m.show(weID, itemDir, entry, outputs, propsJSON, fit, nil, nil)
}

// ShowWithAudio is Show with the requested per-output mute and volume maps.
func (m *webManager) ShowWithAudio(weID, itemDir, entry string, outputs []string, propsJSON, fit string, mute map[string]bool, volume map[string]int) ([]string, bool, error) {
	return m.show(weID, itemDir, entry, outputs, propsJSON, fit, mute, volume)
}

func (m *webManager) show(weID, itemDir, entry string, outputs []string, propsJSON, fit string, mute map[string]bool, volume map[string]int) ([]string, bool, error) {
	targets := m.targets(outputs)
	if len(targets) == 0 {
		return nil, false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.TrimSpace(propsJSON) == "" {
		propsJSON = `{"properties":{},"general":{}}`
	}
	m.deaths = 0
	m.deathAt = time.Time{}
	def := wallAudioDefaults()

	type slotChange struct {
		output       string
		viewChanged  bool
		propsChanged bool
		audioChanged bool
	}
	var changes []slotChange
	viewChanged := false
	for _, output := range targets {
		if output == "" {
			continue
		}
		muted, vol := webOutputAudio(output, mute, volume, def)
		_, viewKey := m.viewCommand(output, itemDir, entry, fit, 0, muted, vol)
		old := m.slots[output]
		live := false
		viewCmd := ""
		var viewGen int64
		if old != nil && old.viewKey == viewKey {
			live = old.live
			viewCmd = old.viewCmd
			viewGen = old.viewGen
		} else {
			m.viewSeq++
			viewGen = m.viewSeq
			viewCmd, _ = m.viewCommand(output, itemDir, entry, fit, viewGen, muted, vol)
		}
		slot := &webSlot{
			output:  output,
			weID:    weID,
			itemDir: itemDir,
			url:     entry,
			fit:     fit,
			viewKey: viewKey,
			viewCmd: viewCmd,
			viewGen: viewGen,
			props:   propsJSON,
			mute:    muted,
			volume:  vol,
			live:    live,
		}
		m.slots[output] = slot
		if old != nil && old.viewKey == viewKey {
			propsChanged := old.weID != weID || old.itemDir != itemDir || old.props != propsJSON
			audioChanged := old.mute != muted || old.volume != vol
			if audioChanged {
				slot.viewCmd, _ = m.viewCommand(output, itemDir, entry, fit, viewGen, muted, vol)
			}
			if propsChanged || audioChanged {
				changes = append(changes, slotChange{output: output, propsChanged: propsChanged, audioChanged: audioChanged})
			}
			continue
		}
		viewChanged = true
		changes = append(changes, slotChange{output: output, viewChanged: true, propsChanged: true})
	}

	if len(m.slots) == 0 {
		return targets, false, nil
	}
	if m.helper == nil {
		return targets, viewChanged, m.startHelperLocked()
	}
	if m.paused {
		var loading []string
		needUpdate := false
		for _, change := range changes {
			if change.viewChanged {
				loading = append(loading, change.output)
			} else if change.propsChanged || change.audioChanged {
				needUpdate = true
			}
		}
		if len(loading) > 0 {
			m.armPausedLoadLocked(m.helper, loading)
		} else if needUpdate {
			m.armPausedUpdateLocked(m.helper)
		}
	}
	for _, change := range changes {
		slot := m.slots[change.output]
		if change.viewChanged {
			if !m.helper.enqueue(slot.viewCmd, true) {
				return targets, viewChanged, m.restartHelperLocked()
			}
		}
		if change.propsChanged {
			if !m.helper.enqueue(propsCommand(change.output, slot.props), true) {
				return targets, viewChanged, m.restartHelperLocked()
			}
		}
		if change.audioChanged {
			if !m.helper.enqueue(audioCommand(change.output, slot.mute, slot.volume), true) {
				return targets, viewChanged, m.restartHelperLocked()
			}
		}
	}
	m.ensureAudioLocked()
	return targets, viewChanged, nil
}

// SetAudio updates the audio settings of live web slots addressed by outputs
// (empty or "*" means all) without recreating their views.
func (m *webManager) SetAudio(mute *bool, volume *int, outputs []string) {
	if mute == nil && volume == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.slots) == 0 {
		return
	}
	all := len(outputs) == 0 || contains(outputs, "*")
	var changed []string
	for _, output := range m.sortedSlotOutputsLocked() {
		if !all && !contains(outputs, output) {
			continue
		}
		slot := m.slots[output]
		muted, vol := slot.mute, slot.volume
		if mute != nil {
			muted = *mute
		}
		if volume != nil {
			vol = clampVolume(*volume)
		}
		if muted == slot.mute && vol == slot.volume {
			continue
		}
		slot.mute, slot.volume = muted, vol
		slot.viewCmd, _ = m.viewCommand(slot.output, slot.itemDir, slot.url, slot.fit, slot.viewGen, muted, vol)
		changed = append(changed, output)
	}
	if len(changed) == 0 || m.helper == nil {
		return
	}
	if m.paused {
		m.armPausedUpdateLocked(m.helper)
	}
	for _, output := range changed {
		slot := m.slots[output]
		if !m.helper.enqueue(audioCommand(output, slot.mute, slot.volume), true) {
			if err := m.restartHelperLocked(); err != nil {
				fmt.Fprintf(os.Stderr, "ryogami: restart %s: %v\n", webDaemon, err)
			}
			return
		}
	}
}

func (m *webManager) outputLive(output string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	slot := m.slots[output]
	return slot != nil && slot.live
}

// StopOutputs tears down web views on the named outputs (empty or "*" means all).
func (m *webManager) StopOutputs(want []string) {
	all := len(want) == 0 || contains(want, "*")
	m.mu.Lock()
	if all {
		m.slots = map[string]*webSlot{}
		h := m.helper
		m.helper = nil
		m.stopAudioLocked()
		m.stopPauseTimerLocked()
		if h != nil {
			h.loading = nil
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
	if len(removed) == 0 {
		m.mu.Unlock()
		return
	}
	if len(m.slots) == 0 {
		h := m.helper
		m.helper = nil
		m.stopAudioLocked()
		m.stopPauseTimerLocked()
		if h != nil {
			h.loading = nil
			m.killHelperLocked(h)
		}
		m.mu.Unlock()
		return
	}
	if m.helper == nil {
		// A respawn may already be waiting for the surviving slots; it will start
		// the helper with the reduced slot set.
		m.mu.Unlock()
		return
	}
	for _, output := range removed {
		if m.helper.loading != nil {
			delete(m.helper.loading, output)
		}
		if !m.helper.enqueue("R"+output, true) {
			if err := m.restartHelperLocked(); err != nil {
				fmt.Fprintf(os.Stderr, "ryogami: restart %s: %v\n", webDaemon, err)
			}
			m.mu.Unlock()
			return
		}
	}
	m.finishPausedLoadLocked(m.helper)
	if m.paused {
		m.armPausedUpdateLocked(m.helper)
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
	m.slots = map[string]*webSlot{}
	h := m.helper
	m.helper = nil
	m.stopAudioLocked()
	m.stopPauseTimerLocked()
	if h != nil {
		h.loading = nil
		m.killHelperLocked(h)
	}
	m.mu.Unlock()
	m.reapOrphans()
}

// Pause halts the helper process group in place, matching the video player. A
// view selected while paused briefly resumes only until it reports ready, then
// stops again so the chosen wallpaper is visible while still using no CPU.
func (m *webManager) Pause(paused bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paused == paused {
		return
	}
	m.paused = paused
	m.stopPauseTimerLocked()
	if m.helper != nil && m.helper.loading != nil {
		m.helper.loading = nil
	}
	if paused {
		m.signalHelperLocked(m.helper, syscall.SIGSTOP)
		m.stopAudioLocked()
		return
	}
	m.signalHelperLocked(m.helper, syscall.SIGCONT)
	if m.helper != nil && len(m.slots) > 0 {
		m.ensureAudioLocked()
	}
}

// Playing reports whether a web host is running.
func (m *webManager) Playing() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.helper != nil && len(m.slots) > 0
}

func (d *daemon) setWebViewLive(output, weID string, live bool) {
	if d.surface == nil || output == "" || weID == "" {
		return
	}
	if d.showing(output) != "we:"+weID {
		return
	}
	d.surface.setWebLive([]string{output}, live)
}
