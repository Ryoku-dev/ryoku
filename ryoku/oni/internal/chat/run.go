package chat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ryoku/oni/internal/acp"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// Bounds on what one prompt carries.
const (
	maxPromptText = 256 << 10
	maxImages     = 8
	maxImageBytes = 10 << 20
	maxRecap      = 8 << 10
)

// errNoReopen is a harness that can neither resume nor load a session.
var errNoReopen = errors.New("the harness cannot reopen a session")

// ensure starts the chat's harness when none runs: a session of its own
// (shielded as its record says, pointed at the Gate when the Gate is on),
// the ACP handshake, and the harness's own session, reopened when the chat
// had one: resumed, else loaded, else a fresh one whose next prompt
// carries a recap of the transcript.
func (c *chat) ensure(ctx context.Context) error {
	c.start.Lock()
	defer c.start.Unlock()
	c.mu.Lock()
	if c.client != nil {
		c.mu.Unlock()
		return nil
	}
	harnessID, workspace, previous, owned, forkFrom, bot := c.info.Harness, c.workspace, c.acpSession, c.ownedWork, c.forkFrom, c.info.Bot
	c.mu.Unlock()
	rec, err := harness.Lookup(harnessID)
	if err != nil {
		return harness.AsWire(err)
	}
	launch, err := harness.ACPCommand(rec)
	if err != nil {
		return harness.AsWire(err)
	}
	if owned {
		if err := os.MkdirAll(workspace, 0o700); err != nil {
			return wire.NewError(wire.CodeUnavailable, "Oni could not make a folder for this chat.")
		}
		if err := assist.WriteAgents(workspace); err != nil {
			return wire.NewError(wire.CodeUnavailable, err.Error())
		}
	}
	profile, err := c.botProfile(bot, workspace)
	if err != nil {
		return err
	}
	s, err := c.h.o.Sessions.Open(rec.ID, assist.OpenOptions{
		Argv: launch.Argv, Workspace: workspace, Gate: true, Env: launch.Env, EnvNames: launch.Names,
		ReadWrite: profile.ReadWrite, Hide: profile.Hide,
	})
	if err != nil {
		return harness.AsWire(err)
	}
	client, err := acp.Start(s.Cmd(), handler{c})
	if err != nil {
		_ = c.h.o.Sessions.Close(s.ID)
		return wire.NewError(wire.CodeUnavailable, fmt.Sprintf("Oni could not start %s.", rec.Name))
	}
	fail := func(err error) error {
		client.Close()
		_ = c.h.o.Sessions.Close(s.ID)
		if ctx.Err() != nil {
			return wire.NewError(wire.CodeCancelled, "Oni stopped while the harness started.")
		}
		return startError(rec, err, client.Stderr())
	}
	sctx, cancel := context.WithTimeout(ctx, c.h.o.StartTimeout)
	defer cancel()
	if _, err := client.Initialize(sctx); err != nil {
		return fail(err)
	}
	var res acp.SessionResult
	fresh, forked := false, false
	if previous != "" {
		res, err = c.reopen(sctx, client, previous, workspace)
		if err != nil {
			if sctx.Err() != nil {
				return fail(err)
			}
			fresh = true
		}
	}
	if previous == "" && forkFrom != "" {
		// an exact fork: the harness copies the source's session itself
		res, err = client.ForkSession(sctx, forkFrom, workspace)
		if err == nil {
			forked = true
		} else if sctx.Err() != nil {
			return fail(err)
		}
	}
	if (previous == "" && !forked) || fresh {
		res, err = client.NewSession(sctx, workspace)
		if err != nil {
			return fail(err)
		}
	}
	c.mu.Lock()
	c.client, c.sess = client, &s
	c.acpSession = res.SessionID
	if fresh {
		c.fresh = true
		c.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticeFresh,
			Text: rec.Name + " could not reopen its own session, so this chat goes on in a fresh one; Oni sends it a summary of the conversation with your next message."})
	}
	if previous == "" && forkFrom != "" {
		c.forkFrom = ""
		c.settleForkLocked(forked, rec.Name)
	}
	for _, ev := range c.tr.SetOptions(res.ConfigOptions) {
		c.emitLocked(ev.Kind, ev.Data)
	}
	model, options := c.wantModel, c.wantOptions
	c.wantModel, c.wantOptions = "", nil
	c.saveMetaLocked()
	c.setStateLocked(c.restingStateLocked())
	c.mu.Unlock()
	go func() {
		<-client.Done()
		c.exited(client)
	}()
	c.h.o.Changed()
	if model != "" {
		if err := c.setModel(sctx, model); err != nil {
			c.notice("Oni could not choose the model " + model + ": " + sentence(err))
		}
	}
	for id, value := range options {
		if err := c.setOption(sctx, id, value); err != nil {
			c.notice("Oni could not set " + id + ": " + sentence(err))
		}
	}
	return nil
}

