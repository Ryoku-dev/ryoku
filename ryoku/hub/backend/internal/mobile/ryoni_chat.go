package mobile

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type threadMessage struct {
	ID    string     `json:"id"`
	Mine  bool       `json:"mine"`
	Text  string     `json:"text"`
	At    int64      `json:"at"`
	Tools []chatTool `json:"tools,omitempty"`
	// Stopped marks where the person cut the answer off.
	Stopped bool `json:"stopped,omitempty"`
}

func (d nativeDetail) transcript(owner, key, before string) ([]threadMessage, bool) {
	lines := []threadMessage{}
	budget := 192 << 10
	// A running turn's own words are only in the live parts until the turn is saved.
	all := slices.Clip(d.Messages)
	for _, part := range d.StreamParts {
		if part.Kind == "prompt" && !slices.ContainsFunc(d.Messages, func(m nativeMessage) bool { return m.PromptID == part.Message.PromptID }) {
			all = append(all, part.Message)
		}
	}
	for i := len(all) - 1; i >= 0; i-- {
		m := all[i]
		if len(m.Images) > 0 {
			for _, im := range m.Images[:min(2, len(m.Images))] {
				m.Text = "▧ " + musicLabel(im.Name, "Image") + "\n" + m.Text
			}
		}
		tools := toolsForPhone(m.Activity)
		if m.Role != "bot" && m.Role != "user" || strings.TrimSpace(m.Text) == "" && len(tools) == 0 {
			continue
		}
		// The live prompt and the saved message share only the prompt id.
		id := kitID(owner, "message", key+"\x00"+cmp.Or(m.PromptID, m.ID))
		if before != "" {
			if id == before {
				before = ""
			}
			continue
		}
		if len(lines) == 80 || budget <= 0 {
			slices.Reverse(lines)
			return lines, true
		}
		text := boundedText(m.Text, 24000)
		lines = append(lines, threadMessage{id, m.Role == "user", text, m.At, tools, m.Stopped})
		budget -= len(text)
	}
	slices.Reverse(lines)
	return lines, false
}
func (s Service) ryoniChat(w http.ResponseWriter, r *http.Request, st state, id string) {
	key := r.PathValue("thread")
	owner := st.Keys[id]
	index, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	t := index.thread(owner, key)
	if t == nil {
		fail(w, 404, "Thread unavailable")
		return
	}
	if r.Method == http.MethodPost {
		var req composerRequest
		if !decode(w, r, 6<<20, &req) {
			return
		}
		req.Text = strings.TrimSpace(req.Text)
		if !req.validImages() {
			fail(w, 400, "Choose up to two images under 2 MB each.")
			return
		}
		op := map[string]any{"chatId": t.ID}
		switch req.Action {
		case "send", "queue", "steer":
			if req.Text == "" && len(req.Images) == 0 || len([]rune(req.Text)) > 24000 {
				fail(w, 400, "Enter a message of up to 24,000 characters.")
				return
			}
			op["op"] = "omp-send"
			op["text"] = req.Text
			if len(req.Images) > 0 {
				op["images"] = req.Images
			}
			if req.Action == "queue" || req.Action == "steer" {
				op["op"] = "omp-chat-queue"
				op["action"] = "follow_up"
				if req.Action == "steer" {
					op["action"] = "steer"
				}
			}
		case "stop":
			op["op"] = "omp-cancel"
		case "access":
			if !ryoniReview(st.permissions) {
				failCode(w, 403, approvalsOff, "approvals")
				return
			}
			if !slices.Contains([]string{"default", "ask", "full"}, req.Permission) {
				fail(w, 400, "Choose a conversation access mode.")
				return
			}
			op["op"], op["permission"] = "omp-chat-access", req.Permission
		case "delete":
			op["op"], op["chatIds"] = "omp-chat-delete", []string{t.ID}
		case "retry", "compact":
			op["op"], op["action"] = "omp-chat-action", req.Action
		default:
			if why := req.apply(r.Context(), owner, t.ID, op); why != "" {
				fail(w, 400, why)
				return
			}
		}
		if !s.lateAccess(w, r, ryoniRight) {
			return
		}
		result, err := ryoniRPC(r.Context(), op)
		if err != nil {
			// A send that lands on a running thread is not a failure: the phone reads
			// code "busy" and offers the same text as a queue instead.
			if req.Action == "send" && faultOf(err) == engineRefused {
				if working, ok := s.threadWorking(r.Context(), t.ID); ok && working {
					failCode(w, 409, busyText(err), "busy")
					return
				}
			}
			ryoniFault(w, err, ryoniUnavailable, ryoniUncertain)
			return
		}
		if row, bad := refusedTrash(result.OmpDeleteResults); bad {
			fail(w, 409, binText(row.Reason, "This thread is still in use. Try again after its turn ends."))
			return
		}
		s.ryoniResult(w, r, ryoniRight, struct{}{})
		return
	}
	snapshot, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat", "chatId": t.ID})
	if err != nil || snapshot.OmpChat == nil {
		ryoniOffline(w, "Couldn’t load this thread. Try again.")
		return
	}
	d := snapshot.OmpChat
	index.OmpChatActivity = map[string]nativeActivity{t.ID: {Working: d.Busy, Attention: len(d.Dialogs) > 0}}
	messages, more := d.transcript(owner, key, r.URL.Query().Get("before"))
	queued := []string{}
	for _, m := range d.QueuedMessages {
		if len(queued) >= 8 {
			break
		}
		queued = append(queued, boundedText(m.Text, 800))
	}
	if len(queued) == 0 && d.Queued != "" {
		queued = append(queued, boundedText(d.Queued, 800))
	}
	queue := d.QueuedMessages[:min(len(d.QueuedMessages), 8)]
	s.ryoniResult(w, r, ryoniRight, map[string]any{
		"progress": d.progress(), "queue": queue,
		"thread": index.row(owner, *t), "messages": messages, "more": more,
		"busy": d.Busy, "status": musicLabel(d.Status, ""), "stream": boundedText(d.Stream, 24000), "queued": queued,
		"reviews": d.reviews(owner, *t), "draft": strings.TrimSpace(snapshot.Workspace.OmpDrafts[t.ID]) != "",
	})
}

