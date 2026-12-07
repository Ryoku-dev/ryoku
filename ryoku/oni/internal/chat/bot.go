package chat

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"ryoku/oni/internal/acp"
	"ryoku/oni/wire"
)

// A bot's chats (its own chat and its runs) are agent chats in the bot's
// work folder, marked with the bot. They differ from the person's chats in
// three places, each a call to the bot hooks: the harness starts with the
// bot's preamble as its instructions file and the bot's Shield folders; a
// permission the chat's mode would ask the person about goes to the hooks,
// which allow it or park the run; and every turn's end is reported.

// turnTextMax bounds the text of one turn a bot chat keeps for its report.
const turnTextMax = 32 << 10

// BotProfile is how a bot chat's harness starts: the text of its
// instructions file and the Shield's extra folders.
type BotProfile struct {
	Instructions string
	ReadWrite    []string
	Hide         []string
}

// BotAsk is a harness's permission request in a bot chat that its mode
// would ask the person about.
type BotAsk struct {
	Title string
	Kind  string
	Input string
}

// BotTurn is how a bot chat's turn ended, with the text it wrote.
type BotTurn struct {
	Turn  int
	Stop  string
	Usage *wire.ChatTokenUsage
	Text  string
	Error string
}

// BotDecision is what the bots decide about a permission request.
type BotDecision int

const (
	// BotAskPerson asks the person as in any chat: the bot's own chat
	// with the person in it.
	BotAskPerson BotDecision = iota
	// BotAllow lets the request go ahead.
	BotAllow
	// BotPark refuses the request and cancels the turn: the run waits for
	// the person in the Inbox and goes on in this chat once answered.
	BotPark
)

// BotHooks are the bots' side of their chats. BotPermission runs with the
// chat locked and must not call back into the Host; the others run on
// their own goroutine.
type BotHooks interface {
	BotProfile(chat, bot string) (BotProfile, error)
	BotPermission(chat, bot string, ask BotAsk) BotDecision
	BotTurnEnded(chat, bot string, turn BotTurn)
}

// SetBots hands the Host the bots' hooks; nil leaves bot chats as plain
// agent chats.
func (h *Host) SetBots(b BotHooks) {
	h.mu.Lock()
	h.bots = b
	h.mu.Unlock()
}

func (h *Host) botHooks() BotHooks {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.bots
}

// BotChat is a bot's chat to start.
type BotChat struct {
	Bot       string
	Harness   string
	Model     string
	Mode      string
	Title     string
	Workspace string
}

// NewBot makes a bot's chat in its work folder, kept whatever the history
// setting says, since a parked run resumes in it. No harness runs yet.
func (h *Host) NewBot(args BotChat) (wire.ChatInfo, error) {
	if strings.TrimSpace(args.Bot) == "" {
		return wire.ChatInfo{}, wire.NewError(wire.CodeInvalid, "A bot's chat names its bot.")
	}
	c, err := h.create(wire.ChatNewArgs{
		Kind: wire.ChatKindAgent, Cwd: args.Workspace, Harness: args.Harness, Model: args.Model,
		Mode: args.Mode, Title: args.Title, Origin: "bot",
	}, func(c *chat) {
		c.info.Bot = args.Bot
		c.info.Temporary = false
	})
	if err != nil {
		return wire.ChatInfo{}, err
	}
	return c.snapshot(), nil
}

// ChatOfSession names the chat whose harness runs in session id and the
// bot it belongs to; empty when no chat's harness runs there.
func (h *Host) ChatOfSession(id string) (chat, bot string) {
	c := h.chatOfSession(id)
	if c == nil {
		return "", ""
	}
	info := c.snapshot()
	return info.ID, info.Bot
}

// SessionOf is the harness session chat id runs in now, or "".
func (h *Host) SessionOf(id string) string {
	c, err := h.get(id)
	if err != nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sess == nil {
		return ""
	}
	return c.sess.ID
}

// Info is chat id's summary.
func (h *Host) Info(id string) (wire.ChatInfo, error) {
	c, err := h.get(id)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	return c.snapshot(), nil
}

