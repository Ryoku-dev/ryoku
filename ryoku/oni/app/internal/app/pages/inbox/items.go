package inbox

import (
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// kind is what asked: Oni or a chat wanting to do something, a harness
// asking a question, or a team.
type kind uint8

const (
	kindApproval kind = iota
	kindQuestion
	kindTeam
)

// filters of the feed, as its segmented control lists them
const (
	filterAll = iota
	filterApprovals
	filterQuestions
	filterTeam
)

// item is one thing waiting for the reader, whoever asked, in the shape
// every card draws: a title in the asker's words, where it came from, and
// what can be answered.
type item struct {
	key   string
	kind  kind
	high  bool
	title string
	// fromChat says the source is a chat, which the source line marks with
	// the chat glyph; from is its name and fromKind what it is
	fromChat       bool
	fromKind, from string
	asked          time.Time
	expires        time.Time

	// the exact thing that would run, and what is said about its risk
	exact string
	risk  string
	notes string
	class string

	// an approval Oni waits on
	oni *wire.Approval
	// a chat's open permission or question
	session    string
	permission *protocol.PermissionData
	// a team's request
	need *teamsui.Need
}

// tile is the item's leading glyph and the tone it stands on.
func (it item) tile() (*widget.Icon, palette.Tone) {
	switch {
	case it.kind == kindApproval && it.high:
		return look.Icon.Warning, palette.Failed
	case it.kind == kindApproval:
		return look.Icon.Lock, palette.Attention
	case it.kind == kindQuestion:
		return look.Icon.Ask, palette.Attention
	case it.need != nil && len(it.need.Memories) > 0:
		return look.Icon.Memory, palette.Becoming
	case it.need != nil && it.need.Task != nil:
		return look.Icon.Error, palette.Failed
	}
	return look.Icon.Teams, palette.Becoming
}

// sendsWords says whether answering yes sends something out, so its words
// must be read before: a team's request for an action.
func (it item) sendsWords() bool { return it.kind == kindTeam }

// quick says whether the item may be answered from its folded row: never a
// high-risk approval, never a team's request.
func (it item) quick() bool {
	return it.kind == kindQuestion || it.kind == kindApproval && !it.high
}

// matches says whether the item stands under a filter.
func (it item) matches(filter int) bool {
	switch filter {
	case filterApprovals:
		return it.kind == kindApproval
	case filterQuestions:
		return it.kind == kindQuestion
	case filterTeam:
		return it.kind == kindTeam
	}
	return true
}

// sourceDot joins the parts of a source line, as the mockup sets them.
const sourceDot = "  ·  "

// riskyPrefix opens the detail line Oni adds to a command whose name looks
// risky; that line is the approval's risk, said once.
const riskyPrefix = "Looks risky: "

// oniItem reads an approval Oni waits on.
func oniItem(snapshot state.Snapshot, names map[string]string, a wire.Approval) item {
	it := item{
		key: "oni:" + a.ID, kind: kindApproval, high: a.Risk == "high", title: a.Title, exact: a.Subject, class: a.Class,
		asked: time.UnixMilli(a.Created), expires: time.UnixMilli(a.Expires), oni: &a,
	}
	var notes []string
	for _, detail := range a.Detail {
		if rest, ok := strings.CutPrefix(detail, riskyPrefix); ok && it.risk == "" {
			it.risk = i18n.Tf("Looks risky: %s", rest)
			continue
		}
		notes = append(notes, detail)
	}
	switch {
	case it.risk != "":
	case it.high:
		it.risk = i18n.T("Looks risky.")
	default:
		it.risk = i18n.T("Nothing flagged.")
	}
	it.notes = strings.Join(notes, " ")
	if info, ok := snapshot.Sessions[a.Requester.Session]; ok && info.Title != "" {
		it.fromChat, it.fromKind, it.from = true, i18n.T("Chat"), info.Title
	} else {
		it.fromKind, it.from = i18n.T("Oni"), pages.AskerName(a.Requester, names)
	}
	return it
}

// tool kinds a chat asks about that can change or run anything
var riskyTools = []string{"execute", "delete", "move"}

// chatItems reads the open requests of one chat.
func chatItems(info protocol.SessionInfo, open []protocol.PermissionData, harness string) []item {
	items := make([]item, 0, len(open))
	for index := range open {
		data := open[index]
		it := item{
			key: "chat:" + info.ID + ":" + data.Request, session: info.ID, permission: &open[index],
			title: data.Title, exact: data.Input, fromChat: true, fromKind: i18n.T("Chat"), from: info.Title,
			asked: info.Updated,
		}
		if harness != "" {
			it.fromKind = i18n.T("Chat") + sourceDot + harness
		}
		switch data.Kind {
		case protocol.PermissionQuestion, protocol.PermissionPlan:
			it.kind = kindQuestion
		default:
			it.kind = kindApproval
			it.high = slices.Contains(riskyTools, data.Kind)
			it.risk = i18n.T("Nothing flagged.")
			if it.high {
				it.risk = i18n.T("Looks risky: it can change or run anything the harness can reach.")
			}
		}
		items = append(items, it)
	}
	return items
}

// teamItem reads one thing a team asks of the reader.
func teamItem(snapshot state.Snapshot, need *teamsui.Need) item {
	it := item{key: "team:" + teamsui.NeedKey(*need), kind: kindTeam, need: need, asked: need.At, fromKind: i18n.T("Team")}
	approval := need.Approval
	switch {
	case len(need.Memories) == 1:
		it.title, it.from = env.PlainMemory(need.Memories[0].Text), teamsui.SuggestedBy(snapshot, need.Memories[0])
		it.fromKind = i18n.T("Memory")
	case len(need.Memories) > 1:
		it.title = i18n.Tf("%d suggestions from %s", len(need.Memories), teamsui.SuggestedFrom(snapshot, need.Memories[0]))
		it.from, it.fromKind = teamsui.SuggestedBy(snapshot, need.Memories[0]), i18n.T("Memory")
	case approval != nil:
		it.title, it.exact = approval.Title, approval.Detail
		it.from = teamsui.ApprovalWord(approval.Kind)
		if approval.Team != "" {
			it.from = teamsui.TeamName(snapshot.Teams, approval.Team)
			if member := teamsui.MemberOf(snapshot, approval.Team, approval.Member); member != "" {
				it.from += sourceDot + member
			}
		}
		if !approval.Expires.IsZero() {
			it.expires = approval.Expires
		}
	case need.Task != nil:
		word, _, _ := teamsui.TaskStanding(*need.Task)
		it.title = need.Task.Title
		it.from = teamsui.TeamName(snapshot.Teams, need.Task.Team) + sourceDot + word
	}
	return it
}

// bucket orders the kinds by how soon they run out and how much care they
// need: a risky approval first, then the approvals that expire in a minute
// or two, the questions that wait, and what teams ask.
func (it item) bucket() int {
	switch {
	case it.kind == kindApproval && it.high:
		return 0
	case it.kind == kindApproval:
		return 1
	case it.kind == kindQuestion:
		return 2
	}
	return 3
}

// sortItems puts what needs the most care and runs out first on top: the
// bucket, then the nearest expiry, then the oldest ask.
func sortItems(items []item) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case a.bucket() != b.bucket():
			return a.bucket() < b.bucket()
		case a.expires.IsZero() != b.expires.IsZero():
			return !a.expires.IsZero()
		case !a.expires.IsZero() && !a.expires.Equal(b.expires):
			return a.expires.Before(b.expires)
		}
		return a.asked.Before(b.asked)
	})
}

