package chat

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"

	"ryoku/oni/internal/acp"
	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// perm is one permission request open in a chat: the harness's own (call
// set), or one of Oni's tool approvals for the chat's harness, mirrored
// into the chat (call nil).
type perm struct {
	request  string
	call     *acp.PermissionCall
	cancel   context.CancelFunc
	approval string
	// chosen is the option the person picked in the chat, so the harness
	// gets that exact option back.
	chosen string
}

// handler is what a chat's harness sends.
type handler struct{ c *chat }

func (h handler) Update(n acp.SessionNotification) {
	c := h.c
	c.mu.Lock()
	defer c.mu.Unlock()
	if n.SessionID != "" && c.acpSession != "" && n.SessionID != c.acpSession {
		return
	}
	for _, ev := range c.tr.Update(n.Update) {
		c.emitLocked(ev.Kind, ev.Data)
	}
}

// Permission decides by the chat's mode, or asks the person through the
// broker and answers when they do. Every request shows in the chat.
func (h handler) Permission(p *acp.PermissionCall) {
	c := h.c
	c.mu.Lock()
	defer c.mu.Unlock()
	req := "p" + strconv.FormatInt(c.seq+1, 10)
	data := wire.ChatPermissionData{
		Request: req,
		Call:    p.ToolCall.ToolCallID,
		Title:   permissionTitle(p),
		Kind:    acp.ToolKind(p.ToolCall.Kind),
		Input:   acp.InputText(p.ToolCall.RawInput),
		Options: make([]wire.ChatPermissionOption, 0, len(p.Options)),
	}
	for _, o := range p.Options {
		data.Options = append(data.Options, wire.ChatPermissionOption{ID: o.OptionID, Label: o.Name, Kind: o.Kind})
	}
	c.emitLocked(wire.ChatEvPermission, data)
	if c.info.Bot != "" && botVerbCall(p.ToolCall) {
		// a bot's own verbs reach only its own run, in every mode
		c.resolveLocked(req, p, wire.VerdictOnce, wire.ChatByPolicy)
		return
	}
	switch decide(c.info.Mode, p.ToolCall, c.workspace) {
	case allow:
		c.resolveLocked(req, p, wire.VerdictOnce, wire.ChatByPolicy)
		return
	case refuse:
		c.resolveLocked(req, p, wire.VerdictDeny, wire.ChatByPolicy)
		c.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticePolicy,
			Text: "The chat is read-only, so Oni refused: " + data.Title + "."})
		return
	}
	if c.botPermissionLocked(req, p, data) {
		return
	}
	rec, err := harness.Lookup(c.info.Harness)
	if err != nil || c.sess == nil || c.client == nil {
		c.resolveLocked(req, p, "", wire.ChatByUser)
		return
	}
	ctx, cancel := context.WithCancel(c.h.ctx)
	pm := &perm{request: req, call: p, cancel: cancel}
	c.perms[req] = pm
	c.setStateLocked(wire.ChatWaiting)
	r := assist.PermissionRequest(rec, *c.sess, c.client.Pid(), p, approve.AgentTTL)
	r.Opened = func(a wire.Approval) {
		c.mu.Lock()
		pm.approval = a.ID
		c.mu.Unlock()
	}
	c.h.spawn(func(context.Context) {
		defer cancel()
		verdict, answered, err := c.h.o.Broker.Wait(ctx, r)
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.perms, req)
		if err != nil || !answered {
			verdict = ""
		}
		if pm.chosen != "" && answered {
			_ = p.Select(pm.chosen)
			c.emitLocked(wire.ChatEvPermissionResolved, wire.ChatPermissionResolvedData{Request: req, Option: pm.chosen, Outcome: wire.ChatOutcomeSelected, By: wire.ChatByUser})
		} else {
			c.resolveLocked(req, p, verdict, wire.ChatByUser)
		}
		c.setStateLocked(c.restingStateLocked())
	})
}

