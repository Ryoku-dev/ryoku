// Package run starts a program with Kura items in its environment, for an
// approved use. It is one of the three ways a stored value leaves the keeper.
//
// The program's environment is set here, and the caller picks only its
// terminal and locale variables: a fixed system PATH, HOME, USER, LOGNAME and
// XDG_RUNTIME_DIR of the keeper's own user, those caller variables, and the
// items. Anything else a program needs is stored in Kura as a variable. Every
// byte the program prints passes through one scrubber over all of the run's
// items, which replaces the forms of each value it knows (values shorter than
// six bytes are left alone, since they would match ordinary text), and this
// package puts no value in argv, an error or a log. The program itself holds
// the values, though, and can send them wherever it is able to.
//
// The program starts in the caller's working directory, since a bound program
// needs its project, and it reads its settings from that directory. A program
// that runs commands named in its settings (a task runner, a build tool, git
// with hooks) hands the values to whoever wrote those settings.
package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"ryoku/oni/internal/kura/connect"
)

// Secret is one variable placed in the program's environment.
type Secret struct {
	Name  string
	Value []byte
}

// TTY is a terminal size in character cells.
type TTY struct{ Cols, Rows int }

// Spec describes one run.
type Spec struct {
	// Program is the absolute path named by the matched binding; it is never
	// looked up on PATH.
	Program string
	// PinSHA256, when set, is the hex SHA-256 the file must have. The store
	// pins exactly the programs the user could change, and such a program
	// runs from a sealed copy of the bytes that were hashed. A program with
	// no pin was found changeable only by root, so it runs from its path:
	// the user cannot rewrite it between a check and the start. A pin covers
	// this one file: a pinned script that loads other files runs whatever
	// those hold.
	PinSHA256 string
	// Args are the arguments after the program name.
	Args      []string
	Dir       string
	CallerEnv []string
	Secrets   []Secret
	// TTY, when set, runs the program on a pseudo-terminal of that size.
	TTY *TTY
	// Wrap, when set, turns the final argv into the argv actually started
	// (the shield). Its first element must be an absolute path.
	Wrap func(argv, env []string) []string
}

// drainGrace bounds how long output is still read after the program and its
// process group are gone, for a descendant that left the group holding the
// output open.
const drainGrace = 2 * time.Second

// pinnedFD is where the hashed program file lands in the child.
const pinnedFD = 3

// account is who a run is. HOME, USER and LOGNAME never come from the
// caller. HOME is the keeper's own, the directory the shield hides secrets
// under, so a run and its shield agree on where home is; the user database
// answers when the keeper was started without one.
var account = sync.OnceValues(func() (string, string) {
	home, name := "", ""
	if u, err := user.Current(); err == nil {
		home, name = u.HomeDir, u.Username
	}
	if own := os.Getenv("HOME"); filepath.IsAbs(own) {
		home = filepath.Clean(own)
	}
	return home, name
})

// Run starts the program, relays stdin and the scrubbed output, and returns
// the program's exit status (128 plus the signal number when a signal ended
// it). A non-zero status is not an error. Cancelling ctx kills the program's
// whole process group and returns ctx's error.
func Run(ctx context.Context, spec Spec, stdin io.Reader, stdout, stderr io.Writer, resize <-chan TTY) (int, error) {
	if !filepath.IsAbs(spec.Program) || filepath.Clean(spec.Program) != spec.Program {
		return -1, fmt.Errorf("The program %q is not a clean absolute path.", spec.Program)
	}
	if err := checkSecrets(spec.Secrets); err != nil {
		return -1, err
	}
	scrubber := connect.NewScrubber(scrubbed(spec.Secrets), connect.ScrubOptions{Quiet: connect.DefaultQuiet})
	if err := ctx.Err(); err != nil {
		return -1, err
	}
	home, name := account()
	if home == "" || name == "" {
		return -1, errors.New("Cannot find the home directory of the user Kura runs as.")
	}
	env := Environment(spec.CallerEnv, spec.Secrets, home, name, os.Getenv("XDG_RUNTIME_DIR"))

	path, argv0 := spec.Program, spec.Program
	var extra []*os.File
	if spec.PinSHA256 != "" {
		file, err := sealedCopy(spec.Program, spec.PinSHA256)
		if err != nil {
			return -1, err
		}
		defer file.Close()
		extra = []*os.File{file}
		path = "/proc/self/fd/" + strconv.Itoa(pinnedFD)
	}
	argv := append([]string{path}, spec.Args...)
	if spec.Wrap != nil {
		argv = spec.Wrap(argv, env)
		if len(argv) == 0 || !filepath.IsAbs(argv[0]) {
			return -1, errors.New("The shield did not give an absolute program to start.")
		}
		path, argv0 = argv[0], argv[0]
	}
	cmd := &exec.Cmd{
		Path:       path,
		Args:       append([]string{argv0}, argv[1:]...),
		Env:        env,
		Dir:        spec.Dir,
		ExtraFiles: extra,
	}

	var s *session
	var err error
	if spec.TTY != nil {
		s, err = terminalSession(cmd, *spec.TTY)
	} else {
		s, err = pipeSession(cmd)
	}
	if err != nil {
		return -1, err
	}
	return s.run(ctx, spec.Program, scrubber, stdin, stdout, stderr, resize)
}

