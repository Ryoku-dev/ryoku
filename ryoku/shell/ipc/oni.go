package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	child         *exec.Cmd
	retryAfter    time.Time
	lifeline      *os.File
	startListener *net.UnixListener
	startPath     string
	startInfo     os.FileInfo
	startSlots    chan struct{}
	brokerActive  bool
	brokerConns   *oniBrokerConnections
	brokerStopped bool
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

// ensureDaemon starts at most one child and only acknowledges a socket owned by
// that child. A retired child must exit before another launch is attempted.
func (s *oniService) ensureDaemon() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enabled || s.brokerStopped {
		return "disabled\n"
	}
	if s.child == nil {
		if time.Now().Before(s.retryAfter) {
			return "wait\n"
		}
		lockFD, err := syscall.Open(filepath.Join(filepath.Dir(s.startPath), "daemon.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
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
		var cmd *exec.Cmd
		if s.startCommand != nil {
			cmd = s.startCommand()
		} else {
			cmd = exec.Command("ryoku-oni", "_serve")
		}
		reader, writer, err := os.Pipe()
		if err != nil {
			return "error\n"
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.ExtraFiles = []*os.File{reader}
		if cmd.Env == nil {
			cmd.Env = os.Environ()
		}
		cmd.Env = append(cmd.Env, "RYOKU_ONI_LIFELINE_FD=3")
		err = cmd.Start()
		_ = reader.Close()
		if err != nil {
			_ = writer.Close()
			return "error\n"
		}
		s.child, s.lifeline = cmd, writer
		started := time.Now()
		go func() {
			_ = cmd.Wait()
			stoppedQuickly := time.Since(started) < time.Second
			s.mu.Lock()
			if stoppedQuickly {
				s.retryAfter = time.Now().Add(time.Second)
			}
			if s.lifeline != nil {
				_ = s.lifeline.Close()
				s.lifeline = nil
			}
			s.child = nil
			s.mu.Unlock()
		}()
	}
	if s.lifeline == nil {
		return "wait\n"
	}
	conn, err := net.DialTimeout("unix", filepath.Join(filepath.Dir(s.startPath), "daemon.sock"), 100*time.Millisecond)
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

// startBroker exposes only the fixed daemon start operation in Oni's private
// runtime directory, never the shell's general-purpose control bus.
func (s *oniService) startBroker() error {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, fmt.Sprintf("ryoku-oni-%d", os.Getuid()))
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
	}
}

func (s *oniService) stopBroker() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.brokerStopped = true
	if s.lifeline != nil {
		_ = s.lifeline.Close()
		s.lifeline = nil
	}
	s.stopBrokerLocked()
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
	cmd := exec.CommandContext(ctx, "ryoku-oni", "action")
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(strings.TrimPrefix(stderr.String(), "ryoku-oni:"))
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
				msg == "Hermes is disconnected or its plugin activation cannot be verified; reconnect it and run `hermes plugins enable ryoku-oni`" {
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
	d.startOniVoice()
	machine.mu.Lock()
	machine.watch = d.oniVoice.machineFrame
	machine.mu.Unlock()
	s := d.oni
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
		d.syncOniHold(frame)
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
	register("oni.machine.authorize", func(raw json.RawMessage) (any, error) {
		var request struct {
			Argv []string `json:"argv"`
		}
		if json.Unmarshal(raw, &request) != nil {
			return nil, errors.New("Invalid command")
		}
		if err := machine.authorize(request.Argv); err != nil {
			return nil, err
		}
		return map[string]bool{"allowed": true}, nil
	})
	register("oni.machine.approve", func(raw json.RawMessage) (any, error) {
		var request struct {
			ID uint64 `json:"id"`
		}
		if json.Unmarshal(raw, &request) != nil {
			return nil, errors.New("This action is no longer available")
		}
		return nil, machine.approve(request.ID)
	})
	d.setCallLane("oni.machine.cancel", "cancel")
	d.registerCall("oni.machine.cancel", func(json.RawMessage) (any, error) { machine.cancel(); return nil, nil })
	register("oni.action", func(raw json.RawMessage) (any, error) { return s.action(raw) })
	register("oni.models", func(raw json.RawMessage) (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var req struct {
			Harness string `json:"harness"`
		}
		_ = json.Unmarshal(raw, &req)
		args := []string{"models"}
		if h := strings.TrimSpace(req.Harness); h != "" {
			args = append(args, h)
		}
		cmd := exec.CommandContext(ctx, "ryoku-oni", args...)
		var out, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errBuf
		if err := cmd.Run(); err != nil || out.Len() == 0 {
			return nil, errors.New("Could not read the harness models")
		}
		var value any
		if json.Unmarshal(out.Bytes(), &value) != nil {
			return nil, errors.New("Invalid model report")
		}
		return value, nil
	})
	d.setCallLane("oni.cancel", "cancel")
	d.registerCall("oni.cancel", func(json.RawMessage) (any, error) { s.cancel(); return nil, nil })
	register("oni.harness.connect", func(raw json.RawMessage) (any, error) {
		var req struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &req) != nil || strings.TrimSpace(req.ID) == "" {
			return nil, errors.New("No harness given")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ryoku-oni", "harness", "connect", strings.TrimSpace(req.ID))
		var out, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errBuf
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(errBuf.String())
			if msg == "" {
				msg = "Could not connect that harness"
			}
			return nil, errors.New(msg)
		}
		var value any
		if json.Unmarshal(out.Bytes(), &value) == nil {
			return value, nil
		}
		return map[string]any{"connected": true}, nil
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
