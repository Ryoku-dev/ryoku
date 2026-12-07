package wire

import "time"

// Bots are persistent, named agents on this computer. A bot is a folder
// under Oni's data folder (bots/<id>/: bot.json, SOUL.md, MEMORY.md,
// memory/, skills/, tasks.json, schedules.json, runs/ and work/) plus a
// harness, a Shield profile of its own, tasks, schedules and the Kura items
// it may use. A run is an ordinary chat whose harness works in the bot's
// work folder with the bot's preamble as its instructions.
//
// The admin ops are the person's: a caller in a harness session or a
// shield is refused, so a bot cannot widen itself. The one agent op,
// bot.agent, is for a bot's own running harness only: it reports, asks,
// keeps tasks and memory, proposes and hands off.
const (
	// OpBotList lists the bots, live ones first, then the deleted ones
	// still inside their undo window.
	OpBotList = "bot.list"
	// OpBotGet returns one bot with its soul, memory, tasks, schedules,
	// next fires and latest runs.
	OpBotGet = "bot.get"
	// OpBotCreate makes a bot; nothing exists before it.
	OpBotCreate = "bot.create"
	// OpBotUpdate changes a bot's record, soul or memory.
	OpBotUpdate = "bot.update"
	// OpBotPause and OpBotResume stop and restart a bot's schedules and
	// runs; a paused bot's running run is stopped.
	OpBotPause  = "bot.pause"
	OpBotResume = "bot.resume"
	// OpBotDuplicate copies a bot's record, soul, memory, skills and
	// schedules (switched off) into a new bot.
	OpBotDuplicate = "bot.duplicate"
	// OpBotDelete removes a bot; it is kept until its undo window passes.
	OpBotDelete = "bot.delete"
	// OpBotRestore undoes a delete inside the window.
	OpBotRestore = "bot.restore"
	// OpBotExport copies a bot to a folder without history, values or
	// secret-looking files; OpBotImport makes a paused bot from such a
	// folder, its schedules off.
	OpBotExport = "bot.export"
	OpBotImport = "bot.import"
	// OpBotRun starts a run now: a schedule's (skipping its precheck) or
	// one with a text of its own.
	OpBotRun = "bot.run"
	// OpBotRuns lists runs, newest first; OpBotRunGet returns one with its
	// report.
	OpBotRuns   = "bot.runs"
	OpBotRunGet = "bot.run.get"
	// OpBotTaskList, OpBotTaskAdd and OpBotTaskSet read and change a bot's
	// tasks; a change names the version it read.
	OpBotTaskList = "bot.task.list"
	OpBotTaskAdd  = "bot.task.add"
	OpBotTaskSet  = "bot.task.set"
	// The schedule ops. Preview says a schedule in words with its next
	// five fires and writes nothing.
	OpBotScheduleList    = "bot.schedule.list"
	OpBotScheduleCreate  = "bot.schedule.create"
	OpBotScheduleUpdate  = "bot.schedule.update"
	OpBotScheduleDelete  = "bot.schedule.delete"
	OpBotSchedulePreview = "bot.schedule.preview"
	// OpBotInbox lists the bots' Inbox cards that are not questions (those
	// are approvals of kind bot); OpBotInboxDismiss marks one read;
	// OpBotProposalAccept makes what a proposal card proposes.
	OpBotInbox          = "bot.inbox"
	OpBotInboxDismiss   = "bot.inbox.dismiss"
	OpBotProposalAccept = "bot.proposal.accept"
	// OpBotAgent is a bot's own run using `ryoni bot <verb>`.
	OpBotAgent = "bot.agent"
)

// TopicBots names a change to the bots, their runs or their Inbox cards.
const TopicBots = "bots" // data BotsEvent

// Limits a bot's record and schedules keep.
const (
	BotWritableMax    = 16
	BotHiddenMax      = 64
	BotHelpersMax     = 16
	BotKuraMax        = 32
	BotScheduleMin    = 15 * time.Minute
	BotSchedulesOnMax = 20
	BotFailuresMax    = 5
	BotHandoffHops    = 4
	BotOptionsMin     = 2
	BotOptionsMax     = 6
	BotOptionRunes    = 80
	// BotApprovalHours is how long a parked question or approval waits
	// before it counts as no.
	BotApprovalHours = 24
)

