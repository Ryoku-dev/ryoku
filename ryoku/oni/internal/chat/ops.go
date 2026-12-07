package chat

import (
	"context"
	"errors"
	"strings"
	"time"

	"ryoku/oni/internal/acp"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// pageBytes bounds one attach page well under the wire's message cap.
const pageBytes = 1 << 20

// optionTimeout bounds one change of a harness option.
const optionTimeout = 30 * time.Second

// Register hangs the chat ops on r. Every one is refused to a harness: a
// chat runs a harness, and a harness must not start or steer another.
func Register(r opmux.Registrar, h *Host) {
	handle := func(op string, fn opmux.Handler) {
		r.Handle(op, func(c opmux.Call) (any, error) {
			if who := c.Requester(); who.Shielded || who.Session != "" {
				return nil, wire.NewError(wire.CodeDenied, "A harness cannot run or answer a chat; chats come from the person.")
			}
			return fn(c)
		})
	}
	handle(wire.OpChatNew, func(c opmux.Call) (any, error) {
		var args wire.ChatNewArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if args.Kind == wire.ChatKindAgent && args.Cwd == "" {
			args.Cwd = c.Meta().Cwd
		}
		return h.New(args)
	})
	handle(wire.OpChatList, func(c opmux.Call) (any, error) {
		var args wire.ChatListArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.List(args)
	})
	handle(wire.OpChatAttach, func(c opmux.Call) (any, error) {
		var args wire.ChatAttachArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.Attach(args)
	})
	handle(wire.OpChatFeed, func(c opmux.Call) (any, error) {
		var args wire.ChatFeedArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return nil, h.Feed(c.Context(), args.Sessions, c.Event)
	})
	handle(wire.OpChatPrompt, func(c opmux.Call) (any, error) {
		var args wire.ChatPromptArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.Prompt(args)
	})
	handle(wire.OpChatCancel, idOp(h.Cancel))
	handle(wire.OpChatStop, idOp(h.Stop))
	handle(wire.OpChatDelete, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, h.Delete(args.ID)
	})
	handle(wire.OpChatRead, idOp(h.Read))
	handle(wire.OpChatRename, func(c opmux.Call) (any, error) {
		var args wire.ChatRenameArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.Rename(args.ID, args.Title)
	})
	handle(wire.OpChatSetMode, func(c opmux.Call) (any, error) {
		var args wire.ChatSetModeArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.SetMode(args.ID, args.Mode)
	})
	handle(wire.OpChatSetModel, func(c opmux.Call) (any, error) {
		var args wire.ChatSetModelArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.SetModel(c.Context(), args.ID, args.Model)
	})
	handle(wire.OpChatSetOption, func(c opmux.Call) (any, error) {
		var args wire.ChatSetOptionArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.SetOption(c.Context(), args.ID, args.Option, args.Value)
	})
	handle(wire.OpChatFork, func(c opmux.Call) (any, error) {
		var args wire.ChatForkArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return h.Fork(c.Context(), args)
	})
	handle(wire.OpChatPermission, func(c opmux.Call) (any, error) {
		var args wire.ChatPermissionArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, h.Permission(args)
	})
}

func idOp(fn func(string) (wire.ChatInfo, error)) opmux.Handler {
	return func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return fn(args.ID)
	}
}

// Attach returns the chat and its events after args.Since, one page of at
// most a megabyte (and args.Limit events when set).
func (h *Host) Attach(args wire.ChatAttachArgs) (wire.ChatAttachResult, error) {
	c, err := h.get(args.ID)
	if err != nil {
		return wire.ChatAttachResult{}, err
	}
	c.mu.Lock()
	if err := c.loadLocked(); err != nil {
		c.mu.Unlock()
		return wire.ChatAttachResult{}, err
	}
	events := c.events
	st := c.store
	info := c.info
	c.mu.Unlock()
	if len(events) > 0 && args.Since < events[0].Seq-1 && st != nil {
		// older than memory holds: read them back from the transcript
		if all, err := readEvents(st.dir); err == nil {
			events = append(olderThan(all, events[0].Seq), events...)
		}
	}
	out := wire.ChatAttachResult{Info: info, Events: []wire.ChatEvent{}}
	size := 0
	for _, ev := range events {
		if ev.Seq <= args.Since {
			continue
		}
		if (args.Limit > 0 && len(out.Events) >= args.Limit) || (size+len(ev.Data)+128 > pageBytes && len(out.Events) > 0) {
			out.More = true
			break
		}
		size += len(ev.Data) + 128
		out.Events = append(out.Events, ev)
	}
	return out, nil
}

