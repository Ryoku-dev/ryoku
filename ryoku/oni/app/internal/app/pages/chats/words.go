package chats

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

var (
	iconChat     = kit.Icon(symbols.Forum)
	iconChild    = kit.Icon(symbols.SmartToy)
	iconWorking  = kit.Icon(symbols.Update)
	iconDrag     = kit.Icon(symbols.DragIndicator)
	iconHome     = kit.Icon(symbols.Home)
	iconWorktree = kit.Icon(symbols.DeviceHub)
	iconChanges  = kit.Icon(symbols.Difference)
	iconPanel    = kit.Icon(symbols.SideNavigation)
	iconMenu     = kit.Icon(symbols.FormatListBulleted)
)

func chatTitle(info protocol.SessionInfo) string {
	if title := strings.TrimSpace(info.Title); title != "" {
		return title
	}
	if info.Kind == protocol.KindAsk {
		return i18n.T("New question")
	}
	return i18n.T("New chat")
}

// harnessName is a chat's harness as Oni names it; an Ask chat is Ask.
func harnessName(e *env.Env, info protocol.SessionInfo) string {
	if info.Kind == protocol.KindAsk {
		return i18n.T("Ask")
	}
	return harnessLabel(e, info.Harness)
}

func harnessLabel(e *env.Env, id string) string {
	if e != nil && e.Client != nil {
		if chats := e.Client.Chats(); chats != nil {
			harnesses, _ := chats.Harnesses()
			for _, h := range harnesses {
				if h.ID == id && h.Name != "" {
					return h.Name
				}
			}
		}
	}
	if id == "" {
		return i18n.T("Agent")
	}
	return id
}

// placeWord is where a chat works in one word: its folder's name, or this
// machine for an Ask chat, which works in a scratch folder of Oni's.
func placeWord(info protocol.SessionInfo) string {
	if info.Kind == protocol.KindAsk {
		return i18n.T("This machine")
	}
	folder := info.Worktree
	if folder == "" {
		folder = info.Cwd
	}
	if folder == "" {
		return i18n.T("Home folder")
	}
	return filepath.Base(folder)
}

// folderOf is the folder a chat works in.
func folderOf(info protocol.SessionInfo) string {
	if info.Worktree != "" {
		return info.Worktree
	}
	return info.Cwd
}