// botProfile is the bot's start profile of a bot chat, written into its
// workspace as the instructions file harnesses read there.
func (c *chat) botProfile(bot, workspace string) (BotProfile, error) {
	hooks := c.h.botHooks()
	if bot == "" || hooks == nil {
		return BotProfile{}, nil
	}
	p, err := hooks.BotProfile(c.info.ID, bot)
	if err != nil {
		return BotProfile{}, err
	}
	if err := os.WriteFile(filepath.Join(workspace, "AGENTS.md"), []byte(p.Instructions), 0o600); err != nil {
		return BotProfile{}, wire.NewError(wire.CodeUnavailable, "Oni could not prepare the bot's work folder.")
	}
	return p, nil
}

// botPermissionLocked hands a request the mode would ask about in a bot
// chat to the hooks. It reports false when the chat is not a bot's, so the
// person is asked as in any chat.
func (c *chat) botPermissionLocked(req string, p *acp.PermissionCall, data wire.ChatPermissionData) bool {
	hooks := c.h.botHooks()
	if c.info.Bot == "" || hooks == nil {
		return false
	}
	switch hooks.BotPermission(c.info.ID, c.info.Bot, BotAsk{Title: data.Title, Kind: data.Kind, Input: data.Input}) {
	case BotAskPerson:
		return false
	case BotAllow:
		c.resolveLocked(req, p, wire.VerdictOnce, wire.ChatByPolicy)
		return true
	}
	c.resolveLocked(req, p, "", wire.ChatByPolicy)
	c.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticePolicy,
		Text: "This run waits for you: " + data.Title + ". Answer it in the Inbox and the run goes on here."})
	id := c.info.ID
	c.h.spawn(func(context.Context) { _, _ = c.h.Cancel(id) })
	return true
}

// botTurnEndedLocked tells the hooks a bot chat's turn ended.
func (c *chat) botTurnEndedLocked(n int, stop string, usage *wire.ChatTokenUsage, err error) {
	hooks := c.h.botHooks()
	if c.info.Bot == "" || hooks == nil {
		return
	}
	t := BotTurn{Turn: n, Stop: stop, Usage: usage, Text: c.turnText.String()}
	if err != nil {
		t.Error = sentence(err)
	}
	c.turnText.Reset()
	id, bot := c.info.ID, c.info.Bot
	c.h.spawn(func(context.Context) { hooks.BotTurnEnded(id, bot, t) })
}

// botVerbCall reports a harness command that is exactly one call of
// `ryoni bot`: plain words, quoted or not, with nothing the shell would
// run or expand besides it. Those verbs reach only the bot's own run, so
// a bot chat lets them go in every mode; anything more goes by the mode.
func botVerbCall(call acp.ToolCall) bool {
	if acp.ToolKind(call.Kind) != "execute" {
		return false
	}
	var in struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(call.RawInput, &in) != nil {
		return false
	}
	words, ok := plainWords(in.Command)
	return ok && len(words) >= 3 && words[0] == "ryoni" && words[1] == "bot"
}

// plainWords splits a shell command into its words when it is one simple
// command of literal words: single quotes keep everything, double quotes
// keep everything but $, ` and \, and outside quotes only letters,
// digits and harmless marks may stand. Anything else is not plain.
func plainWords(cmd string) ([]string, bool) {
	var words []string
	var cur strings.Builder
	in := false
	for i := 0; i < len(cmd); i++ {
		c := cmd[i]
		switch {
		case c == '\'':
			j := strings.IndexByte(cmd[i+1:], '\'')
			if j < 0 {
				return nil, false
			}
			cur.WriteString(cmd[i+1 : i+1+j])
			i += j + 1
			in = true
		case c == '"':
			j := strings.IndexByte(cmd[i+1:], '"')
			if j < 0 {
				return nil, false
			}
			part := cmd[i+1 : i+1+j]
			if strings.ContainsAny(part, "$`\\") {
				return nil, false
			}
			cur.WriteString(part)
			i += j + 1
			in = true
		case c == ' ' || c == '\t':
			if in {
				words = append(words, cur.String())
				cur.Reset()
				in = false
			}
		case strings.IndexByte(";&|<>(){}$`\\\n\r*?[]~#!", c) >= 0:
			return nil, false
		default:
			cur.WriteByte(c)
			in = true
		}
	}
	if in {
		words = append(words, cur.String())
	}
	return words, len(words) > 0
}
