package chat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/wire"
)

// The agent's door: `ryoni tool chat <verb>` from a harness running in an
// Oni chat (see wire.ChatToolChat). Starting a child chat asks the person
// first, as tool class chat; everything else stays inside the caller's own
// family, so no approval is needed: read reaches the chat itself, its
// parent, its children and the chats the person linked into it; send, wait
// and stop reach its children only. A child runs in a mode no wider than
// its parent's, starts with only its task, and cannot answer its own
// questions or anyone else's: those go to the person like every other.
const (
	// maxChildren is how many child chats one chat may have running.
	maxChildren = 8
	// maxDepth is how far children may start children of their own.
	maxDepth = 2
	// readMessages and readBytes bound one read; messageRunes one message.
	readMessages = 200
	readBytes    = 32 << 10
	messageRunes = 8000
	// waitDefault and waitMax bound one wait.
	waitDefault = 30 * time.Second
	waitMax     = 45 * time.Second
)

const chatToolUsage = "chat new [--title T] [--harness H] [--mode read-only|ask|auto] -- <task> | list | read <id> [--since SEQ] [--limit N] | send <id> -- <text> | wait <id> [--timeout SECONDS] | stop <id>"

// ChatTool serves one `ryoni tool chat` verb, argv after "chat", for the
// harness who runs in a chat's session.
func (h *Host) ChatTool(ctx context.Context, who wire.Requester, argv []string) (any, error) {
	self := h.chatOfSession(who.Session)
	if self == nil {
		return nil, wire.NewError(wire.CodeDenied, "Only a harness running in an Oni chat can use its chats.")
	}
	if len(argv) == 0 {
		return nil, usage("Name a chat verb.")
	}
	verb, rest := argv[0], argv[1:]
	switch verb {
	case "new":
		return h.toolNew(ctx, who, self, rest)
	case "list":
		if len(rest) != 0 {
			return nil, usage("chat list takes nothing.")
		}
		return h.toolList(self), nil
	case "read":
		return h.toolRead(self, rest)
	case "send":
		return h.toolSend(self, rest)
	case "wait":
		return h.toolWait(ctx, self, rest)
	case "stop":
		f, err := parseToolArgs(rest)
		if err != nil {
			return nil, err
		}
		child, err := h.ownChild(self, f.one())
		if err != nil {
			return nil, err
		}
		info, err := h.Stop(child.info.ID)
		if err != nil {
			return nil, err
		}
		return toolChat(info), nil
	}
	return nil, usage(fmt.Sprintf("%q is not a chat verb.", verb))
}

func usage(problem string) error {
	return wire.NewError(wire.CodeInvalid, problem+" Usage: ryoni tool "+chatToolUsage)
}

// chatOfSession is the chat whose harness runs in session id.
func (h *Host) chatOfSession(id string) *chat {
	if id == "" {
		return nil
	}
	for _, c := range h.list() {
		c.mu.Lock()
		mine := c.sess != nil && c.sess.ID == id
		c.mu.Unlock()
		if mine {
			return c
		}
	}
	return nil
}

// toolArgs are a verb's flags, its words before "--" and the text after.
type toolArgs struct {
	flags map[string]string
	words []string
	text  string
}

// one is the single word a verb names, or "" when it names none or more.
func (a toolArgs) one() string {
	if len(a.words) != 1 || a.text != "" {
		return ""
	}
	return a.words[0]
}

// parseToolArgs reads --name value and --name=value for the names given,
// words, and everything after "--" as one text.
func parseToolArgs(argv []string, names ...string) (toolArgs, error) {
	a := toolArgs{flags: map[string]string{}}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			a.text = strings.Join(argv[i+1:], " ")
			break
		}
		if !strings.HasPrefix(arg, "--") {
			a.words = append(a.words, arg)
			continue
		}
		name, value, ok := strings.Cut(arg[2:], "=")
		if !slices.Contains(names, name) {
			return a, usage(fmt.Sprintf("%q is not an option of this verb.", arg))
		}
		if !ok {
			if i+1 >= len(argv) {
				return a, usage("--" + name + " needs a value.")
			}
			i++
			value = argv[i]
		}
		a.flags[name] = value
	}
	return a, nil
}

// modeRank orders the modes from narrowest to widest.
var modeRank = map[string]int{wire.ChatModeReadOnly: 0, wire.ChatModeAsk: 1, wire.ChatModeAuto: 2}

