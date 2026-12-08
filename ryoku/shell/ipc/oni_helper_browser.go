package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The browser half of the helper. Each running browser has one native host
// (`ryoku-shell browser-host`), which calls oni.helper.browser with what the
// extension saw and forwards to its tab the events on oni_helper_browser
// that name it. Page content is untrusted data: it is shown and sent to a
// model as quoted text, never acted on.

const oniHelperBrowserFresh = 10 * time.Minute

type oniHelperBrowserMessage struct {
	Type     string          `json:"type"`
	Tab      int64           `json:"tab"`
	Frame    int64           `json:"frame"`
	Text     string          `json:"text"`
	Rect     *oniHelperRectF `json:"rect"`
	Point    *oniHelperPoint `json:"point"`
	DPR      float64         `json:"dpr"`
	Zoom     float64         `json:"zoom"`
	Mode     string          `json:"mode"`
	Editable bool            `json:"editable"`
	URL      string          `json:"url"`
	Title    string          `json:"title"`
	Req      uint64          `json:"req"`
	Op       string          `json:"op"`
	OK       bool            `json:"ok"`
	Reason   string          `json:"reason"`
	Origin   string          `json:"origin"`
	Off      bool            `json:"off"`
}

type oniHelperRectF struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// browserCall is oni.helper.browser from a native host.
func (h *oniHelper) browserCall(peer int, raw json.RawMessage) (any, error) {
	h.mu.Lock()
	on, epoch := h.on, h.epoch
	allowed := h.peerAllowed
	h.mu.Unlock()
	var call struct {
		Host    string                  `json:"host"`
		Browser string                  `json:"browser"`
		Msg     oniHelperBrowserMessage `json:"msg"`
	}
	if len(raw) > 128<<10 || json.Unmarshal(raw, &call) != nil {
		return nil, errors.New("Could not read the browser message")
	}
	if !oniHelperHostID(call.Host, peer) || !allowed(peer) {
		return nil, errors.New("This request is accepted only from Ryoku's browser host")
	}
	if !on {
		return map[string]bool{"off": true}, nil
	}
	m := call.Msg
	switch m.Type {
	case "hello", "page":
		return map[string]bool{"ok": true}, nil
	case "selection":
		return nil, h.browserSelection(epoch, call.Host, peer, m)
	case "clear":
		h.browserClear(call.Host, m.Tab)
	case "bye":
		h.browserClear(call.Host, -1)
	case "done":
		h.browserDone(epoch, call.Host, m)
	case "site":
		host := oniHelperSiteHost(m.Origin)
		if !m.Off || host == "" {
			return nil, errors.New("Could not read the site")
		}
		h.mu.Lock()
		sites := append([]string(nil), h.settings.DisabledSites...)
		h.mu.Unlock()
		for _, site := range sites {
			if site == host {
				return map[string]bool{"ok": true}, nil
			}
		}
		if err := h.patchSetting("disabledSites", append(sites, host)); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("Unknown browser message")
	}
	return map[string]bool{"ok": true}, nil
}

// oniHelperHostID checks that the host names itself "<browser>-<pid>" with
// the pid the kernel gave for the caller.
func oniHelperHostID(host string, peer int) bool {
	i := strings.LastIndexByte(host, '-')
	if peer <= 0 || i < 1 || len(host) > 128 {
		return false
	}
	pid, err := strconv.Atoi(host[i+1:])
	return err == nil && pid == peer
}

// oniHelperPeerIsShell admits a caller only when it runs this very
// executable: the browser host is `ryoku-shell browser-host`.
func oniHelperPeerIsShell(pid int) bool {
	if pid <= 0 {
		return false
	}
	self, err := os.Stat("/proc/self/exe")
	if err != nil {
		return false
	}
	other, err := os.Stat(fmt.Sprintf("/proc/%d/exe", pid))
	return err == nil && os.SameFile(self, other)
}

// oniHelperHostOwns tells whether the host is a child of the window's
// process: the browser that started it.
func oniHelperHostOwns(hostPID, windowPID int) bool {
	if hostPID <= 0 || windowPID <= 0 {
		return false
	}
	current := hostPID
	for range 8 {
		parent, err := parentPid(current)
		if err != nil || parent <= 1 {
			return false
		}
		if parent == windowPID {
			return true
		}
		current = parent
	}
	return false
}

