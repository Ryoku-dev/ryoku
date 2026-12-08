package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// oniApprovalVerdicts are the only answers onid understands.
var oniApprovalVerdicts = []string{"once", "session", "always", "deny"}

// The kinds of approval the shell draws, each in its own shape: a tool
// action (its exact command), a use of a stored item, a harness's own
// permission request in a chat, a plan of steps run after one yes, a
// question only the person may answer (a blocked shortcut: once or deny,
// never a grant) and a site Oni's browser may use.
const (
	oniKindTool     = "tool"
	oniKindUse      = "use"
	oniKindAgent    = "agent"
	oniKindPlan     = "plan"
	oniKindExplicit = "explicit"
	oniKindSite     = "site"
)

// oniExplicitVerdicts are the only answers an explicit approval offers.
var oniExplicitVerdicts = []string{"once", "deny"}

// oniApprovalLongest bounds how long an approval may hold the bar, whatever
// expiry onid sends.
const oniApprovalLongest = 15 * time.Minute

var (
	errOniApprovalGone     = errors.New("This approval is no longer available")
	errOniApprovalCaller   = errors.New("Answer approvals from Oni in the desktop shell")
	errOniApprovalVerdict  = errors.New("Choose one of the answers this approval offers")
	errOniApprovalNotReady = errors.New("Oni is not running, so this approval can no longer be answered")
)

type oniApprovalRequest struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Subject   string   `json:"subject"`
	Detail    []string `json:"detail"`
	Risk      string   `json:"risk"`
	Requester string   `json:"requester"`
	Options   []string `json:"options"`
	Expires   int64    `json:"expires"`
}

func (a *oniApprovalRequest) valid() bool {
	if len(a.ID) != 32 || strings.Trim(a.ID, "0123456789abcdef") != "" {
		return false
	}
	switch a.Kind {
	case oniKindTool, oniKindUse, oniKindAgent, oniKindPlan, oniKindSite:
	case oniKindExplicit:
		for _, option := range a.Options {
			if !slices.Contains(oniExplicitVerdicts, option) {
				return false
			}
		}
	default:
		return false
	}
	if a.Risk != "" && a.Risk != "normal" && a.Risk != "high" {
		return false
	}
	if strings.TrimSpace(a.Title) == "" || a.Expires <= 0 || len(a.Options) == 0 || len(a.Options) > len(oniApprovalVerdicts) || len(a.Detail) > 64 {
		return false
	}
	for _, option := range a.Options {
		if !slices.Contains(oniApprovalVerdicts, option) {
			return false
		}
	}
	for _, text := range append([]string{a.Title, a.Subject, a.Requester}, a.Detail...) {
		if !utf8.ValidString(text) {
			return false
		}
	}
	return true
}

type oniPendingApproval struct {
	request oniApprovalRequest
	raw     json.RawMessage
	link    *oniLink
	arrived time.Time
	timer   *time.Timer
}

type oniStatus struct {
	Gate    string `json:"gate"`
	Kura    string `json:"kura"`
	Pending int    `json:"pending"`
	Harness string `json:"harness"`
	Wired   int    `json:"wired"`
}

func (s *oniStatus) valid() bool {
	switch s.Gate {
	case "off", "idle", "active":
	default:
		return false
	}
	switch s.Kura {
	case "none", "locked", "unlocked":
	default:
		return false
	}
	return s.Pending >= 0 && s.Wired >= 0 && utf8.ValidString(s.Harness)
}

// oniApprovals is what the shell shows of onid: the approvals waiting for the
// reader and the last status line. It is the only place either is kept.
type oniApprovals struct {
	mu            sync.Mutex
	pending       []*oniPendingApproval
	topic         *stateTopic
	statusTopic   *stateTopic
	running       bool
	status        oniStatus
	gateBindError string
	startError    string
	machine       *oniMachine
	helper        *oniHelper
}

func newOniApprovals(d *daemon, machine *oniMachine) *oniApprovals {
	b := &oniApprovals{
		topic:       d.registerTopic("oni_approval"),
		statusTopic: d.registerTopic("oni_status"),
		machine:     machine,
	}
	b.mu.Lock()
	b.publishLocked()
	b.publishStatusLocked()
	b.mu.Unlock()
	return b
}

func (b *oniApprovals) publishLocked() {
	frame := struct {
		Pending []json.RawMessage `json:"pending"`
		// Helper lists the approvals Oni Helper shows in its own window;
		// the separate pop-up skips them.
		Helper []string `json:"helper"`
	}{Pending: make([]json.RawMessage, 0, len(b.pending)), Helper: []string{}}
	view := make([]oniMachineApproval, 0, len(b.pending))
	for _, entry := range b.pending {
		frame.Pending = append(frame.Pending, entry.raw)
		view = append(view, oniMachineApproval{
			ID: entry.request.ID, Title: entry.request.Title, Subject: entry.request.Subject,
			Options: entry.request.Options, Arrived: entry.arrived, Raw: entry.raw,
		})
	}
	if b.helper != nil {
		if claimed := b.helper.syncApprovals(view); claimed != nil {
			frame.Helper = claimed
		}
	}
	if b.topic != nil {
		body, _ := json.Marshal(frame)
		b.topic.publish(body)
	}
	if b.machine != nil {
		b.machine.syncApprovals(view)
	}
}

// refresh publishes the board again, after the helper's claim changed.
func (b *oniApprovals) refresh() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.publishLocked()
}

