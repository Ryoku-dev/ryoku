package mobile

import (
	"net/http"
	"slices"
	"strings"
)

type threadMessage struct {
	ID    string     `json:"id"`
	Mine  bool       `json:"mine"`
	Text  string     `json:"text"`
	At    int64      `json:"at"`
	Tools []chatTool `json:"tools,omitempty"`
}

func (d nativeDetail) transcript(owner, key, before string) ([]threadMessage, bool) {
	lines := []threadMessage{}
	budget := 192 << 10
	for i := len(d.Messages) - 1; i >= 0; i-- {
		m := d.Messages[i]
		if len(m.Images) > 0 {
			for _, im := range m.Images[:min(2, len(m.Images))] {
				m.Text = "▧ " + musicLabel(im.Name, "Image") + "\n" + m.Text
			}
		}
		tools := toolsForPhone(m.Activity)
		if m.Role != "bot" && m.Role != "user" || strings.TrimSpace(m.Text) == "" && len(tools) == 0 {
			continue
		}
		id := kitID(owner, "message", key+"\x00"+m.ID)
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
		lines = append(lines, threadMessage{id, m.Role == "user", text, m.At, tools})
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
		fail(w, 503, ryoniUnavailable)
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
			if strings.TrimSpace(index.Workspace.OmpDrafts[t.ID]) != "" {
				fail(w, 409, "Finish the existing desktop draft before sending.")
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
		default:
			if !req.apply(r.Context(), owner, t.ID, op) {
				fail(w, 400, "That option is no longer available. Refresh the thread.")
				return
			}
		}
		if !s.ryoniStillAllowed(r, ryoniAccess) {
			fail(w, 403, "Ryoni paused")
			return
		}
		_, err = ryoniRPC(r.Context(), op)
		if err != nil {
			fail(w, 409, "Ryoni couldn’t confirm that action. Check the thread before retrying.")
			return
		}
		s.ryoniResult(w, r, ryoniAccess, struct{}{})
		return
	}
	snapshot, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat", "chatId": t.ID})
	if err != nil || snapshot.OmpChat == nil {
		fail(w, 503, "Couldn’t load this thread. Try again.")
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
	s.ryoniResult(w, r, ryoniAccess, map[string]any{
		"progress": d.progress(), "queue": queue,
		"thread": index.row(owner, *t), "messages": messages, "more": more,
		"busy": d.Busy, "status": musicLabel(d.Status, ""), "stream": boundedText(d.Stream, 24000), "queued": queued,
		"reviews": d.reviews(owner, *t), "draft": strings.TrimSpace(snapshot.Workspace.OmpDrafts[t.ID]) != "",
	})
}
