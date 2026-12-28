package mobile

import (
	"context"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"
)

// changesRight lets a phone read what its thread changed: today's project-file right,
// and the ryoni wrapper decides what the lock allows. Reading stays free of a code so a
// lapsed right never reads as a revocation.
var changesRight = access{projectFiles, offFeature, "", true}

// stillWorking is the answer for a commit or a push while the thread is running: Git
// would race the agent's own writes.
const stillWorking = "Ryoni is still working in this thread. Wait or stop it first."

// workspaceDiff is the engine's workspace-diff reply, patches left out of the view a
// phone gets for the list.
type workspaceDiff struct {
	Repository bool
	Branch     string
	Added      int
	Removed    int
	Unpushed   int
	More       int
	Files      []engineChange
}

// turnChanges is the engine's workspace-turn-changes reply: what the last turn touched.
type turnChanges struct {
	Files []struct{ Path, Status string }
	More  int
	Redo  bool
	Kept  int // files of the turn changed again since, which stay
}

// turnNames is how many of them a phone lists by name before undo or redo.
const turnNames = 60

type engineChange struct {
	Path         string
	PreviousPath string
	Status       string
	Added        int
	Removed      int
	Binary       bool
	Truncated    bool
	Patch        string
}

type changeFile struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	From      string `json:"from"`
	Status    string `json:"status"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"`
	Secret    bool   `json:"secret,omitempty"`
}

type changeList struct {
	Repository bool         `json:"repository"`
	Branch     string       `json:"branch"`
	Added      int          `json:"added"`
	Removed    int          `json:"removed"`
	Unpushed   int          `json:"unpushed"`
	More       int          `json:"more"`
	Turn       int          `json:"turn"`
	TurnFiles  []string     `json:"turnFiles"`
	TurnKept   int          `json:"turnKept"`
	Redo       bool         `json:"redo"`
	Files      []changeFile `json:"files"`
}

type changeAction struct {
	Action  string
	Files   []string
	Message string
	Request string
}

// changeID is the phone's handle for one changed file. The thread key is inside it, so
// ids never reach across threads, phones, or a file that moved.
func changeID(owner, thread, path string) string {
	return kitID(owner, "change", thread+"\x00"+path)
}

// changeThread finds the thread the phone named, or answers the request.
func (s Service) changeThread(w http.ResponseWriter, r *http.Request, owner, key string) (*nativeThread, bool) {
	index, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return nil, false
	}
	t := index.thread(owner, key)
	if t == nil {
		fail(w, 404, "Thread unavailable")
		return nil, false
	}
	return t, true
}

// threadDiff reads the thread's folder as it is now, or answers the request. A nil diff
// with ok means there is nothing to show: no project folder, or no Git.
func (s Service) threadDiff(w http.ResponseWriter, r *http.Request, t *nativeThread) (*workspaceDiff, bool) {
	if t.Cwd == "" {
		return nil, true
	}
	page, err := ryoniRPC(r.Context(), map[string]any{"op": "workspace-diff", "cwd": t.Cwd, "scope": "working"})
	if err != nil {
		ryoniFault(w, err, ryoniUnavailable, ryoniUncertain)
		return nil, false
	}
	if page.WorkspaceRefused != "" {
		fail(w, 409, gitReason(page.WorkspaceRefused, t.Cwd))
		return nil, false
	}
	if page.WorkspaceDiff == nil || !page.WorkspaceDiff.Repository {
		return nil, true
	}
	return page.WorkspaceDiff, true
}

// turnUndo is what putting the last turn back, or forward again, would touch. It stays
// empty when Git cannot say, which is the truth.
func turnUndo(ctx context.Context, chat string) turnChanges {
	data, err := ryoniRPC(ctx, map[string]any{"op": "workspace-turn-changes", "chatId": chat})
	if err != nil || data.TurnChanges == nil {
		return turnChanges{}
	}
	return *data.TurnChanges
}

