package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const idleTimeout = 60 * time.Second
const requestTimeout = 100 * time.Second
const assistantTimeout = 5 * time.Minute

func operationTimeout(op string) time.Duration {
	if op == "ask" {
		return assistantTimeout
	}
	return requestTimeout
}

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
	path := filepath.Join(dir, "daemon.sock")
	var conn net.Conn
	deadline := time.Now().Add(4 * time.Second)
	var startErr error
	for {
		if !oniEnabled() {
			return nil, errDisabled
		}
		if time.Now().After(deadline) {
			if startErr != nil {
				return nil, fmt.Errorf("could not start Oni through the Ryoku shell: %w", startErr)
			}
			return nil, errors.New("could not start Oni service")
		}
		status, e := requestDaemonStart(dir)
		if e != nil {
			startErr = e
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if status == "disabled" {
			return nil, errDisabled
		}
		if status == "error" {
			return nil, errors.New("Oni startup was not accepted by the Ryoku shell")
		}
		if status == "wait" {
			startErr = nil
			time.Sleep(100 * time.Millisecond)
			continue
		}
		startErr = nil
		conn, err = net.DialTimeout("unix", path, 200*time.Millisecond)
		if err == nil {
			_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			var ready [1]byte
			if _, err = io.ReadFull(conn, ready[:]); err == nil && ready[0] == 1 {
				timeout := operationTimeout(req.Op)
				if req.Op == "ask" {
					timeout += 5 * time.Second
				}
				_ = conn.SetDeadline(time.Now().Add(timeout))
				break
			}
			conn.Close()
		}
		// No request bytes have been sent, so retrying cannot repeat an action.
		time.Sleep(100 * time.Millisecond)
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

func requestDaemonStart(dir string) (string, error) {
	conn, err := net.DialTimeout("unix", filepath.Join(dir, "start.sock"), 500*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := io.WriteString(conn, "start\n"); err != nil {
		return "", err
	}
	line, err := bufio.NewReaderSize(conn, 64).ReadSlice('\n')
	if err != nil {
		return "", err
	}
	switch string(line) {
	case "ok\n", "wait\n", "disabled\n", "error\n":
		return strings.TrimSpace(string(line)), nil
	default:
		return "", errors.New("invalid Oni startup response")
	}
}

func serve() error {
	if !oniEnabled() {
		return errDisabled
	}
	if os.Getenv("RYOKU_ONI_LIFELINE_FD") != "3" {
		return errors.New("Oni must be started by the Ryoku shell")
	}
	lifeline := os.NewFile(3, "Oni shell lifeline")
	if lifeline == nil {
		return errors.New("Oni shell lifeline is unavailable")
	}
	defer lifeline.Close()
	info, err := lifeline.Stat()
	if err != nil || info.Mode()&(os.ModeNamedPipe|os.ModeSocket) == 0 {
		return errors.New("Oni shell lifeline is invalid")
	}
	dir, err := runtimeDir()
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0600)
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
	path := filepath.Join(dir, "daemon.sock")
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
	go func() {
		var b [1]byte
		_, _ = lifeline.Read(b[:])
		stop()
	}()
	err = serveListener(ctx, listener, func() bool { return oniEnabled() && lifelineActive(lifeline) }, idleTimeout, changes)
	if cleanupErr := desktopVisualCleanup(); cleanupErr != nil {
		return errors.Join(err, fmt.Errorf("remove desktop captures: %w", cleanupErr))
	}
	return err
}

func lifelineActive(f *os.File) bool {
	fd := int(f.Fd())
	if fd != 3 {
		return false
	}
	var read syscall.FdSet
	read.Bits[0] |= 1 << uint(fd)
	timeout := syscall.Timeval{}
	n, err := syscall.Select(fd+1, &read, nil, nil, &timeout)
	return err == nil && n == 0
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
			timeout := operationTimeout(req.Op)
			_ = conn.SetDeadline(time.Now().Add(timeout))
			job, finish := context.WithTimeout(ctx, timeout)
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

type contextResult struct {
	ClassificationStatus string         `json:"classification_status"`
	KnowledgeStatus      string         `json:"knowledge_status"`
	Machine              machineContext `json:"machine"`
	Knowledge            []knowledgeHit `json:"knowledge"`
	Guidance             []string       `json:"guidance"`
}

func dispatch(ctx context.Context, req request) (any, error) {
	switch req.Op {
	case "tool":
		if len(req.Args) == 0 || req.Text != "" {
			return nil, errors.New("invalid tool request")
		}
		return executeTool(ctx, req.Args)
	case "ask":
		if len(req.Args) != 0 || req.Text == "" {
			return nil, errors.New("invalid ask request")
		}
		return runAssistant(ctx, req.Text)
	case "context":
		if len(req.Args) != 0 || req.Text == "" {
			return nil, errors.New("invalid context request")
		}
		return localContext(ctx, req.Text)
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