func olderThan(list []wire.ChatEvent, seq int64) []wire.ChatEvent {
	var out []wire.ChatEvent
	for _, ev := range list {
		if ev.Seq < seq {
			out = append(out, ev)
		}
	}
	return out
}

// Rename titles the chat.
func (h *Host) Rename(id, title string) (wire.ChatInfo, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return wire.ChatInfo{}, wire.NewError(wire.CodeInvalid, "Give the chat a title.")
	}
	return h.change(id, func(c *chat) {
		c.emitLocked(wire.ChatEvTitle, wire.ChatTitleData{Title: oneLine(title, 200)})
	})
}

// Read marks the chat's last turn read.
func (h *Host) Read(id string) (wire.ChatInfo, error) {
	return h.change(id, func(c *chat) {
		c.info.Unread = false
		c.publishInfoLocked()
	})
}

// SetMode sets how far the chat goes before asking; it applies from the
// next permission request on, with no restart.
func (h *Host) SetMode(id, mode string) (wire.ChatInfo, error) {
	if !validMode(mode) {
		return wire.ChatInfo{}, wire.NewError(wire.CodeInvalid, "A chat's mode is read-only, ask or auto.")
	}
	return h.change(id, func(c *chat) {
		c.info.Mode = mode
		c.emitLocked(wire.ChatEvMode, modeData(mode))
	})
}

func (h *Host) change(id string, fn func(*chat)) (wire.ChatInfo, error) {
	c, err := h.get(id)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.loadLocked(); err != nil {
		return wire.ChatInfo{}, err
	}
	fn(c)
	c.saveMetaLocked()
	return c.info, nil
}

// SetModel chooses the harness's model for the chat; while no harness runs
// the choice waits for the next start.
func (h *Host) SetModel(ctx context.Context, id, model string) (wire.ChatInfo, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return wire.ChatInfo{}, wire.NewError(wire.CodeInvalid, "Name the model.")
	}
	c, err := h.get(id)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, optionTimeout)
	defer cancel()
	if err := c.setModel(ctx, model); err != nil {
		return wire.ChatInfo{}, err
	}
	return c.snapshot(), nil
}

// SetOption sets one of the harness's options for the chat.
func (h *Host) SetOption(ctx context.Context, id, option, value string) (wire.ChatInfo, error) {
	if strings.TrimSpace(option) == "" {
		return wire.ChatInfo{}, wire.NewError(wire.CodeInvalid, "Name the option.")
	}
	c, err := h.get(id)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, optionTimeout)
	defer cancel()
	if err := c.setOption(ctx, option, value); err != nil {
		return wire.ChatInfo{}, err
	}
	return c.snapshot(), nil
}

func (c *chat) setModel(ctx context.Context, model string) error {
	c.mu.Lock()
	if c.client == nil {
		c.wantModel = model
		c.mu.Unlock()
		return nil
	}
	id := ""
	for _, o := range c.tr.Options() {
		if o.Category == acp.CategoryModel {
			id = o.ID
		}
	}
	c.mu.Unlock()
	if id == "" {
		return wire.NewError(wire.CodeUnsupported, "This harness offers no choice of model.")
	}
	return c.setOption(ctx, id, model)
}

func (c *chat) setOption(ctx context.Context, option, value string) error {
	c.mu.Lock()
	client, sid := c.client, c.acpSession
	if client == nil {
		if c.wantOptions == nil {
			c.wantOptions = map[string]string{}
		}
		c.wantOptions[option] = value
		c.mu.Unlock()
		return nil
	}
	var known *acp.ConfigOption
	for _, o := range c.tr.Options() {
		if o.ID == option {
			known = &o
		}
	}
	c.mu.Unlock()
	if known == nil {
		return wire.NewError(wire.CodeInvalid, "This harness has no option called "+option+".")
	}
	var v any = value
	if known.Type == "boolean" {
		v = value == "true"
	} else if len(known.Options) > 0 && !hasValue(known.Options, value) {
		return wire.NewError(wire.CodeInvalid, value+" is not one of the choices of "+known.Name+".")
	}
	opts, err := client.SetConfigOption(ctx, sid, option, v)
	if err != nil {
		var rpc *acp.Error
		if errors.As(err, &rpc) {
			return wire.NewError(wire.CodeInvalid, "The harness refused: "+oneLine(rpc.Message, 200))
		}
		return wire.NewError(wire.CodeUnavailable, "The harness did not take the change.")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, ev := range c.tr.SetOptions(opts) {
		c.emitLocked(ev.Kind, ev.Data)
	}
	return nil
}

func hasValue(list []acp.ConfigValue, v string) bool {
	for _, c := range list {
		if c.Value == v {
			return true
		}
	}
	return false
}
