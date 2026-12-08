package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

type oniService struct {
	mu            sync.Mutex
	enabled       bool
	epoch         uint64
	voice         bool
	stop          context.CancelFunc
	generation    uint64
	target        *oniReplaceTarget
	targetID      uint64
	guide         *oniGuideState
	guideID       uint64
	run           func(context.Context, json.RawMessage) (json.RawMessage, error)
	startCommand  func() *exec.Cmd
	retireCommand func() *exec.Cmd
	retireMu      sync.Mutex
	d             *daemon
	board         *oniApprovals
	child         *exec.Cmd
	childExit     chan struct{}
	link          *oniLink
	retryAfter    time.Time
	restartWait   time.Duration
	settingsSeen  []byte
	startProblem  string
	lifeline      *os.File
	gate          oniGateState
	startListener *net.UnixListener
	startPath     string
	startInfo     os.FileInfo
	startSlots    chan struct{}
	brokerActive  bool
	brokerConns   *oniBrokerConnections
	brokerStopped bool
	// wake is the one timer that brings onid back for its bots; triggers
	// watch for their event schedules.
	wake     *oniWake
	triggers *oniTriggers
}

type oniBrokerConnections struct {
	mu     sync.Mutex
	closed bool
	conns  map[net.Conn]struct{}
}

func (s *oniService) action(input json.RawMessage) (json.RawMessage, error) {
	if len(input) > 2_800_000 || !json.Valid(input) {
		return nil, errors.New("Selection is too large or invalid")
	}
	s.mu.Lock()
	if !s.enabled {
		s.mu.Unlock()
		return nil, errors.New("Turn on Oni in Settings")
	}
	if s.stop != nil {
		s.stop()
	}
	ctx, stop := context.WithTimeout(context.Background(), 95*time.Second)
	s.generation++
	id := s.generation
	s.stop = stop
	s.mu.Unlock()
	defer func() {
		stop()
		s.mu.Lock()
		if s.generation == id {
			s.stop = nil
		}
		s.mu.Unlock()
	}()
	return s.run(ctx, input)
}

func (s *oniService) cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		s.stop()
	}
}

func (s *oniService) isEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enabled
}

func (s *oniService) access() (uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.epoch, s.enabled
}

func (s *oniService) accepts(epoch uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enabled && s.epoch == epoch
}

// oniRuntimeDir is onid's private runtime directory, where start.sock,
// onid.lock and onid.sock live.
func oniRuntimeDir() string {
	if base := os.Getenv("XDG_RUNTIME_DIR"); base != "" {
		return filepath.Join(base, "onid")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("onid-%d", os.Getuid()))
}