func (s Service) ryoniChanges(w http.ResponseWriter, r *http.Request, st state, id string) {
	owner, key := st.Keys[id], r.PathValue("thread")
	t, ok := s.changeThread(w, r, owner, key)
	if !ok {
		return
	}
	diff, ok := s.threadDiff(w, r, t)
	if !ok {
		return
	}
	if diff == nil {
		s.ryoniResult(w, r, changesRight, struct {
			Repository bool `json:"repository"`
		}{false})
		return
	}
	turn := turnUndo(r.Context(), t.ID)
	names := []string{}
	for _, file := range turn.Files[:min(turnNames, len(turn.Files))] {
		names = append(names, file.Path)
	}
	rows := make([]changeFile, 0, len(diff.Files))
	for _, file := range diff.Files {
		rows = append(rows, changeFile{changeID(owner, key, file.Path), file.Path, file.PreviousPath,
			file.Status, file.Added, file.Removed, file.Binary, file.Truncated, changeIsSecret(file)})
	}
	s.ryoniResult(w, r, changesRight, changeList{true, diff.Branch, diff.Added, diff.Removed, diff.Unpushed, diff.More,
		len(turn.Files) + turn.More, names, turn.Kept, turn.Redo, rows})
}

func (s Service) ryoniChangeFile(w http.ResponseWriter, r *http.Request, st state, id string) {
	owner, key := st.Keys[id], r.PathValue("thread")
	t, ok := s.changeThread(w, r, owner, key)
	if !ok {
		return
	}
	missing := func() {
		fail(w, 404, "Change no longer available.")
	}
	diff, ok := s.threadDiff(w, r, t)
	if !ok || diff == nil {
		if ok {
			missing()
		}
		return
	}
	want := r.PathValue("file")
	for _, file := range diff.Files {
		if changeID(owner, key, file.Path) == want {
			if changeIsSecret(file) {
				s.ryoniResult(w, r, changesRight, struct {
					Path      string `json:"path"`
					Secret    bool   `json:"secret"`
					Truncated bool   `json:"truncated"`
					Binary    bool   `json:"binary"`
				}{file.Path, true, false, false})
				return
			}
			s.ryoniResult(w, r, changesRight, struct {
				Path      string `json:"path"`
				Patch     string `json:"patch,omitempty"`
				Truncated bool   `json:"truncated"`
				Binary    bool   `json:"binary"`
			}{file.Path, file.Patch, file.Truncated, file.Binary})
			return
		}
	}
	missing()
}

// changeIsSecret keeps a key out of the phone's hands even when Git tracks it: the new
// name and the old one of a rename both count.
func changeIsSecret(file engineChange) bool {
	return secretName(file.Path) || file.PreviousPath != "" && secretName(file.PreviousPath)
}

func (s Service) ryoniChangeAction(w http.ResponseWriter, r *http.Request, st state, id string) {
	var body changeAction
	if !decode(w, r, 64<<10, &body) {
		return
	}
	owner, key := st.Keys[id], r.PathValue("thread")
	t, ok := s.changeThread(w, r, owner, key)
	if !ok {
		return
	}
	switch body.Action {
	case "undo", "redo": // the engine itself refuses these while the thread runs
		s.runChange(w, r, t, map[string]any{"op": "workspace-turn-undo", "chatId": t.ID, "redo": body.Action == "redo"}, body.Action)
		return
	case "push":
		if !s.threadFree(w, r, t) {
			return
		}
		s.runChange(w, r, t, map[string]any{"op": "workspace-push", "cwd": t.Cwd}, body.Action)
		return
	case "message", "commit":
	default:
		fail(w, 400, "Choose a change action.")
		return
	}
	if len(body.Files) == 0 {
		fail(w, 400, "Choose at least one file.")
		return
	}
	message := strings.TrimSpace(body.Message)
	if body.Action == "commit" && (message == "" || utf8.RuneCountInString(message) > 4000) {
		fail(w, 400, "Write a commit message of up to 4,000 characters.")
		return
	}
	if body.Action == "commit" && !s.threadFree(w, r, t) {
		return
	}
	diff, ok := s.threadDiff(w, r, t)
	if !ok {
		return
	}
	paths := chosenPaths(owner, key, diff, body.Files)
	if paths == nil {
		fail(w, 409, "These files changed. Refresh and choose again.")
		return
	}
	op := map[string]any{"cwd": t.Cwd, "paths": paths}
	if body.Action == "commit" {
		op["op"], op["message"] = "workspace-commit", message
	} else {
		op["op"], op["chatId"] = "workspace-commit-message", t.ID
	}
	s.runChange(w, r, t, op, body.Action)
}

