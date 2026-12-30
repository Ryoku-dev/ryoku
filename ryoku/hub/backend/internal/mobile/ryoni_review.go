package mobile

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

func ryoniReview(p permissions) bool { return p.Ryoni && p.Reviews }

type nativeApproval struct {
	ID, Action, Target, Detail string
	Origin                     struct {
		ID, Kind, Title string
		FullAccess      bool
	}
	Vault               bool
	ProjectTool, Secret json.RawMessage
}

type nativeDialog struct {
	ID, Kind, Title, Text, Prefill, Placeholder, URL, HTML, SelectionMarker string
	Approval, Secret                                                        bool
	Options, Descriptions                                                   []string
	CheckedIndices                                                          []int
	MarkableCount                                                           int
	Questions                                                               []struct {
		ID, Question string
		Multi        bool
		Options      []struct{ Label, Description string }
	}
}

type mobileReview struct {
	ID        string           `json:"id"`
	Thread    string           `json:"thread,omitempty"`
	Origin    string           `json:"origin"`
	Kind      string           `json:"kind"`
	Title     string           `json:"title"`
	Detail    string           `json:"detail"`
	Options   []string         `json:"options"`
	Questions []mobileQuestion `json:"questions"`
	ref, chat string
	failed    bool
}

type mobileQuestion struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Multi    bool     `json:"multi"`
	ref      string
}

var approvalTitles = map[string]string{
	"team": "Change this worker team", "configure": "Update this worker", "read": "Read this conversation",
	"create": "Create a conversation", "rename": "Rename this conversation", "draft": "Save a draft",
	"send": "Send a message", "settle": "Settle this conversation", "snooze": "Snooze this conversation",
	"wake": "Wake this conversation", "schedule": "Change automation", "hire": "Create this worker",
	"assign": "Assign this task", "tool": "Allow this action?", "connector-access": "Change connector access",
	"ryoport": "Approve this Ryoport action?", "ryoport-view": "Open the guest view?",
	"ryoku-desktop": "Approve this desktop action?", "doctor": "Repair this issue?", "show": "Show this file?",
}

func newReview(owner, source, ref, origin string, payload any) mobileReview {
	raw, _ := json.Marshal(payload)
	return mobileReview{ID: kitID(owner, source, string(raw)), Origin: origin, ref: ref, Options: []string{}, Questions: []mobileQuestion{}}
}

func (item mobileReview) desktop() mobileReview {
	return mobileReview{ID: item.ID, Thread: item.Thread, Origin: "Ryoni", Kind: "desktop", Title: "Continue on your computer",
		Detail: "Open Ryoni to review this request.", Options: []string{}, Questions: []mobileQuestion{}}
}

func (item mobileReview) checked() mobileReview {
	raw, _ := json.Marshal(item)
	if len(raw) > 32<<10 || strings.TrimSpace(item.Title) == "" || strings.Contains(string(raw), "… (truncated)") || strings.Contains(string(raw), "ch elided…]") {
		return item.desktop()
	}
	return item
}

// Ryoni slices native previews in JavaScript UTF-16 code units.
func previewAtLimit(text string, limit int) bool {
	return len(text) >= limit && len(utf16.Encode([]rune(text))) >= limit
}

func (a nativeApproval) desktopOnly() bool {
	if a.Vault || a.Secret != nil || a.ProjectTool != nil || approvalTitles[a.Action] == "" ||
		strings.TrimSpace(a.Target) == "" || strings.TrimSpace(a.Origin.Title) == "" {
		return true
	}
	switch a.Action {
	case "create", "settle", "wake":
		return false
	case "tool":
		if previewAtLimit(a.Detail, 8000) || strings.HasPrefix(a.Detail, "Allow tool: ") && !strings.Contains(a.Detail, "\n") {
			return true
		}
	case "ryoport":
		if strings.Contains(a.Detail, "Includes scripted terminal input.") || a.Detail == "key in the Ryoport workspace" || a.Detail == "click in the Ryoport workspace" {
			return true
		}
	}
	return strings.TrimSpace(a.Detail) == ""
}

