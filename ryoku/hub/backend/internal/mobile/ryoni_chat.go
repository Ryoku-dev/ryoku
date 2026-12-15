package mobile

import (
	"net/http"
	"slices"
	"strings"
)

type threadMessage struct {
	ID   string `json:"id"`
	Mine bool   `json:"mine"`
	Text string `json:"text"`
	At   int64  `json:"at"`
}

func (d nativeDetail) transcript(owner, key, before string) ([]threadMessage, bool) {
	lines := []threadMessage{}
	budget := 192 << 10
	for i := len(d.Messages) - 1; i >= 0; i-- {
		m := d.Messages[i]
		if m.Role != "bot" && m.Role != "user" || strings.TrimSpace(m.Text) == "" {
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
		lines = append(lines, threadMessage{id, m.Role == "user", text, m.At})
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
		var req struct{ Action, Text string }
		if !decode(w, r, 128<<10, &req) {
			return
		}
		req.Text = strings.TrimSpace(req.Text)
		op := map[string]any{"chatId": t.ID}
		switch req.Action {
		case "send", "queue":
			if req.Text == "" || len([]rune(req.Text)) > 24000 {
				fail(w, 400, "Enter a message of up to 24,000 characters.")
				return
			}
			if strings.TrimSpace(index.Workspace.OmpDrafts[t.ID]) != "" {
				fail(w, 409, "Finish the existing desktop draft before sending.")
				return
			}
			op["op"] = "omp-send"
			op["text"] = req.Text
			if req.Action == "queue" {
				op["op"] = "omp-chat-queue"
				op["action"] = "follow_up"
			}
		case "stop":
			op["op"] = "omp-cancel"
		default:
			fail(w, 400, "Choose a thread action.")
			return
		}
		if !s.stillAllowed(r, ryoniAccess) {
			fail(w, 403, "Ryoni paused")
			return
		}
		_, err = ryoniRPC(r.Context(), op)
		if err != nil {
			fail(w, 409, "Ryoni couldn’t confirm that action. Check the thread before retrying.")
			return
		}
		s.kitResult(w, r, ryoniAccess, struct{}{})
		return
	}
	snapshot, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat", "chatId": t.ID})
	if err != nil || snapshot.OmpChat == nil {
		fail(w, 503, "Couldn’t load this thread. Try again.")
		return
	}
	d := snapshot.OmpChat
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
	s.kitResult(w, r, ryoniAccess, map[string]any{
		"thread": index.row(owner, *t), "messages": messages, "more": more,
		"busy": d.Busy, "status": musicLabel(d.Status, ""), "stream": boundedText(d.Stream, 24000), "queued": queued,
		"reviews": d.reviews(owner, *t), "draft": strings.TrimSpace(snapshot.Workspace.OmpDrafts[t.ID]) != "",
	})
}
