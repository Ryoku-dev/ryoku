// Package launch delivers section requests to the per-user market instance.
package launch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxSection = 4096
const deliveryTimeout = 5 * time.Second

// Instance owns the primary instance's listener and request queue.
type Instance struct {
	listener *net.UnixListener
	lock     *os.File
	path     string
	sections chan string
	wake     chan struct{}
	done     chan struct{}
	mu       sync.Mutex
	queue    []string
	clients  map[net.Conn]struct{}
	wg       sync.WaitGroup
	once     sync.Once
	closeErr error
}

// Acquire delivers initial to the primary. If primary is true, the caller owns
// the returned instance and must consume Sections and call Close. Otherwise the
// request has been acknowledged by the existing instance and instance is nil.
func Acquire(initial string) (instance *Instance, primary bool, err error) {
	if !validSection(initial) {
		return nil, false, errors.New("invalid section")
	}
	dir, err := runtimeDir()
	if err != nil {
		return nil, false, err
	}
	path := filepath.Join(dir, "market.sock")
	fd, err := syscall.Open(filepath.Join(dir, "market.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, false, fmt.Errorf("open instance lock: %w", err)
	}
	lock := os.NewFile(uintptr(fd), "market.lock")
	var st syscall.Stat_t
	if err = syscall.Fstat(fd, &st); err != nil || st.Mode&syscall.S_IFMT != syscall.S_IFREG || st.Uid != uint32(os.Getuid()) || st.Mode&0077 != 0 {
		lock.Close()
		return nil, false, errors.New("instance lock is not a private owned file")
	}
	deadline := time.Now().Add(deliveryTimeout)
	var last error
	for {
		err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			inst, e := startPrimary(lock, path, initial)
			if e != nil {
				lock.Close()
				return nil, false, e
			}
			return inst, true, nil
		}
		if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
			lock.Close()
			return nil, false, fmt.Errorf("lock instance: %w", err)
		}
		last = send(path, initial, deadline)
		if last == nil {
			lock.Close()
			return nil, false, nil
		}
		if time.Now().After(deadline) {
			lock.Close()
			return nil, false, fmt.Errorf("deliver section: %w", last)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func runtimeDir() (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(base) {
		return "", errors.New("XDG_RUNTIME_DIR must be an absolute path")
	}
	info, err := os.Lstat(base)
	if err != nil {
		return "", fmt.Errorf("runtime directory: %w", err)
	}
	if err = privateDir(info); err != nil {
		return "", fmt.Errorf("runtime directory: %w", err)
	}
	dir := filepath.Join(base, "ryomarket")
	if err = os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", fmt.Errorf("create instance directory: %w", err)
	}
	info, err = os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if err = privateDir(info); err != nil {
		return "", fmt.Errorf("instance directory: %w", err)
	}
	return dir, nil
}

func privateDir(info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm()&0077 != 0 || st.Uid != uint32(os.Getuid()) {
		return errors.New("not an owned private directory")
	}
	return nil
}

func validSection(s string) bool {
	return len(s) <= maxSection && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func startPrimary(lock *os.File, path, initial string) (*Instance, error) {
	if info, err := os.Lstat(path); err == nil {
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || info.Mode()&os.ModeSocket == 0 || st.Uid != uint32(os.Getuid()) {
			return nil, errors.New("refusing to remove non-owned socket path")
		}
		if err = os.Remove(path); err != nil {
			return nil, fmt.Errorf("remove stale socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen on instance socket: %w", err)
	}
	listener.SetUnlinkOnClose(false)
	if err = os.Chmod(path, 0600); err != nil {
		listener.Close()
		os.Remove(path)
		return nil, fmt.Errorf("protect instance socket: %w", err)
	}
	i := &Instance{listener: listener, lock: lock, path: path, sections: make(chan string), wake: make(chan struct{}, 1), done: make(chan struct{}), queue: []string{initial}, clients: make(map[net.Conn]struct{})}
	i.wg.Add(2)
	go i.accept()
	go i.deliver()
	return i, nil
}

// Sections yields the initial request first, followed by every acknowledged request.
func (i *Instance) Sections() <-chan string { return i.sections }

func (i *Instance) enqueue(s string) {
	i.mu.Lock()
	i.queue = append(i.queue, s)
	i.mu.Unlock()
	select {
	case i.wake <- struct{}{}:
	default:
	}
}

func (i *Instance) deliver() {
	defer i.wg.Done()
	defer close(i.sections)
	for {
		i.mu.Lock()
		if len(i.queue) == 0 {
			i.mu.Unlock()
			select {
			case <-i.wake:
				continue
			case <-i.done:
				return
			}
		}
		s := i.queue[0]
		i.mu.Unlock()
		select {
		case i.sections <- s:
			i.mu.Lock()
			i.queue[0] = ""
			i.queue = i.queue[1:]
			i.mu.Unlock()
		case <-i.done:
			return
		}
	}
}

func (i *Instance) accept() {
	defer i.wg.Done()
	for {
		conn, err := i.listener.Accept()
		if err != nil {
			return
		}
		i.mu.Lock()
		select {
		case <-i.done:
			i.mu.Unlock()
			conn.Close()
			return
		default:
		}
		i.clients[conn] = struct{}{}
		i.wg.Add(1)
		i.mu.Unlock()
		go i.receive(conn)
	}
}

func (i *Instance) receive(conn net.Conn) {
	defer i.wg.Done()
	defer func() { i.mu.Lock(); delete(i.clients, conn); i.mu.Unlock(); conn.Close() }()
	conn.SetDeadline(time.Now().Add(deliveryTimeout))
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return
	}
	n := binary.BigEndian.Uint32(header[:])
	if n > maxSection {
		return
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(conn, buf); err != nil || !validSection(string(buf)) {
		return
	}
	i.enqueue(string(buf))
	conn.Write([]byte{1})
}

func send(path, section string, deadline time.Time) error {
	conn, err := net.DialTimeout("unix", path, time.Until(deadline))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(deadline); err != nil {
		return err
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(section)))
	if _, err = conn.Write(header[:]); err != nil {
		return err
	}
	if _, err = io.WriteString(conn, section); err != nil {
		return err
	}
	var ack [1]byte
	if _, err = io.ReadFull(conn, ack[:]); err != nil {
		return err
	}
	if ack[0] != 1 {
		return errors.New("instance rejected section")
	}
	return nil
}

// Close stops delivery, removes the socket while retaining the lock, and releases it.
func (i *Instance) Close() error {
	i.once.Do(func() {
		close(i.done)
		i.closeErr = i.listener.Close()
		i.mu.Lock()
		for conn := range i.clients {
			conn.Close()
		}
		i.mu.Unlock()
		i.wg.Wait()
		if err := os.Remove(i.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			i.closeErr = errors.Join(i.closeErr, err)
		}
		i.closeErr = errors.Join(i.closeErr, i.lock.Close())
	})
	return i.closeErr
}
