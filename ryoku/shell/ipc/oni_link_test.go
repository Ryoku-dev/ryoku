package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// oniTestLink connects a link to a socket the test drives as onid, after
// reading the shell's greeting.
func oniTestLink(t *testing.T, board *oniApprovals, presence *stateTopic, sleeping func() bool) (*oniLink, net.Conn, *bufio.Reader) {
	t.Helper()
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	conns := make([]net.Conn, 2)
	for i, fd := range pair {
		file := os.NewFile(uintptr(fd), "link")
		conn, err := net.FileConn(file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		conns[i] = conn
	}
	link := startOniLink(conns[0], board, presence, sleeping, nil, nil)
	t.Cleanup(func() {
		link.close()
		_ = conns[1].Close()
	})
	reader := bufio.NewReader(conns[1])
	if hello := oniReadLine(t, conns[1], reader); hello != `{"t":"hello","v":1}` {
		t.Fatalf("shell greeting: %s", hello)
	}
	return link, conns[1], reader
}

func oniSendLine(t *testing.T, conn net.Conn, line string) {
	t.Helper()
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(line + "\n")); err != nil {
		t.Fatal(err)
	}
}

func oniReadLine(t *testing.T, conn net.Conn, reader *bufio.Reader) string {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("reading the link: %v", err)
	}
	return strings.TrimSpace(line)
}

func oniApprovalLine(id string, expires int64, options ...string) string {
	body, _ := json.Marshal(map[string]any{
		"t": "approval", "id": id, "kind": "tool", "title": "Run a command", "subject": "du -sh /home",
		"detail": []string{"in /home"}, "risk": "normal", "requester": "claude", "options": options, "expires": expires,
	})
	return string(body)
}

func oniTopicLast(topic *stateTopic) []byte {
	topic.mu.Lock()
	defer topic.mu.Unlock()
	return topic.last
}

func oniPendingIDs(t *testing.T, board *oniApprovals) []string {
	t.Helper()
	var frame struct {
		Pending []struct {
			ID string `json:"id"`
		} `json:"pending"`
	}
	if err := json.Unmarshal(oniTopicLast(board.topic), &frame); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(frame.Pending))
	for _, p := range frame.Pending {
		ids = append(ids, p.ID)
	}
	return ids
}

func oniLinkClosed(link *oniLink) bool {
	select {
	case <-link.done:
		return true
	default:
		return false
	}
}

func TestOniLinkCloseClearsApprovals(t *testing.T) {
	d := &daemon{}
	board := newOniApprovals(d, nil)
	link, onid, _ := oniTestLink(t, board, nil, nil)
	expires := time.Now().Add(time.Minute).Unix()
	first, second := strings.Repeat("1", 32), strings.Repeat("2", 32)
	oniSendLine(t, onid, oniApprovalLine(first, expires, "once", "deny"))
	oniSendLine(t, onid, `{"t":"status","gate":"active","kura":"unlocked","pending":2,"harness":"claude","wired":1}`)
	oniSendLine(t, onid, oniApprovalLine(second, expires, "once"))
	oniWait(t, func() bool { return len(oniPendingIDs(t, board)) == 2 })
	var raw struct {
		Pending []map[string]any `json:"pending"`
	}
	if err := json.Unmarshal(oniTopicLast(board.topic), &raw); err != nil || raw.Pending[0]["t"] != "approval" || raw.Pending[0]["requester"] != "claude" {
		t.Fatalf("approval not published as received: %s", oniTopicLast(board.topic))
	}
	oniWait(t, func() bool {
		return string(oniTopicLast(board.statusTopic)) == `{"running":true,"gate":"active","kura":"unlocked","pending":2,"harness":"claude","wired":1,"gateBindError":"","startError":""}`
	})
	_ = onid.Close()
	oniWait(t, func() bool { return oniLinkClosed(link) && len(oniPendingIDs(t, board)) == 0 })
	if got := string(oniTopicLast(board.statusTopic)); got != `{"running":false,"gate":"","kura":"","pending":0,"harness":"","wired":0,"gateBindError":"","startError":""}` {
		t.Fatalf("status after onid left: %s", got)
	}
	if err := board.answer(first, "once"); err == nil {
		t.Fatal("answered an approval whose onid is gone")
	}
}