// threadWorking asks the engine, never the words: a refusal is busy only when that
// thread is running, whatever else Ryoni happened to say. ok is false when the engine
// could not answer, which says nothing at all about the thread.
func (s Service) threadWorking(ctx context.Context, chat string) (working, ok bool) {
	activity, err := ryoniRPC(ctx, map[string]any{"op": "omp-chat-activity"})
	if err != nil {
		return false, false
	}
	return activity.OmpChatActivity[chat].Working, true
}

func busyText(err error) string {
	var engine engineError
	if errors.As(err, &engine) && safeSentence(engine.text) {
		return engine.text
	}
	return "Ryoni is already working in this thread. Wait or stop it first."
}

// binText keeps the engine's own reason when it stays away from paths and long dumps.
func binText(reason, fallback string) string {
	if safeSentence(reason) {
		return reason
	}
	return fallback
}

// refusedTrash is the first thread the engine would not move to the bin.
func refusedTrash(rows []trashResult) (trashResult, bool) {
	for _, row := range rows {
		if row.Status != "deleted" && row.Status != "hidden" {
			return row, true
		}
	}
	return trashResult{}, false
}

// binRows are the threads waiting in the bin, newest first as the engine keeps them. A
// thread of a project the owner hid stays out of the bin, as it stays out of the list.
func binRows(hidden []string, data *ryoniSnapshot) []nativeTrash {
	rows := []nativeTrash{}
	for _, row := range data.OmpTrash {
		if len(rows) >= 60 {
			break
		}
		if row.ID == "" || slices.Contains(hidden, row.Cwd) {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

// ryoniTrash lists the threads waiting in the bin.
func (s Service) ryoniTrash(w http.ResponseWriter, r *http.Request, st state, id string) {
	index, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	data, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat-trash"})
	if err != nil {
		ryoniOffline(w, "Couldn’t load the bin. Try again.")
		return
	}
	owner, home := st.Keys[id], os.Getenv("HOME")
	rows := []trashRow{}
	for _, row := range binRows(index.Workspace.HiddenOmpProjects, data) {
		project := ""
		if row.Cwd != "" && row.Cwd != home {
			project = filepath.Base(row.Cwd)
		}
		rows = append(rows, trashRow{kitID(owner, "thread", row.ID), titleLabel(row.Title, "Conversation"), project, row.DeletedAt})
	}
	s.ryoniResult(w, r, ryoniRight, map[string]any{"threads": rows})
}

func (s Service) ryoniTrashAction(w http.ResponseWriter, r *http.Request, st state, id string) {
	var body struct{ Action string }
	if !decode(w, r, 128, &body) {
		return
	}
	if body.Action != "restore" {
		fail(w, 400, staleOption)
		return
	}
	owner, key := st.Keys[id], r.PathValue("thread")
	data, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat-trash"})
	if err != nil {
		ryoniOffline(w, "Couldn’t load the bin. Try again.")
		return
	}
	engine := ""
	index, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	for _, row := range binRows(index.Workspace.HiddenOmpProjects, data) {
		if kitID(owner, "thread", row.ID) == key {
			engine = row.ID
			break
		}
	}
	if engine == "" {
		fail(w, 404, "Thread unavailable")
		return
	}
	if !s.lateAccess(w, r, ryoniRight) {
		return
	}
	restored, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat-restore", "chatIds": []string{engine}})
	if err != nil {
		ryoniFault(w, err, "Couldn’t bring the thread back. Try again.", ryoniUncertain)
		return
	}
	for _, row := range restored.OmpRestoreFailures {
		if row.ID == engine || len(restored.OmpRestoreFailures) == 1 {
			fail(w, 409, binText(row.Reason, "That thread is still in the bin."))
			return
		}
	}
	// A bin thread is not in the live list, so nothing read here can describe it back. The
	// phone asks for the list again and finds it where it belongs. The engine keeps its old
	// list for a few seconds, so ask it to read the list again first; a failed refresh says
	// nothing about a restore that worked.
	ryoniRPC(r.Context(), map[string]any{"op": "omp-chats", "refresh": true})
	s.ryoniResult(w, r, ryoniRight, struct{}{})
}
