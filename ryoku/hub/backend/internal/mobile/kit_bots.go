package mobile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

type kitBot struct {
	Paused     bool   `json:"paused"`
	Manager    bool   `json:"manager"`
	Active     bool   `json:"active"`
	HasChat    bool   `json:"hasChat"`
	Queued     int    `json:"queued"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Portrait   string `json:"portrait"`
	State      string `json:"state"`
	Status     string `json:"status"`
	Thread     string `json:"thread"`
	Blocked    string `json:"blocked"`
	Permission string `json:"permission"`
}

type kitLine struct {
	Mine bool   `json:"mine"`
	Text string `json:"text"`
}

type ryoniBot struct {
	ID, Name, Permission, Character string
	Paused                          bool
}

type ryoniThread struct {
	ID, BotID, Draft, Permission string
	Files, Queued                []json.RawMessage
	Messages                     []struct {
		Role, Text, Source, Run, Tool, ApprovalID string
		Preview                                   bool
	}
}

type ryoniSnapshot struct {
	Harnesses      []mobileHarness
	DefaultHarness string
	WorkspaceFiles *struct {
		Files []string
		More  bool
	}
	UsageOverview   *usageOverview
	UsageAllowances []usageAllowance
	ProwlOverview   *struct {
		Incomplete bool
		Projects   []struct {
			Indexed                            bool
			Queries, SavedTokens, AnswerTokens int64
		}
	}

	Workspace *struct {
		Bots            []ryoniBot
		Threads         []ryoniThread
		SelectedThreads map[string]string
		Tasks           []nativeTask
		Routines        []struct {
			TaskID, Cadence   string
			Paused, Completed bool
			NextAt            int64
		}
		Runs []struct {
			TaskID string
			At     int64
		}
		OmpProjects, HiddenOmpProjects []string
		OmpDrafts                      map[string]string
		OmpChatAccess                  map[string]string
		OmpThreadStates                map[string]struct{ SettledAt, SnoozedUntil int64 }
	}
	Active                []string
	ConversationApprovals []nativeApproval
	BotTurnBusy           string
	ForgePage             *ryoniForgePage
	ForgeDetail           *ryoniForgeItem
	ForgeContent          *ryoniForgeContent
	ForgeError            string
	OmpModelPicker        struct{ Rows []chatModel }
	OmpChats              []nativeThread
	OmpNewChat            *nativeThread
	OmpChat               *nativeDetail
	OmpChatActivity       map[string]nativeActivity
	OmpTrash              []nativeTrash
	OmpDeleteResults      []trashResult
	OmpRestoreFailures    []trashResult
	// The changes screen and its actions.
	WorkspaceDiff      *workspaceDiff
	TurnChanges        *turnChanges
	WorkspaceRefused   string
	WorkspaceMessage   string
	WorkspaceCommitted string
	WorkspacePushed    string
}

// Resolve the local profile the same way as Ryoni's engine/src/paths.ts.
// Keep raw workspace snapshots and engine identifiers on the desktop.
func ryoniHomeDir() string {
	if home := os.Getenv("RYONI_ENGINE_HOME"); home != "" {
		return home
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		state = filepath.Join(os.Getenv("HOME"), ".local", "state")
	}
	return filepath.Join(state, "ryoku", "ryoni-engine")
}

func ryoniSocket() string {
	home := ryoniHomeDir()
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" || os.Getenv("RYONI_ENGINE_HOME") != "" {
		dir = home
	}
	return filepath.Join(dir, "ryoni-"+hash(home)[:14], "engine.sock")
}

var errOMPUnconfigured = errors.New("Connect a provider in Settings › OMP accounts.")

// errNoEngine is a failure before the request was written, so the engine cannot have run it.
var errNoEngine = errors.New("no local engine")

// fault says how far a request reached the Ryoni engine, which decides what a phone may
// do next: send it again, read the reason, or look at the thread.
type fault int

const (
	mayHaveRun fault = iota
	neverSent
	engineRefused
)

type engineError struct {
	what fault
	text string
}

func (engineError) Error() string { return "Ryoni unavailable" }

// faultOf reads how far a failed call got. A dial that never connected is the only
// transport failure that proves the engine did not see the request.
func faultOf(err error) fault {
	var engine engineError
	if errors.As(err, &engine) {
		return engine.what
	}
	var op *net.OpError
	if errors.Is(err, errNoEngine) || errors.As(err, &op) && op.Op == "dial" {
		return neverSent
	}
	return mayHaveRun
}

// ryoniTimeout is how long one engine call may take. Giving up early is not harmless: the
// phone is told the action may have run, when it is still running.
func ryoniTimeout(op map[string]any) time.Duration {
	action, _ := op["op"].(string)
	switch {
	case action == "omp-send": // Ryoni itself waits 26 s for a send to be written
		return 30 * time.Second
	case action == "omp-chat-action" && op["action"] == "compact": // a model writes the summary
		return 55 * time.Second
	case action == "omp-model-picker" || action == "omp-chat-model" || action == "omp-chat-new" || action == "harnesses" || action == "usage-overview":
		return 55 * time.Second
	case strings.HasPrefix(action, "forge-"):
		return 35 * time.Second
	case action == "workspace-commit" || action == "workspace-commit-message" || action == "workspace-push":
		return 140 * time.Second // hooks and remotes: the engine itself waits 135 s
	}
	return 12 * time.Second
}

func ryoniRPC(ctx context.Context, op map[string]any) (*ryoniSnapshot, error) {
	socket := ryoniSocket()
	if !filepath.IsAbs(socket) {
		return nil, errNoEngine
	}
	ctx, cancel := context.WithTimeout(ctx, ryoniTimeout(op))
	defer cancel()
	data, err := json.Marshal(op)
	if err != nil {
		return nil, errNoEngine
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/rpc", bytes.NewReader(data))
	if err != nil {
		return nil, errNoEngine
	}
	req.Header.Set("Content-Type", "application/json")
	transport := http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dial net.Dialer
		conn, err := dial.DialContext(ctx, "unix", socket)
		if err != nil && (op["op"] == "get" || op["op"] == "omp-chats") {
			if err := ensureKit(ctx, "ryoku-ryoni-engine"); err != nil {
				return nil, errors.Join(errNoEngine, err)
			}
			return dial.DialContext(ctx, "unix", socket)
		}
		return conn, err
	}}
	response, err := transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusBadRequest {
		var failure struct{ Error string }
		if json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&failure) == nil && failure.Error != "" {
			if op["op"] == "omp-chat-new" && failure.Error == errOMPUnconfigured.Error() {
				return nil, errOMPUnconfigured
			}
			return nil, engineError{engineRefused, failure.Error}
		}
	}
	var result ryoniSnapshot
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 32<<20)).Decode(&result) != nil || result.Workspace == nil {
		return nil, engineError{mayHaveRun, ""}
	}
	return &result, nil
}

// Match the portraits in the desktop's Kit when a bot has no saved character.
func (bot ryoniBot) portrait() string {
	portraits := []string{"crown", "cloud", "brain", "rocket", "sprout", "chat", "barbell", "star", "bunny", "magnifier", "mug", "witch-hat",
		"book", "shield", "ghost", "lightbulb", "camera", "bull", "paint-brush", "controller", "palette", "cat", "egg", "watering-can"}
	if slices.Contains(portraits, bot.Character) {
		return bot.Character
	}
	defaults := []string{"controller", "demo:disk", "demo:memory", "demo:updates", "demo:focus"}
	if i := slices.Index(defaults, bot.ID); i >= 0 {
		return portraits[i]
	}
	var h uint32
	for _, c := range utf16.Encode([]rune(bot.ID)) {
		h = 31*h + uint32(c)
	}
	return portraits[1+h%uint32(len(portraits)-1)]
}

func (snapshot *ryoniSnapshot) profile(owner string, bot ryoniBot, grants phoneGrants) (kitBot, ryoniThread) {
	workspace := snapshot.Workspace
	var current ryoniThread
	var working, approval bool
	for _, thread := range workspace.Threads {
		if thread.BotID != bot.ID {
			continue
		}
		if current.ID == "" || workspace.SelectedThreads[bot.ID] == thread.ID {
			current = thread
		}
		if slices.Contains(snapshot.Active, thread.ID) {
			working = true
		}
		for _, a := range snapshot.ConversationApprovals {
			if a.Origin.Kind == "bot" && a.Origin.ID == thread.ID {
				approval = true
			}
		}
	}
	permission := current.Permission
	if permission == "" {
		permission = bot.Permission
	}
	result := kitBot{Paused: bot.Paused, Manager: bot.ID == "controller", Active: slices.Contains(snapshot.Active, current.ID), HasChat: current.ID != "", Queued: len(current.Queued), Permission: permission, ID: kitID(owner, "bot", bot.ID), Name: musicLabel(bot.Name, "Ryoni"), Portrait: bot.portrait(),
		Thread: kitID(owner, "bot-thread", bot.ID+"\x00"+current.ID+"\x00"+permission)}
	for _, task := range workspace.Tasks {
		if task.BotID == bot.ID && task.Status == "review" {
			result.State, result.Status = "review", "Ready for review"
			break
		}
	}
	switch {
	case approval:
		result.State, result.Status = "approval", "Needs a decision"
	case working:
		result.State, result.Status = "working", "Working"
	case bot.Paused:
		result.State, result.Status = "paused", "Tasks paused"
	case result.State == "":
		result.State, result.Status = "ready", "Ready"
	}
	switch {
	case permission == "full" && !grants.Ryoni:
		result.Blocked = "Turn on Ryoni workspace for this phone under Super + K → Phone → Access → Tools to use Full access."
	case permission != "ask" && permission != "read-only" && permission != "full":
		result.Blocked = "Choose a permission for this conversation in Ryoni."
	case strings.TrimSpace(current.Draft) != "" || len(current.Files) > 0 || len(current.Queued) > 0:
		result.Blocked = "Finish the draft or queued messages on your computer first."
	case approval:
		result.Blocked = "Open Ryoni → Review to answer the pending request."
	case slices.Contains(snapshot.Active, current.ID):
		result.Blocked = "Waiting for a reply…"
	}
	return result, current
}

func (thread ryoniThread) lines() []kitLine {
	lines := make([]kitLine, 0, 16)
	for i := len(thread.Messages) - 1; i >= 0 && len(lines) < 16; i-- {
		m := thread.Messages[i]
		if m.Source != "" || m.Run != "" || m.Tool != "" || m.ApprovalID != "" || m.Preview || m.Role != "bot" && m.Role != "user" {
			continue
		}
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		if runes := []rune(text); len(runes) > 4000 {
			text = string(runes[:4000]) + "…"
		}
		lines = append(lines, kitLine{m.Role == "user", text})
	}
	slices.Reverse(lines)
	return lines
}

func (s Service) kitBots(w http.ResponseWriter, r *http.Request, st state, id string) {
	var body struct{ Thread, Text string }
	if r.Method == http.MethodPost {
		if !decode(w, r, 24<<10, &body) {
			return
		}
		body.Text = strings.TrimSpace(body.Text)
		if !validID(body.Thread) || body.Text == "" || len([]rune(body.Text)) > 4000 {
			fail(w, 400, "Enter a shorter message.")
			return
		}
	}
	snapshot, err := ryoniRPC(r.Context(), map[string]any{"op": "get"})
	if err != nil {
		ryoniOffline(w, "Open Bots in Super + K on your computer and try again.")
		return
	}
	target := r.PathValue("bot")
	rows := make([]kitBot, 0, len(snapshot.Workspace.Bots))
	for _, bot := range snapshot.Workspace.Bots {
		if bot.ID == "" {
			continue
		}
		row, thread := snapshot.profile(st.Keys[id], bot, st.phoneGrants)
		if target == "" {
			rows = append(rows, row)
			continue
		}
		if row.ID != target {
			continue
		}
		if r.Method == http.MethodGet {
			s.ryoniResult(w, r, botsRight, map[string]any{"bot": row, "messages": thread.lines()})
			return
		}
		if body.Thread != row.Thread || row.Blocked != "" {
			fail(w, 409, "The conversation changed. Refresh before sending.")
			return
		}
		if !s.lateAccess(w, r, botsRight) {
			return
		}
		op := map[string]any{"op": "send", "botId": bot.ID, "text": body.Text}
		if thread.ID != "" {
			op["threadId"] = thread.ID
		}
		sent, err := ryoniRPC(r.Context(), op)
		if err != nil {
			ryoniFault(w, err, "Open Bots in Super + K on your computer and try again.", "Check the conversation on your computer before sending again.")
			return
		}
		if sent.BotTurnBusy != "" {
			fail(w, 409, "Your bot is already working. Refresh for its reply.")
			return
		}
		send(w, 200, struct{}{})
		return
	}
	if target != "" {
		fail(w, 404, "This bot is no longer available.")
		return
	}
	s.ryoniResult(w, r, botsRight, map[string]any{"bots": rows})
}
