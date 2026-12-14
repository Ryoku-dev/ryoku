package doctor

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"ryoku-cli/internal/findings"
	"ryoku-cli/internal/updater"

	i18n "ryoku-i18n"
)

// `ryoku doctor --events` is the same run for a window instead of a terminal:
// JSON lines on stdout, and a password on stdin when something asks for one.
//
// Three processes, each for a reason. The front is the one the window starts
// and may kill. The host sits in its own session holding the pseudo terminal,
// so closing the window never cuts a package install in half. The run itself
// is a plain `ryoku doctor` on that terminal, which keeps sudo's own rules.

// event is one line of the stream.
type event struct {
	Event   string            `json:"event"` // start | checking | finding | line | password | done
	Total   int               `json:"total,omitempty"`
	At      int               `json:"at,omitempty"` // which check, from 1
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name,omitempty"`
	Finding *findings.Finding `json:"finding,omitempty"`
	Text    string            `json:"text,omitempty"`
	Again   bool              `json:"again,omitempty"` // the last password was refused
	OK      bool              `json:"ok,omitempty"`
}

// eventWriter reports a run's progress to the host. A nil one reports nothing,
// so a terminal run takes the same path.
type eventWriter struct {
	mu    sync.Mutex
	out   *json.Encoder
	ended bool // "done" is the last line, whatever still prints
}

func (w *eventWriter) send(e event) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ended {
		return
	}
	w.ended = e.Event == "done"
	_ = w.out.Encode(e)
}

func (w *eventWriter) start(total int) { w.send(event{Event: "start", Total: total}) }
func (w *eventWriter) checking(r reconciler, i int) {
	if w != nil {
		w.send(event{Event: "checking", At: i + 1, ID: r.id(), Name: r.name})
	}
}
func (w *eventWriter) finding(f finding) {
	saved := f.saved()
	w.send(event{Event: "finding", Finding: &saved})
}

const eventFDEnv = "RYOKU_DOCTOR_EVENT_FD"

// openEventWriter picks up the host's pipe. The descriptor and its name stop
// here: a desktop daemon this run restarts must not hold the pipe open.
func openEventWriter() *eventWriter {
	if os.Getenv(eventFDEnv) != "3" {
		return nil
	}
	_ = os.Unsetenv(eventFDEnv)
	syscall.CloseOnExec(3)
	return &eventWriter{out: json.NewEncoder(os.NewFile(3, "doctor-events"))}
}

// streamEvents is the front (host false) or the host (host true).
func streamEvents(host bool, args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if !host {
		cmd := exec.Command(self, append([]string{"doctor", "--events-host"}, args...)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		return cmd.Run()
	}
	signal.Ignore(syscall.SIGPIPE, syscall.SIGHUP)
	return hostRun(exec.Command(self, append([]string{"doctor"}, args...)...), os.Stdin, os.Stdout)
}

// hostRun gives cmd a terminal and turns what happens there into events.
func hostRun(cmd *exec.Cmd, in io.Reader, stdout io.Writer) error {
	out := &eventWriter{out: json.NewEncoder(stdout)}
	fail := func(err error) error {
		out.send(event{Event: "done", Text: err.Error()})
		return err
	}
	master, slave, err := updater.OpenPTY()
	if err != nil {
		return fail(err)
	}
	defer master.Close()
	read, write, err := os.Pipe()
	if err != nil {
		slave.Close()
		return fail(err)
	}
	defer read.Close()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.ExtraFiles = []*os.File{write}
	cmd.Env = append(os.Environ(), eventFDEnv+"=3")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	err = cmd.Start()
	slave.Close()
	write.Close()
	if err != nil {
		return fail(err)
	}

	var pipe sync.WaitGroup
	pipe.Add(1)
	go func() {
		defer pipe.Done()
		lines := bufio.NewScanner(read)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			var e event
			if json.Unmarshal(lines.Bytes(), &e) == nil {
				out.send(e)
			}
		}
	}()

	secret := &secretLine{in: make(chan string)}
	go func() {
		defer close(secret.in)
		lines := bufio.NewScanner(in)
		for lines.Scan() {
			secret.in <- lines.Text()
		}
	}()
	done := make(chan struct{})
	var asking sync.WaitGroup
	asking.Add(1)
	go func() { defer asking.Done(); secret.serve(master, out, done) }()
	printed := make(chan struct{})
	go func() { defer close(printed); secret.forward(master, out) }()

	err = cmd.Wait()
	close(done)
	asking.Wait()
	pipe.Wait()
	// The last lines are still on their way. A daemon the run restarted can
	// hold the terminal open for good, so this does not wait for its end.
	select {
	case <-printed:
	case <-time.After(500 * time.Millisecond):
	}
	e := event{Event: "done", OK: err == nil}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		e.Text = err.Error()
	}
	out.send(e)
	return nil
}

