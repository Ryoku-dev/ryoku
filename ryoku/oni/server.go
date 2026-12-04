package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const idleTimeout = 60 * time.Second
const requestTimeout = 100 * time.Second

// Account refresh has a 40-second deadline and must persist a rotated token
// before the Hub exits. Allow time for persistence before killing its group.
const routeShutdownGrace = 45 * time.Second

func oniEnabled() bool {
	dir, err := os.UserConfigDir()
	if err != nil {
		return false
	}
	f, err := os.Open(filepath.Join(dir, "ryoku", "shell.json"))
	if err != nil {
		return false
	}
	defer f.Close()
	var settings struct {
		Oni struct {
			On bool `json:"on"`
		} `json:"oni"`
	}
	return json.NewDecoder(io.LimitReader(f, 1024*1024)).Decode(&settings) == nil && settings.Oni.On
}

// Watch the directory rather than shell.json so atomic replacement remains visible.
// A closed channel means the watch was lost and the service must fail closed.
func watchSettings(dir string) (<-chan struct{}, func(), error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, nil, err
	}
	file := os.NewFile(uintptr(fd), "oni-settings-watch")
	_, err = syscall.InotifyAddWatch(fd, dir, syscall.IN_CLOSE_WRITE|syscall.IN_MOVED_TO|syscall.IN_MOVED_FROM|syscall.IN_CREATE|syscall.IN_DELETE|syscall.IN_ATTRIB|syscall.IN_DELETE_SELF|syscall.IN_MOVE_SELF)
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	events := make(chan struct{}, 1)
	go func() {
		defer close(events)
		buf := make([]byte, 16*1024)
		for {
			n, err := file.Read(buf)
			if err != nil || n == 0 {
				return
			}
			for off := 0; off < n; {
				if n-off < 16 {
					return
				}
				mask := binary.NativeEndian.Uint32(buf[off+4 : off+8])
				size := int(binary.NativeEndian.Uint32(buf[off+12 : off+16]))
				if size > n-off-16 {
					return
				}
				if mask&(syscall.IN_Q_OVERFLOW|syscall.IN_IGNORED|syscall.IN_DELETE_SELF|syscall.IN_MOVE_SELF) != 0 {
					return
				}
				name := bytes.TrimRight(buf[off+16:off+16+size], "\x00")
				if string(name) == "shell.json" {
					select {
					case events <- struct{}{}:
					default:
					}
				}
				off += 16 + size
			}
		}
	}()
	return events, func() { file.Close() }, nil
}

// The directory excludes other users, not other processes running as this user.
func runtimeDir() (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, fmt.Sprintf("ryoku-oni-%d", os.Getuid()))
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm() != 0700 || st.Uid != uint32(os.Getuid()) {
		return "", errors.New("unsafe Oni runtime directory")
	}
	return dir, nil
}

func callDaemon(req request) (json.RawMessage, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if len(data) > maxInput {
		return nil, errors.New("input is too large")
	}
	dir, err := runtimeDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "oni.sock")
	var conn net.Conn
	deadline := time.Now().Add(4 * time.Second)
	for {
		conn, err = net.DialTimeout("unix", path, 200*time.Millisecond)
		if err == nil {
			_ = conn.SetDeadline(time.Now().Add(requestTimeout))
			var ready [1]byte
			if _, err = io.ReadFull(conn, ready[:]); err == nil && ready[0] == 1 {
				break
			}
			conn.Close()
		}
		// No request bytes have been sent, so retrying cannot repeat an action.
		if !oniEnabled() {
			return nil, errDisabled
		}
		if time.Now().After(deadline) {
			return nil, errors.New("could not start Oni service")
		}
		exe, e := os.Executable()
		if e != nil {
			return nil, e
		}
		cmd := exec.Command(exe, "_serve")
		if e = cmd.Start(); e != nil {
			return nil, e
		}
		go cmd.Wait()
		time.Sleep(25 * time.Millisecond)
	}
	defer conn.Close()
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err = conn.Write(header[:]); err != nil {
		return nil, err
	}
	if _, err = conn.Write(data); err != nil {
		return nil, err
	}
	var reply response
	if err = decodeBounded(conn, maxOutput, &reply); err != nil {
		return nil, err
	}
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	if len(reply.Result) == 0 {
		return nil, errors.New("invalid Oni service response")
	}
	return reply.Result, nil
}

func serve() error {
	if !oniEnabled() {
		return errDisabled
	}
	dir, err := runtimeDir()
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "oni.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil
		}
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	changes, closeWatch, err := watchSettings(filepath.Join(config, "ryoku"))
	if err != nil {
		return err
	}
	defer closeWatch()
	if !oniEnabled() {
		return errDisabled
	}
	path := filepath.Join(dir, "oni.sock")
	if err = os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(path, 0600); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serveListener(ctx, listener, oniEnabled, idleTimeout, changes)
}