// scrubbed lists the run's secrets for its scrubber, shown by variable name.
func scrubbed(secrets []Secret) []connect.Secret {
	out := make([]connect.Secret, len(secrets))
	for i, s := range secrets {
		out[i] = connect.Secret{Name: s.Name, Value: s.Value}
	}
	return out
}

// session holds the parent's ends of the program's standard streams.
type session struct {
	cmd *exec.Cmd
	// childEnds are closed in the parent once the program has started.
	childEnds []*os.File
	// input receives stdin; output and errput are read for stdout and stderr.
	// In terminal mode input and output are the master and errput is nil.
	input, output, errput *os.File
	terminal              bool
}

func pipeSession(cmd *exec.Cmd) (*session, error) {
	files := make([]*os.File, 0, 6)
	fail := func(err error) (*session, error) {
		for _, f := range files {
			f.Close()
		}
		return nil, fmt.Errorf("Cannot create the program's pipes: %v.", err)
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	files = append(files, inR, inW)
	outR, outW, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	files = append(files, outR, outW)
	errR, errW, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = inR, outW, errW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	return &session{cmd: cmd, childEnds: []*os.File{inR, outW, errW}, input: inW, output: outR, errput: errR}, nil
}

func terminalSession(cmd *exec.Cmd, size TTY) (*session, error) {
	master, child, err := openPTY(size)
	if err != nil {
		return nil, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = child, child, child
	// A new session makes the program the leader of its own process group
	// and lets the terminal become its controlling terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0, Pdeathsig: syscall.SIGKILL}
	return &session{cmd: cmd, childEnds: []*os.File{child}, input: master, output: master, terminal: true}, nil
}

func (s *session) closeAll() {
	for _, f := range s.childEnds {
		f.Close()
	}
	s.input.Close()
	s.output.Close()
	if s.errput != nil {
		s.errput.Close()
	}
}

func (s *session) run(ctx context.Context, program string, scrubber *connect.Scrubber, stdin io.Reader, stdout, stderr io.Writer, resize <-chan TTY) (int, error) {
	// Pdeathsig follows the thread that forked the child, so that thread is
	// held until the child has been reaped.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := s.cmd.Start(); err != nil {
		s.closeAll()
		return -1, fmt.Errorf("Cannot start %s: %v.", program, cause(err))
	}
	for _, f := range s.childEnds {
		f.Close()
	}
	pid := s.cmd.Process.Pid

	var failMu sync.Mutex
	var failure error
	fail := func(err error) {
		failMu.Lock()
		if failure == nil {
			failure = err
		}
		failMu.Unlock()
		killGroup(pid)
	}

	// One lock over both destinations: the scrubber may release a held tail
	// from a timer, and the caller's stdout and stderr may be one writer.
	var outMu sync.Mutex
	streams := []struct {
		from *os.File
		to   io.WriteCloser
	}{{s.output, scrubber.Writer(serial{&outMu, stdout})}}
	if s.errput != nil {
		streams = append(streams, struct {
			from *os.File
			to   io.WriteCloser
		}{s.errput, scrubber.Writer(serial{&outMu, stderr})})
	}
	pumped := make(chan struct{}, len(streams))
	for _, stream := range streams {
		go func() {
			defer func() { pumped <- struct{}{} }()
			if err := copyOutput(stream.to, stream.from, s.terminal); err != nil {
				fail(err)
			}
		}()
	}

	done := make(chan struct{})
	go s.feed(stdin, done)
	if s.terminal && resize != nil {
		go s.follow(resize, done)
	}
	go func() {
		select {
		case <-ctx.Done():
			killGroup(pid)
		case <-done:
		}
	}()

	// The leader stays a zombie until the group is killed, so its pid cannot
	// be reused as a group id by the time the kill is sent.
	var info unix.Siginfo
	for {
		err := unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	killGroup(pid)
	s.cmd.Wait()
	close(done)

	timer := time.NewTimer(drainGrace)
	for range streams {
		select {
		case <-pumped:
		case <-timer.C:
			s.output.Close()
			if s.errput != nil {
				s.errput.Close()
			}
			<-pumped
		}
	}
	timer.Stop()
	s.closeAll()
	for _, stream := range streams {
		if err := stream.to.Close(); err != nil {
			fail(err)
		}
	}

	status := s.cmd.ProcessState.Sys().(syscall.WaitStatus)
	exit := status.ExitStatus()
	if status.Signaled() {
		exit = 128 + int(status.Signal())
	}
	if err := ctx.Err(); err != nil {
		return exit, err
	}
	return exit, failure
}

// feed relays stdin to the program. At the end of stdin a pipe is closed and
// a terminal receives its end-of-file character, after a second one when the
// last line was not finished. A feed still blocked on stdin when the program
// ends stays blocked until the caller's reader returns; its writes then fail.
func (s *session) feed(stdin io.Reader, done <-chan struct{}) {
	if stdin == nil {
		if !s.terminal {
			s.input.Close()
		}
		return
	}
	buf := make([]byte, 32*1024)
	last := byte('\n')
	for {
		n, err := stdin.Read(buf)
		if n > 0 {
			if _, werr := s.input.Write(buf[:n]); werr != nil {
				return
			}
			last = buf[n-1]
		}
		if err != nil {
			break
		}
	}
	select {
	case <-done:
		return
	default:
	}
	if !s.terminal {
		s.input.Close()
		return
	}
	var eof byte
	withFD(s.input, func(fd int) { eof = eofByte(fd) })
	end := []byte{eof}
	if last != '\n' {
		end = append(end, eof)
	}
	s.input.Write(end)
}

func (s *session) follow(resize <-chan TTY, done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case size, ok := <-resize:
			if !ok {
				return
			}
			withFD(s.input, func(fd int) { setSize(fd, size) })
		}
	}
}

