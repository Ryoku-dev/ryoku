package env

// BotsPlace is a place in the Bots destination: one of its tabs and what is
// open in it, or the Inbox, which a bot's card links to. Draft opens a new
// thing instead: DraftBot (with Sentence or from Template) or DraftSchedule
// (for Bot).
type BotsPlace struct {
	// Tab is TabBots, TabSchedules, TabRuns or protocol.TabInbox
	Tab string
	// Bot is the open bot and View its tab; Task is a task open on its Work
	// tab
	Bot  string
	View string
	Task string
	// Schedule is the schedule open in an editor, Run the run open beside
	// the ledger
	Schedule string
	Run      string
	Draft    string
	Template string
	// Sentence is what a new bot is for, as typed or asked for elsewhere
	Sentence string
}

// The Bots destination's tabs.
const (
	TabBots      = "bots"
	TabSchedules = "schedules"
	TabRuns      = "runs"
)

// Drafts a Bots page opens in its work pane.
const (
	DraftBot      = "bot"
	DraftSchedule = "schedule"
)

// Views of a bot's page, as BotsPlace.View names them.
const (
	BotOverview  = "overview"
	BotWork      = "work"
	BotSchedules = "schedules"
	BotMind      = "mind"
	BotSettings  = "settings"
	// BotsDreams, as the View of the Bots tab with no bot, shows the list's
	// dreams; with DraftBot it opens the draft on a dream
	BotsDreams = "dreams"
)

// BotsPage is a Bots destination: a page that opens a place.
type BotsPage interface {
	Page
	// Select shows place, which belongs to this page's destination.
	Select(e *Env, place BotsPlace)
}
