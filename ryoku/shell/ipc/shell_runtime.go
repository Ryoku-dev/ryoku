package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	i18n "ryoku-i18n"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const runtimeReadyTimeout = 30 * time.Second

func nextRuntimeBackoff(delay time.Duration) time.Duration {
	return capDur(delay*2, 30*time.Second)
}

type desktopRun struct {
	runtime     bool
	item        *shellItem
	ready       string
	intentional atomic.Bool
	failed      atomic.Bool
}

func (d *daemon) desktopSelection() *shellItem {
	index := d.currentShellIndex()
	if index == nil {
		return nil
	}
	item := index.item(index.Active)
	if item == nil || item.Runtime.Start == "" {
		return nil
	}
	return item
}

func runtimeEnv(item *shellItem, ready string) []string {
	env := shellItemEnvFrom(qsEnv(), item)
	filtered := env[:0]
	for _, value := range env {
		if strings.HasPrefix(value, "RYOKU_RUNTIME_MANAGED=") || strings.HasPrefix(value, "RYOKU_RUNTIME_READY_FILE=") {
			continue
		}
		filtered = append(filtered, value)
	}
	filtered = append(filtered, "RYOKU_RUNTIME_MANAGED=1")
	if ready == "" {
		return filtered
	}
	return append(filtered, "RYOKU_RUNTIME_READY_FILE="+ready)
}

func (d *daemon) installRuntime(item *shellItem, env []string) error {
	if item.Runtime.Install == "" {
		return nil
	}
	key := shellItemKey(item) + ":" + item.Runtime.Install
	d.runtimeInstallMu.Lock()
	if d.runtimeInstalled == nil {
		d.runtimeInstalled = map[string]bool{}
	}
	if d.runtimeInstalled[key] {
		d.runtimeInstallMu.Unlock()
		return nil
	}
	d.runtimeInstallMu.Unlock()
	if err := runItemScript(item.Runtime.Install, env); err != nil {
		return err
	}
	d.runtimeInstallMu.Lock()
	d.runtimeInstalled[key] = true
	d.runtimeInstallMu.Unlock()
	return nil
}

func (d *daemon) desktopCommand() (*exec.Cmd, *desktopRun, error) {
	item := d.desktopSelection()
	run := &desktopRun{item: item, runtime: item != nil}
	if item == nil {
		return d.residentShell(), run, nil
	}
	env := shellItemEnv(item)
	if item.Runtime.Check != "" {
		if err := runItemScript(item.Runtime.Check, env); err != nil {
			run.runtime = false
			return d.residentShell(), run, nil
		}
	}
	if err := d.installRuntime(item, env); err != nil {
		return nil, run, fmt.Errorf("runtime install for %s: %w", item.ID, err)
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return nil, run, fmt.Errorf("shell runtime requires XDG_RUNTIME_DIR")
	}
	file, err := os.CreateTemp(dir, "ryoku-shell-runtime-ready-")
	if err != nil {
		return nil, run, err
	}
	run.ready = file.Name()
	if err := file.Close(); err != nil {
		os.Remove(run.ready)
		return nil, run, err
	}
	cmd := exec.Command(item.Runtime.Start)
	cmd.Env = runtimeEnv(item, run.ready)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, run, nil
}

// own process group like an item runtime, so stopping the shell reaches every helper it started
func (d *daemon) residentShell() *exec.Cmd {
	cmd := exec.Command("qs", qsSelect("shell")...)
	cmd.Env = d.shellQsEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

func runtimeReady(path string, pid int) bool {
	body, err := os.ReadFile(path)
	return err == nil && strings.TrimSpace(string(body)) == strconv.Itoa(pid)
}

func (d *daemon) setRuntimeRun(run *desktopRun) {
	d.runtimeRunMu.Lock()
	d.runtimeRun = run
	runtimeIPCReadyFile.Store(run.ready)
	d.runtimeRunMu.Unlock()
}

func (d *daemon) clearRuntimeRun(run *desktopRun) {
	if run == nil {
		return
	}
	d.runtimeRunMu.Lock()
	if d.runtimeRun == run {
		d.runtimeRun = nil
		runtimeIPCReadyFile.Store("")
	}
	d.runtimeRunMu.Unlock()
}

func (d *daemon) markRuntimeRunIntentional() {
	d.runtimeRunMu.Lock()
	if d.runtimeRun != nil {
		d.runtimeRun.intentional.Store(true)
	}
	d.runtimeRunMu.Unlock()
}

func terminateDesktop(cmd *exec.Cmd, exited <-chan struct{}) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	go func() {
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}()
}

