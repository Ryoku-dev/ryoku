package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

const (
	chatUsage     = "chat new | send | log | list | fork | stop | cancel | delete | mode | model"
	chatNewUsage  = "chat new [--harness=ID] [--agent] [--cwd=DIR] [--mode=read-only|ask|auto] [--model=MODEL] [--title=TITLE] [--temporary]"
	chatSendUsage = "chat send <id> [--no-wait] [--image=PATH]... [--link=CHAT]... <message...>"
	chatForkUsage = "chat fork <id> [--seq=SEQ] [--mode=auto|exact|recap] [--title=TITLE] [--cwd=DIR]"
	chatLogUsage  = "chat log <id> [--since=SEQ]"
)

// chatVerb drives the chats onid hosts, for the person and for tests that
// run without the app. Every result and event is one JSON line.
func chatVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(chatUsage, "Name a chat verb.")
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "new":
		return chatNew(c, rest)
	case "send":
		return chatSend(c, rest)
	case "log":
		return chatLog(c, rest)
	case "list":
		var list wire.ChatListArgs
		for _, a := range rest {
			name, value, ok := strings.Cut(a, "=")
			if !ok || name != "--kind" {
				return usagef("chat list [--kind=ask|agent]", "%q is not a chat list option.", a)
			}
			list.Kind = value
		}
		return show[wire.ChatListResult](c, wire.SideAdmin, wire.OpChatList, list)
	case "stop", "cancel", "delete":
		if len(rest) != 1 {
			return usagef("chat "+verb+" <id>", "Name one chat.")
		}
		op := map[string]string{"stop": wire.OpChatStop, "cancel": wire.OpChatCancel, "delete": wire.OpChatDelete}[verb]
		if verb == "delete" {
			return show[wire.Empty](c, wire.SideAdmin, op, wire.IDArgs{ID: rest[0]})
		}
		return show[wire.ChatInfo](c, wire.SideAdmin, op, wire.IDArgs{ID: rest[0]})
	case "fork":
		return chatFork(c, rest)
	case "mode":
		if len(rest) != 2 {
			return usagef("chat mode <id> <read-only|ask|auto>", "Name the chat and its mode.")
		}
		return show[wire.ChatInfo](c, wire.SideAdmin, wire.OpChatSetMode, wire.ChatSetModeArgs{ID: rest[0], Mode: rest[1]})
	case "model":
		if len(rest) != 2 {
			return usagef("chat model <id> <model>", "Name the chat and the model.")
		}
		return show[wire.ChatInfo](c, wire.SideAdmin, wire.OpChatSetModel, wire.ChatSetModelArgs{ID: rest[0], Model: rest[1]})
	}
	return usagef(chatUsage, "%q is not a chat verb.", verb)
}

func chatNew(c *cli, args []string) error {
	var a wire.ChatNewArgs
	a.Origin = "cli"
	for _, arg := range args {
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case arg == "--agent":
			a.Kind = wire.ChatKindAgent
		case arg == "--temporary":
			a.Temporary = true
		case hasValue && name == "--harness":
			a.Harness = value
		case hasValue && name == "--cwd":
			a.Cwd = value
		case hasValue && name == "--mode":
			a.Mode = value
		case hasValue && name == "--model":
			a.Model = value
		case hasValue && name == "--title":
			a.Title = value
		default:
			return usagef(chatNewUsage, "%q is not a chat new option.", arg)
		}
	}
	if a.Kind == wire.ChatKindAgent && a.Cwd == "" {
		a.Cwd, _ = os.Getwd()
	}
	return show[wire.ChatInfo](c, wire.SideAdmin, wire.OpChatNew, a)
}