// ensureDaemon starts at most one onid and only acknowledges a socket owned by
// that child. A retired child must exit before another launch is attempted.
func (s *oniService) ensureDaemon() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enabled || s.brokerStopped || s.startListener == nil {
		return "disabled\n"
	}
	dir := filepath.Dir(s.startPath)
	if s.child == nil {
		if time.Now().Before(s.retryAfter) {
			return "wait\n"
		}
		lockFD, err := syscall.Open(filepath.Join(dir, "onid.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
		if err != nil {
			return "error\n"
		}
		var st syscall.Stat_t
		if err := syscall.Fstat(lockFD, &st); err != nil || st.Mode&syscall.S_IFMT != syscall.S_IFREG || st.Uid != uint32(os.Getuid()) {
			_ = syscall.Close(lockFD)
			return "error\n"
		}
		err = syscall.Flock(lockFD, syscall.LOCK_SH|syscall.LOCK_NB)
		if err != nil {
			_ = syscall.Close(lockFD)
			if errors.Is(err, syscall.EWOULDBLOCK) {
				return "wait\n"
			}
			return "error\n"
		}
		_ = syscall.Flock(lockFD, syscall.LOCK_UN)
		_ = syscall.Close(lockFD)
		if s.gateWantedLocked() && s.gate.portOK && s.gate.held == nil {
			s.syncGateLocked()
		}
		if !s.startChildLocked() {
			return "error\n"
		}
	}
	if s.lifeline == nil {
		return "wait\n"
	}
	conn, err := net.DialTimeout("unix", filepath.Join(dir, "onid.sock"), 100*time.Millisecond)
	if err != nil {
		return "wait\n"
	}
	defer conn.Close()
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		return "wait\n"
	}
	raw, err := unix.SyscallConn()
	if err != nil {
		return "wait\n"
	}
	var cred *syscall.Ucred
	var socketErr error
	err = raw.Control(func(fd uintptr) {
		cred, socketErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if err != nil || socketErr != nil || cred == nil || int(cred.Pid) != s.child.Process.Pid {
		return "wait\n"
	}
	return "ok\n"
}

// onidPath names onid's file when an edition installs it away from the shell
// daemon: go build -ldflags "-X main.onidPath=/path/to/onid".
var onidPath string

// onidExecutable is the onid this daemon may start: the file named at link
// time, else the onid beside this daemon's own executable. PATH is never
// searched, so nothing earlier on it can stand in for onid.
func onidExecutable() (string, error) {
	path := onidPath
	if path == "" {
		self, err := os.Executable()
		if err != nil {
			return "", errors.New("Oni cannot start because the shell daemon cannot find its own location.")
		}
		path = filepath.Join(filepath.Dir(self), "onid")
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return "", fmt.Errorf("Oni cannot start because %s is missing.", path)
	}
	return path, nil
}

// noteStartProblemLocked shows why onid could not start in oni_status, and
// logs each new reason once; an empty problem clears it.
func (s *oniService) noteStartProblemLocked(problem string) {
	if problem != s.startProblem && problem != "" {
		log.Printf("ryoku-shell: %s", problem)
	}
	s.startProblem = problem
	if s.board != nil {
		s.board.setStartError(problem)
	}
}

// Restart pacing: an onid that dies within oniQuickExit of starting makes the
// next start wait, from oniRestartFirst doubling to oniRestartLongest; a run
// past oniSteadyRun, or any change to Oni's settings, forgets the wait.
var (
	oniQuickExit      = 5 * time.Second
	oniSteadyRun      = 30 * time.Second
	oniRestartFirst   = time.Second
	oniRestartLongest = 60 * time.Second
)

func (s *oniService) childExitedLocked(ran time.Duration) {
	switch {
	case ran > oniSteadyRun:
		s.restartWait = 0
	case ran < oniQuickExit:
		if s.restartWait == 0 {
			s.restartWait = oniRestartFirst
		} else {
			s.restartWait = min(2*s.restartWait, oniRestartLongest)
		}
		s.retryAfter = time.Now().Add(s.restartWait)
	}
}

// noteSettings forgets the restart wait when anything under oni changed, since
// the reader may just have fixed what made onid fail.
func (s *oniService) noteSettings(oni json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settingsSeen != nil && !bytes.Equal(s.settingsSeen, oni) {
		s.restartWait = 0
		s.retryAfter = time.Time{}
	}
	s.settingsSeen = append([]byte{}, oni...)
}

// startChildLocked runs onid with fd 3 the lifeline, fd 4 the supervisor link
// and fds 5 and 6 the Gate listeners when the shell holds them.
func (s *oniService) startChildLocked() bool {
	var cmd *exec.Cmd
	if s.startCommand != nil {
		cmd = s.startCommand()
	} else {
		path, err := onidExecutable()
		if err != nil {
			s.noteStartProblemLocked(err.Error())
			s.childExitedLocked(0)
			return false
		}
		cmd = exec.Command(path)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return false
	}
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		_ = reader.Close()
		_ = writer.Close()
		return false
	}
	ours := os.NewFile(uintptr(pair[0]), "onid-link")
	theirs := os.NewFile(uintptr(pair[1]), "onid-link")
	conn, err := net.FileConn(ours)
	_ = ours.Close()
	if err != nil {
		_ = theirs.Close()
		_ = reader.Close()
		_ = writer.Close()
		return false
	}
	env := append(oniChildEnv(cmd.Env), "ONID_LIFELINE_FD=3", "ONID_LINK_FD=4")
	files := []*os.File{reader, theirs}
	if gateFiles, names := s.gateFilesLocked(); len(gateFiles) > 0 {
		files = append(files, gateFiles...)
		env = append(env, "ONID_GATE_FDS="+names)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.ExtraFiles = files
	cmd.Env = env
	err = cmd.Start()
	_ = reader.Close()
	_ = theirs.Close()
	if err != nil {
		_ = writer.Close()
		_ = conn.Close()
		s.noteStartProblemLocked("Oni could not start onid.")
		s.childExitedLocked(0)
		return false
	}
	s.noteStartProblemLocked("")
	var presence *stateTopic
	var sleeping func() bool
	if s.d != nil {
		d := s.d
		presence = d.topic("presence")
		sleeping = func() bool {
			cycle := d.currentSleepCycle()
			return cycle != nil && cycle.sleepInProgress()
		}
	}
	link := startOniLink(conn, s.board, presence, sleeping, s.setWake, s.setTriggers)
	exit := make(chan struct{})
	s.child, s.lifeline, s.link, s.childExit = cmd, writer, link, exit
	started := time.Now()
	go func() {
		_ = cmd.Wait()
		link.close()
		s.mu.Lock()
		s.childExitedLocked(time.Since(started))
		if s.lifeline == writer {
			_ = s.lifeline.Close()
			s.lifeline = nil
		}
		s.child, s.link = nil, nil
		close(exit)
		s.mu.Unlock()
	}()
	return true
}

// startBroker exposes only the fixed daemon start operation in Oni's private
// runtime directory, never the shell's general-purpose control bus.
func (s *oniService) startBroker() error {
	dir := oniRuntimeDir()
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm() != 0700 || stat.Uid != uint32(os.Getuid()) {
		return errors.New("unsafe Oni runtime directory")
	}
	path := filepath.Join(dir, "start.sock")
	if old, err := os.Lstat(path); err == nil {
		st, ok := old.Sys().(*syscall.Stat_t)
		if !ok || old.Mode()&os.ModeSocket == 0 || st.Uid != uint32(os.Getuid()) {
			return errors.New("unsafe Oni start socket")
		}
		conn, dialErr := net.DialTimeout("unix", path, 200*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			return errors.New("Oni start socket already in use")
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) {
			return dialErr
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	ln.SetUnlinkOnClose(false)
	if err := os.Chmod(path, 0600); err != nil {
		ln.Close()
		os.Remove(path)
		return err
	}
	info, err = os.Lstat(path)
	if err != nil {
		ln.Close()
		return err
	}
	s.startListener, s.startPath, s.startInfo = ln, path, info
	slots := make(chan struct{}, 64)
	conns := &oniBrokerConnections{conns: make(map[net.Conn]struct{})}
	s.startSlots, s.brokerConns = slots, conns
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conns.mu.Lock()
			if conns.closed {
				conns.mu.Unlock()
				_ = conn.Close()
				continue
			}
			select {
			case slots <- struct{}{}:
				conns.conns[conn] = struct{}{}
				conns.mu.Unlock()
				go func() {
					defer func() {
						conns.mu.Lock()
						delete(conns.conns, conn)
						conns.mu.Unlock()
						<-slots
					}()
					s.handleStart(conn)
				}()
			default:
				conns.mu.Unlock()
				_ = conn.Close()
			}
		}
	}()
	return nil
}

func (s *oniService) handleStart(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	line, err := bufio.NewReader(io.LimitReader(conn, 7)).ReadString('\n')
	if err == nil && line == "start\n" {
		_, _ = io.WriteString(conn, s.ensureDaemon())
		return
	}
	_, _ = io.WriteString(conn, "error\n")
}

// stopBrokerLocked closes all accepted clients as well as the listener.
func (s *oniService) stopBrokerLocked() {
	if s.startListener != nil {
		_ = s.startListener.Close()
		s.brokerConns.mu.Lock()
		s.brokerConns.closed = true
		for conn := range s.brokerConns.conns {
			_ = conn.Close()
		}
		s.brokerConns.mu.Unlock()
		if info, err := os.Lstat(s.startPath); err == nil && os.SameFile(info, s.startInfo) {
			_ = os.Remove(s.startPath)
		}
		s.startListener = nil
	}
}

func (s *oniService) activateBroker() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.brokerActive = true
	if s.enabled && !s.brokerStopped {
		if err := s.startBroker(); err != nil {
			fmt.Fprintf(os.Stderr, "Oni start socket: %v\n", err)
		}
		if s.wake != nil {
			s.wake.resume()
		}
		if s.triggers != nil {
			s.triggers.resume()
		}
	}
}

func (s *oniService) stopBroker() {
	s.mu.Lock()
	s.brokerStopped = true
	if s.lifeline != nil {
		_ = s.lifeline.Close()
		s.lifeline = nil
	}
	s.stopBrokerLocked()
	if s.wake != nil {
		s.wake.pause()
	}
	if s.triggers != nil {
		s.triggers.pause()
	}
	drop := s.syncGateLocked()
	s.mu.Unlock()
	if drop != nil {
		drop.release()
	}
}

func (s *oniService) setEnabled(enabled bool, d *daemon) {
	s.mu.Lock()
	wasEnabled := s.enabled
	if wasEnabled != enabled {
		s.epoch++
	}
	s.enabled = enabled
	cancelVoice := wasEnabled && !enabled && s.voice
	if wasEnabled && !enabled {
		if s.stop != nil {
			s.stop()
		}
		s.generation++
		s.target = nil
		s.targetID++
		s.guide = nil
		s.guideID++
		s.voice = false
	}
	if s.brokerActive && !s.brokerStopped && wasEnabled != enabled {
		if s.wake != nil {
			if enabled {
				s.wake.resume()
			} else {
				s.wake.pause()
			}
		}
		if s.triggers != nil {
			if enabled {
				s.triggers.resume()
			} else {
				s.triggers.pause()
			}
		}
		if enabled {
			if err := s.startBroker(); err != nil {
				fmt.Fprintf(os.Stderr, "Oni start socket: %v\n", err)
			}
		} else {
			if s.lifeline != nil {
				_ = s.lifeline.Close()
				s.lifeline = nil
			}
			s.stopBrokerLocked()
		}
	}
	s.mu.Unlock()
	if cancelVoice {
		go d.dictateCommand("cancel capture")
	}
}

func oniRunBackend(ctx context.Context, input json.RawMessage) (json.RawMessage, error) {
	cmd := exec.CommandContext(ctx, "ryoni", "action")
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(strings.TrimPrefix(stderr.String(), "ryoni:"))
		switch msg {
		case "Oni is disabled in Ryoku Settings", "Selection is too large", "Could not read the action",
			"Choose an available action", "Choose an image action", "Select a valid image",
			"Select some text (up to 12,000 bytes)", "Choose a target language", "Enter what to ask or count",
			"No accessible controls to guide", "Guide history is too large", "Could not prepare the request",
			"The harness returned no readable text", "harness output exceeded Oni's limit",
			"this harness cannot safely run an Oni request", "choose a connected harness in Oni settings",
			"the selected Oni harness is not recognized; choose a connected harness in settings":
			return nil, errors.New(msg)
		default:
			if strings.HasSuffix(msg, "could not complete the request; check its sign-in, permissions and configuration") ||
				strings.HasSuffix(msg, "is disconnected or its integration changed; reconnect it in Oni settings") ||
				strings.HasPrefix(msg, "Hermes is disconnected or its plugin activation cannot be verified") {
				return nil, errors.New(msg)
			}
			return nil, errors.New("Oni could not complete the action")
		}
	}
	if stdout.Len() > 1<<20 || !json.Valid(stdout.Bytes()) {
		return nil, errors.New("Oni returned an invalid response")
	}
	return append(json.RawMessage(nil), stdout.Bytes()...), nil
}