// What a bot's tool class may do: ask the person, go ahead, or never.
const (
	BotToolAsk   = "ask"
	BotToolAllow = "allow"
	BotToolOff   = "off"
)

// Bot is bot.json.
type Bot struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Harness string            `json:"harness"`
	Model   string            `json:"model,omitempty"`
	Options map[string]string `json:"options,omitempty"`
	// Mode is how unattended runs treat the harness's own permission
	// requests: read-only, ask (the default: a request parks the run) or
	// auto.
	Mode    string      `json:"mode"`
	Avatar  string      `json:"avatar,omitempty"`
	Paused  bool        `json:"paused,omitempty"`
	Folders []BotFolder `json:"folders"`
	Hidden  []string    `json:"hidden"`
	// Tools gives each tool class ask, allow or off for this bot.
	Tools map[string]string `json:"tools"`
	// Kura are the stored items the bot may use; Kura's own grants name
	// the bot as their requester.
	Kura          []BotSecret `json:"kura"`
	Notify        string      `json:"notify"`
	Budget        BotBudget   `json:"budget"`
	Helpers       []string    `json:"helpers"`
	ApprovalHours int         `json:"approvalHours"`
	// Home is the bot's own chat; it forks like any chat.
	Home    string    `json:"home,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// Notification levels of a bot.
const (
	BotNotifyAll   = "all"
	BotNotifyNeeds = "needs"
	BotNotifyNone  = "none"
)

// BotFolder is a folder the bot reads, or changes when Write is set.
type BotFolder struct {
	Path  string `json:"path"`
	Write bool   `json:"write,omitempty"`
}

// BotSecret is one Kura item the bot may use, by name, for a kind of use
// (http, run or fill).
type BotSecret struct {
	Item string `json:"item"`
	Kind string `json:"kind"`
}

// BotBudget are onid's caps; zero means no cap of that kind.
type BotBudget struct {
	MonthTokens int64 `json:"monthTokens,omitempty"`
	TaskTurns   int   `json:"taskTurns,omitempty"`
	TaskMinutes int   `json:"taskMinutes,omitempty"`
}

// BotSummary is a bot as a list shows it.
type BotSummary struct {
	Bot
	// About is the first paragraph of SOUL.md.
	About   string     `json:"about,omitempty"`
	State   string     `json:"state"`
	NextRun *time.Time `json:"nextRun,omitempty"`
	// Deleted is set on a bot inside its undo window; Purge is when it goes.
	Deleted *time.Time `json:"deleted,omitempty"`
	Purge   *time.Time `json:"purge,omitempty"`
}

// States a bot summary shows.
const (
	BotStateIdle     = "idle"
	BotStateWorking  = "working"
	BotStateNeedsYou = "needs-you"
	BotStatePaused   = "paused"
	BotStateDeleted  = "deleted"
)

// BotListResult is every bot.
type BotListResult struct {
	Bots []BotSummary `json:"bots"`
}

// BotDetail is one bot in full.
type BotDetail struct {
	BotSummary
	Soul      string         `json:"soul"`
	Memory    string         `json:"memory"`
	History   []BotMemoryLog `json:"history"`
	Tasks     []BotTask      `json:"tasks"`
	Schedules []BotSchedule  `json:"schedules"`
	Next      []time.Time    `json:"next"`
	Runs      []BotRun       `json:"runs"`
	// MonthTokens is what the bot's runs used this calendar month.
	MonthTokens int64 `json:"monthTokens"`
}

// BotMemoryLog is one change of MEMORY.md.
type BotMemoryLog struct {
	Time time.Time `json:"time"`
	Kind string    `json:"kind"` // added, forgot or edited
	Line string    `json:"line,omitempty"`
	Run  string    `json:"run,omitempty"`
}

// BotCreateArgs make a bot. Name is required; Soul is SOUL.md's text.
type BotCreateArgs struct {
	Name    string `json:"name"`
	Harness string `json:"harness,omitempty"`
	Model   string `json:"model,omitempty"`
	Mode    string `json:"mode,omitempty"`
	Avatar  string `json:"avatar,omitempty"`
	Soul    string `json:"soul,omitempty"`
}

// BotUpdateArgs change what they set.
type BotUpdateArgs struct {
	ID            string             `json:"id"`
	Name          *string            `json:"name,omitempty"`
	Harness       *string            `json:"harness,omitempty"`
	Model         *string            `json:"model,omitempty"`
	Options       *map[string]string `json:"options,omitempty"`
	Mode          *string            `json:"mode,omitempty"`
	Avatar        *string            `json:"avatar,omitempty"`
	Folders       *[]BotFolder       `json:"folders,omitempty"`
	Hidden        *[]string          `json:"hidden,omitempty"`
	Tools         *map[string]string `json:"tools,omitempty"`
	Kura          *[]BotSecret       `json:"kura,omitempty"`
	Notify        *string            `json:"notify,omitempty"`
	Budget        *BotBudget         `json:"budget,omitempty"`
	Helpers       *[]string          `json:"helpers,omitempty"`
	ApprovalHours *int               `json:"approvalHours,omitempty"`
	Soul          *string            `json:"soul,omitempty"`
	Memory        *string            `json:"memory,omitempty"`
}

// BotDuplicateArgs copy bot ID as Name.
type BotDuplicateArgs struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// BotDeleted says until when a delete can be undone.
type BotDeleted struct {
	ID    string    `json:"id"`
	Purge time.Time `json:"purge"`
}

// BotExportArgs copy bot ID into Dir, which must not exist yet.
type BotExportArgs struct {
	ID  string `json:"id"`
	Dir string `json:"dir"`
}

// BotExported is what an export wrote and what it left out.
type BotExported struct {
	Dir     string   `json:"dir"`
	Skipped []string `json:"skipped"`
}

// BotImportArgs make a bot from an exported folder.
type BotImportArgs struct {
	Dir  string `json:"dir"`
	Name string `json:"name,omitempty"`
}

// BotRunArgs start a run now: a schedule's, or Text as its brief.
type BotRunArgs struct {
	ID       string `json:"id"`
	Schedule string `json:"schedule,omitempty"`
	Text     string `json:"text,omitempty"`
}

// BotRun is one run of a bot.
type BotRun struct {
	ID       string `json:"id"`
	Bot      string `json:"bot"`
	Schedule string `json:"schedule,omitempty"`
	// Instant is the schedule occurrence the run is for; zero for a run
	// nothing scheduled.
	Instant time.Time `json:"instant,omitzero"`
	Trigger string    `json:"trigger"`
	Task    string    `json:"task,omitempty"`
	Status  string    `json:"status"`
	Reason  string    `json:"reason,omitempty"`
	Chat    string    `json:"chat,omitempty"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
	// Duration is in milliseconds.
	Duration int64      `json:"duration"`
	Tokens   int64      `json:"tokens"`
	Turns    int        `json:"turns"`
	Report   *BotReport `json:"report,omitempty"`
	// Approval is the waiting question or permission of a parked run;
	// Expires is when it counts as no.
	Approval string     `json:"approval,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"`
}