func (d *daemon) watchDesktop(cmd *exec.Cmd, run *desktopRun, exited <-chan struct{}, timeout time.Duration) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	deadline := time.Now().Add(timeout)
	ready := !run.runtime
	for {
		select {
		case <-exited:
			return
		case <-d.quit:
			run.intentional.Store(true)
			terminateDesktop(cmd, exited)
			return
		case <-tick.C:
			if !ready {
				ready = runtimeReady(run.ready, cmd.Process.Pid)
				if ready {
					go recordBootOK(exited)
				}
				if !ready && time.Now().After(deadline) {
					run.failed.Store(true)
					terminateDesktop(cmd, exited)
					return
				}
			}
		}
	}
}

func (d *daemon) restoreAfterDesktop(run *desktopRun) {
	if !run.runtime {
		return
	}
	defer os.Remove(run.ready)
	cleanupRuntimeWindows(run.ready)
	select {
	case <-d.quit:
		return
	default:
	}
	if run.intentional.Load() {
		return
	}
	d.fallbackRuntime(run.item, "shell runtime exited or failed readiness")
}

func (d *daemon) fallbackRuntime(failed *shellItem, reason string) {
	index := d.currentShellIndex()
	if index == nil || failed == nil || index.Active != failed.ID || index.Fallback == "" || index.Fallback == failed.ID {
		return
	}
	if d.settings == nil {
		return
	}
	value, _ := json.Marshal(index.Fallback)
	if err := d.settings.patch("barStyle", value); err != nil {
		fmt.Fprintf(os.Stderr, "shell runtime fallback could not persist: %v\n", err)
		return
	}
	if err := d.syncShellsNow(false); err != nil {
		fmt.Fprintf(os.Stderr, "shell runtime fallback could not sync: %v\n", err)
	}
	fmt.Fprintf(os.Stderr, "%s; restoring %s\n", reason, index.Fallback)
}

// A subshell without a runtime of its own draws inside the resident shell, so
// one that cannot start takes the whole desktop with it.
const (
	residentDeathLimit  = 3
	residentDeathUptime = 30 * time.Second
)

// deadShell counts quick deaths in a row of the resident shell, for one item.
type deadShell struct {
	id string
	n  int
	// off: its Store parts were turned off, and that is tried once
	off bool
}

// compositorAnswers is false while the compositor is gone or restarting: the
// shell dies then whatever it draws.
var compositorAnswers = func(d *daemon) bool {
	if d.wmc == nil {
		return false
	}
	_, err := d.wmc.State()
	return err == nil
}

// leaveDeadSubshell counts quick deaths of the resident shell and, on the third
// in a row, switches to Ryoku's own; on Ryoku's own it turns off the Store parts
// in use instead. A run that stayed up ends the row however
// it ended; a reload's signal and a clean exit are not deaths.
func (d *daemon) leaveDeadSubshell(dead deadShell, clean bool, uptime time.Duration) deadShell {
	index := d.currentShellIndex()
	if index == nil || index.Active != dead.id {
		dead = deadShell{}
		if index != nil {
			dead.id = index.Active
		}
	}
	if uptime >= residentDeathUptime {
		return deadShell{id: dead.id, off: dead.off}
	}
	var parts []string
	if index != nil && index.Active == index.Fallback && !dead.off {
		parts = index.storeParts()
	}
	if clean || index == nil || index.Fallback == "" || (index.Active == index.Fallback && parts == nil) || index.item(index.Active) == nil || !compositorAnswers(d) {
		return dead
	}
	if dead.n++; dead.n < residentDeathLimit {
		return dead
	}
	fmt.Fprintf(os.Stderr, "%s did not stay up\n", index.Active)
	name := index.item(index.Active).Name
	if name == "" {
		name = index.Active
	}
	// apart from this goroutine: the switch waits for the shell it supervises, and
	// the notice comes after it, as the shell that died serves notifications
	go func() {
		if parts != nil {
			gone, err := d.dropStoreParts(parts)
			if err != nil {
				fmt.Fprintln(os.Stderr, "store parts:", err)
			} else if len(gone) > 0 {
				studioNotify(i18n.Tf("The desktop kept stopping, so Ryoku turned off the parts from %s. You can choose them again in Settings.", strings.Join(gone, ", ")))
			}
			return
		}
		if reply := d.applySubshell([]string{index.Fallback}); reply != "ok" {
			fmt.Fprintln(os.Stderr, reply)
			return
		}
		studioNotify(i18n.Tf("%s could not start, so Ryoku switched back to its own desktop", name))
	}()
	if parts != nil {
		return deadShell{id: index.Active, off: true}
	}
	return deadShell{}
}

// cleanExit is an exit the daemon or the session asked for.
func cleanExit(state *os.ProcessState) bool {
	if state.Success() {
		return true
	}
	ws, ok := state.Sys().(syscall.WaitStatus)
	return ok && ws.Signaled() && (ws.Signal() == syscall.SIGTERM || ws.Signal() == syscall.SIGINT || ws.Signal() == syscall.SIGHUP)
}

func ownedRuntimeWindow(argv []string, environ, token string) bool {
	if len(argv) < 1 || token == "" {
		return false
	}
	exe := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(argv[0]), "."), "-wrapped")
	if exe != "qs" && exe != "quickshell" {
		return false
	}
	for _, value := range strings.Split(environ, "\x00") {
		if value == "RYOKU_RUNTIME_READY_FILE="+token {
			return true
		}
	}
	return false
}

