package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// oniLinkLineMax is the longest line either side of the supervisor link may
// write, newline excluded.
const oniLinkLineMax = 64 * 1024

type oniLinkAnswer struct {
	T       string `json:"t"`
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
}

type oniLinkSession struct {
	T     string `json:"t"`
	State string `json:"state"`
}

// oniLink is the shell's end of the socketpair handed to onid as fd 4. It
// lives exactly as long as that onid: when either side closes it, every
// approval it carried is gone.
type oniLink struct {
	conn  net.Conn
	board *oniApprovals
	// wake hears the moment onid's bots next need it, and triggers what
	// to watch for their event schedules; nil ignores them.
	wake      func(time.Time)
	triggers  func(oniTriggerSet)
	writeMu   sync.Mutex
	done      chan struct{}
	closeOnce sync.Once
}

// oniNotify shows an onid notice the way the rest of the desktop raises one:
// through the notification server, by notify-send.
var oniNotify = func(level, title, body string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	icon := "dialog-information"
	if level == "warn" {
		icon = "dialog-warning"
	}
	args := []string{"--app-name=Oni", "--icon=" + icon, title}
	if body != "" {
		args = append(args, body)
	}
	_ = exec.CommandContext(ctx, "notify-send", args...).Run()
}

// startOniLink greets onid and serves the link until it closes. A nil board
// leaves approvals and status unshown, for a service the daemon never wired.
func startOniLink(conn net.Conn, board *oniApprovals, presence *stateTopic, sleeping func() bool, wake func(time.Time), triggers func(oniTriggerSet)) *oniLink {
	l := &oniLink{conn: conn, board: board, wake: wake, triggers: triggers, done: make(chan struct{})}
	if board != nil {
		board.linkStarted()
	}
	go l.read()
	_ = l.send(struct {
		T string `json:"t"`
		V int    `json:"v"`
	}{T: "hello", V: 1})
	if presence != nil {
		go l.watchSession(presence, sleeping)
	}
	return l
}

type oniLinkGate struct {
	T         string `json:"t"`
	On        bool   `json:"on"`
	Port      int    `json:"port,omitempty"`
	Listeners int    `json:"listeners,omitempty"`
}

// sendGate hands a running onid the Gate's listeners, or tells it the Gate is
// off when fds is empty. The descriptors ride the same sendmsg as their line
// and nothing else does, so onid pairs them with the line exactly.
func (l *oniLink) sendGate(port int, fds []int32) error {
	message := oniLinkGate{T: "gate", On: len(fds) > 0}
	var rights []byte
	if message.On {
		message.Port, message.Listeners = port, len(fds)
		ints := make([]int, len(fds))
		for i, fd := range fds {
			ints[i] = int(fd)
		}
		rights = syscall.UnixRights(ints...)
	}
	line, err := json.Marshal(message)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	unixConn, ok := l.conn.(*net.UnixConn)
	if !ok {
		return net.ErrClosed
	}
	select {
	case <-l.done:
		return net.ErrClosed
	default:
	}
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	_ = l.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	n, oobn, err := unixConn.WriteMsgUnix(line, rights, nil)
	if err == nil && (n != len(line) || oobn != len(rights)) {
		err = io.ErrShortWrite
	}
	if err != nil {
		l.close()
	}
	return err
}

func (l *oniLink) send(message any) error {
	line, err := json.Marshal(message)
	if err != nil {
		return err
	}
	select {
	case <-l.done:
		return net.ErrClosed
	default:
	}
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	_ = l.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := l.conn.Write(append(line, '\n')); err != nil {
		l.close()
		return err
	}
	return nil
}

func (l *oniLink) close() {
	l.closeOnce.Do(func() {
		close(l.done)
		_ = l.conn.Close()
		if l.board != nil {
			l.board.linkClosed(l)
		}
	})
}

func (l *oniLink) read() {
	defer l.close()
	reader := bufio.NewReaderSize(l.conn, oniLinkLineMax+1)
	for {
		line, err := reader.ReadSlice('\n')
		if err != nil {
			return
		}
		if !l.handle(bytes.TrimSpace(line)) {
			return
		}
	}
}

// handle reports false for a line that breaks the protocol, which ends the link.
func (l *oniLink) handle(line []byte) bool {
	if len(line) == 0 {
		return true
	}
	if line[0] != '{' || !json.Valid(line) {
		return false
	}
	var head struct {
		T string `json:"t"`
	}
	if json.Unmarshal(line, &head) != nil {
		return false
	}
	switch head.T {
	case "hello":
		var hello struct {
			V int `json:"v"`
		}
		return json.Unmarshal(line, &hello) == nil && hello.V == 1
	case "approval":
		var request oniApprovalRequest
		if json.Unmarshal(line, &request) != nil || !request.valid() {
			return false
		}
		if l.board != nil {
			l.board.add(l, request, line)
		}
	case "approval.end":
		var end struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(line, &end) != nil || end.ID == "" {
			return false
		}
		if l.board != nil {
			l.board.end(l, end.ID)
		}
	case "status":
		var status oniStatus
		if json.Unmarshal(line, &status) != nil || !status.valid() {
			return false
		}
		if l.board != nil {
			l.board.setStatus(status)
		}
	case "notice":
		var notice struct {
			Level string `json:"level"`
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if json.Unmarshal(line, &notice) != nil || (notice.Level != "info" && notice.Level != "warn") ||
			strings.TrimSpace(notice.Title) == "" || len(notice.Title) > 256 || len(notice.Body) > 4096 ||
			!utf8.ValidString(notice.Title) || !utf8.ValidString(notice.Body) {
			return false
		}
		go oniNotify(notice.Level, notice.Title, notice.Body)
	case "wake":
		var wake struct {
			At *int64 `json:"at"`
		}
		if json.Unmarshal(line, &wake) != nil || wake.At == nil || *wake.At < 0 {
			return false
		}
		if l.wake != nil {
			at := time.Time{}
			if *wake.At > 0 {
				at = time.UnixMilli(*wake.At)
			}
			l.wake(at)
		}
	case "triggers":
		var set oniTriggerSet
		if json.Unmarshal(line, &set) != nil || !set.valid() {
			return false
		}
		if set.Hooks == nil {
			set.Hooks = []oniHookWatch{}
		}
		if set.Events == nil {
			set.Events = []oniEventWatch{}
		}
		if l.triggers != nil {
			l.triggers(set)
		}
	}
	return true
}

// sendFire tells onid that the moment its bots asked for has come.
func (l *oniLink) sendFire() error {
	return l.send(struct {
		T string `json:"t"`
	}{T: "fire"})
}

// watchSession tells onid when the screen locks, unlocks or locks for a
// suspend, read from the presence topic the lockscreen already drives. A link
// that starts unlocked says nothing: onid starts out assuming an open session.
func (l *oniLink) watchSession(presence *stateTopic, sleeping func() bool) {
	sub := presence.subscribe()
	defer presence.unsubscribe(sub)
	last := ""
	for {
		select {
		case <-l.done:
			return
		case frame := <-sub.frames:
			var state presenceFrame
			if json.Unmarshal(frame, &state) != nil {
				continue
			}
			next := "unlocked"
			if state.Locked {
				next = "locked"
				if sleeping != nil && sleeping() {
					next = "suspending"
				}
			}
			if next == last || (last == "" && next == "unlocked") {
				last = next
				continue
			}
			last = next
			if l.send(oniLinkSession{T: "session", State: next}) != nil {
				return
			}
		}
	}
}