// Run triggers and statuses.
const (
	BotTriggerSchedule = "schedule"
	BotTriggerManual   = "manual"
	BotTriggerHandoff  = "handoff"

	BotRunRunning = "running"
	BotRunParked  = "parked"
	BotRunDone    = "done"
	BotRunQuiet   = "quiet"
	BotRunSkipped = "skipped"
	BotRunBlocked = "blocked"
	BotRunFailed  = "failed"
	BotRunStopped = "stopped"
)

// BotReport is what a run says it did.
type BotReport struct {
	Title string   `json:"title"`
	Body  string   `json:"body"`
	Files []string `json:"files,omitempty"`
	Quiet bool     `json:"quiet,omitempty"`
}

// BotRunsArgs filter the runs: one bot when ID is set, Limit 0 means 50.
type BotRunsArgs struct {
	ID     string `json:"id,omitempty"`
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// BotRunsResult is runs, newest first.
type BotRunsResult struct {
	Runs []BotRun `json:"runs"`
}

// BotRunRef names one run of one bot.
type BotRunRef struct {
	ID  string `json:"id"`
	Run string `json:"run"`
}

// BotTask is one deliverable or decision of a bot.
type BotTask struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	Brief     string       `json:"brief,omitempty"`
	DoneMeans string       `json:"doneMeans,omitempty"`
	Status    string       `json:"status"`
	Origin    string       `json:"origin"`
	Parent    string       `json:"parent,omitempty"`
	Hops      int          `json:"hops,omitempty"`
	Question  *BotQuestion `json:"question,omitempty"`
	Waiting   *BotWaiting  `json:"waiting,omitempty"`
	Notes     []BotNote    `json:"notes,omitempty"`
	Runs      []string     `json:"runs,omitempty"`
	Version   int          `json:"version"`
	Created   time.Time    `json:"created"`
	Updated   time.Time    `json:"updated"`
}