// waits says whether a chat holds a request for the reader: the daemon
// counts them, and a chat that waits holds one even before it is read.
func waits(info protocol.SessionInfo) bool {
	return info.Pending > 0 || info.State == protocol.StateWaiting
}

// collect gathers everything waiting: Oni's approvals, the chats' open
// requests, and the teams' needs. It asks a chat with an open request for
// its record once, to know what the request says.
func (p *Page) collect(e *env.Env) []item {
	snapshot := e.Snapshot()
	var items []item
	var names map[string]string
	if p.Oni != nil {
		oni := p.Oni.Snapshot()
		if oni.Phase == conn.Ready || oni.Phase == conn.Lost {
			names = pages.HarnessNames(oni.Harnesses)
			for _, a := range oni.Pending {
				items = append(items, oniItem(snapshot, names, a))
			}
		}
	}
	for _, id := range snapshot.Order {
		info, ok := snapshot.Sessions[id]
		if !ok || !waits(info) {
			continue
		}
		attached, ok := snapshot.Attached[id]
		if !ok || attached.Model == nil {
			p.attach(e, id)
			continue
		}
		harness := info.Harness
		if name, ok := names[harness]; ok {
			harness = name
		}
		items = append(items, chatItems(info, attached.Model.Pending(), harness)...)
	}
	p.suggestions.Want(e)
	needs := p.needs.Shown(teamsui.WithSuggestions(teamsui.Needs(snapshot), p.suggestions.Needs()))
	p.teamNeeds = needs
	for index := range p.teamNeeds {
		items = append(items, teamItem(snapshot, &p.teamNeeds[index]))
	}
	sortItems(items)
	return items
}

// attach opens a chat's record once so its open requests can be read here.
func (p *Page) attach(e *env.Env, id string) {
	if p.attached == nil {
		p.attached = make(map[string]bool)
	}
	if p.attached[id] {
		return
	}
	p.attached[id] = true
	e.Attach(id, func(err error) {
		if err != nil {
			delete(p.attached, id)
		}
	})
}

// waiting counts what waits without reading any chat's record: the badge
// of the rail says it wherever the reader is.
func (p *Page) waiting(e *env.Env) int {
	snapshot := e.Snapshot()
	count := 0
	if p.Oni != nil {
		if oni := p.Oni.Snapshot(); oni.Phase == conn.Ready || oni.Phase == conn.Lost {
			count += len(oni.Pending)
		}
	}
	for _, info := range snapshot.Sessions {
		if waits(info) {
			count += max(info.Pending, 1)
		}
	}
	p.suggestions.Want(e)
	needs := teamsui.WithSuggestions(teamsui.Needs(snapshot), p.suggestions.Needs())
	return count + p.needs.Open(p.needs.Shown(needs))
}