func (snapshot *ryoniSnapshot) reviews(owner string) []mobileReview {
	items := []mobileReview{}
	for _, a := range snapshot.ConversationApprovals {
		if a.ID == "" || a.Origin.ID == "" || a.Origin.Kind != "bot" && (a.Origin.Kind != "project" || snapshot.thread(owner, kitID(owner, "thread", a.Origin.ID)) == nil) {
			continue
		}
		item := newReview(owner, "approval", a.ID, a.Origin.Title, a)
		item.Kind, item.Title, item.Detail = "confirm", approvalTitles[a.Action], a.Target
		if a.Detail != "" {
			item.Detail += "\n\n" + a.Detail
		}
		if a.desktopOnly() {
			item = item.desktop()
		}
		items = append(items, item.checked())
	}
	for _, task := range snapshot.Workspace.Tasks {
		if len(items) >= 48 {
			break
		}
		if task.ID == "" || task.Flow == nil || task.Flow.Stage != "ask" || strings.TrimSpace(task.Flow.Question) == "" {
			continue
		}
		item := newReview(owner, "task-answer", task.ID, "Ryoni", task)
		item.Kind, item.Title, item.Detail = "input", task.Title, task.Flow.Question
		for _, bot := range snapshot.Workspace.Bots {
			if bot.ID == task.BotID {
				item.Origin = bot.Name
				break
			}
		}
		switch {
		// A failed run is a card that says why, with nothing to type into. A reason that Ryoni cut
		// short still says enough; only a question has to be read whole before it is answered.
		case task.failed() && strings.TrimSpace(task.Title) != "":
			item.Kind = "desktop"
		case previewAtLimit(task.Flow.Question, 1200):
			item = item.desktop()
		default:
			item = item.checked()
		}
		item.failed = task.failed()
		items = append(items, item)
	}
	return items
}

func (detail *nativeDetail) reviews(owner string, thread nativeThread) []mobileReview {
	items := []mobileReview{}
	for _, dialog := range detail.Dialogs {
		if dialog.ID == "" {
			continue
		}
		item := newReview(owner, "dialog-"+thread.ID, dialog.ID, thread.Title, dialog)
		item.chat, item.Thread = thread.ID, kitID(owner, "thread", thread.ID)
		items = append(items, item.dialog(dialog).checked())
		if len(items) >= 32 {
			break
		}
	}
	return items
}