// secretLine carries a password from the window to whatever asked for it. A
// program reading one turns the terminal's echo off, which is what is watched:
// it needs no knowledge of sudo's wording, language or PAM modules.
type secretLine struct {
	in   chan string
	mu   sync.Mutex
	last string
}

func echoOff(tty *os.File) bool {
	var t syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, tty.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return e == 0 && t.Lflag&syscall.ECHO == 0 && t.Lflag&syscall.ICANON != 0
}

func (s *secretLine) serve(master *os.File, out *eventWriter, done chan struct{}) {
	const endOfInput = "\x04"
	refused, cancelled := false, false
	for {
		select {
		case <-done:
			return
		case <-time.After(150 * time.Millisecond):
		}
		if !echoOff(master) {
			continue
		}
		answer := ""
		if !cancelled {
			out.send(event{Event: "password", Again: refused})
			select {
			case <-done:
				return
			case answer = <-s.in:
			}
		}
		// An empty answer, or a window that went away, declines this and every
		// later request of the run; each one then fails as sudo reports it.
		if answer == "" {
			cancelled = true
			_, _ = master.WriteString(endOfInput)
		} else {
			s.mu.Lock()
			s.last = answer
			s.mu.Unlock()
			_, _ = master.WriteString(answer + "\n")
			refused = true
		}
		time.Sleep(300 * time.Millisecond)
	}
}

var terminalCodes = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07]*\x07|[@-_])`)

// forward sends what the run printed, line by line. The password never shows:
// the terminal does not echo it, and a line repeating it is dropped anyway.
func (s *secretLine) forward(master *os.File, out *eventWriter) {
	lines := bufio.NewReader(master)
	for {
		raw, err := lines.ReadString('\n')
		raw = strings.TrimRight(raw, "\r\n")
		text := strings.TrimSpace(terminalCodes.ReplaceAllString(raw[strings.LastIndexByte(raw, '\r')+1:], ""))
		s.mu.Lock()
		leaked := s.last != "" && strings.Contains(text, s.last)
		s.mu.Unlock()
		if text != "" && !leaked {
			out.send(event{Event: "line", Text: text})
		}
		if err != nil {
			return
		}
	}
}

// printPending answers the Hub's Home from the saved run: how many problems are
// there that doctor can repair or that failed. A warning alone does not call.
func printPending() error {
	run, err := findings.Load()
	if err != nil {
		return nil
	}
	count := 0
	for _, f := range run.Open() {
		if f.Status != "warn" {
			count++
		}
	}
	if count > 0 {
		fmt.Printf("{\"pending\":true,\"args\":[\"%d\"]}\n", count)
	}
	return nil
}

// askRyoni opens what is wrong with Doctor, the bot Ryoni ships on a Ryoku
// desktop. about is "update" after a failed update; without it Doctor gets the
// open findings of the last check.
func askRyoni(args []string) error {
	about := "checks"
	if len(args) > 1 || len(args) == 1 && args[0] != "update" {
		return errors.New(i18n.T("use `ryoku doctor --ask`, or `ryoku doctor --ask update` after a failed update"))
	}
	if len(args) == 1 {
		about = args[0]
	}
	engine, err := exec.LookPath("ryoku-ryoni-engine")
	if err != nil {
		return errors.New(i18n.T("Doctor lives in Ryoni, which is not installed. Add it from Ryoku Settings, Ryoku apps."))
	}
	if _, err := findings.Load(); err != nil && about == "checks" {
		found := runReconcilers(true)
		saveFindings(found, time.Now(), false)
	}
	request, _ := json.Marshal(map[string]string{"op": "doctor-start", "about": about})
	cmd := exec.Command(engine, "rpc")
	cmd.Stdin = strings.NewReader(string(request))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	body, err := cmd.Output()
	if said := strings.TrimSpace(stderr.String()); err != nil && said != "" && said != "Unknown Ryoni operation." {
		return errors.New(said)
	}
	var reply struct {
		ThreadID string `json:"threadId"`
	}
	if err != nil || json.Unmarshal(body, &reply) != nil || reply.ThreadID == "" {
		return errors.New(i18n.T("this version of Ryoni has no Doctor yet. Update Ryoni in Ryoku Settings, Ryoku apps, then try again."))
	}
	// Through ryoku-host app, so Ryoni is not counted inside whatever asked.
	window := exec.Command("ryoku-host", "app", "--label", "ryoni", "--", "ryoku-ryoni", "doctor", reply.ThreadID)
	window.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := window.Start(); err != nil {
		return err
	}
	return window.Process.Release()
}