// reopen resumes the harness's own session where it can, else loads it
// while the replay is dropped.
func (c *chat) reopen(ctx context.Context, client *acp.Client, id, cwd string) (acp.SessionResult, error) {
	caps := client.Info.AgentCapabilities
	switch {
	case caps.SessionCapabilities.CanResume():
		return client.ResumeSession(ctx, id, cwd)
	case caps.LoadSession:
		c.mu.Lock()
		c.tr.Replaying = true
		c.mu.Unlock()
		res, err := client.LoadSession(ctx, id, cwd)
		c.mu.Lock()
		c.tr.Replaying = false
		c.mu.Unlock()
		return res, err
	}
	return acp.SessionResult{}, errNoReopen
}

// startError says why a harness did not start, with the last line it
// wrote to its error output.
func startError(rec harness.Record, err error, stderr string) error {
	if acp.IsCode(err, acp.CodeAuthRequired) {
		return wire.NewError(wire.CodeUnavailable, rec.Name+" needs you to sign in; run it once in a terminal, then try again.")
	}
	msg := rec.Name + " did not start a chat"
	if last := lastLine(stderr); last != "" {
		msg += ": " + last
	}
	return wire.NewError(wire.CodeUnavailable, msg+".")
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return oneLine(lines[len(lines)-1], 200)
}

// exited cleans up after the harness process ended, for whatever reason:
// its session closes, open permissions are withdrawn, and the chat rests
// stopped until the next prompt resumes it.
func (c *chat) exited(client *acp.Client) {
	c.mu.Lock()
	if c.client != client {
		c.mu.Unlock()
		return
	}
	c.client = nil
	s := c.sess
	c.sess = nil
	for _, p := range c.perms {
		if p.call != nil {
			p.cancel()
		}
	}
	if c.info.State != wire.ChatFailed {
		c.setStateLocked(c.restingStateLocked())
	} else {
		c.info.Alive = false
		c.publishInfoLocked()
	}
	c.mu.Unlock()
	if s != nil {
		_ = c.h.o.Sessions.Close(s.ID)
	}
	c.h.o.Changed()
}

// stop ends the harness and waits until it is gone.
func (c *chat) stop() {
	c.mu.Lock()
	client := c.client
	c.mu.Unlock()
	if client == nil {
		return
	}
	client.Close()
	c.exited(client)
}

// Prompt sends the person's message as the next turn and returns its
// number; the turn runs in the background and its events go to the feeds.
func (h *Host) Prompt(args wire.ChatPromptArgs) (wire.ChatPromptResult, error) {
	return h.prompt(args, "")
}

// prompt sends a message as chat args.ID's next turn: the person's, or,
// with from set, one the harness of chat from sent to its child. The
// summaries of the linked chats go before the text, and linking grants
// this chat's harness a read of each.
func (h *Host) prompt(args wire.ChatPromptArgs, from string) (wire.ChatPromptResult, error) {
	c, err := h.get(args.ID)
	if err != nil {
		return wire.ChatPromptResult{}, err
	}
	text := strings.TrimSpace(args.Text)
	if text == "" {
		return wire.ChatPromptResult{}, wire.NewError(wire.CodeInvalid, "Enter a message.")
	}
	if len(text) > maxPromptText {
		return wire.ChatPromptResult{}, wire.NewError(wire.CodeTooLarge, "The message is longer than a chat takes.")
	}
	images, err := checkImages(args.Images)
	if err != nil {
		return wire.ChatPromptResult{}, err
	}
	links, prefix, err := h.linkBlocks(args.ID, args.Links)
	if err != nil {
		return wire.ChatPromptResult{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return wire.ChatPromptResult{}, wire.NewError(wire.CodeBusy, "This chat is still working on the last message; wait for it or cancel it.")
	}
	if err := c.loadLocked(); err != nil {
		return wire.ChatPromptResult{}, err
	}
	c.running = true
	c.turn++
	n := c.turn
	now := h.o.Now().UTC()
	c.info.Turns = n
	c.info.TurnStarted = &now
	c.info.Steps = 0
	c.info.Unread = false
	c.calls = nil
	c.turnText.Reset()
	if grown := addLinks(c.links, links); len(grown) != len(c.links) {
		c.links = grown
		c.saveMetaLocked()
	}
	c.emitLocked(wire.ChatEvUser, wire.ChatUserData{Text: text, Images: images, Links: links, From: from})
	c.emitLocked(wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: n})
	c.setStateLocked(wire.ChatWorking)
	h.spawn(func(ctx context.Context) { c.runTurn(ctx, n, prefix+text, images) })
	return wire.ChatPromptResult{Turn: n}, nil
}

