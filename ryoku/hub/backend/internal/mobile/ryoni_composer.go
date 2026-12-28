package mobile

import (
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

type chatModel struct {
	nativeID      string
	ID            string   `json:"id"`
	Provider      string   `json:"provider"`
	Name          string   `json:"name,omitempty"`
	Current       bool     `json:"current,omitempty"`
	Thinking      []string `json:"thinking,omitempty"`
	ThinkingLevel string   `json:"thinkingLevel,omitempty"`
	OverContext   bool     `json:"overContext,omitempty"`
}
type chatTool struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Denied bool   `json:"denied,omitempty"`
}
type chatImage struct {
	Name string `json:"name"`
	MIME string `json:"mimeType"`
	Data string `json:"data"`
}
type queuedTurn struct {
	Text string `json:"text"`
	Type string `json:"type"`
}
type chatCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
type chatProgress struct {
	Usage *struct {
		Used  int64 `json:"contextTokens"`
		Limit int64 `json:"contextLimit"`
	} `json:"usage"`
	Model          *chatModel `json:"model"`
	StreamActivity []chatTool
	Levels         []string
	Thinking       string
	Commands       []chatCommand
	TodoPhases     []struct {
		Tasks []struct{ Content, Status string }
	}
	Agents []struct{ Name, Status string }
	Error  string
}
type composerRequest struct {
	Action, Text, Model, Queue, Permission string
	Images                                 []chatImage
	Request                                string
	Until                                  int64
}

func toolsForPhone(tools []chatTool) []chatTool {
	var rows []chatTool
	for _, tool := range tools[max(0, len(tools)-18):] {
		if tool.Kind != "tool" && tool.Kind != "subagent" {
			continue
		}
		tool.Name = musicLabel(tool.Name, "Tool")
		tool.State = musicLabel(tool.State, "")
		// A step the person refused did not run. An older engine calls it complete and only flags it.
		if tool.Denied {
			tool.State, tool.Denied = "denied", false
		}
		rows = append(rows, tool)
	}
	return rows
}
func (d nativeDetail) progress() map[string]any {
	var plan []map[string]string
	for _, phase := range d.TodoPhases {
		for _, task := range phase.Tasks {
			if len(plan) >= 40 {
				break
			}
			plan = append(plan, map[string]string{"text": boundedText(task.Content, 320), "state": task.Status})
		}
	}
	tools := toolsForPhone(d.StreamActivity)
	for _, agent := range d.Agents[:min(10, len(d.Agents))] {
		tools = append(tools, chatTool{Kind: "subagent", Name: musicLabel(agent.Name, "Agent"), State: musicLabel(agent.Status, "")})
	}
	var cmds []chatCommand
	for _, cmd := range d.Commands[:min(80, len(d.Commands))] {
		if cmd.Name != "" && len(cmd.Name) < 100 && !strings.ContainsAny(cmd.Name, " \t\r\n") {
			cmds = append(cmds, chatCommand{cmd.Name, boundedText(cmd.Description, 160)})
		}
	}
	model := ""
	if d.Model != nil {
		model = musicLabel(d.Model.Name, musicLabel(d.Model.ID, ""))
	}
	return map[string]any{"context": d.Usage, "tools": tools, "plan": plan, "model": model, "commands": cmds,
		"thinking": d.Thinking, "levels": d.Levels, "error": boundedText(d.Error, 600)}
}

func modelRows(ctx context.Context, owner, thread string) ([]chatModel, error) {
	data, err := ryoniRPC(ctx, map[string]any{"op": "omp-model-picker", "chatId": thread, "query": "", "limit": 100})
	if err != nil {
		return nil, err
	}
	rows := []chatModel{}
	for _, model := range data.OmpModelPicker.Rows {
		if model.ID == "" || model.Provider == "" || model.OverContext {
			continue
		}
		model.nativeID = model.ID
		model.Name = musicLabel(model.Name, musicLabel(model.ID, "Model"))
		model.ID = kitID(owner, "model", thread+"\x00"+model.Provider+"\x00"+model.ID)
		rows = append(rows, model)
	}
	return rows, nil
}

func (s Service) ryoniModels(w http.ResponseWriter, r *http.Request, st state, id string) {
	index, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	owner := st.Keys[id]
	t := index.thread(owner, r.PathValue("thread"))
	if t == nil {
		fail(w, 404, "Thread unavailable")
		return
	}
	rows, err := modelRows(r.Context(), owner, t.ID)
	if err != nil {
		ryoniOffline(w, "Couldn’t load models from Ryoni.")
		return
	}
	s.ryoniResult(w, r, ryoniRight, map[string]any{"models": rows})
}

// staleOption is the answer when the phone asked for something the thread no longer
// offers. apply returns "" once the op is ready to send.
const staleOption = "That option is no longer available. Refresh the thread."

func (c composerRequest) apply(ctx context.Context, owner, thread string, op map[string]any) string {
	switch c.Action {
	case "model":
		models, err := modelRows(ctx, owner, thread)
		if err != nil {
			return staleOption
		}
		for _, model := range models {
			if model.ID == c.Model {
				op["op"] = "omp-chat-model"
				op["model"] = map[string]string{"id": model.nativeID, "provider": model.Provider}
				return ""
			}
		}
	case "effort":
		if c.Text == "" || len(c.Text) > 40 {
			return staleOption
		}
		data, err := ryoniRPC(ctx, map[string]any{"op": "omp-chat", "chatId": thread})
		if err != nil || data.OmpChat == nil || !slices.Contains(data.OmpChat.Levels, c.Text) {
			return staleOption
		}
		op["op"], op["level"] = "omp-chat-thinking", c.Text
		return ""
	case "remove":
		if c.Queue != "steering" && c.Queue != "followUp" || c.Text == "" {
			return staleOption
		}
		op["op"], op["action"], op["queue"], op["text"] = "omp-chat-queue", "remove", c.Queue, c.Text
		return ""
	case "rename":
		if c.Text == "" || len(utf16.Encode([]rune(c.Text))) > 120 {
			return staleOption
		}
		op["op"], op["action"], op["value"] = "omp-chat-action", "rename", c.Text
		return ""
	case "settle", "reopen", "snooze", "wake", "keep-active", "auto-settle":
		op["op"], op["action"] = "omp-chat-organize", c.Action
		if c.Action == "snooze" {
			until := time.Now().Add(time.Hour)
			// A phone that picked its own time may not sleep a thread into the past
			// or past a year.
			if c.Until > 0 {
				now := time.Now()
				if c.Until <= now.UnixMilli() || c.Until > now.Add(366*24*time.Hour).UnixMilli() {
					return "Choose a time in the future, up to a year ahead."
				}
				until = time.UnixMilli(c.Until)
			}
			op["until"] = until.UnixMilli()
		}
		return ""
	}
	return staleOption
}

func (c composerRequest) validImages() bool {
	if len(c.Images) > 2 || len(c.Images) > 0 && c.Action != "send" {
		return false
	}
	for _, img := range c.Images {
		if img.Name == "" || len(img.Name) > 200 || strings.ContainsAny(img.Name, "/\\\x00\r\n") || len(img.Data) > 2666668 {
			return false
		}
		body, err := base64.StdEncoding.Strict().DecodeString(img.Data)
		if err != nil || len(body) == 0 || len(body) > 2000000 || http.DetectContentType(body) != img.MIME {
			return false
		}
		switch img.MIME {
		case "image/png", "image/jpeg", "image/webp", "image/gif":
		default:
			return false
		}
	}
	return true
}