func (item mobileReview) dialog(d nativeDialog) mobileReview {
	// Oh My Pi sends no message with an approval: the whole request is under the title's first line.
	_, asked, _ := strings.Cut(d.Title, "\n")
	if d.Secret || d.HTML != "" || d.URL != "" || previewAtLimit(d.Title, 2000) || previewAtLimit(d.Text, 20000) || previewAtLimit(d.Prefill, 20000) ||
		d.SelectionMarker == "checkbox" || len(d.CheckedIndices) != 0 || d.MarkableCount > 0 || previewAtLimit(d.Placeholder, 2000) ||
		d.Approval && (strings.TrimSpace(d.Text+asked) == "" || previewAtLimit(strings.TrimPrefix(d.Text, "Arguments: "), 8000)) {
		return item.desktop()
	}
	item.Kind, item.Title, item.Detail = d.Kind, d.Title, d.Text
	switch d.Kind {
	case "confirm":
	case "input", "editor":
		item.Kind = "input"
		for _, text := range []string{d.Placeholder, d.Prefill} {
			if text != "" {
				item.Detail = strings.TrimSpace(item.Detail + "\n\n" + text)
			}
		}
	case "select":
		if len(d.Options) == 0 || len(d.Options) > 64 || len(d.Descriptions) > len(d.Options) {
			return item.desktop()
		}
		for i, label := range d.Options {
			if strings.TrimSpace(label) == "" || slices.Contains(item.Options, label) {
				return item.desktop()
			}
			item.Options = append(item.Options, label)
			if i < len(d.Descriptions) && d.Descriptions[i] != "" {
				if previewAtLimit(d.Descriptions[i], 2000) {
					return item.desktop()
				}
				item.Detail += "\n\n" + label + " — " + d.Descriptions[i]
			}
		}
	case "ask":
		if len(d.Questions) == 0 || len(d.Questions) >= 40 {
			return item.desktop()
		}
		seen := map[string]bool{}
		for _, q := range d.Questions {
			if q.ID == "" || seen[q.ID] || previewAtLimit(q.ID, 180) || strings.TrimSpace(q.Question) == "" || previewAtLimit(q.Question, 2000) || len(q.Options) >= 100 {
				return item.desktop()
			}
			seen[q.ID] = true
			question := mobileQuestion{ID: kitID(item.ID, "question", q.ID), ref: q.ID, Question: q.Question, Options: []string{}, Multi: q.Multi}
			for _, o := range q.Options {
				if strings.TrimSpace(o.Label) == "" || previewAtLimit(o.Label, 2000) || previewAtLimit(o.Description, 2000) || slices.Contains(question.Options, o.Label) {
					return item.desktop()
				}
				question.Options = append(question.Options, o.Label)
				if o.Description != "" {
					question.Question += "\n\n" + o.Label + " — " + o.Description
				}
			}
			item.Questions = append(item.Questions, question)
		}
	default:
		return item.desktop()
	}
	return item
}

type reviewAnswer struct {
	ID              string   `json:"id"`
	SelectedOptions []string `json:"selectedOptions"`
	CustomInput     string   `json:"customInput,omitempty"`
}

type reviewRequest struct {
	Thread           string
	Allow, Cancelled *bool
	Value            *string
	Answers          []reviewAnswer
}

func (item mobileReview) decision(body reviewRequest) map[string]any {
	if item.Kind == "desktop" || item.Thread != body.Thread {
		return nil
	}
	count := 0
	for _, set := range []bool{body.Allow != nil, body.Cancelled != nil, body.Value != nil, body.Answers != nil} {
		if set {
			count++
		}
	}
	if count != 1 {
		return nil
	}
	answer := map[string]any{}
	switch {
	case body.Cancelled != nil && *body.Cancelled && item.chat != "":
		answer["cancelled"] = true
	case item.Kind == "confirm" && body.Allow != nil:
		if item.chat == "" {
			return map[string]any{"op": "conversation-approval", "approvalId": item.ref, "allow": *body.Allow}
		}
		answer["value"] = *body.Allow
	case item.Kind == "input" && body.Value != nil && strings.TrimSpace(*body.Value) != "" && len(*body.Value) <= 12000:
		if item.chat == "" {
			return map[string]any{"op": "task-answer", "taskId": item.ref, "text": *body.Value}
		}
		answer["value"] = *body.Value
	case item.Kind == "select" && body.Value != nil && slices.Contains(item.Options, *body.Value):
		answer["value"] = *body.Value
	case item.Kind == "ask" && len(body.Answers) == len(item.Questions):
		answers := make([]reviewAnswer, len(item.Questions))
		for i, q := range item.Questions {
			a := body.Answers[i]
			if a.ID != q.ID || a.SelectedOptions == nil || !q.Multi && len(a.SelectedOptions) > 1 || len(a.CustomInput) > 12000 ||
				len(a.SelectedOptions) == 0 && strings.TrimSpace(a.CustomInput) == "" {
				return nil
			}
			for j, selected := range a.SelectedOptions {
				if !slices.Contains(q.Options, selected) || slices.Contains(a.SelectedOptions[:j], selected) {
					return nil
				}
			}
			a.ID = q.ref
			answers[i] = a
		}
		answer["answers"] = answers
	default:
		return nil
	}
	return map[string]any{"op": "omp-dialog-answer", "chatId": item.chat, "dialogId": item.ref, "answer": answer}
}