// resolveLocked answers p with verdict (cancels it when verdict is empty
// or no option carries it) and writes the outcome into the chat.
func (c *chat) resolveLocked(req string, p *acp.PermissionCall, verdict, by string) {
	d := wire.ChatPermissionResolvedData{Request: req, Outcome: wire.ChatOutcomeCancelled, By: by}
	if verdict == "" {
		_ = p.Cancel()
	} else if option, _ := p.Answer(verdict); option != "" {
		d.Option, d.Outcome = option, wire.ChatOutcomeSelected
	}
	c.emitLocked(wire.ChatEvPermissionResolved, d)
}

// permissionTitle is the harness's own title of the call, or its kind.
func permissionTitle(p *acp.PermissionCall) string {
	if t := strings.TrimSpace(p.ToolCall.Title); t != "" {
		return oneLine(t, 200)
	}
	return "Use a tool (" + acp.ToolKind(p.ToolCall.Kind) + ")"
}

type decision int

const (
	ask decision = iota
	allow
	refuse
)

// decide applies the chat's mode to a permission request. read-only
// allows reading and searching inside the chat's folder, thinking and
// fetching, and refuses the rest; ask allows only those reads inside the
// folder and a command that is exactly one call of `ryoni tool`, which Oni
// asks about itself; auto allows everything. Oni's own approvals still
// apply to every `ryoni tool` call in every mode. Harness permissions are
// advisory: what keeps a harness in its folder is the Shield.
func decide(mode string, call acp.ToolCall, workspace string) decision {
	kind := acp.ToolKind(call.Kind)
	inside := kind == "read" || kind == "search"
	inside = inside && within(call, workspace)
	switch mode {
	case wire.ChatModeAuto:
		return allow
	case wire.ChatModeReadOnly:
		if inside || kind == "think" || kind == "fetch" {
			return allow
		}
		return refuse
	}
	if inside || kind == "think" || oniToolCall(call) {
		return allow
	}
	return ask
}

// within reports a call whose files all lie inside workspace: the
// locations it names, or else the path its input names.
func within(call acp.ToolCall, workspace string) bool {
	paths := make([]string, 0, len(call.Locations))
	for _, l := range call.Locations {
		paths = append(paths, l.Path)
	}
	if len(paths) == 0 {
		var in map[string]json.RawMessage
		if json.Unmarshal(call.RawInput, &in) != nil {
			return false
		}
		for _, key := range []string{"path", "file_path"} {
			var p string
			if json.Unmarshal(in[key], &p) == nil && p != "" {
				paths = append(paths, p)
			}
		}
	}
	if len(paths) == 0 || workspace == "" {
		return false
	}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			p = filepath.Join(workspace, p)
		}
		p = filepath.Clean(p)
		if p != workspace && !strings.HasPrefix(p, strings.TrimSuffix(workspace, "/")+"/") {
			return false
		}
	}
	return true
}

// oniToolCall reports a command that is one plain call of `ryoni tool`:
// Oni asks about that call itself, so the harness's own question would
// only ask twice. Anything a shell would read as more than one command, a
// substitution or a redirection, is not one.
func oniToolCall(call acp.ToolCall) bool {
	if acp.ToolKind(call.Kind) != "execute" {
		return false
	}
	var in struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(call.RawInput, &in) != nil {
		return false
	}
	cmd := strings.TrimSpace(in.Command)
	if !strings.HasPrefix(cmd, "ryoni tool ") {
		return false
	}
	return !strings.ContainsAny(cmd, ";&|`$<>(){}\n\r\\")
}

