package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func ryoniAccess(p permissions) bool { return p.Ryoni }

type nativeThread struct {
	ID, Title, Cwd, Harness string
	Local, Failed, Stopped  bool
	Updated                 float64
	Model                   *struct{ ID, Name string }
}
type nativeActivity struct{ Working, Attention bool }
type nativeTask struct {
	ID, BotID, Title, Detail, Status, ThreadID string
	Flow                                       *struct {
		Stage, Question, Report string
		Log                     []struct {
			At   int64
			Kind string
		}
	}
}

// failed: the engine keeps a run that could not go on in stage "ask", with the error where
// a question goes. Only its last note tells the two apart, as in Ryoni's own window.
func (t nativeTask) failed() bool {
	return t.Flow != nil && t.Flow.Stage == "ask" && len(t.Flow.Log) > 0 && t.Flow.Log[len(t.Flow.Log)-1].Kind == "failed"
}

// stage is what a phone is told. A failed run is no question to type into: "held" offers
// Resume and a note, and every phone already knows it.
func (t nativeTask) stage() string {
	if t.failed() {
		return "held"
	}
	return t.Flow.Stage
}

type nativeMessage struct {
	ID, Role, Text, PromptID string
	Activity                 []chatTool
	Images                   []struct{ Name string }
	At                       int64
	Stopped                  bool
}
type nativeDetail struct {
	chatProgress
	Busy                   bool
	Stream, Status, Queued string
	Messages               []nativeMessage
	StreamParts            []struct {
		Kind    string
		Message nativeMessage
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
	Failed     bool   `json:"failed,omitempty"`
	Stopped    bool   `json:"stopped,omitempty"`
}

// nativeTrash is a thread the engine keeps out of the list until it comes back.
type nativeTrash struct {
	ID, Title, Cwd string
	DeletedAt      int64
}
type trashResult struct{ ID, Status, Reason string }
type trashRow struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Project string `json:"project"`
	Deleted int64  `json:"deleted"`
}
type taskRow struct {
	ID      string `json:"id"`
	Flow    bool   `json:"flow"`
	Updated int64  `json:"updated"`

	Title  string `json:"title"`
	Bot    string `json:"bot"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	Failed bool   `json:"failed,omitempty"`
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

// "~/", "~name/" and "$HOME/" are the home folder by another name.
var homeRef = regexp.MustCompile(`(?:~(?:[A-Za-z_][\w.-]*)?|\$\{?HOME\}?)/`)

// titleLabel is for a title a person wrote. A slash word such as /events is part of the
// sentence; only what points into this computer is left out: the home folder, or a path
// that starts in a folder which is really there.
func titleLabel(text, fallback string) string {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 512 || strings.Contains(text, "LOCAL:") || strings.Contains(text, "://") ||
		strings.IndexFunc(text, unicode.IsControl) >= 0 || homeRef.MatchString(text) {
		return fallback
	}
	if home := os.Getenv("HOME"); len(home) > 1 && strings.Contains(text, home) {
		return fallback
	}
	for i := range len(text) {
		if text[i] != '/' {
			continue
		}
		// A slash inside a word, as in src/home or ./run, does not start a path.
		if before, _ := utf8.DecodeLastRuneInString(text[:i]); i > 0 && (unicode.IsLetter(before) || unicode.IsNumber(before) || strings.ContainsRune("._-/", before)) {
			continue
		}
		folder, rest, more := strings.Cut(strings.TrimLeft(text[i:], "/"), "/")
		if !more || folder == "" || rest == "" {
			continue
		}
		if info, err := os.Stat("/" + folder); err == nil && info.IsDir() {
			return fallback
		}
	}
	return text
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
	title := titleLabel(t.Title, "Conversation")
	// An error from before says nothing about a turn that runs or waits now. A stopped turn is
	// told the same way, and an error is the better word for a thread that has both.
	failed := t.Failed && !activity.Working && !activity.Attention
	stopped := t.Stopped && !failed && !activity.Working && !activity.Attention
	return threadRow{kitID(owner, "thread", t.ID), project, title, int64(t.Updated), musicLabel(model, ""), s.Workspace.OmpChatAccess[t.ID], state, failed, stopped}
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

const ryoniUncertain = "Ryoni couldn’t confirm that action. Check the thread before retrying."

// ryoniFault answers a call that got no result. offline is what to say when the engine
// never received the request, uncertain when it may have run. A refusal passes on the
// engine's own sentence when that is short and names no path.
func ryoniFault(w http.ResponseWriter, err error, offline, uncertain string) {
	switch faultOf(err) {
	case neverSent:
		failCode(w, 503, offline, "offline")
	case engineRefused:
		var engine engineError
		if errors.As(err, &engine) && safeSentence(engine.text) {
			fail(w, 409, engine.text)
			return
		}
		fail(w, 409, "Ryoni didn’t accept that. Check the thread on your computer.")
	default:
		failCode(w, 409, uncertain, "uncertain")
	}
}

// ryoniOffline answers a read, or a step before the request that changes something. None of
// them reached the engine's work, so the phone may ask again: a timeout here is not an
// action whose result is unknown.
func ryoniOffline(w http.ResponseWriter, text string) {
	failCode(w, 503, text, "offline")
}

// An engine sentence may hold a path or a provider answer meant for the desktop, so only
// a short plain one reaches a phone.
func safeSentence(text string) bool {
	text = strings.TrimSpace(text)
	return text != "" && len([]rune(text)) <= 200 && !strings.Contains(text, "/")
}

func (s Service) ryoniHome(w http.ResponseWriter, r *http.Request, st state, id string) {
	data, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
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
			label = task.stage()
			if task.Flow.Report != "" {
				detail = task.Flow.Report
			}
			if task.Flow.Question != "" && task.Flow.Stage == "ask" {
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
		tasks = append(tasks, taskRow{taskTicket(owner, task), task.Flow != nil, updated, titleLabel(task.Title, "Task"), musicLabel(name, "Ryoni"), label, boundedText(detail, 3200), task.failed()})
		if len(tasks) >= 100 {
			break
		}
	}
	s.ryoniResult(w, r, ryoniRight, map[string]any{"version": 2, "threads": threads, "projects": projects, "tasks": tasks, "reviews": data.reviews(owner)})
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
	var choice struct{ Model, Effort, Permission, Request string }
	if !decode(w, r, 1024, &choice) {
		return
	}
	data, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	op := map[string]any{"op": "omp-chat-new"}
	owner := st.Keys[id]
	if choice.Permission != "" {
		if !slices.Contains([]string{"default", "ask", "full"}, choice.Permission) {
			fail(w, 400, "Choose a conversation access mode.")
			return
		}
		// Only a phone that may answer approvals can change what needs one.
		if choice.Permission != "default" && !ryoniReview(st.permissions) {
			failCode(w, 403, approvalsOff, "approvals")
			return
		}
		op["permission"] = choice.Permission
	}
	if choice.Model != "" || choice.Effort != "" {
		if choice.Model == "" {
			fail(w, 400, "Choose a model for that thinking level.")
			return
		}
		options, err := ryoniRPC(r.Context(), map[string]any{"op": "harnesses"})
		if err != nil {
			ryoniOffline(w, ryoniUnavailable)
			return
		}
		picked := options.pickEngine(owner, choice.Model)
		if picked == nil {
			fail(w, 409, "That model is unavailable. Choose a connected model.")
			return
		}
		for k, v := range picked.selection {
			op[k] = v
		}
		// An effort the model does not offer is a stale picker, not a new choice.
		if choice.Effort != "" {
			if !slices.Contains(picked.Efforts, choice.Effort) {
				fail(w, 400, "Choose a thinking level this model offers.")
				return
			}
			op["thinkingLevel"] = choice.Effort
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
	if !s.lateAccess(w, r, ryoniRight) {
		return
	}
	created, err := ryoniRPC(r.Context(), op)
	if err == errOMPUnconfigured && choice.Model == "" && noHarnessPreference() {
		options, loadErr := ryoniRPC(r.Context(), map[string]any{"op": "harnesses"})
		if loadErr == nil && options.DefaultHarness == "omp" && options.chooseEngine(owner, "", op) {
			if !s.lateAccess(w, r, ryoniRight) {
				return
			}
			created, err = ryoniRPC(r.Context(), op)
		}
	}
	if err == errOMPUnconfigured {
		fail(w, 409, "Choose a connected model or add a provider in Ryoni → OMP accounts.")
		return
	}
	if err != nil {
		ryoniFault(w, err, "Couldn’t start the thread. Check the project and try another connected model.", ryoniUncertain)
		return
	}
	if created.OmpNewChat == nil || created.OmpNewChat.ID == "" {
		failCode(w, 409, ryoniUncertain, "uncertain")
		return
	}
	s.ryoniResult(w, r, ryoniRight, map[string]any{"thread": created.row(owner, *created.OmpNewChat)})
}