// copyOutput moves one stream into its scrubber. A terminal reports the
// program side closing as EIO, and a stream closed after the drain grace
// reports ErrClosed; both are a normal end.
func copyOutput(to io.Writer, from *os.File, terminal bool) error {
	buf := make([]byte, 32*1024)
	for {
		n, err := from.Read(buf)
		if n > 0 {
			if _, werr := to.Write(buf[:n]); werr != nil {
				return fmt.Errorf("Cannot pass on the program's output: %v.", werr)
			}
		}
		switch {
		case err == nil:
		case errors.Is(err, io.EOF), errors.Is(err, os.ErrClosed), terminal && errors.Is(err, unix.EIO):
			return nil
		default:
			return fmt.Errorf("Cannot read the program's output: %v.", cause(err))
		}
	}
}

// withFD runs fn on f's descriptor without taking it out of the poller, which
// f.Fd would do.
func withFD(f *os.File, fn func(int)) {
	if conn, err := f.SyscallConn(); err == nil {
		conn.Control(func(fd uintptr) { fn(int(fd)) })
	}
}

func killGroup(pid int) {
	unix.Kill(-pid, unix.SIGKILL)
}

// cause drops the path an fs error repeats, since messages already name it.
func cause(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

// serial writes to w under a lock shared by both output streams.
type serial struct {
	mu *sync.Mutex
	w  io.Writer
}

func (s serial) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}