// oniHelperSiteHost is the host name of an origin or URL.
func oniHelperSiteHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// browserSelection keeps the tab's selection and shows the pill at it,
// unless a composer or an answer window is open.
func (h *oniHelper) browserSelection(epoch uint64, host string, peer int, m oniHelperBrowserMessage) error {
	if strings.TrimSpace(m.Text) == "" || len(m.Text) > oniHelperTextMax || !utf8.ValidString(m.Text+m.Title+m.URL) || len(m.Title) > 1024 || len(m.URL) > 4096 {
		return errors.New("Could not read the selection")
	}
	site := oniHelperSiteHost(m.URL)
	if h.siteDisabled(site) {
		return nil
	}
	win := h.focused()
	if h.appDisabled(win.App) {
		return nil
	}
	b := &oniHelperBrowserSelection{
		host: host, hostPID: peer, tab: m.Tab, frame: m.Frame, text: m.Text, mode: oniHelperMode(m.Mode),
		editable: m.Editable && m.Mode == "write", url: m.URL, host2: site, title: m.Title,
		dpr: m.DPR, zoom: m.Zoom, point: m.Point,
	}
	if m.Rect != nil && m.Rect.W >= 0 && m.Rect.H >= 0 {
		b.rect = &oniHelperRect{X: int(m.Rect.X), Y: int(m.Rect.Y), W: int(m.Rect.W), H: int(m.Rect.H)}
	}
	h.mu.Lock()
	locate, scaleOf := h.locate, h.scaleOf
	h.mu.Unlock()
	pointer, scale, located := locate()
	if !located {
		pointer = oniHelperAnchor{Output: win.Output, Kind: "probe"}
	} else if scale <= 0 {
		scale = scaleOf(pointer.Output)
	}
	if located && b.point != nil {
		b.anchor = oniHelperBrowserRect(pointer, scale, b)
	} else {
		b.anchor = pointer
	}
	h.mu.Lock()
	b.at = h.now()
	if !h.current(epoch) {
		h.mu.Unlock()
		return nil
	}
	h.browser = b
	if h.frame.Surface == "window" || h.frame.Surface == "composer" {
		h.mu.Unlock()
		return nil
	}
	sel := oniHelperSelection{Text: b.text, Mode: b.mode, Source: "browser", App: win.App, URL: b.url, Host: site,
		Title: b.title, Replace: b.editable, Chars: utf8.RuneCountInString(b.text)}
	h.clearLocked()
	h.selection = sel
	if !located && b.point != nil {
		h.pending = b
	}
	h.frame.Seq++
	h.frame.Surface = "pill"
	h.frame.Anchor = b.anchor
	h.frame.Selection = sel
	h.publishLocked()
	h.mu.Unlock()
	h.background(func() { h.refreshMenu(epoch) })
	return nil
}

// browserClear hides the pill of a tab whose selection went away; tab -1 is
// every tab of the host (the browser closed).
func (h *oniHelper) browserClear(host string, tab int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	b := h.browser
	if b == nil || b.host != host || (tab >= 0 && b.tab != tab) {
		return
	}
	h.browser = nil
	if h.selection.Source == "browser" && h.frame.Surface == "pill" {
		h.clearLocked()
		h.publishLocked()
	}
}

// browserDone is the tab's answer to a write-back.
func (h *oniHelper) browserDone(epoch uint64, host string, m oniHelperBrowserMessage) {
	h.mu.Lock()
	defer h.mu.Unlock()
	pending := h.writes[m.Req]
	if pending == nil || pending.host != host || !h.current(epoch) {
		return
	}
	delete(h.writes, m.Req)
	if !m.OK {
		switch m.Reason {
		case "changed":
			h.setNoticeLocked("The text changed on the page. Copy the result instead.")
		case "secret":
			h.setNoticeLocked("Oni does not write into protected fields")
		default:
			h.setNoticeLocked("Could not write into the page. Copy the result instead.")
		}
		h.publishLocked()
		return
	}
	switch m.Op {
	case "replace":
		h.undo = pending
		h.frame.Undo = true
		h.setNoticeLocked("Replaced")
	case "insert":
		h.undo = nil
		h.frame.Undo = false
		h.setNoticeLocked("Inserted")
	case "undo":
		h.undo = nil
		h.frame.Undo = false
		h.setNoticeLocked("Restored")
	}
	h.publishLocked()
}

func (h *oniHelper) publishOutboundLocked(host string, tab int64, msg map[string]any) {
	if h.outbound == nil {
		return
	}
	body, _ := json.Marshal(map[string]any{"host": host, "tab": tab, "msg": msg})
	h.outbound.publish(body)
}

// sendWriteLocked asks the tab to write and remembers what undoes it.
func (h *oniHelper) sendWriteLocked(b *oniHelperBrowserSelection, op string, msg map[string]any, undo *oniHelperUndo) {
	h.req++
	msg["type"] = op
	msg["req"] = h.req
	if h.writes == nil {
		h.writes = map[uint64]*oniHelperUndo{}
	}
	if len(h.writes) > 32 {
		h.writes = map[uint64]*oniHelperUndo{}
	}
	if undo == nil {
		undo = &oniHelperUndo{}
	}
	undo.host, undo.tab, undo.browser = b.host, b.tab, true
	h.writes[h.req] = undo
	h.publishOutboundLocked(b.host, b.tab, msg)
}

// oniHelperRefocusWait is how long a write into an AT-SPI field keeps trying
// while the field gets the focus back: the helper's own surface held the
// keyboard until it folded, and until the compositor and then the toolkit
// have handed the focus back (niri reports no focused window, the field is
// not "focused" yet) the write refuses. Only that refusal is tried again;
// nothing is written until every check passes.
var oniHelperRefocusWait = 1500 * time.Millisecond

