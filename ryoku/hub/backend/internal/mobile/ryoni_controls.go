package mobile

import (
	"net/http"
	"slices"
	"strings"
)

type controlRequest struct{ Action, Thread, Permission, Text string }

func (body controlRequest) hasText() bool { return body.Text != "" && len([]rune(body.Text)) <= 4000 }

func (s *ryoniSnapshot) botOp(owner, key string, grants phoneGrants, body controlRequest) map[string]any {
	for _, bot := range s.Workspace.Bots {
		if bot.ID == "" || kitID(owner, "bot", bot.ID) != key {
			continue
		}
		row, thread := s.profile(owner, bot, grants)
		if body.Thread != row.Thread {
			return nil
		}
		active := thread.ID != "" && slices.Contains(s.Active, thread.ID)
		switch body.Action {
		case "pause", "resume":
			paused := body.Action == "pause"
			if bot.ID != "controller" && paused != bot.Paused {
				return map[string]any{"op": "bot-work", "action": "pause", "botId": bot.ID, "paused": paused}
			}
		case "cancel":
			if active {
				return map[string]any{"op": "bot-cancel", "threadId": thread.ID}
			}
		case "queue":
			if active && body.hasText() {
				return map[string]any{"op": "bot-queue", "action": "add", "botId": bot.ID, "threadId": thread.ID, "text": body.Text}
			}
		case "access":
			if !active && thread.ID != "" && slices.Contains([]string{"default", "ask", "read-only", "full"}, body.Permission) {
				return map[string]any{"op": "bot-chat-access", "botId": bot.ID, "threadId": thread.ID, "permission": body.Permission}
			}
		case "task":
			if bot.ID != "controller" && body.hasText() {
				return map[string]any{"op": "task-create", "botId": bot.ID, "text": body.Text}
			}
		}
	}
	return nil
}

func (s *ryoniSnapshot) taskOp(owner, key string, body controlRequest) map[string]any {
	if key == "new" && body.Action == "create" && body.hasText() {
		return map[string]any{"op": "task-create", "text": body.Text}
	}
	for _, task := range s.Workspace.Tasks {
		if task.Flow == nil || task.ID == "" || key != taskTicket(owner, task) {
			continue
		}
		stage := task.Flow.Stage
		op := map[string]any{"taskId": task.ID}
		switch {
		case body.Action == "answer" && body.hasText() && (stage == "ask" || stage == "held" || stage == "done"):
			op["text"] = body.Text
		case body.Action == "stop" && stage != "done" && stage != "held":
		case body.Action == "resume" && stage == "held":
		case body.Action == "done" && (stage == "held" || stage == "ask" || stage == "ready"):
		default:
			return nil
		}
		op["op"] = "task-" + body.Action
		return op
	}
	return nil
}

func taskTicket(owner string, task nativeTask) string {
	key := task.ID
	if task.Flow != nil {
		key += "\x00" + task.Flow.Stage + "\x00" + task.Flow.Question
	}
	return kitID(owner, "task", key)
}

func (s Service) ryoniControl(w http.ResponseWriter, r *http.Request, st state, id string) {
	var body controlRequest
	if !decode(w, r, 24<<10, &body) {
		return
	}
	body.Text = strings.TrimSpace(body.Text)
	allowed := ryoniAccess
	if body.Action == "access" || body.Action == "answer" || body.Action == "done" {
		allowed = ryoniReview
	}
	if !allowed(st.permissions) {
		fail(w, 403, "Enable Ryoni reviews for this phone.")
		return
	}
	snapshot, err := ryoniRPC(r.Context(), map[string]any{"op": "get"})
	if err != nil {
		fail(w, 503, ryoniUnavailable)
		return
	}
	var op map[string]any
	if bot := r.PathValue("bot"); bot != "" {
		op = snapshot.botOp(st.Keys[id], bot, st.phoneGrants, body)
	} else {
		op = snapshot.taskOp(st.Keys[id], r.PathValue("task"), body)
	}
	if op == nil {
		fail(w, 409, "This changed in Ryoni. Refresh and try again.")
		return
	}
	if !s.ryoniStillAllowed(r, allowed) {
		fail(w, 403, "Sharing paused")
		return
	}
	if _, err := ryoniRPC(r.Context(), op); err != nil {
		fail(w, 503, "Check the result in Ryoni before trying again.")
		return
	}
	send(w, 200, struct{}{})
}