// checkImages accepts pictures on this machine the person attached.
func checkImages(list []wire.ChatAttachment) ([]wire.ChatAttachment, error) {
	if len(list) > maxImages {
		return nil, wire.NewError(wire.CodeTooLarge, fmt.Sprintf("A message takes at most %d pictures.", maxImages))
	}
	var out []wire.ChatAttachment
	for _, a := range list {
		if !filepath.IsAbs(a.Path) {
			return nil, wire.NewError(wire.CodeInvalid, "A picture needs its full path.")
		}
		info, err := os.Stat(a.Path)
		if err != nil || !info.Mode().IsRegular() {
			return nil, wire.NewError(wire.CodeInvalid, a.Path+" is not a file.")
		}
		if info.Size() > maxImageBytes {
			return nil, wire.NewError(wire.CodeTooLarge, a.Path+" is larger than a chat takes.")
		}
		m := a.Mime
		if m == "" {
			m = mime.TypeByExtension(strings.ToLower(filepath.Ext(a.Path)))
		}
		if !strings.HasPrefix(m, "image/") {
			return nil, wire.NewError(wire.CodeInvalid, a.Path+" is not a picture.")
		}
		out = append(out, wire.ChatAttachment{Path: filepath.Clean(a.Path), Mime: strings.SplitN(m, ";", 2)[0]})
	}
	return out, nil
}

// runTurn starts the harness when it must and runs turn n to its end.
func (c *chat) runTurn(ctx context.Context, n int, text string, images []wire.ChatAttachment) {
	if err := c.ensure(ctx); err != nil {
		c.mu.Lock()
		c.endTurnLocked(n, wire.ChatStopError, nil, err)
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	client, sid := c.client, c.acpSession
	if client == nil {
		c.endTurnLocked(n, wire.ChatStopError, nil, wire.NewError(wire.CodeUnavailable, "The harness stopped before the message reached it."))
		c.mu.Unlock()
		return
	}
	prompt := text
	if c.fresh {
		prompt = c.recapLocked(n) + text
		c.fresh = false
		c.saveMetaLocked()
	}
	blocks := []acp.ContentBlock{{Type: "text", Text: prompt}}
	if len(images) > 0 {
		if client.Info.AgentCapabilities.PromptCapabilities.Image {
			for _, img := range images {
				data, err := os.ReadFile(img.Path)
				if err != nil {
					c.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Text: "Oni could not read " + img.Path + ", so it was left out."})
					continue
				}
				blocks = append(blocks, acp.ContentBlock{Type: "image", MimeType: img.Mime, Data: base64.StdEncoding.EncodeToString(data)})
			}
		} else {
			c.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Text: "This harness takes no pictures, so they were left out."})
		}
	}
	c.tr.StartTurn(n)
	c.mu.Unlock()
	res, err := client.Prompt(ctx, sid, blocks)
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case err != nil && (c.cancelling || ctx.Err() != nil):
		c.endTurnLocked(n, wire.ChatStopCancelled, nil, nil)
	case err != nil:
		c.endTurnLocked(n, wire.ChatStopError, nil, turnError(c.info.Harness, err, client))
	default:
		var usage *wire.ChatTokenUsage
		if res.Usage != nil {
			usage = &wire.ChatTokenUsage{Input: res.Usage.InputTokens, Output: res.Usage.OutputTokens}
		}
		c.endTurnLocked(n, cmpOr(res.StopReason, wire.ChatStopEnd), usage, nil)
	}
}

// turnError says why a turn failed.
func turnError(harnessID string, err error, client *acp.Client) error {
	name := harnessID
	if rec, lerr := harness.Lookup(harnessID); lerr == nil {
		name = rec.Name
	}
	var rpc *acp.Error
	switch {
	case errors.As(err, &rpc) && rpc.Code == acp.CodeAuthRequired:
		return wire.NewError(wire.CodeUnavailable, name+" needs you to sign in; run it once in a terminal, then try again.")
	case errors.As(err, &rpc):
		return wire.NewError(wire.CodeUnavailable, name+" could not answer: "+oneLine(rpc.Message, 300))
	}
	msg := name + " stopped during the turn"
	if last := lastLine(client.Stderr()); last != "" {
		msg += ": " + last
	}
	return wire.NewError(wire.CodeUnavailable, msg+".")
}

