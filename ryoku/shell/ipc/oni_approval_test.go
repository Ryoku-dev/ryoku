package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// oniQuickshell is the test binary under the name qs, so the kernel reports
// it as a quickshell process.
func oniQuickshell(t *testing.T) string {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "qs")
	if os.Link(binary, path) == nil {
		return path
	}
	in, err := os.Open(binary)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// oniBusSocket serves d's bus on a real unix socket, which carries the
// caller's credentials as the live control socket does.
func oniBusSocket(t *testing.T, d *daemon) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bus.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go d.handle(conn)
		}
	}()
	return path
}

type oniAnswerReply struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// oniAnswerFromQuickshell runs a qs process that calls oni.approval.answer,
// registered as the supervised shell first when supervised is set.
func oniAnswerFromQuickshell(t *testing.T, d *daemon, qs, bus string, supervised bool, args string) oniAnswerReply {
	t.Helper()
	record := filepath.Join(t.TempDir(), "reply")
	cmd := exec.Command(qs, "-test.run=^TestOniStartHelper$")
	cmd.Env = append(os.Environ(), "ONI_START_HELPER=1", "ONI_HELPER_MODE=qs", "ONI_HELPER_BUS="+bus, "ONI_HELPER_CALL="+args, "ONI_HELPER_RECORD="+record)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if supervised {
		d.mu.Lock()
		d.proc["shell"] = cmd
		d.mu.Unlock()
		defer func() {
			d.mu.Lock()
			delete(d.proc, "shell")
			d.mu.Unlock()
		}()
	}
	_, _ = io.WriteString(stdin, "go\n")
	if err := cmd.Wait(); err != nil {
		t.Fatalf("quickshell caller: %v", err)
	}
	var reply oniAnswerReply
	body, err := os.ReadFile(record)
	if err != nil || json.Unmarshal(body, &reply) != nil {
		t.Fatalf("no reply recorded: %s, %v", body, err)
	}
	return reply
}

func TestOniApprovalAnswerOnlyFromSupervisedShell(t *testing.T) {
	s := &oniService{enabled: true}
	d := &daemon{oni: s, proc: map[string]*exec.Cmd{}}
	d.startOni()
	_, onid, reader := oniTestLink(t, s.board, nil, nil)
	id := strings.Repeat("9", 32)
	oniSendLine(t, onid, oniApprovalLine(id, time.Now().Add(time.Minute).Unix(), "once", "session", "deny"))
	oniWait(t, func() bool { return len(oniPendingIDs(t, s.board)) == 1 })
	bus := oniBusSocket(t, d)
	qs := oniQuickshell(t)
	args := fmt.Sprintf(`{"id":%q,"verdict":"session"}`, id)

	if reply := oniAnswerFromQuickshell(t, d, qs, bus, false, args); reply.OK || reply.Error != errOniApprovalCaller.Error() {
		t.Fatalf("an unsupervised quickshell answered: %+v", reply)
	}

	conn, err := net.Dial("unix", bus)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(conn, "bus {\"v\":1,\"client\":\"shell\",\"pid\":%d}\n{\"op\":\"call\",\"id\":1,\"method\":\"oni.approval.answer\",\"args\":%s}\n", os.Getpid(), args)
	lines := bufio.NewReader(conn)
	for {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(line, `"op":"reply"`) {
			if !strings.Contains(line, errOniApprovalCaller.Error()) {
				t.Fatalf("a process that is not quickshell answered: %s", line)
			}
			break
		}
	}

	piped := shellHello(t, d)
	piped.send(map[string]any{"op": "call", "id": 2, "method": "oni.approval.answer", "args": json.RawMessage(args)})
	if reply := piped.next(); reply.OK || reply.Error != errOniApprovalCaller.Error() {
		t.Fatalf("an unidentified connection answered: %+v", reply)
	}
	if _, err := d.callHandler("oni.approval.answer")(json.RawMessage(args)); err == nil {
		t.Fatal("the control socket path answered an approval")
	}

	if reply := oniAnswerFromQuickshell(t, d, qs, bus, true, fmt.Sprintf(`{"id":%q,"verdict":"always"}`, id)); reply.OK || reply.Error != errOniApprovalVerdict.Error() {
		t.Fatalf("an unoffered verdict was accepted: %+v", reply)
	}
	if ids := oniPendingIDs(t, s.board); len(ids) != 1 {
		t.Fatalf("a refused answer changed the approvals: %v", ids)
	}
	if reply := oniAnswerFromQuickshell(t, d, qs, bus, true, args); !reply.OK {
		t.Fatalf("the supervised shell could not answer: %+v", reply)
	}
	if line := oniReadLine(t, onid, reader); line != `{"t":"answer","id":"`+id+`","verdict":"session"}` {
		t.Fatalf("onid heard %s", line)
	}
	if ids := oniPendingIDs(t, s.board); len(ids) != 0 {
		t.Fatalf("answered approval still pending: %v", ids)
	}
}
