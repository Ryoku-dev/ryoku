package mobile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func ryoniAccess(p permissions) bool { return p.Ryoni }

type nativeThread struct {
	ID, Title, Cwd, Harness string
	Local                   bool
	Updated                 float64
	Model                   *struct{ ID, Name string }
}
type nativeActivity struct{ Working, Attention bool }
type nativeTask struct {
	ID, BotID, Title, Detail, Status, ThreadID string
	Flow                                       *struct {
		Stage, Question, Report string
		Log                     []struct{ At int64 }
	}
}
type nativeDetail struct {
	chatProgress
	Busy                   bool
	Stream, Status, Queued string
	Messages               []struct {
		ID, Role, Text string
		Activity       []chatTool
		Images         []struct{ Name string }
		At             int64
	}
	Dialogs        []nativeDialog
	QueuedMessages []queuedTurn
}

type projectRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Local bool   `json:"local"`
}
type threadRow struct {
	ID         string `json:"id"`
	Project    string `json:"project"`
	Title      string `json:"title"`
	Updated    int64  `json:"updated"`
	Model      string `json:"model"`
	Permission string `json:"permission"`
	State      string `json:"state"`
}
type taskRow struct {
	ID      string `json:"id"`
	Flow    bool   `json:"flow"`
	Updated int64  `json:"updated"`

	Title  string `json:"title"`
	Bot    string `json:"bot"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

func boundedText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	chars := []rune(s)
	if len(chars) > n {
		return string(chars[:n]) + "…"
	}
	return s
}
func (s *ryoniSnapshot) visible(cwd string) bool {
	return filepath.IsAbs(cwd) && filepath.Clean(cwd) == cwd && !slices.Contains(s.Workspace.HiddenOmpProjects, cwd)
}
func (s *ryoniSnapshot) thread(owner, key string) *nativeThread {
	for i := range s.OmpChats {
		t := &s.OmpChats[i]
		if t.ID != "" && s.visible(t.Cwd) && kitID(owner, "thread", t.ID) == key {
			return t
		}
	}
	return nil
}

func (s *ryoniSnapshot) projectPath(owner, key string) string {
	valid := func(cwd string) bool {
		return cwd != os.Getenv("HOME") && s.visible(cwd) && kitID(owner, "project", cwd) == key
	}
	for _, path := range s.Workspace.OmpProjects {
		if valid(path) {
			return path
		}
	}
	for _, t := range s.OmpChats {
		if !t.Local && valid(t.Cwd) {
			return t.Cwd
		}
	}
	return ""
}
func (s *ryoniSnapshot) row(owner string, t nativeThread) threadRow {
	project := kitID(owner, "project", t.Cwd)
	if t.Local || t.Cwd == os.Getenv("HOME") {
		project = "local"
	}
	state := "idle"
	activity := s.OmpChatActivity[t.ID]
	saved := s.Workspace.OmpThreadStates[t.ID]
	switch {
	case activity.Attention:
		state = "attention"
	case saved.SnoozedUntil > time.Now().UnixMilli():
		state = "snoozed"
	case activity.Working:
		state = "working"
	case saved.SettledAt > 0:
		state = "settled"
	}
	model := t.Harness
	if t.Model != nil {
		model = t.Model.Name
		if model == "" {
			model = t.Model.ID
		}
	}
	return threadRow{kitID(owner, "thread", t.ID), project, musicLabel(t.Title, "Conversation"), int64(t.Updated), musicLabel(model, ""), s.Workspace.OmpChatAccess[t.ID], state}
}
func (s *ryoniSnapshot) projects(owner string) ([]projectRow, []threadRow) {
	seen := map[string]bool{}
	projects := []projectRow{}
	threads := []threadRow{}
	add := func(path string) {
		if !s.visible(path) || seen[path] || path == os.Getenv("HOME") {
			return
		}
		seen[path] = true
		projects = append(projects, projectRow{kitID(owner, "project", path), musicLabel(filepath.Base(path), "Project"), false})
	}
	for _, path := range s.Workspace.OmpProjects {
		add(path)
	}
	for _, t := range s.OmpChats {
		if t.ID == "" || !s.visible(t.Cwd) {
			continue
		}
		if !t.Local {
			add(t.Cwd)
		}
		threads = append(threads, s.row(owner, t))
	}
	projects = append(projects, projectRow{"local", "No project", true})
	slices.SortStableFunc(threads, func(a, b threadRow) int {
		if a.Updated > b.Updated {
			return -1
		}
		if a.Updated < b.Updated {
			return 1
		}
		return 0
	})
	return projects, threads
}

func ryoniIndex(ctx context.Context) (*ryoniSnapshot, error) {
	return ryoniRPC(ctx, map[string]any{"op": "omp-chats"})
}

const ryoniUnavailable = "Couldn’t reach Ryoni. Open it on your computer and try again."

func (s Service) ryoniHome(w http.ResponseWriter, r *http.Request, st state, id string) {
	data, err := ryoniIndex(r.Context())
	if err != nil {
		fail(w, 503, ryoniUnavailable)
		return
	}
	activity, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chat-activity"})
	if err == nil {
		data.OmpChatActivity = activity.OmpChatActivity
	}
	owner := st.Keys[id]
	projects, threads := data.projects(owner)
	tasks := []taskRow{}
	for _, task := range data.Workspace.Tasks {
		label, detail := task.Status, task.Detail
		if task.Flow != nil {
			label = task.Flow.Stage
			if task.Flow.Report != "" {
				detail = task.Flow.Report
			}
			if task.Flow.Question != "" && label == "ask" {
				detail = task.Flow.Question
			}
		}
		name := ""
		for _, bot := range data.Workspace.Bots {
			if bot.ID == task.BotID {
				name = bot.Name
				break
			}
		}
		var updated int64
		if task.Flow != nil && len(task.Flow.Log) > 0 {
			updated = task.Flow.Log[len(task.Flow.Log)-1].At
		}
		tasks = append(tasks, taskRow{taskTicket(owner, task), task.Flow != nil, updated, musicLabel(task.Title, "Task"), musicLabel(name, "Ryoni"), label, boundedText(detail, 3200)})
		if len(tasks) >= 100 {
			break
		}
	}
	s.ryoniResult(w, r, ryoniAccess, map[string]any{"threads": threads, "projects": projects, "tasks": tasks, "reviews": data.reviews(owner)})
}

// The harness list reports "omp" for both the factory default and an explicit
// selection. Only recover from the former, and never retry an uncertain create.
func noHarnessPreference() bool {
	f, err := os.Open(filepath.Join(ryoniHomeDir(), "harnesses.json"))
	if err != nil {
		return os.IsNotExist(err)
	}
	defer f.Close()
	var prefs struct{ Default string }
	return json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&prefs) == nil && prefs.Default == ""
}

func (s Service) ryoniNew(w http.ResponseWriter, r *http.Request, st state, id string) {
	var choice struct{ Model string }
	if !decode(w, r, 128, &choice) {
		return
	}
	data, err := ryoniIndex(r.Context())
	if err != nil {
		fail(w, 503, ryoniUnavailable)
		return
	}
	op := map[string]any{"op": "omp-chat-new"}
	owner := st.Keys[id]
	if choice.Model != "" {
		if !validID(choice.Model) {
			fail(w, 400, "Choose a model.")
			return
		}
		options, err := ryoniRPC(r.Context(), map[string]any{"op": "harnesses"})
		if err != nil || !options.chooseEngine(owner, choice.Model, op) {
			fail(w, 409, "That model is unavailable. Choose a connected model.")
			return
		}
	}
	if key := r.PathValue("project"); key != "local" {
		path := data.projectPath(owner, key)
		if path == "" {
			fail(w, 404, "Project unavailable")
			return
		}
		op["cwd"] = path
	}
	if !s.ryoniStillAllowed(r, ryoniAccess) {
		fail(w, 403, "Ryoni paused")
		return
	}
	created, err := ryoniRPC(r.Context(), op)
	if err == errOMPUnconfigured && choice.Model == "" && noHarnessPreference() {
		options, loadErr := ryoniRPC(r.Context(), map[string]any{"op": "harnesses"})
		if loadErr == nil && options.DefaultHarness == "omp" && options.chooseEngine(owner, "", op) {
			if !s.ryoniStillAllowed(r, ryoniAccess) {
				fail(w, 403, "Ryoni paused")
				return
			}
			created, err = ryoniRPC(r.Context(), op)
		}
	}
	if err == errOMPUnconfigured {
		fail(w, 409, "Choose a connected model or add a provider in Ryoni → OMP accounts.")
		return
	}
	if err != nil || created.OmpNewChat == nil || created.OmpNewChat.ID == "" {
		fail(w, 503, "Couldn’t start the thread. Check the project and try another connected model.")
		return
	}
	s.ryoniResult(w, r, ryoniAccess, map[string]any{"thread": created.row(owner, *created.OmpNewChat)})
}