// toolNew starts a child chat of self once the person allows it, and sends
// it its task.
func (h *Host) toolNew(ctx context.Context, who wire.Requester, self *chat, argv []string) (any, error) {
	a, err := parseToolArgs(argv, "title", "harness", "mode")
	if err != nil {
		return nil, err
	}
	task := strings.TrimSpace(a.text)
	if task == "" {
		task = strings.TrimSpace(strings.Join(a.words, " "))
	}
	if task == "" {
		return nil, usage("Give the child chat its task.")
	}
	if len(task) > maxPromptText {
		return nil, wire.NewError(wire.CodeTooLarge, "The task is longer than a chat takes.")
	}
	parent := self.snapshot()
	self.mu.Lock()
	parentTurn, parentSeq, workspace := self.turn, self.seq, self.workspace
	self.mu.Unlock()
	if depth := h.depth(parent); depth >= maxDepth {
		return nil, wire.NewError(wire.CodeDenied, fmt.Sprintf("A child chat may start chats only %d levels deep.", maxDepth))
	}
	live := 0
	for _, c := range h.children(parent.ID) {
		if i := c.snapshot(); i.Rel == wire.ChatRelChild && i.State != wire.ChatStopped && i.State != wire.ChatFailed {
			live++
		}
	}
	if live >= maxChildren {
		return nil, wire.NewError(wire.CodeBusy, fmt.Sprintf("This chat already has %d child chats running; stop one first.", maxChildren))
	}
	mode := cmpOr(a.flags["mode"], parent.Mode)
	if !validMode(mode) {
		return nil, usage("A chat's mode is read-only, ask or auto.")
	}
	if modeRank[mode] > modeRank[parent.Mode] {
		mode = parent.Mode
	}
	harnessID := cmpOr(a.flags["harness"], parent.Harness)
	rec, err := harness.Lookup(harnessID)
	if err != nil {
		return nil, harness.AsWire(err)
	}
	title := plain(cmpOr(a.flags["title"], task))
	title = oneLine(title, 80)
	where := "It works in a folder of its own."
	if parent.Kind == wire.ChatKindAgent {
		where = "It works in " + plain(workspace) + ", as this chat does."
	}
	risk := approve.RiskNormal
	if mode == wire.ChatModeAuto {
		risk = approve.RiskHigh
	}
	detail := []string{
		"Task: " + oneLine(plain(task), 300),
		where,
		"It runs in " + mode + " mode, as far as this chat may go and no further; its own questions come to you.",
		"It starts from «" + oneLine(plain(parent.Title), 80) + "» and gets only the task, not this conversation.",
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{wire.ClassChat, parent.ID, rec.ID, mode}, "\x00")))
	err = h.o.Broker.Authorize(ctx, wire.ClassChat,
		fmt.Sprintf("%s wants to start a chat: «%s».", harnessName(parent.Harness), title),
		wire.ChatToolSubjectPrefix+"«"+title+"», "+mode+", "+rec.Name+")",
		detail, risk, hex.EncodeToString(sum[:]), who, false)
	if err != nil {
		return nil, err
	}
	child, err := h.create(wire.ChatNewArgs{
		Harness: rec.ID, Kind: parent.Kind, Cwd: workspace, Mode: mode, Title: title, Origin: "chat", Temporary: parent.Temporary,
	}, func(c *chat) {
		c.info.Parent, c.info.Rel, c.info.StartedBy = parent.ID, wire.ChatRelChild, wire.ChatByAgent
		c.info.ForkSeq, c.info.ForkTurn = parentSeq, parentTurn
	})
	if err != nil {
		return nil, err
	}
	h.adopt(parent.ID, child)
	self.mu.Lock()
	self.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticeChild,
		Text: fmt.Sprintf("%s started the chat «%s».", harnessName(parent.Harness), title)})
	self.mu.Unlock()
	// the task's turn starts the child's harness
	if _, err := h.prompt(wire.ChatPromptArgs{ID: child.info.ID, Text: task}, parent.ID); err != nil {
		_ = h.Delete(child.info.ID)
		return nil, err
	}
	return toolChat(child.snapshot()), nil
}

// depth counts the harness-started chats from info up to the first one a
// person started.
func (h *Host) depth(info wire.ChatInfo) int {
	n := 0
	for info.Rel == wire.ChatRelChild && n <= maxDepth {
		n++
		p, err := h.get(info.Parent)
		if err != nil {
			break
		}
		info = p.snapshot()
	}
	return n
}

// ownChild is chat id when self's harness started it.
func (h *Host) ownChild(self *chat, id string) (*chat, error) {
	if id == "" {
		return nil, usage("Name one child chat.")
	}
	c, err := h.get(id)
	if err != nil {
		return nil, err
	}
	if info := c.snapshot(); info.Parent != self.info.ID || info.Rel != wire.ChatRelChild {
		return nil, wire.NewError(wire.CodeDenied, "A chat can send to, wait for and stop only the chats its harness started.")
	}
	return c, nil
}