// Task statuses and origins.
const (
	BotTaskReady    = "ready"
	BotTaskWorking  = "working"
	BotTaskWaiting  = "waiting"
	BotTaskNeedsYou = "needs-you"
	BotTaskDone     = "done"
	BotTaskBlocked  = "blocked"
	BotTaskStopped  = "stopped"

	BotOriginYou      = "you"
	BotOriginSchedule = "schedule"
	BotOriginBot      = "bot"
	BotOriginHelper   = "helper"
)

// BotQuestion is what a task waits on the person for.
type BotQuestion struct {
	Ask         string   `json:"ask"`
	Options     []string `json:"options,omitempty"`
	Recommended int      `json:"recommended,omitempty"`
	// Answer is the option chosen, or the note given, once answered.
	Answer string `json:"answer,omitempty"`
}

// BotWaiting is what a waiting task waits on and what wakes it.
type BotWaiting struct {
	On    string `json:"on"`
	Wakes string `json:"wakes"`
}

// BotNote is one line of a task's activity.
type BotNote struct {
	Time time.Time `json:"time"`
	By   string    `json:"by"`
	Text string    `json:"text"`
}

// BotTaskListResult is a bot's tasks, newest first.
type BotTaskListResult struct {
	Tasks []BotTask `json:"tasks"`
}

// BotTaskAddArgs add a task the person gives.
type BotTaskAddArgs struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Brief     string `json:"brief,omitempty"`
	DoneMeans string `json:"doneMeans,omitempty"`
}

// BotTaskSetArgs change task Task of bot ID read at Version.
type BotTaskSetArgs struct {
	ID      string  `json:"id"`
	Task    string  `json:"task"`
	Version int     `json:"version"`
	Status  *string `json:"status,omitempty"`
	Title   *string `json:"title,omitempty"`
	Brief   *string `json:"brief,omitempty"`
	Note    string  `json:"note,omitempty"`
}

// BotSchedule is one schedule of a bot.
type BotSchedule struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Brief string  `json:"brief"`
	When  BotWhen `json:"when"`
	// Precheck runs inside the bot's Shield first; exit 0 lets the run go.
	Precheck *BotPrecheck `json:"precheck,omitempty"`
	// Missed is skip or once; Grace bounds how late once still runs.
	Missed       string `json:"missed"`
	GraceMinutes int    `json:"graceMinutes,omitempty"`
	// Overlap is skip or queue when the last run is still going.
	Overlap string `json:"overlap"`
	// RunsIn is new (a fresh chat each run) or chat (the bot's own chat).
	RunsIn string `json:"runsIn"`
	// Report is inbox, inbox-if-changed or files-only.
	Report      string     `json:"report"`
	Enabled     bool       `json:"enabled"`
	Failures    int        `json:"failures"`
	QuietStreak int        `json:"quietStreak"`
	LastRun     string     `json:"lastRun,omitempty"`
	LastStatus  string     `json:"lastStatus,omitempty"`
	NextRun     *time.Time `json:"nextRun,omitempty"`
	Sentence    string     `json:"sentence"`
	// Checked is when onid last looked for its due fires.
	Checked time.Time `json:"checked,omitzero"`
	// Queued is an occurrence waiting for the running one to end.
	Queued *time.Time `json:"queued,omitempty"`
	// ReportHash tells inbox-if-changed whether a report says anything new.
	ReportHash string    `json:"reportHash,omitempty"`
	Created    time.Time `json:"created"`
}

// BotWhen is when a schedule fires: Kind cron (Cron, five fields), once (At)
// or manual (only Run now).
type BotWhen struct {
	Kind string    `json:"kind"`
	Cron string    `json:"cron,omitempty"`
	At   time.Time `json:"at,omitzero"`
}