func TestOniLinkEndsOnBrokenLines(t *testing.T) {
	expires := time.Now().Add(time.Minute).Unix()
	for _, tc := range []struct {
		name string
		line string
	}{
		{"not json", `{"t":"approval",`},
		{"not an object", `["approval"]`},
		{"short id", `{"t":"approval","id":"abc","kind":"tool","title":"x","options":["once"],"expires":` + fmt.Sprint(expires) + `}`},
		{"unknown verdict", oniApprovalLine(strings.Repeat("d", 32), expires, "forever")},
		{"bad status", `{"t":"status","gate":"open","kura":"none"}`},
		{"newer protocol", `{"t":"hello","v":2,"pid":1}`},
		{"empty notice", `{"t":"notice","level":"info","title":""}`},
		{"too long", `{"t":"future","pad":"` + strings.Repeat("x", oniLinkLineMax) + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			board := newOniApprovals(&daemon{}, nil)
			link, onid, _ := oniTestLink(t, board, nil, nil)
			oniSendLine(t, onid, oniApprovalLine(strings.Repeat("e", 32), expires, "once"))
			oniWait(t, func() bool { return len(oniPendingIDs(t, board)) == 1 })
			oniSendLine(t, onid, tc.line)
			oniWait(t, func() bool { return oniLinkClosed(link) && len(oniPendingIDs(t, board)) == 0 })
		})
	}
}

func TestOniLinkIgnoresUnknownMessagesAndShowsNotices(t *testing.T) {
	var mu sync.Mutex
	var shown []string
	previous := oniNotify
	oniNotify = func(level, title, body string) {
		mu.Lock()
		shown = append(shown, level+"|"+title+"|"+body)
		mu.Unlock()
	}
	t.Cleanup(func() { oniNotify = previous })
	board := newOniApprovals(&daemon{}, nil)
	link, onid, _ := oniTestLink(t, board, nil, nil)
	oniSendLine(t, onid, `{"t":"hello","v":1,"pid":42}`)
	oniSendLine(t, onid, `{"t":"later","anything":[1,2]}`)
	oniSendLine(t, onid, `{"t":"notice","level":"warn","title":"Kura locked","body":"The screen locked, so Kura locked too."}`)
	oniSendLine(t, onid, oniApprovalLine(strings.Repeat("f", 32), time.Now().Add(time.Minute).Unix(), "once"))
	oniWait(t, func() bool { return len(oniPendingIDs(t, board)) == 1 })
	oniWait(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(shown) == 1
	})
	if shown[0] != "warn|Kura locked|The screen locked, so Kura locked too." || oniLinkClosed(link) {
		t.Fatalf("notice %v, closed %t", shown, oniLinkClosed(link))
	}
}

func TestOniLinkReportsSessionChanges(t *testing.T) {
	presence := newStateTopic()
	presence.publish([]byte(`{"locked":false,"displaysOff":false}`))
	var sleeping atomic.Bool
	_, onid, reader := oniTestLink(t, nil, presence, sleeping.Load)
	presence.publish([]byte(`{"locked":false,"displaysOff":true}`))
	presence.publish([]byte(`{"locked":true,"displaysOff":true}`))
	if got := oniReadLine(t, onid, reader); got != `{"t":"session","state":"locked"}` {
		t.Fatalf("lock: %s", got)
	}
	sleeping.Store(true)
	presence.publish([]byte(`{"locked":true,"displaysOff":false}`))
	if got := oniReadLine(t, onid, reader); got != `{"t":"session","state":"suspending"}` {
		t.Fatalf("suspend: %s", got)
	}
	sleeping.Store(false)
	presence.publish([]byte(`{"locked":false,"displaysOff":false}`))
	if got := oniReadLine(t, onid, reader); got != `{"t":"session","state":"unlocked"}` {
		t.Fatalf("unlock: %s", got)
	}
}