func (b *oniApprovals) publishStatusLocked() {
	if b.statusTopic == nil {
		return
	}
	frame := struct {
		Running bool `json:"running"`
		oniStatus
		GateBindError string `json:"gateBindError"`
		StartError    string `json:"startError"`
	}{Running: b.running, GateBindError: b.gateBindError, StartError: b.startError}
	if b.running {
		frame.oniStatus = b.status
	}
	body, _ := json.Marshal(frame)
	b.statusTopic.publish(body)
}

func (b *oniApprovals) add(link *oniLink, request oniApprovalRequest, raw json.RawMessage) {
	wait := time.Until(time.Unix(request.Expires, 0))
	if wait <= 0 {
		return
	}
	wait = min(wait, oniApprovalLongest)
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, entry := range b.pending {
		if entry.request.ID == request.ID {
			return
		}
	}
	entry := &oniPendingApproval{request: request, raw: compact.Bytes(), link: link, arrived: time.Now()}
	entry.timer = time.AfterFunc(wait, func() { b.expire(entry) })
	b.pending = append(b.pending, entry)
	b.publishLocked()
}

func (b *oniApprovals) removeLocked(match func(*oniPendingApproval) bool) bool {
	removed := false
	b.pending = slices.DeleteFunc(b.pending, func(entry *oniPendingApproval) bool {
		if !match(entry) {
			return false
		}
		entry.timer.Stop()
		removed = true
		return true
	})
	return removed
}

func (b *oniApprovals) expire(target *oniPendingApproval) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.removeLocked(func(entry *oniPendingApproval) bool { return entry == target }) {
		b.publishLocked()
	}
}

func (b *oniApprovals) end(link *oniLink, id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.removeLocked(func(entry *oniPendingApproval) bool { return entry.link == link && entry.request.ID == id }) {
		b.publishLocked()
	}
}

func (b *oniApprovals) linkStarted() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running = true
	b.status = oniStatus{}
	b.publishStatusLocked()
}

// linkClosed drops everything that link carried: nobody is left to hear an
// answer to its approvals, and its status describes a process that is gone.
func (b *oniApprovals) linkClosed(link *oniLink) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.removeLocked(func(entry *oniPendingApproval) bool { return entry.link == link }) {
		b.publishLocked()
	}
	b.running = false
	b.status = oniStatus{}
	b.publishStatusLocked()
}

func (b *oniApprovals) setStatus(status oniStatus) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.status = status
	b.publishStatusLocked()
}

func (b *oniApprovals) setGateBindError(message string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.gateBindError == message {
		return
	}
	b.gateBindError = message
	b.publishStatusLocked()
}

func (b *oniApprovals) setStartError(message string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.startError == message {
		return
	}
	b.startError = message
	b.publishStatusLocked()
}

// answer forwards the reader's verdict to the onid that asked; the approval
// leaves the board whether or not onid is still there to hear it.
func (b *oniApprovals) answer(id, verdict string) error {
	b.mu.Lock()
	var target *oniPendingApproval
	for _, entry := range b.pending {
		if entry.request.ID == id {
			target = entry
			break
		}
	}
	if target == nil {
		b.mu.Unlock()
		return errOniApprovalGone
	}
	if !slices.Contains(target.request.Options, verdict) {
		b.mu.Unlock()
		return errOniApprovalVerdict
	}
	b.removeLocked(func(entry *oniPendingApproval) bool { return entry == target })
	b.publishLocked()
	b.mu.Unlock()
	if err := target.link.send(oniLinkAnswer{T: "answer", ID: id, Verdict: verdict}); err != nil {
		return errOniApprovalNotReady
	}
	return nil
}

// supervisesQuickshell reports whether pid is a quickshell process that this
// daemon started, directly or through a desktop runtime script it supervises.
func (d *daemon) supervisesQuickshell(pid int) bool {
	if pid <= 0 {
		return false
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return false
	}
	name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(strings.TrimSuffix(exe, " (deleted)")), "."), "-wrapped")
	if name != "qs" && name != "quickshell" {
		return false
	}
	roots := map[int]bool{}
	d.mu.Lock()
	for _, cmd := range d.proc {
		if cmd != nil && cmd.Process != nil {
			roots[cmd.Process.Pid] = true
		}
	}
	d.mu.Unlock()
	self := os.Getpid()
	for current, hops := pid, 0; current > 1 && hops < 32; hops++ {
		if roots[current] {
			return true
		}
		parent, err := parentPid(current)
		if err != nil || parent == self {
			return false
		}
		current = parent
	}
	return false
}

func (d *daemon) startOniApprovals(s *oniService) {
	s.mu.Lock()
	if s.board == nil {
		s.board = newOniApprovals(d, d.oniMachine)
	}
	board := s.board
	s.mu.Unlock()
	d.registerPeerCall("oni.approval.answer", func(peer int, raw json.RawMessage) (any, error) {
		if !s.isEnabled() {
			return nil, errors.New("Turn on Oni in Settings")
		}
		if !d.supervisesQuickshell(peer) {
			return nil, errOniApprovalCaller
		}
		var request struct {
			ID      string `json:"id"`
			Verdict string `json:"verdict"`
		}
		if json.Unmarshal(raw, &request) != nil {
			return nil, errOniApprovalGone
		}
		return nil, board.answer(request.ID, request.Verdict)
	})
}