// chatSend sends a message and, unless told not to, prints the turn's
// events as they come until it ends; the exit status is 0 for a turn that
// ended normally, 3 for one cancelled and 1 for one that failed.
func chatSend(c *cli, args []string) error {
	var p wire.ChatPromptArgs
	wait := true
	var words []string
	for _, a := range args {
		name, value, hasValue := strings.Cut(a, "=")
		switch {
		case a == "--no-wait":
			wait = false
		case hasValue && name == "--link":
			p.Links = append(p.Links, value)
		case hasValue && name == "--image":
			p.Images = append(p.Images, wire.ChatAttachment{Path: value})
		case strings.HasPrefix(a, "--"):
			return usagef(chatSendUsage, "%q is not a chat send option.", a)
		case p.ID == "":
			p.ID = a
		default:
			words = append(words, a)
		}
	}
	if p.ID == "" {
		return usagef(chatSendUsage, "Name the chat.")
	}
	p.Text = strings.Join(words, " ")
	if strings.TrimSpace(p.Text) == "" {
		return usagef(chatSendUsage, "Write the message after the chat's name.")
	}
	if !wait {
		return show[wire.ChatPromptResult](c, wire.SideAdmin, wire.OpChatPrompt, p)
	}
	before, err := attachAll(c, p.ID, -1)
	if err != nil {
		return err
	}
	last := before.Info.LastSeq
	feedConn, err := c.dial(wire.SideAdmin, wire.Meta{})
	if err != nil {
		return err
	}
	defer feedConn.Close()
	stream := feedConn.Stream(c.ctx, wire.OpChatFeed, wire.ChatFeedArgs{Sessions: []string{p.ID}})
	var turn wire.ChatPromptResult
	if err := c.call(wire.SideAdmin, wire.OpChatPrompt, p, &turn); err != nil {
		return err
	}
	if err := c.print(turn); err != nil {
		return err
	}
	printed := last
	// print is in sequence order, once each; it reports the turn's end
	print := func(ev wire.ChatEvent) (bool, string, error) {
		if ev.Seq <= printed {
			return false, "", nil
		}
		printed = ev.Seq
		if err := c.print(ev); err != nil {
			return false, "", err
		}
		if ev.Kind != wire.ChatEvTurnEnd {
			return false, "", nil
		}
		var end wire.ChatTurnEndData
		if json.Unmarshal(ev.Data, &end) == nil && end.Turn == turn.Turn {
			return true, end.Stop, nil
		}
		return false, "", nil
	}
	// catch up: the feed may have started after the turn's first events
	catchUp := func() (bool, string, error) {
		page, err := attachAll(c, p.ID, printed)
		if err != nil {
			return false, "", err
		}
		for _, ev := range page.Events {
			if done, stop, err := print(ev); done || err != nil {
				return done, stop, err
			}
		}
		return false, "", nil
	}
	if done, stop, err := catchUp(); done || err != nil {
		return turnExit(stop, err)
	}
	for {
		part, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = errors.New("Oni ended the chat feed before the turn ended.")
			}
			return err
		}
		var done bool
		var stop string
		switch part.Event {
		case wire.EventChatEvent:
			var ev wire.ChatEvent
			if err := json.Unmarshal(part.Data, &ev); err != nil {
				return err
			}
			if ev.Seq > printed+1 {
				done, stop, err = catchUp()
			} else {
				done, stop, err = print(ev)
			}
		case wire.EventChatGap:
			done, stop, err = catchUp()
		}
		if done || err != nil {
			return turnExit(stop, err)
		}
	}
}

func turnExit(stop string, err error) error {
	switch {
	case err != nil:
		return err
	case stop == wire.ChatStopCancelled:
		return exitCode(3)
	case stop == wire.ChatStopError:
		return exitCode(1)
	}
	return nil
}

// attachAll reads every event of chat id after since, page by page; a
// negative since reads only the chat's summary.
func attachAll(c *cli, id string, since int64) (wire.ChatAttachResult, error) {
	conn, err := c.dial(wire.SideAdmin, wire.Meta{})
	if err != nil {
		return wire.ChatAttachResult{}, err
	}
	defer conn.Close()
	var out wire.ChatAttachResult
	args := wire.ChatAttachArgs{ID: id, Since: since}
	if since < 0 {
		args.Since, args.Limit = 1<<62, 1
	}
	for {
		var page wire.ChatAttachResult
		if err := conn.Call(c.ctx, wire.OpChatAttach, args, &page); err != nil {
			return out, err
		}
		out.Info = page.Info
		out.Events = append(out.Events, page.Events...)
		if !page.More || len(page.Events) == 0 {
			return out, nil
		}
		args.Since = page.Events[len(page.Events)-1].Seq
	}
}

// chatLog prints a chat's transcript, one event per line.
func chatLog(c *cli, args []string) error {
	var id string
	var since int64
	for _, a := range args {
		name, value, hasValue := strings.Cut(a, "=")
		switch {
		case hasValue && name == "--since":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n < 0 {
				return usagef(chatLogUsage, "%q is not a sequence number.", value)
			}
			since = n
		case strings.HasPrefix(a, "--") || id != "":
			return usagef(chatLogUsage, "%q is not something chat log takes.", a)
		default:
			id = a
		}
	}
	if id == "" {
		return usagef(chatLogUsage, "Name the chat.")
	}
	page, err := attachAll(c, id, since)
	if err != nil {
		return err
	}
	for _, ev := range page.Events {
		if err := c.print(ev); err != nil {
			return err
		}
	}
	return nil
}

// chatFork copies a chat up to a finished turn into a new one and prints
// it; its forkMode says whether the harness got the exact conversation.
func chatFork(c *cli, args []string) error {
	var a wire.ChatForkArgs
	for _, arg := range args {
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case hasValue && name == "--seq":
			seq, err := strconv.ParseInt(value, 10, 64)
			if err != nil || seq < 0 {
				return usagef(chatForkUsage, "--seq is an event's sequence number.")
			}
			a.Seq = seq
		case hasValue && name == "--mode":
			a.Mode = value
		case hasValue && name == "--title":
			a.Title = value
		case hasValue && name == "--cwd":
			a.Cwd = value
			if value != "" && !filepath.IsAbs(value) {
				abs, err := filepath.Abs(value)
				if err != nil {
					return err
				}
				a.Cwd = abs
			}
		case strings.HasPrefix(arg, "--"):
			return usagef(chatForkUsage, "%q is not a chat fork option.", arg)
		case a.ID == "":
			a.ID = arg
		default:
			return usagef(chatForkUsage, "Name one chat.")
		}
	}
	if a.ID == "" {
		return usagef(chatForkUsage, "Name the chat to fork.")
	}
	return show[wire.ChatInfo](c, wire.SideAdmin, wire.OpChatFork, a)
}
