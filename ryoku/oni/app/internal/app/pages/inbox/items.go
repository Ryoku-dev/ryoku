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
// asking a question, a bot, or memory suggesting what to keep.
type kind uint8

const (
	kindApproval kind = iota
	kindQuestion
	kindBot
	kindMemory
)

// filters of the feed, as its segmented control lists them
const (
	filterAll = iota
	filterApprovals
	filterQuestions
	filterBots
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
	// memory's suggestions
	need *teamsui.Need
	// a bot that asks or tells: the bot, a question's choices and the one
	// it recommends, or one of its cards
	bot         string
	choices     []string
	recommended int
	botCard     *wire.BotCard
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
	case it.kind == kindMemory:
		return look.Icon.Memory, palette.Becoming
	case it.botCard != nil:
		switch it.botCard.Kind {
		case wire.BotCardReport:
			return look.Icon.Report, palette.Alive
		case wire.BotCardProposal:
			return look.Icon.Add, palette.Becoming
		case wire.BotCardLimit:
			return look.Icon.Spend, palette.Attention
		}
		return look.Icon.Error, palette.Failed
	}
	return look.Icon.Ask, palette.Attention
}

// sendsWords says whether its words must be read before it is answered: a
// bot's question that carries what would go out, and a bot's proposal.
func (it item) sendsWords() bool {
	return it.kind == kindBot && (it.exact != "" && it.botCard == nil || it.botCard != nil && it.botCard.Kind == wire.BotCardProposal)
}

// quick says whether the item may be answered from its folded row: never a
// high-risk approval, never what must be read first, never memory's
// suggestions, which keep their own card.
func (it item) quick() bool {
	switch it.kind {
	case kindQuestion:
		return true
	case kindApproval:
		return !it.high
	case kindBot:
		return !it.sendsWords()
	}
	return false
}

// matches says whether the item stands under a filter.
func (it item) matches(filter int) bool {
	switch filter {
	case filterApprovals:
		return it.kind == kindApproval
	case filterQuestions:
		return it.kind == kindQuestion || it.kind == kindMemory
	case filterBots:
		return it.kind == kindBot || it.bot != ""
	}
	return true
}

// sourceDot joins the parts of a source line, as the mockup sets them.
const sourceDot = "  ·  "

// riskyPrefix opens the detail line Oni adds to a command whose name looks
// risky; that line is the approval's risk, said once.
const riskyPrefix = "Looks risky: "

