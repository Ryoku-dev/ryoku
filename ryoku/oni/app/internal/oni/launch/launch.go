// Package launch keeps the Oni app to one window per user: the first launch
// owns a lock and a socket, and a later launch hands it a route and exits.
package launch

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxRoute        = 512
	deliveryTimeout = 3 * time.Second
)

// Instance is the first launch: it hears the routes later launches send.
type Instance struct {
	listener net.Listener
	lock     *os.File
	path     string
	routes   chan string
	done     chan struct{}
}

// Acquire makes this launch the app's one instance, or, when another already
// is, hands it route and reports primary false. The primary must Close.
func Acquire(route string) (instance *Instance, primary bool, err error) {
	if !validRoute(route) {
		return nil, false, errors.New("the route is not a line of text")
	}
	dir, err := runtimeDir()
	if err != nil {
		return nil, false, err
	}
	path := filepath.Join(dir, "app.sock")
	fd, err := syscall.Open(filepath.Join(dir, "app.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("open the instance lock: %w", err)
	}
	lock := os.NewFile(uintptr(fd), "app.lock")
	deadline := time.Now().Add(deliveryTimeout)
	for {
		err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			instance, err := listen(lock, path)
			if err != nil {
				lock.Close()
				return nil, false, err
			}
			return instance, true, nil
		}
		if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
			lock.Close()
			return nil, false, fmt.Errorf("lock the instance: %w", err)
		}
		// the lock is held: its holder is listening, or about to be
		if err = send(path, route); err == nil {
			lock.Close()
			return nil, false, nil
		}
		if time.Now().After(deadline) {
			lock.Close()
			return nil, false, fmt.Errorf("the running Oni window did not take the request: %w", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// runtimeDir is the app's own directory under the user's runtime directory.
// It is not onid's: the daemon checks what lives in its own.
func runtimeDir() (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(base) {
		return "", errors.New("XDG_RUNTIME_DIR is not set, so the app cannot tell whether it is already open")
	}
	dir := filepath.Join(base, "ryoni-app")
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", fmt.Errorf("create the instance directory: %w", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm()&0o077 != 0 || st.Uid != uint32(os.Getuid()) {
		return "", fmt.Errorf("the instance directory %s is not private to this user", dir)
	}
	return dir, nil
}

func validRoute(route string) bool {
	return len(route) <= maxRoute && utf8.ValidString(route) && strings.IndexFunc(route, unicode.IsControl) < 0
}

func listen(lock *os.File, path string) (*Instance, error) {
	// a socket left by a launch that died is ours to replace: we hold the lock
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the stale instance socket: %w", err)
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen for later launches: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return nil, err
	}
	i := &Instance{listener: listener, lock: lock, path: path, routes: make(chan string, 8), done: make(chan struct{})}
	go i.accept()
	return i, nil
}

// Routes yields each route a later launch sent.
func (i *Instance) Routes() <-chan string { return i.routes }

func (i *Instance) accept() {
	defer close(i.routes)
	for {
		conn, err := i.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(deliveryTimeout))
			line, err := bufio.NewReaderSize(conn, maxRoute+2).ReadString('\n')
			if err != nil {
				return
			}
			route := strings.TrimSuffix(line, "\n")
			if !validRoute(route) {
				return
			}
			select {
			case i.routes <- route:
				_, _ = conn.Write([]byte("ok\n"))
			case <-i.done:
			}
		}()
	}
}

// Close stops listening and frees the lock for the next launch.
func (i *Instance) Close() error {
	close(i.done)
	err := i.listener.Close()
	_ = os.Remove(i.path)
	if lockErr := i.lock.Close(); err == nil {
		err = lockErr
	}
	return err
}

// send hands a route to the running instance and waits for it to take it.
func send(path, route string) error {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(deliveryTimeout))
	if _, err := conn.Write([]byte(route + "\n")); err != nil {
		return err
	}
	reply, err := bufio.NewReaderSize(conn, 8).ReadString('\n')
	if err != nil {
		return err
	}
	if reply != "ok\n" {
		return errors.New("the running window sent an unexpected reply")
	}
	return nil
}