// oniRunHistory runs a `ryoni history` verb. Only the disabled sentence
// passes through; anything else the CLI says becomes failure.
func oniRunHistory(failure string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ryoni", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(strings.TrimPrefix(stderr.String(), "ryoni:")); msg == "Oni is disabled in Ryoku Settings" {
			return nil, errors.New(msg)
		}
		return nil, errors.New(failure)
	}
	return stdout.Bytes(), nil
}

func oniReadSelection(primary bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	args := []string{"--no-newline", "--type", "text/plain"}
	if primary {
		args = append(args, "--primary")
	}
	cmd := exec.CommandContext(ctx, "wl-paste", args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", errors.New("Could not read the selection")
	}
	if err = cmd.Start(); err != nil {
		return "", errors.New("Could not read the selection")
	}
	raw, readErr := io.ReadAll(io.LimitReader(pipe, 65537))
	if len(raw) > 65536 {
		_ = cmd.Process.Kill()
	}
	err = cmd.Wait()
	if len(raw) > 65536 {
		return "", errors.New("Selection is too large")
	}
	if readErr != nil || err != nil || !utf8.Valid(raw) || strings.TrimSpace(string(raw)) == "" {
		return "", errors.New("Copy some text, then open Oni")
	}
	return string(raw), nil
}

