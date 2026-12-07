package assist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/acp"
	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/wire"
)

// runACP runs one prompt over the Agent Client Protocol in a session of
// its own. A permission the harness asks for goes to the person as an
// approval of its own, with the usual short wait; one nobody answers is
// cancelled, not refused, so the harness learns no refusal from silence.
func (a *Assist) runACP(ctx context.Context, rec harness.Record, s Session, prompt string) (string, error) {
	name := rec.Name
	h := &askHandler{a: a, ctx: ctx, rec: rec, s: s}
	client, err := acp.Start(s.Cmd(), h)
	if err != nil {
		return "", fmt.Errorf("Oni could not start %s.", name)
	}
	defer client.Close()
	h.mu.Lock()
	h.pid = client.Pid()
	h.mu.Unlock()
	stop := context.AfterFunc(ctx, client.Close)
	defer stop()
	if _, err := client.Initialize(ctx); err != nil {
		return "", acpFailure(ctx, name, "Oni could not initialize %s.", err)
	}
	session, err := client.NewSession(ctx, s.Workspace)
	if err != nil {
		return "", acpFailure(ctx, name, "Oni could not start a %s session.", err)
	}
	res, err := client.Prompt(ctx, session.SessionID, []acp.ContentBlock{{Type: "text", Text: prompt}})
	h.wait.Wait()
	if err != nil {
		return "", acpFailure(ctx, name, "%s could not complete the request; check its sign-in and configuration.", err)
	}
	answer, over := h.text()
	switch {
	case over:
		return "", errors.New("The harness's output exceeded Oni's limit.")
	case res.StopReason != acp.StopEndTurn:
		return "", fmt.Errorf("%s did not complete the request.", name)
	case strings.TrimSpace(answer) == "":
		return "", errors.New("The harness returned no answer.")
	}
	return strings.TrimSpace(answer), nil
}

// acpFailure is the sentence for a failed ACP step; a context that ended
// keeps its own error, so a timeout or cancel reads as one.
func acpFailure(ctx context.Context, name, format string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if acp.IsCode(err, acp.CodeAuthRequired) {
		return fmt.Errorf("%s needs you to sign in; run it once yourself, then try again.", name)
	}
	return fmt.Errorf(format, name)
}

// askHandler collects one ask's answer and hands its permission requests
// to the broker.
type askHandler struct {
	a    *Assist
	ctx  context.Context
	rec  harness.Record
	s    Session
	wait sync.WaitGroup

	mu     sync.Mutex
	pid    int
	answer strings.Builder
	over   bool
}

func (h *askHandler) text() (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.answer.String(), h.over
}

func (h *askHandler) Update(n acp.SessionNotification) {
	var u struct {
		SessionUpdate string          `json:"sessionUpdate"`
		Content       json.RawMessage `json:"content"`
	}
	if json.Unmarshal(n.Update, &u) != nil || u.SessionUpdate != "agent_message_chunk" {
		return
	}
	var block acp.ContentBlock
	if json.Unmarshal(u.Content, &block) != nil || block.Type != "text" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.answer.Len()+len(block.Text) > harness.OutputLimit {
		h.over = true
		return
	}
	h.answer.WriteString(block.Text)
}

func (h *askHandler) Permission(p *acp.PermissionCall) {
	if h.a.broker == nil {
		_ = p.Cancel()
		return
	}
	h.mu.Lock()
	pid := h.pid
	h.mu.Unlock()
	h.wait.Add(1)
	go func() {
		defer h.wait.Done()
		verdict, answered, err := h.a.broker.Wait(h.ctx, PermissionRequest(h.rec, h.s, pid, p, 0))
		if err != nil || !answered {
			_ = p.Cancel()
			return
		}
		_, _ = p.Answer(verdict)
	}()
}

// PermissionRequest is the approval a harness's ACP permission request
// becomes: what kind of thing the harness wants to do as the title, its
// command or path as the subject, its own title and the files it names as
// detail, the session's harness process as the asker. A zero ttl is the
// broker's usual wait.
func PermissionRequest(rec harness.Record, s Session, pid int, p *acp.PermissionCall, ttl time.Duration) approve.Request {
	detail := []string{}
	if title := strings.TrimSpace(p.ToolCall.Title); title != "" {
		detail = append(detail, title)
	}
	for _, l := range p.ToolCall.Locations {
		detail = append(detail, l.Path)
	}
	return approve.Request{
		Kind:    approve.KindAgent,
		Title:   rec.Name + " wants to " + wants(p.ToolCall.Kind) + ".",
		Subject: acp.InputText(p.ToolCall.RawInput),
		Detail:  detail,
		Options: acp.Verdicts(p.Options),
		TTL:     ttl,
		Requester: wire.Requester{
			Session: s.ID, Harness: rec.ID, Exe: rec.Command, Pid: pid, Shielded: s.Shielded,
		},
	}
}

// wants says what a tool call of kind does, to finish "omp wants to ...".
func wants(kind string) string {
	switch acp.ToolKind(kind) {
	case "execute":
		return "run a command"
	case "read":
		return "read a file"
	case "edit":
		return "change a file"
	case "delete":
		return "delete a file"
	case "move":
		return "move a file"
	case "search":
		return "search files"
	case "fetch":
		return "fetch from the web"
	}
	return "use a tool"
}