func serveListener(parent context.Context, listener net.Listener, enabled func() bool, idle time.Duration, changes <-chan struct{}) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var mu sync.Mutex
	active := 0
	last := time.Now()
	var workers sync.WaitGroup
	connections := make(map[net.Conn]struct{})
	done := make(chan struct{})
	activity := make(chan struct{}, 1)
	kick := func() {
		select {
		case activity <- struct{}{}:
		default:
		}
	}
	go func() {
		defer func() {
			listener.Close()
			mu.Lock()
			for conn := range connections {
				conn.Close()
			}
			mu.Unlock()
		}()
		defer close(done)
		timer := time.NewTimer(idle)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-changes:
				// A coalesced replacement may hide an off/on transition.
				cancel()
				return
			case <-activity:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				mu.Lock()
				count, remaining := active, idle-time.Since(last)
				if count == 0 && remaining <= 0 {
					cancel()
					listener.Close()
					mu.Unlock()
					return
				}
				mu.Unlock()
				if count == 0 {
					timer.Reset(remaining)
				}
			case <-timer.C:
				mu.Lock()
				count, remaining := active, idle-time.Since(last)
				if count == 0 && remaining <= 0 {
					cancel()
					listener.Close()
					mu.Unlock()
					return
				}
				mu.Unlock()
				if count == 0 {
					timer.Reset(remaining)
				}
			}
		}
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			break
		}
		mu.Lock()
		if ctx.Err() != nil {
			mu.Unlock()
			conn.Close()
			break
		}
		active++
		connections[conn] = struct{}{}
		mu.Unlock()
		kick()
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() {
				conn.Close()
				mu.Lock()
				delete(connections, conn)
				active--
				last = time.Now()
				mu.Unlock()
				kick()
			}()
			_ = conn.SetDeadline(time.Now().Add(requestTimeout))
			if _, err := conn.Write([]byte{1}); err != nil {
				return
			}
			var header [4]byte
			if _, err := io.ReadFull(conn, header[:]); err != nil {
				return
			}
			size := binary.BigEndian.Uint32(header[:])
			if size > maxInput {
				_ = writeJSON(conn, response{Error: "input is too large"})
				return
			}
			data := make([]byte, int(size))
			if _, err := io.ReadFull(conn, data); err != nil {
				return
			}
			var req request
			if err := decodeBounded(bytes.NewReader(data), maxInput, &req); err != nil {
				_ = writeJSON(conn, response{Error: err.Error()})
				return
			}
			if !enabled() || ctx.Err() != nil {
				_ = writeJSON(conn, response{Error: errDisabled.Error()})
				return
			}
			job, finish := context.WithTimeout(ctx, requestTimeout)
			defer finish()
			go func() {
				var extra [1]byte
				_, _ = conn.Read(extra[:])
				finish()
			}()
			result, err := dispatch(job, req)
			if !enabled() || ctx.Err() != nil {
				err = errDisabled
			}
			if err != nil {
				_ = writeJSON(conn, response{Error: err.Error()})
				return
			}
			output, err := json.Marshal(result)
			if err != nil || len(output) > maxOutput-1024 {
				_ = writeJSON(conn, response{Error: "output is too large"})
				return
			}
			_ = writeJSON(conn, response{Result: output})
		}()
	}
	cancel()
	<-done
	workers.Wait()
	return nil
}

type classification struct {
	Area      string              `json:"area"`
	Intent    string              `json:"intent"`
	Embedding *knowledgeEmbedding `json:"embedding,omitempty"`
}
type contextResult struct {
	Area      string         `json:"area"`
	Intent    string         `json:"intent"`
	Knowledge []knowledgeHit `json:"knowledge"`
}

func dispatch(ctx context.Context, req request) (any, error) {
	switch req.Op {
	case "tool":
		if len(req.Args) == 0 || req.Text != "" {
			return nil, errors.New("invalid tool request")
		}
		return executeTool(ctx, req.Args)
	case "context":
		if len(req.Args) != 0 || req.Text == "" {
			return nil, errors.New("invalid context request")
		}
		payload, err := json.Marshal(struct {
			Text string `json:"text"`
		}{req.Text})
		if err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, "ryoku-hub", "oni", "route")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		var killTimer *time.Timer
		killDone := make(chan struct{})
		cmd.Cancel = func() error {
			err := cmd.Process.Signal(syscall.SIGTERM)
			if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			}
			killTimer = time.AfterFunc(routeShutdownGrace, func() {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				close(killDone)
			})
			return err
		}
		cmd.Stdin = bytes.NewReader(payload)
		// Use an explicit pipe so Wait observes the Hub's exit without waiting
		// for descendants that inherited stdout. They are cleaned up below.
		readOutput, writeOutput, err := os.Pipe()
		if err != nil {
			return nil, errors.New("Oni classification is unavailable")
		}
		cmd.Stdout = writeOutput
		var output limitedBuffer
		outputDone := make(chan struct{})
		go func() {
			_, _ = io.Copy(&output, readOutput)
			close(outputDone)
		}()
		err = cmd.Start()
		_ = writeOutput.Close()
		if err == nil {
			err = cmd.Wait()
		}
		if killTimer != nil {
			if !killTimer.Stop() {
				<-killDone
			}
		}
		select {
		case <-ctx.Done():
			if cmd.Process != nil {
				// Kill any group members that outlived the Hub.
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			<-outputDone
		case <-outputDone:
			if cmd.Process != nil && ctx.Err() != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
		}
		_ = readOutput.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, errors.New("Oni classification is unavailable")
		}
		if output.overflow {
			return nil, errors.New("invalid classification response")
		}
		var c classification
		if err := decodeBounded(bytes.NewReader(output.Bytes()), maxOutput, &c); err != nil {
			return nil, errors.New("invalid classification response")
		}
		switch c.Area {
		case "applications", "browser", "system", "desktop", "ryoku", "other":
		default:
			return nil, errors.New("invalid classification response")
		}
		switch c.Intent {
		case "query", "open", "change":
		default:
			return nil, errors.New("invalid classification response")
		}
		hits, err := searchKnowledgeSemantic(req.Text, c.Embedding)
		if err != nil {
			return nil, err
		}
		if hits == nil {
			hits = []knowledgeHit{}
		}
		return contextResult{Area: c.Area, Intent: c.Intent, Knowledge: hits}, nil
	default:
		return nil, errors.New("unknown Oni operation")
	}
}

type limitedBuffer struct {
	bytes.Buffer
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > maxOutput-b.Len() {
		b.overflow = true
		return 0, errors.New("output limit exceeded")
	}
	return b.Buffer.Write(p)
}