func cleanupRuntimeWindows(token string) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		dir := filepath.Join("/proc", entry.Name())
		args, err := os.ReadFile(filepath.Join(dir, "cmdline"))
		if err != nil {
			continue
		}
		env, err := os.ReadFile(filepath.Join(dir, "environ"))
		if err != nil {
			continue
		}
		argv := strings.Split(strings.TrimRight(string(args), "\x00"), "\x00")
		if ownedRuntimeWindow(argv, string(env), token) {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
}

// partRuntimeMaxFailures is how many quick exits in a row stop a part runtime.
const partRuntimeMaxFailures = 5

// partRuntimeSet supervises the [runtime] of every item in use for a part that
// sets requiresRuntime. The active item's runtime is the desktop itself
// (desktopCommand); a part's runs beside the shell, in its own process group.
type partRuntimeSet struct {
	mu   sync.Mutex
	runs map[string]*partRun
}

type partRun struct {
	item shellItem
	stop chan struct{}
}

// partRuntimeItems are the prepared items in use for a part that requires
// their runtime, other than the active item, sorted by key.
func partRuntimeItems(index *shellIndex) []*shellItem {
	if index == nil {
		return nil
	}
	items := []*shellItem{}
	for i := range index.Items {
		item := &index.Items[i]
		if item.RuntimeInUse && item.Prepared && item.ID != index.Active {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return shellItemKey(items[i]) < shellItemKey(items[j]) })
	return items
}

// reconcilePartRuntimes stops the part runtimes the index no longer wants and
// starts the new ones. An item is keyed with its dir, so an update restarts it.
func (d *daemon) reconcilePartRuntimes(index *shellIndex) {
	wanted := map[string]shellItem{}
	for _, item := range partRuntimeItems(index) {
		if item.Runtime.Start != "" {
			wanted[shellItemKey(item)+"\x00"+shellItemDir(item)] = *item
		}
	}
	set := &d.partRuntimes
	set.mu.Lock()
	defer set.mu.Unlock()
	for key, run := range set.runs {
		if _, keep := wanted[key]; !keep {
			close(run.stop)
			delete(set.runs, key)
		}
	}
	if set.runs == nil {
		set.runs = map[string]*partRun{}
	}
	for key, item := range wanted {
		if set.runs[key] == nil {
			run := &partRun{item: item, stop: make(chan struct{})}
			set.runs[key] = run
			go d.superviseItemRuntime(run)
		}
	}
}

// superviseItemRuntime runs a part item's check and install once, then keeps
// its start script running until the part is deselected or the daemon quits.
// A runtime that keeps exiting quickly is given up on.
func (d *daemon) superviseItemRuntime(run *partRun) {
	item := &run.item
	env := shellItemEnv(item)
	if item.Runtime.Check != "" {
		if err := runItemScript(item.Runtime.Check, env); err != nil {
			log.Printf("ryoku-shell: runtime check for %s: %v; not started", item.ID, err)
			return
		}
	}
	if err := d.installRuntime(item, env); err != nil {
		log.Printf("ryoku-shell: runtime install for %s: %v", item.ID, err)
		return
	}
	backoff := time.Second
	failures := 0
	for {
		select {
		case <-run.stop:
			return
		case <-d.quit:
			return
		default:
		}
		started := time.Now()
		if err := d.runItemRuntimeOnce(run); err != nil {
			log.Printf("ryoku-shell: runtime for %s: %v", item.ID, err)
		}
		if time.Since(started) > 30*time.Second {
			failures, backoff = 0, time.Second
		}
		failures++
		if failures >= partRuntimeMaxFailures {
			log.Printf("ryoku-shell: runtime for %s keeps failing; stopped", item.ID)
			return
		}
		select {
		case <-run.stop:
			return
		case <-d.quit:
			return
		case <-time.After(backoff):
		}
		backoff = nextRuntimeBackoff(backoff)
	}
}

// runItemRuntimeOnce starts the runtime and waits for it to exit, ending its
// whole process group when the part is deselected or the daemon quits.
func (d *daemon) runItemRuntimeOnce(run *partRun) error {
	cmd := exec.Command(run.item.Runtime.Start)
	cmd.Env = runtimeEnv(&run.item, "")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if logFile, err := os.Create(surfaceLog("runtime-" + run.item.ID)); err == nil {
		defer logFile.Close()
		cmd.Stdout, cmd.Stderr = logFile, logFile
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() {
		select {
		case <-exited:
		case <-run.stop:
			terminateDesktop(cmd, exited)
		case <-d.quit:
			terminateDesktop(cmd, exited)
		}
	}()
	err := cmd.Wait()
	close(exited)
	reapProcessGroup(cmd.Process.Pid)
	return err
}