func (d *daemon) startOni() {
	if d.oni == nil {
		d.oni = &oniService{run: oniRunBackend}
	}
	if d.oniMachine == nil {
		d.oniMachine = &oniMachine{}
	}
	machine := d.oniMachine
	machine.mu.Lock()
	machine.topic = d.registerTopic("oni_machine")
	machine.publishLocked(oniMachineFrame{State: "idle"})
	machine.mu.Unlock()
	s := d.oni
	s.mu.Lock()
	s.d = d
	if s.wake == nil {
		s.wake = newOniWake(oniRealClock{}, oniWakeFile(), s.wakeFire)
	}
	if s.triggers == nil {
		s.triggers = newOniTriggers(oniTriggersFile(), s.deliverLine, d.topic)
	}
	s.mu.Unlock()
	d.startOniApprovals(s)
	d.startOniHelper()
	register := func(name string, fn callFunc) {
		d.registerCall(name, func(raw json.RawMessage) (any, error) {
			epoch, enabled := s.access()
			if !enabled {
				return nil, errors.New("Turn on Oni in Settings")
			}
			value, err := fn(raw)
			if !s.accepts(epoch) {
				return nil, errors.New("Turn on Oni in Settings")
			}
			return value, err
		})
	}
	if d.settings != nil {
		d.settings.mu.Lock()
		frame := d.settings.frameLocked()
		d.settings.mu.Unlock()
		d.syncOni(frame)
	}
	register("oni.machine.start", func(raw json.RawMessage) (any, error) {
		var request struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(raw, &request) != nil {
			return nil, errors.New("Enter a question")
		}
		return nil, machine.start(request.Text)
	})
	d.setCallLane("oni.machine.cancel", "cancel")
	d.registerCall("oni.machine.cancel", func(json.RawMessage) (any, error) { machine.cancel(); return nil, nil })
	register("oni.action", func(raw json.RawMessage) (any, error) { return s.action(raw) })
	d.setCallLane("oni.cancel", "cancel")
	d.registerCall("oni.cancel", func(json.RawMessage) (any, error) { s.cancel(); return nil, nil })
	register("oni.history", func(json.RawMessage) (any, error) {
		out, err := oniRunHistory("Oni could not read your recent questions", "history")
		if err != nil {
			return nil, err
		}
		if len(out) > 1<<20 || !json.Valid(out) {
			return nil, errors.New("Oni could not read your recent questions")
		}
		return json.RawMessage(out), nil
	})
	register("oni.history.clear", func(json.RawMessage) (any, error) {
		_, err := oniRunHistory("Oni could not clear your recent questions", "history", "clear")
		return nil, err
	})
	register("oni.voice.start", func(json.RawMessage) (any, error) {
		epoch, _ := s.access()
		if isLocked() {
			return nil, errors.New("Unlock your session to use voice")
		}
		if !d.dictationEnabled() {
			return nil, errors.New("Turn on voice typing in Settings to ask by voice")
		}
		value, err := d.dictateCommand("start capture")
		if err == nil {
			s.mu.Lock()
			if s.enabled && s.epoch == epoch {
				s.voice = true
				s.mu.Unlock()
			} else {
				s.mu.Unlock()
				_, _ = d.dictateCommand("cancel capture")
				return nil, errors.New("Turn on Oni in Settings")
			}
		}
		return value, err
	})
	register("oni.voice.stop", func(json.RawMessage) (any, error) {
		return d.dictateCommand("stop capture")
	})
	d.registerCall("oni.voice.cancel", func(json.RawMessage) (any, error) {
		s.mu.Lock()
		s.voice = false
		s.mu.Unlock()
		return d.dictateCommand("cancel capture")
	})
	register("oni.screen.capture", func(raw json.RawMessage) (any, error) {
		var a struct {
			Output string `json:"output"`
			Guide  bool   `json:"guide"`
		}
		if json.Unmarshal(raw, &a) != nil || a.Output == "" {
			return nil, errors.New("Could not capture the screen")
		}
		if a.Guide && !s.guideFocused(a.Output) {
			return nil, errOniGuideUnavailable
		}
		data, err := oniCaptureScreen(a.Output)
		if err != nil {
			return nil, err
		}
		if a.Guide && !s.guideFocused(a.Output) {
			return nil, errOniGuideUnavailable
		}
		return map[string]string{"mime": "image/png", "data": data}, nil
	})
	register("oni.guide.prepare", func(raw json.RawMessage) (any, error) {
		var a struct {
			Output string `json:"output"`
		}
		if json.Unmarshal(raw, &a) != nil || a.Output == "" {
			return nil, errOniGuideUnavailable
		}
		return s.prepareGuide(a.Output)
	})
	register("oni.guide.resolve", func(raw json.RawMessage) (any, error) {
		var a struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &a) != nil || a.ID == "" {
			return nil, errOniGuideUnavailable
		}
		return s.resolveGuide(a.ID)
	})
	d.registerCall("oni.guide.clear", func(json.RawMessage) (any, error) {
		s.clearGuide()
		return nil, nil
	})
	register("oni.image.read", func(raw json.RawMessage) (any, error) {
		var a struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errors.New("Could not read the selected image")
		}
		data, err := oniReadImage(a.Path)
		if err != nil {
			return nil, err
		}
		return map[string]string{"mime": "image/png", "data": data}, nil
	})
	register("oni.image.point", func(raw json.RawMessage) (any, error) {
		var a struct {
			Output string `json:"output"`
			X      int32  `json:"x"`
			Y      int32  `json:"y"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errors.New("No accessible image at the pointer")
		}
		path, err := oniPointedImage(a.Output, a.X, a.Y)
		if err != nil {
			return nil, err
		}
		return map[string]string{"path": path}, nil
	})
	d.registerCall("oni.clear", func(raw json.RawMessage) (any, error) {
		var a struct {
			Target uint64 `json:"target"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errOniReplaceUnavailable
		}
		s.mu.Lock()
		if s.targetID == a.Target {
			s.target = nil
		}
		s.mu.Unlock()
		return nil, nil
	})
	register("oni.replace", func(raw json.RawMessage) (any, error) {
		var a struct {
			Target uint64 `json:"target"`
			Text   string `json:"text"`
			Append bool   `json:"append"`
		}
		if json.Unmarshal(raw, &a) != nil || a.Target == 0 {
			return nil, errOniReplaceUnavailable
		}
		s.mu.Lock()
		if s.targetID != a.Target || s.target == nil {
			s.mu.Unlock()
			return nil, errOniReplaceUnavailable
		}
		target := s.target
		s.target = nil
		s.mu.Unlock()
		if a.Append {
			var err error
			a.Text, err = oniContinuationText(target, a.Text)
			if err != nil {
				return nil, err
			}
		}
		return nil, oniReplace(target, a.Text)
	})
	register("oni.selection", func(raw json.RawMessage) (any, error) {
		var a struct {
			Copied  bool `json:"copied"`
			Primary bool `json:"primary"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errors.New("Could not read the selection")
		}
		s.mu.Lock()
		s.targetID++
		id := s.targetID
		s.target = nil
		s.mu.Unlock()
		if !a.Copied && !a.Primary {
			current, err := oniFocusedContext()
			if err == nil {
				if current.target != nil {
					s.mu.Lock()
					if s.targetID == id {
						s.target = current.target
					}
					s.mu.Unlock()
					return map[string]any{"text": current.Text, "source": current.Source, "target": id}, nil
				}
				return map[string]any{"text": current.Text, "source": current.Source}, nil
			}
			if errors.Is(err, errOniContextUnavailable) {
				return nil, errors.New("Can't detect text here. Use highlighted or copied text.")
			}
			return nil, err
		}
		text, err := oniReadSelection(a.Primary && !a.Copied)
		if err != nil {
			return nil, err
		}
		return map[string]string{"text": text, "source": "clipboard"}, nil
	})
	register("oni.copy", func(raw json.RawMessage) (any, error) {
		var a struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(raw, &a) != nil || len(a.Text) > 1<<20 || a.Text == "" {
			return nil, errors.New("Nothing to copy")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "wl-copy", "--type", "text/plain;charset=utf-8")
		cmd.Stdin = strings.NewReader(a.Text)
		if cmd.Run() != nil {
			return nil, errors.New("Could not copy the result")
		}
		return nil, nil
	})
}

// setWake is onid naming the moment its bots next need it.
func (s *oniService) setWake(at time.Time) {
	s.mu.Lock()
	w := s.wake
	s.mu.Unlock()
	if w != nil {
		w.set(at)
	}
}

// setTriggers is onid naming what to watch for its bots' event schedules.
func (s *oniService) setTriggers(set oniTriggerSet) {
	s.mu.Lock()
	t := s.triggers
	s.mu.Unlock()
	if t != nil {
		t.update(set)
	}
}

// deliverLine starts onid as the start socket would and sends it one
// line; false means onid is off or could not take it yet.
func (s *oniService) deliverLine(message any) bool {
	if s.ensureDaemon() == "disabled\n" {
		return false
	}
	s.mu.Lock()
	link := s.link
	s.mu.Unlock()
	return link != nil && link.send(message) == nil
}

// wakeFire starts onid as the start socket would and sends it the fire.
// It returns how long to wait before trying again when onid could not
// take it yet, and zero when it did or Oni is off.
func (s *oniService) wakeFire() time.Duration {
	switch s.ensureDaemon() {
	case "disabled\n":
		return 0
	case "error\n":
		return time.Minute
	}
	s.mu.Lock()
	link, child, retry := s.link, s.child, s.retryAfter
	s.mu.Unlock()
	if link != nil && link.sendFire() == nil {
		return 0
	}
	if child == nil {
		if wait := time.Until(retry); wait > 0 {
			return wait + 100*time.Millisecond
		}
	}
	return 5 * time.Second
}

func (d *daemon) syncOni(frame []byte) {
	if d.oni == nil && d.oniMachine == nil {
		return
	}
	var settings struct {
		Oni struct {
			On   bool            `json:"on"`
			Gate json.RawMessage `json:"gate"`
		} `json:"oni"`
	}
	if json.Unmarshal(frame, &settings) != nil {
		settings.Oni.On = false
	}
	var whole struct {
		Oni json.RawMessage `json:"oni"`
	}
	_ = json.Unmarshal(frame, &whole)
	if d.oniHelper != nil {
		d.oniHelper.configure(settings.Oni.On, whole.Oni)
	}
	d.syncBrowserHelper(frame)
	if d.oni != nil {
		d.oni.noteSettings(whole.Oni)
		d.oni.setEnabled(settings.Oni.On, d)
		var gate struct {
			On   bool     `json:"on"`
			Port *float64 `json:"port"`
		}
		if len(settings.Oni.Gate) > 0 && json.Unmarshal(settings.Oni.Gate, &gate) != nil {
			gate.On = false
		}
		port, portOK := oniGatePort(gate.Port)
		d.oni.configureGate(settings.Oni.On, gate.On, port, portOK)
	}
	if d.oniMachine != nil {
		d.oniMachine.configure(settings.Oni.On)
	}
}