// threadFree guards a commit or a push: no Git work while the thread runs, and none when
// the engine cannot say, because a turn may be mid-write and its files are not a change
// the phone chose. The phone may ask again.
func (s Service) threadFree(w http.ResponseWriter, r *http.Request, t *nativeThread) bool {
	working, ok := s.threadWorking(r.Context(), t.ID)
	switch {
	case !ok:
		ryoniOffline(w, ryoniUnavailable)
	case working:
		fail(w, 409, stillWorking)
	default:
		return true
	}
	return false
}

// chosenPaths maps the ids the phone chose back to paths against a diff read now, in the
// order Git lists them. A rename carries both names, as the desktop sends them: Git
// commits the new one only. nil means an id is gone: the phone is looking at an old list.
func chosenPaths(owner, key string, diff *workspaceDiff, chosen []string) []string {
	need := make(map[string]bool, len(chosen))
	for _, id := range chosen {
		need[id] = true
	}
	paths := []string{}
	if diff != nil {
		for _, file := range diff.Files {
			id := changeID(owner, key, file.Path)
			if need[id] {
				paths = append(paths, file.Path)
				if file.PreviousPath != "" {
					paths = append(paths, file.PreviousPath)
				}
				delete(need, id)
			}
		}
	}
	if len(need) != 0 {
		return nil
	}
	return paths
}

// runChange does one engine action and passes the answer on. The screen can close and a
// right can go while Git works, so the phone is checked again before the call and after
// the answer. A drafted message never lands in the ledger, and a commit keeps its hash
// without its words.
func (s Service) runChange(w http.ResponseWriter, r *http.Request, t *nativeThread, op map[string]any, action string) {
	if !s.lateAccess(w, r, reviewsRight) {
		return
	}
	result, err := ryoniRPC(r.Context(), op)
	if err != nil {
		ryoniFault(w, err, ryoniUnavailable, ryoniUncertain)
		return
	}
	if result.WorkspaceRefused != "" {
		fail(w, 409, gitReason(result.WorkspaceRefused, t.Cwd))
		return
	}
	switch action {
	case "message":
		s.ryoniResult(w, r, reviewsRight, struct {
			Message string `json:"message"`
		}{strings.TrimSpace(result.WorkspaceMessage)})
		if rec, ok := w.(*recorder); ok {
			rec.drop = true // drafting again costs nothing, and the words may not stay
		}
	case "commit":
		committed := strings.TrimSpace(result.WorkspaceCommitted)
		s.ryoniResult(w, r, reviewsRight, struct {
			Commit string `json:"commit"`
		}{committed})
		if rec, ok := w.(*recorder); ok {
			at := strings.IndexRune(committed, ' ')
			if at > 0 {
				committed = committed[:at]
			}
			// Over what ryoniResult kept on a late refusal: the subject was words for Git.
			rec.replay(200, struct {
				Commit string `json:"commit"`
			}{committed})
		}
	case "push":
		s.ryoniResult(w, r, reviewsRight, struct {
			Pushed string `json:"pushed"`
		}{result.WorkspacePushed})
	default:
		s.ryoniResult(w, r, reviewsRight, struct{}{})
	}
}

// gitReason is Git's own words for a phone: the last lines, where the reason is, with the
// folders cut out and the whole thing short enough to show on one screen.
func gitReason(text, cwd string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	home := os.Getenv("HOME")
	kept := ""
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if cwd != "" {
			line = strings.ReplaceAll(line, cwd, "…")
		}
		if len(home) > 1 {
			line = strings.ReplaceAll(line, home, "…")
		}
		if kept != "" {
			kept = line + "\n" + kept
		} else {
			kept = line
		}
		if utf8.RuneCountInString(kept) >= 400 {
			break
		}
	}
	if kept == "" {
		return "Git could not do that."
	}
	// The reason is at the end, so an over-long text loses its head, not its tail.
	chars := []rune(kept)
	if len(chars) > 400 {
		kept = "…" + string(chars[len(chars)-399:])
	}
	return kept
}