// readable is chat id when self may read it: itself, its parent, its
// children, or a chat the person linked into it.
func (h *Host) readable(self *chat, id string) (*chat, error) {
	if id == "" {
		return nil, usage("Name one chat.")
	}
	me := self.snapshot()
	self.mu.Lock()
	linked := slices.Contains(self.links, id)
	self.mu.Unlock()
	c, err := h.get(id)
	if err != nil {
		if linked {
			return nil, wire.NewError(wire.CodeNotFound, "That linked chat was deleted.")
		}
		return nil, err
	}
	if id == me.ID || id == me.Parent || linked || c.snapshot().Parent == me.ID {
		return c, nil
	}
	return nil, wire.NewError(wire.CodeDenied, "A chat can read only itself, its parent, its children and the chats the person linked into it.")
}

func (h *Host) toolList(self *chat) wire.ChatToolListResult {
	me := self.snapshot()
	out := wire.ChatToolListResult{Self: toolChat(me), Children: []wire.ChatToolChat{}, Linked: []wire.ChatToolChat{}}
	if p, err := h.get(me.Parent); err == nil {
		pc := toolChat(p.snapshot())
		out.Parent = &pc
	}
	for _, c := range h.children(me.ID) {
		out.Children = append(out.Children, toolChat(c.snapshot()))
	}
	self.mu.Lock()
	links := self.links
	self.mu.Unlock()
	for _, id := range links {
		if c, err := h.get(id); err == nil {
			out.Linked = append(out.Linked, toolChat(c.snapshot()))
		}
	}
	return out
}

// toolRead is a page of a chat's messages after --since.
func (h *Host) toolRead(self *chat, argv []string) (any, error) {
	a, err := parseToolArgs(argv, "since", "limit")
	if err != nil {
		return nil, err
	}
	c, err := h.readable(self, a.one())
	if err != nil {
		return nil, err
	}
	since, limit := int64(0), 50
	if v := a.flags["since"]; v != "" {
		if since, err = strconv.ParseInt(v, 10, 64); err != nil || since < 0 {
			return nil, usage("--since is a sequence number.")
		}
	}
	if v := a.flags["limit"]; v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > readMessages {
			return nil, usage(fmt.Sprintf("--limit is from 1 to %d.", readMessages))
		}
	}
	var events []wire.ChatEvent
	more := false
	for range 4 {
		got, err := h.Attach(wire.ChatAttachArgs{ID: c.info.ID, Since: since})
		if err != nil {
			return nil, err
		}
		events = append(events, got.Events...)
		more = got.More
		if !got.More || len(got.Events) == 0 {
			break
		}
		since = got.Events[len(got.Events)-1].Seq
	}
	msgs := messages(events, h.clean)
	out := wire.ChatToolReadResult{Chat: toolChat(c.snapshot()), Messages: []wire.ChatToolMessage{}, More: more}
	size := 0
	for _, m := range msgs {
		if len(out.Messages) == limit || (size+len(m.Text) > readBytes && len(out.Messages) > 0) {
			out.More = true
			break
		}
		size += len(m.Text)
		out.Messages = append(out.Messages, m)
	}
	return out, nil
}

// messages folds events into the messages a harness reads: what was sent,
// each answer whole, and Oni's own lines.
func messages(events []wire.ChatEvent, clean func(string) string) []wire.ChatToolMessage {
	var out []wire.ChatToolMessage
	answer := map[string]int{}
	add := func(seq int64, from, text string) {
		if text = strings.TrimSpace(text); text != "" {
			out = append(out, wire.ChatToolMessage{Seq: seq, From: from, Text: text})
		}
	}
	for _, ev := range events {
		switch ev.Kind {
		case wire.ChatEvUser:
			var d wire.ChatUserData
			if json.Unmarshal(ev.Data, &d) == nil {
				from := wire.ChatToolFromPerson
				if d.From != "" {
					from = wire.ChatToolFromChat
				}
				add(ev.Seq, from, d.Text)
			}
		case wire.ChatEvText:
			var d wire.ChatTextData
			if json.Unmarshal(ev.Data, &d) != nil {
				continue
			}
			if i, ok := answer[d.Message]; ok && i == len(out)-1 {
				out[i].Text += d.Delta
				out[i].Seq = ev.Seq
				continue
			}
			answer[d.Message] = len(out)
			out = append(out, wire.ChatToolMessage{Seq: ev.Seq, From: wire.ChatToolFromAgent, Text: d.Delta})
		case wire.ChatEvError:
			var d wire.ChatErrorData
			if json.Unmarshal(ev.Data, &d) == nil {
				add(ev.Seq, wire.ChatToolFromOni, "Error: "+d.Message)
			}
		case wire.ChatEvNotice:
			var d wire.ChatNoticeData
			if json.Unmarshal(ev.Data, &d) == nil {
				add(ev.Seq, wire.ChatToolFromOni, d.Text)
			}
		case wire.ChatEvTurnEnd:
			var d wire.ChatTurnEndData
			if json.Unmarshal(ev.Data, &d) == nil && d.Stop != wire.ChatStopEnd {
				add(ev.Seq, wire.ChatToolFromOni, fmt.Sprintf("Turn %d ended: %s.", d.Turn, d.Stop))
			}
		}
	}
	kept := out[:0]
	for _, m := range out {
		m.Text = strings.TrimSpace(clean(m.Text))
		if m.Text == "" {
			continue
		}
		if r := []rune(m.Text); len(r) > messageRunes {
			m.Text = string(r[:messageRunes-1]) + "…"
		}
		kept = append(kept, m)
	}
	return kept
}