// oniItem reads an approval Oni waits on; a bot's question becomes the
// bot's card, with its choices.
func oniItem(snapshot state.Snapshot, names map[string]string, bots botNames, a wire.Approval) item {
	it := item{
		key: "oni:" + a.ID, kind: kindApproval, high: a.Risk == "high", title: a.Title, exact: a.Subject, class: a.Class,
		asked: time.UnixMilli(a.Created), expires: time.UnixMilli(a.Expires), oni: &a,
	}
	if a.Requester.Bot != "" {
		it.bot, it.fromKind, it.from = a.Requester.Bot, i18n.T("Bot"), bots.name(a.Requester.Bot)
		if len(a.Choices) > 0 {
			it.kind, it.choices, it.recommended = kindBot, a.Choices, bots.recommended(a.ID, len(a.Choices))
			// a parked question waits its hours; the card says the time, not a countdown
			return it
		}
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
	switch {
	case it.bot != "":
	case snapshot.Sessions[a.Requester.Session].Title != "":
		it.fromChat, it.fromKind, it.from = true, i18n.T("Chat"), snapshot.Sessions[a.Requester.Session].Title
	default:
		it.fromKind, it.from = i18n.T("Oni"), pages.AskerName(a.Requester, names)
	}
	return it
}

// botNames reads what the bots know of a question: who asked, and which
// option its task recommends.
type botNames struct {
	list  []wire.BotSummary
	runs  []wire.BotRun
	tasks map[string]wire.BotQuestion
}

func (b botNames) name(id string) string {
	for _, bot := range b.list {
		if bot.ID == id {
			return bot.Name
		}
	}
	return id
}

// recommended is the option, from 1, the bot's task recommends for the
// question an approval asks; the last when it names none.
func (b botNames) recommended(approval string, count int) int {
	for _, r := range b.runs {
		if r.Approval == approval {
			if q, ok := b.tasks[r.Bot+"/"+r.Task]; ok && q.Recommended >= 1 && q.Recommended <= count {
				return q.Recommended
			}
		}
	}
	return count
}

// botCardItem reads one card a bot left: a report, a proposal, a limit or
// a run that could not go on.
func botCardItem(card *wire.BotCard) item {
	it := item{
		key: "bot:" + card.ID, kind: kindBot, title: card.Title, exact: card.Body, asked: card.Time,
		bot: card.Bot, fromKind: i18n.T("Bot"), from: card.Name, botCard: card,
	}
	if p := card.Proposal; p != nil && p.Schedule != nil {
		when := p.Schedule.Sentence
		if when == "" {
			when = p.Schedule.When.Cron
		}
		it.notes = i18n.Tf("Schedule «%s»: %s. %s It arrives switched off.", p.Schedule.Title, when, p.Schedule.Brief)
	} else if p != nil && p.Bot != nil {
		it.notes = i18n.Tf("A bot called %s. It arrives paused.", p.Bot.Name)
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

// memoryItem reads what memory suggests keeping.
func memoryItem(snapshot state.Snapshot, need *teamsui.Need) item {
	it := item{key: "memory:" + teamsui.NeedKey(*need), kind: kindMemory, need: need, asked: need.At, fromKind: i18n.T("Memory")}
	if len(need.Memories) == 1 {
		it.title, it.from = env.PlainMemory(need.Memories[0].Text), teamsui.SuggestedBy(snapshot, need.Memories[0])
	} else if len(need.Memories) > 1 {
		it.title = i18n.Tf("%d suggestions from %s", len(need.Memories), teamsui.SuggestedFrom(snapshot, need.Memories[0]))
		it.from = teamsui.SuggestedBy(snapshot, need.Memories[0])
	}
	return it
}

// bucket orders the kinds by how soon they run out and how much care they
// need: a risky approval first, then the approvals that expire in a minute
// or two, the questions that wait, what bots ask and tell, and memory.
func (it item) bucket() int {
	switch {
	case it.kind == kindApproval && it.high:
		return 0
	case it.kind == kindApproval:
		return 1
	case it.kind == kindQuestion:
		return 2
	case it.kind == kindBot && it.botCard == nil:
		return 3
	case it.kind == kindBot:
		return 4
	}
	return 5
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

// waitingCard says whether a bot's card still waits on the reader.
func waitingCard(card wire.BotCard) bool {
	return !card.Read && (card.Proposal == nil || card.Proposal.Accepted == "")
}

// botsKnown is what the bots say of their questions and cards.
func botsKnown(e *env.Env) (botNames, []wire.BotCard) {
	bots := e.Client.Bots().Snapshot()
	known := botNames{list: bots.Bots, runs: bots.Runs, tasks: map[string]wire.BotQuestion{}}
	for _, bot := range bots.Bots {
		detail, ok := bots.Detail(bot.ID)
		if !ok {
			continue
		}
		for _, task := range detail.Tasks {
			if task.Question != nil {
				known.tasks[bot.ID+"/"+task.ID] = *task.Question
			}
		}
	}
	return known, bots.Cards
}

// collect gathers everything waiting: Oni's approvals and the bots'
// questions, the chats' open requests, the bots' cards and memory's
// suggestions. It asks a chat with an open request for its record once, to
// know what the request says.
func (p *Page) collect(e *env.Env) []item {
	snapshot := e.Snapshot()
	var items []item
	var names map[string]string
	known, cards := botsKnown(e)
	if p.Oni != nil {
		oni := p.Oni.Snapshot()
		if oni.Phase == conn.Ready || oni.Phase == conn.Lost {
			names = pages.HarnessNames(oni.Harnesses)
			for _, a := range oni.Pending {
				// a bot's question names the option its task recommends, which its bot's record says
				if a.Requester.Bot != "" {
					e.Client.Bots().Want(a.Requester.Bot)
				}
				items = append(items, oniItem(snapshot, names, known, a))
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
	for index := range cards {
		if waitingCard(cards[index]) {
			items = append(items, botCardItem(&cards[index]))
		}
	}
	p.suggestions.Want(e)
	p.memoryNeeds = p.needs.Shown(p.suggestions.Needs())
	for index := range p.memoryNeeds {
		items = append(items, memoryItem(snapshot, &p.memoryNeeds[index]))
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
	for _, card := range e.Client.Bots().Snapshot().Cards {
		if waitingCard(card) {
			count++
		}
	}
	p.suggestions.Want(e)
	return count + p.needs.Open(p.needs.Shown(p.suggestions.Needs()))
}