// shortPath writes a folder under home with a tilde, as the header chip shows it.
func shortPath(path string) string {
	if home := paths.Home(); home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// modeWord is a chat mode as the list's second line says it.
func modeWord(mode string) string {
	switch mode {
	case protocol.ApprovalsReadOnly:
		return i18n.T("read-only")
	case protocol.ApprovalsAuto:
		return i18n.T("auto")
	case protocol.ApprovalsAsk:
		return i18n.T("asks first")
	}
	return ""
}

// rowFacts is a row's second line: who and where for a chat of its own, what
// it is for a fork and a child.
func rowFacts(e *env.Env, snapshot state.Snapshot, info protocol.SessionInfo) string {
	parts := make([]string, 0, 3)
	switch info.Rel {
	case protocol.RelChild:
		parts = append(parts, i18n.T("Child"))
		if word := modeWord(info.Mode); word != "" {
			parts = append(parts, word)
		}
		if progress := stepsWord(snapshot, info); progress != "" && running(info) {
			parts = append(parts, progress)
		} else if info.Cwd != "" {
			if parent, ok := snapshot.Sessions[info.Parent]; ok && folderOf(parent) != folderOf(info) {
				parts = append(parts, i18n.T("own worktree"))
			}
		}
	case protocol.RelFork:
		if info.ForkTurn > 0 {
			parts = append(parts, i18n.Tf("Fork at turn %d", info.ForkTurn))
		} else {
			parts = append(parts, i18n.T("Fork"))
		}
		parts = append(parts, placeWord(info))
	default:
		parts = append(parts, harnessName(e, info), placeWord(info))
		if info.Branch != "" {
			parts = append(parts, info.Branch)
		}
	}
	return strings.Join(parts, "  ·  ")
}

// stepsWord is a running chat's progress through its plan, "2 / 5", or nothing.
func stepsWord(snapshot state.Snapshot, info protocol.SessionInfo) string {
	if info.Goal != nil && info.Goal.MaxTurns > 0 {
		return strconv.Itoa(info.Goal.Turns) + " / " + strconv.Itoa(info.Goal.MaxTurns)
	}
	attached, ok := snapshot.Attached[info.ID]
	if !ok {
		return ""
	}
	done, total := attached.Model.PlanProgress()
	if total == 0 {
		return ""
	}
	return strconv.Itoa(done) + " / " + strconv.Itoa(total)
}

// endWord is what a row says at its end: progress while it runs, else how long ago it last spoke.
func endWord(snapshot state.Snapshot, info protocol.SessionInfo, now time.Time) string {
	if running(info) && info.Rel != protocol.RelChild {
		if progress := stepsWord(snapshot, info); progress != "" {
			return progress
		}
	}
	at := info.LastMessageAt
	if at.IsZero() {
		at = info.Updated
	}
	return shortAgo(now, at)
}

// shortAgo is a list row's age: "now", "3 min", "2 h", "1 d".
func shortAgo(now, when time.Time) string {
	elapsed := now.Sub(when)
	switch {
	case when.IsZero():
		return ""
	case elapsed < time.Minute:
		return i18n.T("now")
	case elapsed < time.Hour:
		return i18n.Tf("%d min", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return i18n.Tf("%d h", int(elapsed.Hours()))
	}
	return i18n.Tf("%d d", int(elapsed.Hours()/24))
}

// tileKind is what the leading tile of a row says.
type tileKind int

const (
	tileIdle tileKind = iota
	tileQuestion
	tileLocked
	tileWorking
	tileFailed
	tileChild
)

func tileOf(snapshot state.Snapshot, info protocol.SessionInfo) tileKind {
	switch {
	case info.State == protocol.StateFailed:
		return tileFailed
	case info.Pending > 0 || info.State == protocol.StateWaiting:
		if attached, ok := snapshot.Attached[info.ID]; ok {
			for _, pending := range attached.Model.Pending() {
				if pending.Kind == protocol.PermissionQuestion {
					return tileQuestion
				}
			}
			return tileLocked
		}
		// a chat not opened in this window shows what it waits on by its kind: a harness's own question, or an approval
		if info.Rel == "" && info.Kind == protocol.KindAgent {
			return tileQuestion
		}
		return tileLocked
	case running(info):
		return tileWorking
	}
	return tileIdle
}

func (kind tileKind) icon() *widget.Icon {
	switch kind {
	case tileLocked:
		return look.Icon.Lock
	case tileWorking:
		return iconWorking
	case tileFailed:
		return look.Icon.Error
	}
	return iconChat
}

func (kind tileKind) tone() palette.Tone {
	switch kind {
	case tileQuestion, tileLocked:
		return palette.Attention
	case tileWorking:
		return palette.Becoming
	case tileFailed:
		return palette.Failed
	}
	return palette.Idle
}

// stateTag is the words the header, the list and the Inbox use for where a chat stands.
func stateTag(snapshot state.Snapshot, info protocol.SessionInfo) (string, palette.Tone) {
	switch {
	case info.State == protocol.StateFailed:
		return i18n.T("Failed"), palette.Failed
	case needsYou(snapshot, info):
		return i18n.T("Waiting for you"), palette.Attention
	case running(info):
		if progress := stepsWord(snapshot, info); progress != "" {
			return i18n.Tf("Working, step %s", progress), palette.Becoming
		}
		return i18n.T("Working"), palette.Becoming
	}
	return "", palette.Idle
}

// Standing is how a chat stands for someone who is not looking at it.
type Standing struct {
	Needs, Failed, Working bool
	Title                  string
	// what it asks, why it failed or what it said last, and where it works
	Matter, Place string
}

// Standings are every listed chat's standing; team sessions are told about
// as their team's approvals and reports instead.
func Standings(snapshot state.Snapshot) map[string]Standing {
	standings := make(map[string]Standing)
	for id, info := range snapshot.Sessions {
		if !listed(info) {
			continue
		}
		standings[id] = Standing{
			Needs: needsYou(snapshot, info), Failed: info.State == protocol.StateFailed, Working: running(info),
			Title: chatTitle(info), Matter: matter(snapshot, info), Place: placeWord(info),
		}
	}
	return standings
}

func matter(snapshot state.Snapshot, info protocol.SessionInfo) string {
	switch {
	case running(info):
		return info.Activity
	case needsYou(snapshot, info):
		if attached, ok := snapshot.Attached[info.ID]; ok {
			if pending := attached.Model.Pending(); len(pending) > 0 {
				return pending[0].Title
			}
		}
		if info.Error != "" {
			return info.Error
		}
	}
	return info.Preview
}