// toolSend sends a child its next message.
func (h *Host) toolSend(self *chat, argv []string) (any, error) {
	a, err := parseToolArgs(argv)
	if err != nil {
		return nil, err
	}
	if len(a.words) == 0 {
		return nil, usage("Name the child chat.")
	}
	child, err := h.ownChild(self, a.words[0])
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(a.text)
	if text == "" {
		text = strings.TrimSpace(strings.Join(a.words[1:], " "))
	}
	if text == "" {
		return nil, usage("Write the message after the chat's name.")
	}
	res, err := h.prompt(wire.ChatPromptArgs{ID: child.info.ID, Text: text}, self.info.ID)
	if err != nil {
		return nil, err
	}
	return wire.ChatToolSendResult{Chat: toolChat(child.snapshot()), Turn: res.Turn}, nil
}

// toolWait waits until a child has no turn running and no question open,
// or the timeout passes.
func (h *Host) toolWait(ctx context.Context, self *chat, argv []string) (any, error) {
	a, err := parseToolArgs(argv, "timeout")
	if err != nil {
		return nil, err
	}
	child, err := h.ownChild(self, a.one())
	if err != nil {
		return nil, err
	}
	timeout := waitDefault
	if v := a.flags["timeout"]; v != "" {
		s, err := strconv.Atoi(v)
		if err != nil || s < 1 || time.Duration(s)*time.Second > waitMax {
			return nil, usage(fmt.Sprintf("--timeout is from 1 to %d seconds.", int(waitMax/time.Second)))
		}
		timeout = time.Duration(s) * time.Second
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	done := false
	for !done {
		child.mu.Lock()
		state := child.info.State
		changed := child.watchLocked()
		child.mu.Unlock()
		if state == wire.ChatIdle || state == wire.ChatStopped || state == wire.ChatFailed {
			done = true
			break
		}
		select {
		case <-changed:
		case <-deadline.C:
			return wire.ChatToolWaitResult{Chat: toolChat(child.snapshot()), Last: child.lastAnswer()}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return wire.ChatToolWaitResult{Chat: toolChat(child.snapshot()), Done: true, Last: child.lastAnswer()}, nil
}

// lastAnswer is the chat's latest answer, cleaned and bounded.
func (c *chat) lastAnswer() string {
	c.mu.Lock()
	message := ""
	var parts []string
	for i := len(c.events) - 1; i >= 0; i-- {
		ev := c.events[i]
		if ev.Kind == wire.ChatEvUser {
			break
		}
		if ev.Kind != wire.ChatEvText {
			continue
		}
		var d wire.ChatTextData
		if json.Unmarshal(ev.Data, &d) != nil {
			continue
		}
		if message == "" {
			message = d.Message
		}
		if d.Message == message {
			parts = append(parts, d.Delta)
		}
	}
	c.mu.Unlock()
	slices.Reverse(parts)
	text := strings.TrimSpace(c.h.clean(strings.Join(parts, "")))
	if r := []rune(text); len(r) > messageRunes {
		text = string(r[:messageRunes-1]) + "…"
	}
	return text
}

// toolChat is a chat as the agent door shows it.
func toolChat(i wire.ChatInfo) wire.ChatToolChat {
	return wire.ChatToolChat{ID: i.ID, Title: i.Title, State: i.State, Mode: i.Mode, Harness: i.Harness,
		Rel: i.Rel, Parent: i.Parent, Turns: i.Turns, LastSeq: i.LastSeq, Error: i.Error}
}

// harnessName is the registered harness's name, or its id.
func harnessName(id string) string {
	if rec, err := harness.Lookup(id); err == nil && rec.Name != "" {
		return rec.Name
	}
	return id
}

// plain drops control characters, so a title cannot draw as something
// else on the approval card.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