// Schedule kinds and policies.
const (
	BotWhenCron   = "cron"
	BotWhenOnce   = "once"
	BotWhenManual = "manual"

	BotMissedSkip = "skip"
	BotMissedOnce = "once"

	BotOverlapSkip  = "skip"
	BotOverlapQueue = "queue"

	BotRunsInNew  = "new"
	BotRunsInChat = "chat"

	BotReportInbox   = "inbox"
	BotReportChanged = "inbox-if-changed"
	BotReportFiles   = "files-only"
)

// BotPrecheck is a command and how long it may take, in seconds (0 is 60).
type BotPrecheck struct {
	Command  string `json:"command"`
	TimeoutS int    `json:"timeoutS,omitempty"`
}

// BotScheduleListArgs list one bot's schedules, or every bot's.
type BotScheduleListArgs struct {
	ID string `json:"id,omitempty"`
}

// BotScheduleListResult is schedules with their bot.
type BotScheduleListResult struct {
	Schedules []BotScheduleOf `json:"schedules"`
}

// BotScheduleOf is a schedule and the bot it belongs to.
type BotScheduleOf struct {
	Bot string `json:"bot"`
	BotSchedule
}

// BotSchedulePutArgs create or update schedule Schedule of bot ID.
type BotSchedulePutArgs struct {
	ID       string      `json:"id"`
	Schedule BotSchedule `json:"schedule"`
}

// BotScheduleRef names one schedule.
type BotScheduleRef struct {
	ID       string `json:"id"`
	Schedule string `json:"schedule"`
}

// BotPreviewArgs ask what When means.
type BotPreviewArgs struct {
	When BotWhen `json:"when"`
}

// BotPreview says a schedule in words with its next fires, or why it is
// not one.
type BotPreview struct {
	Sentence string      `json:"sentence,omitempty"`
	Next     []time.Time `json:"next"`
	Error    string      `json:"error,omitempty"`
}

// BotCard is one Inbox card from a bot that is not a question.
type BotCard struct {
	ID    string    `json:"id"`
	Bot   string    `json:"bot"`
	Name  string    `json:"name"`
	Kind  string    `json:"kind"`
	Title string    `json:"title"`
	Body  string    `json:"body,omitempty"`
	Run   string    `json:"run,omitempty"`
	Task  string    `json:"task,omitempty"`
	Time  time.Time `json:"time"`
	Read  bool      `json:"read,omitempty"`
	// Proposal is what a proposal card would make once accepted.
	Proposal *BotProposal `json:"proposal,omitempty"`
}

// Card kinds.
const (
	BotCardReport   = "report"
	BotCardProposal = "proposal"
	BotCardBlocked  = "blocked"
	BotCardLimit    = "limit"
)

// BotProposal is a schedule or a bot a run proposes; the person decides.
type BotProposal struct {
	Kind     string         `json:"kind"` // schedule or bot
	Schedule *BotSchedule   `json:"schedule,omitempty"`
	Bot      *BotCreateArgs `json:"bot,omitempty"`
	Accepted string         `json:"accepted,omitempty"`
}

// BotInboxResult is the cards, newest first.
type BotInboxResult struct {
	Cards []BotCard `json:"cards"`
}

// BotsEvent says which bot changed and how many unread cards wait.
type BotsEvent struct {
	Bot    string `json:"bot,omitempty"`
	Unread int    `json:"unread"`
}

// BotAgentArgs are `ryoni bot <verb> [args...]` from a bot's run; Text is
// what came after "--" or on standard input.
type BotAgentArgs struct {
	Verb string   `json:"verb"`
	Args []string `json:"args"`
	Text string   `json:"text,omitempty"`
}

// BotAgentResult is what a verb did; Next says what the bot does now.
type BotAgentResult struct {
	OK    bool      `json:"ok"`
	Next  string    `json:"next,omitempty"`
	Task  *BotTask  `json:"task,omitempty"`
	Tasks []BotTask `json:"tasks,omitempty"`
	Card  *BotCard  `json:"card,omitempty"`
	Run   *BotRun   `json:"run,omitempty"`
}