func (h *oniHelper) writeField(replace func(*oniReplaceTarget, string) error, target *oniReplaceTarget, text string) error {
	deadline := time.Now().Add(oniHelperRefocusWait)
	for {
		err := replace(target, text)
		if !errors.Is(err, errOniReplaceUnavailable) || target.pid <= 0 || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(60 * time.Millisecond)
	}
}

// writeBack is Replace (insert false) or Insert, into the AT-SPI field or the
// browser field the selection came from.
func (h *oniHelper) writeBack(text string, insert bool) error {
	epoch, err := h.access()
	if err != nil {
		return err
	}
	text, err = h.shownAnswer(text)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if !h.current(epoch) {
		h.mu.Unlock()
		return errOniHelperOff
	}
	if b := h.browserSourceLocked(); b != nil {
		if !b.editable {
			h.mu.Unlock()
			return errOniReplaceUnavailable
		}
		if insert {
			h.sendWriteLocked(b, "insert", map[string]any{"text": text}, nil)
		} else {
			h.sendWriteLocked(b, "replace", map[string]any{"text": text, "expect": b.text},
				&oniHelperUndo{text: b.text, expect: text})
		}
		h.mu.Unlock()
		return nil
	}
	target := h.target
	h.target = nil
	replace := h.replace
	h.mu.Unlock()
	if target == nil {
		return errOniReplaceUnavailable
	}
	if insert {
		text, err = oniContinuationText(target, text)
		if err != nil {
			return err
		}
	}
	updated, err := oniReplacementText(target, target.original, text, target.start, target.end, target.selected)
	if err != nil {
		return err
	}
	if err := h.writeField(replace, target, text); err != nil {
		return err
	}
	undo := *target
	undo.original = updated
	undo.selected = false
	undo.start, undo.end = 0, int32(len([]rune(updated)))
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.current(epoch) {
		return nil
	}
	h.undo = &oniHelperUndo{target: &undo, text: target.original}
	h.frame.Undo = target.original != ""
	if insert {
		h.setNoticeLocked("Inserted")
	} else {
		h.setNoticeLocked("Replaced")
	}
	h.publishLocked()
	return nil
}

// undoWrite puts the field back as it was before Replace or Insert.
func (h *oniHelper) undoWrite() error {
	epoch, err := h.access()
	if err != nil {
		return err
	}
	h.mu.Lock()
	undo := h.undo
	h.undo = nil
	h.frame.Undo = false
	replace := h.replace
	if undo != nil && undo.browser {
		b := &oniHelperBrowserSelection{host: undo.host, tab: undo.tab}
		h.sendWriteLocked(b, "undo", map[string]any{"text": undo.text, "expect": undo.expect}, nil)
		h.publishLocked()
		h.mu.Unlock()
		return nil
	}
	h.publishLocked()
	h.mu.Unlock()
	if undo == nil || undo.target == nil {
		return errors.New("There is nothing to undo")
	}
	if err := h.writeField(replace, undo.target, undo.text); err != nil {
		return err
	}
	h.notice(epoch, "Restored")
	return nil
}

// copy puts text (or the shown answer) on the clipboard. Quiet leaves out
// the "Copied" notice: the button that asked shows its own tick.
func (h *oniHelper) copy(text string, quiet bool) error {
	epoch, err := h.access()
	if err != nil {
		return err
	}
	text, err = h.shownAnswer(text)
	if err != nil {
		return err
	}
	h.mu.Lock()
	copyText := h.copyText
	h.mu.Unlock()
	if err := copyText(text); err != nil {
		return err
	}
	if !quiet {
		h.notice(epoch, "Copied")
	}
	return nil
}

func oniHelperCopy(text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wl-copy", "--type", "text/plain;charset=utf-8")
	cmd.Stdin = strings.NewReader(text)
	if cmd.Run() != nil {
		return errors.New("Could not copy the result")
	}
	return nil
}

// oniHelperRyoniPages are the Ryoni routes that fix what keeps the helper
// from answering.
var oniHelperRyoniPages = map[string]string{
	"oni.on":        "overview",
	"helper.on":     "helper",
	"helper.model":  "helper",
	"gate.on":       "models",
	"gate.provider": "models",
	"kura.unlock":   "kura",
}

func oniHelperOpenRyoni(args ...string) error {
	cmd := exec.Command("ryoni", append([]string{"app"}, args...)...)
	if err := cmd.Start(); err != nil {
		return errors.New("Could not open Ryoni")
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (h *oniHelper) openPage(page string) error {
	h.mu.Lock()
	open := h.openRyoni
	h.mu.Unlock()
	return open(page)
}

func (h *oniHelper) fix(action string) error {
	page, ok := oniHelperRyoniPages[action]
	if !ok {
		return errors.New("Oni Helper does not know how to fix this")
	}
	return h.openPage(page)
}