// endTurnLocked writes turn n's end and lets the chat rest.
func (c *chat) endTurnLocked(n int, stop string, usage *wire.ChatTokenUsage, err error) {
	if err != nil {
		c.emitLocked(wire.ChatEvError, wire.ChatErrorData{Message: sentence(err), Code: wire.CodeOf(err)})
	}
	c.emitLocked(wire.ChatEvTurnEnd, wire.ChatTurnEndData{Turn: n, Stop: stop, Usage: usage})
	c.running, c.cancelling = false, false
	if c.cancelTimer != nil {
		c.cancelTimer.Stop()
		c.cancelTimer = nil
	}
	c.info.TurnStarted = nil
	c.info.Unread = true
	c.info.Activity = ""
	c.botTurnEndedLocked(n, stop, usage, err)
	if err != nil && c.client == nil {
		c.info.Error = sentence(err)
		c.setStateLocked(wire.ChatFailed)
		return
	}
	c.setStateLocked(c.restingStateLocked())
}

// recapLocked is what a fresh harness session is told of the conversation
// before the person's new message.
func (c *chat) recapLocked(turn int) string {
	type line struct{ who, text string }
	var lines []line
	byMessage := map[string]int{}
	for _, ev := range c.events {
		switch ev.Kind {
		case wire.ChatEvUser:
			var d wire.ChatUserData
			if json.Unmarshal(ev.Data, &d) == nil {
				lines = append(lines, line{"Person", d.Text})
			}
		case wire.ChatEvText:
			var d wire.ChatTextData
			if json.Unmarshal(ev.Data, &d) != nil {
				continue
			}
			if i, ok := byMessage[d.Message]; ok {
				lines[i].text += d.Delta
				continue
			}
			byMessage[d.Message] = len(lines)
			lines = append(lines, line{"You", d.Delta})
		}
	}
	if len(lines) > 0 && lines[len(lines)-1].who == "Person" {
		// the message this turn sends
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	var parts []string
	size := 0
	for i := len(lines) - 1; i >= 0 && size < maxRecap; i-- {
		text := strings.TrimSpace(lines[i].text)
		if len(text) > 2000 {
			text = text[:2000] + "…"
		}
		part := lines[i].who + ": " + text
		size += len(part)
		parts = append([]string{part}, parts...)
	}
	return "This conversation began in an earlier session you no longer have. What was said so far:\n\n" +
		strings.Join(parts, "\n\n") + "\n\nThe person's new message:\n"
}

// notice writes one quiet line into the transcript.
func (c *chat) notice(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Text: text})
}

// Cancel stops the running turn: the harness is told, open permissions are
// withdrawn, and a harness that does not end the turn within the grace is
// stopped.
func (h *Host) Cancel(id string) (wire.ChatInfo, error) {
	c, err := h.get(id)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	c.mu.Lock()
	if !c.running || c.cancelling {
		info := c.info
		c.mu.Unlock()
		return info, nil
	}
	c.cancelling = true
	client, sid := c.client, c.acpSession
	var open []*perm
	for _, p := range c.perms {
		if p.call != nil {
			open = append(open, p)
		}
	}
	c.cancelTimer = time.AfterFunc(h.o.CancelGrace, func() {
		c.mu.Lock()
		still := c.cancelling && c.client == client
		c.mu.Unlock()
		if still {
			c.stop()
		}
	})
	info := c.info
	c.mu.Unlock()
	if client != nil {
		_ = client.Cancel(sid)
	}
	for _, p := range open {
		p.cancel()
	}
	return info, nil
}

// Stop ends the chat's harness, and those of the child chats its harness
// started; the next prompt resumes each.
func (h *Host) Stop(id string) (wire.ChatInfo, error) {
	c, err := h.get(id)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	c.mu.Lock()
	if c.running {
		c.cancelling = true
	}
	c.mu.Unlock()
	c.stop()
	h.stopChildren(id)
	return c.snapshot(), nil
}

// stopChildren stops every running child chat a harness started from chat
// id, and theirs.
func (h *Host) stopChildren(id string) {
	for _, child := range h.children(id) {
		if child.snapshot().Rel == wire.ChatRelChild {
			_, _ = h.Stop(child.info.ID)
		}
	}
}

// Delete stops the chat and removes its transcript and, for an Ask chat,
// its scratch folder. Its children stay, the running ones stopped.
func (h *Host) Delete(id string) error {
	c, err := h.get(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	if c.running {
		c.cancelling = true
	}
	parent := c.info.Parent
	c.mu.Unlock()
	c.stop()
	h.stopChildren(id)
	h.remove(c)
	h.disown(parent, id)
	c.mu.Lock()
	st, work, owned := c.store, c.workspace, c.ownedWork
	c.store = nil
	c.mu.Unlock()
	if st != nil {
		st.remove()
	}
	if owned {
		_ = os.RemoveAll(filepath.Dir(work))
	}
	h.publish(id, wire.EventChatRemoved, wire.ChatRemoved{ID: id})
	return nil
}