func (s Service) ryoniDecision(w http.ResponseWriter, r *http.Request, st state, id string) {
	var body reviewRequest
	if !decode(w, r, 64<<10, &body) {
		return
	}
	owner, key := st.Keys[id], r.PathValue("decision")
	data, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	var items []mobileReview
	if body.Thread == "" {
		items = data.reviews(owner)
	} else if thread := data.thread(owner, body.Thread); thread != nil {
		snapshot, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat", "chatId": thread.ID})
		if err != nil || snapshot.OmpChat == nil {
			ryoniOffline(w, ryoniUnavailable)
			return
		}
		items = snapshot.OmpChat.reviews(owner, *thread)
	}
	for _, item := range items {
		if item.ID != key {
			continue
		}
		if item.Kind == "desktop" {
			fail(w, 403, "Continue in Ryoni on your computer.")
			return
		}
		op := item.decision(body)
		if op == nil {
			fail(w, 400, "Choose an answer for this request.")
			return
		}
		if !s.lateAccess(w, r, reviewsRight) {
			return
		}
		if _, err := ryoniRPC(r.Context(), op); err != nil {
			ryoniFault(w, err, ryoniUnavailable, "Ryoni couldn’t confirm your answer. Refresh before trying again.")
			return
		}
		s.ryoniResult(w, r, reviewsRight, struct{}{})
		return
	}
	fail(w, 409, "This request changed or was already answered. Refresh to see what’s waiting.")
}

// ryoniPoll asks the engine once what needs an answer and what is still working. Both
// lists are for one events poll, and a sleeping engine is never woken for them.
func ryoniPoll(ctx context.Context, owner string) (reviews, working []string) {
	ctx, cancel := context.WithTimeout(ctx, 1250*time.Millisecond)
	defer cancel()
	snapshot, err := ryoniRPC(ctx, map[string]any{"op": "omp-chat-activity"})
	if err != nil {
		return nil, nil
	}
	var needProjects bool
	for _, a := range snapshot.ConversationApprovals {
		if a.Origin.Kind == "project" {
			needProjects = true
			break
		}
	}
	for _, a := range snapshot.OmpChatActivity {
		if a.Attention || a.Working {
			needProjects = true
			break
		}
	}
	if needProjects && len(snapshot.OmpChats) == 0 {
		if index, err := ryoniIndex(ctx); err == nil {
			snapshot.OmpChats = index.OmpChats
		}
	}
	ids := []string{}
	for _, request := range snapshot.reviews(owner) {
		if request.Kind != "desktop" || request.failed {
			ids = append(ids, request.ID)
		}
	}
	for _, thread := range snapshot.OmpChats {
		if snapshot.OmpChatActivity[thread.ID].Attention && snapshot.visible(thread.Cwd) {
			ids = append(ids, kitID(owner, "attention", thread.ID))
		}
	}
	slices.Sort(ids)
	// The engine answered, so an empty list is a real answer: nothing works right now.
	working = []string{}
	for _, thread := range snapshot.OmpChats {
		// The phone reads a thread missing from this list as finished; one that waits is not.
		busy := snapshot.OmpChatActivity[thread.ID]
		if (busy.Working || busy.Attention) && snapshot.visible(thread.Cwd) {
			working = append(working, kitID(owner, "thread", thread.ID))
		}
	}
	// It goes back to no answer when a busy thread has no chat row to name it, because that
	// list is not known.
	listed := make(map[string]bool, len(snapshot.OmpChats))
	for _, thread := range snapshot.OmpChats {
		listed[thread.ID] = true
	}
	for id, busy := range snapshot.OmpChatActivity {
		if (busy.Working || busy.Attention) && !listed[id] {
			working = nil
			break
		}
	}
	slices.Sort(working)
	return ids[:min(len(ids), 96)], working[:min(len(working), 60)]
}