// Permission answers a permission request shown in chat id with the
// option the person picked. Only the person reaches this: the op is
// person-only.
func (h *Host) Permission(args wire.ChatPermissionArgs) error {
	c, err := h.get(args.ID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	pm := c.perms[args.Request]
	if pm == nil {
		c.mu.Unlock()
		return wire.NewError(wire.CodeNotFound, "That question is no longer waiting for an answer.")
	}
	approval := pm.approval
	verdict := ""
	if pm.call != nil {
		for _, o := range pm.call.Options {
			if o.OptionID == args.Option {
				verdict = acp.VerdictOf(o.Kind)
			}
		}
	} else {
		verdict = args.Option
	}
	if verdict == "" {
		c.mu.Unlock()
		return wire.NewError(wire.CodeInvalid, "That answer is not one this question offers.")
	}
	if approval == "" {
		c.mu.Unlock()
		return wire.NewError(wire.CodeBusy, "That question is still opening; answer it again in a moment.")
	}
	if pm.call != nil {
		pm.chosen = args.Option
	}
	c.mu.Unlock()
	if err := h.o.Broker.Answer(approval, verdict); err != nil {
		c.mu.Lock()
		if pm.chosen == args.Option {
			pm.chosen = ""
		}
		c.mu.Unlock()
		return err
	}
	return nil
}

// ApprovalOf is the broker approval behind permission request of chat id,
// so the control role can refuse an answer from the process that asked.
func (h *Host) ApprovalOf(id, request string) (string, bool) {
	c, err := h.get(id)
	if err != nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	pm := c.perms[request]
	if pm == nil || pm.approval == "" {
		return "", false
	}
	return pm.approval, true
}

// mirroredOptions are Oni's approval answers as chat options.
var mirroredOptions = map[string]wire.ChatPermissionOption{
	wire.VerdictOnce:    {ID: wire.VerdictOnce, Label: "Allow once", Kind: acp.AllowOnce},
	wire.VerdictSession: {ID: wire.VerdictSession, Label: "Allow for this chat", Kind: acp.AllowAlways},
	wire.VerdictAlways:  {ID: wire.VerdictAlways, Label: "Always allow", Kind: acp.AllowAlways},
	wire.VerdictDeny:    {ID: wire.VerdictDeny, Label: "Deny", Kind: acp.RejectOnce},
}

// ApprovalsChanged shows each waiting tool approval a chat's harness asked
// for (through `ryoni tool`) in that chat, so it can be answered there too.
func (h *Host) ApprovalsChanged(pending []wire.Approval) {
	for _, a := range pending {
		if a.Kind != approve.KindTool || a.Requester.Session == "" {
			continue
		}
		h.mu.Lock()
		_, shown := h.mirrored[a.ID]
		h.mu.Unlock()
		if shown {
			continue
		}
		for _, c := range h.list() {
			c.mu.Lock()
			if c.sess == nil || c.sess.ID != a.Requester.Session {
				c.mu.Unlock()
				continue
			}
			req := "a-" + a.ID
			data := wire.ChatPermissionData{Request: req, Title: a.Title, Kind: classKind(a.Class), Input: a.Subject}
			for _, v := range a.Options {
				if o, ok := mirroredOptions[v]; ok {
					data.Options = append(data.Options, o)
				}
			}
			h.mu.Lock()
			h.mirrored[a.ID] = c
			h.mu.Unlock()
			c.perms[req] = &perm{request: req, approval: a.ID}
			c.emitLocked(wire.ChatEvPermission, data)
			c.setStateLocked(wire.ChatWaiting)
			c.mu.Unlock()
			break
		}
	}
}

// ApprovalResolved writes how a mirrored approval ended into its chat.
func (h *Host) ApprovalResolved(a wire.Approval, verdict string, answered bool) {
	h.mu.Lock()
	c := h.mirrored[a.ID]
	delete(h.mirrored, a.ID)
	h.mu.Unlock()
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	req := "a-" + a.ID
	delete(c.perms, req)
	d := wire.ChatPermissionResolvedData{Request: req, Outcome: wire.ChatOutcomeCancelled, By: wire.ChatByUser}
	if answered {
		d.Option, d.Outcome = verdict, wire.ChatOutcomeSelected
	}
	c.emitLocked(wire.ChatEvPermissionResolved, d)
	c.setStateLocked(c.restingStateLocked())
}

// classKind is the tool kind a tool class reads as in a chat.
func classKind(class string) string {
	switch class {
	case wire.ClassExec:
		return "execute"
	case wire.ClassBrowser:
		return "fetch"
	}
	return "other"
}
