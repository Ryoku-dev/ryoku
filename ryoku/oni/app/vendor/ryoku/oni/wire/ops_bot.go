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
	// OpBotRunStop stops a running or parked run and its harness; the run
	// ends stopped and its task goes back to how it was, to be retried.
	OpBotRunStop = "bot.run.stop"
	// OpBotTaskList, OpBotTaskAdd and OpBotTaskSet read and change a bot's
	// tasks; a change names the version it read.
	OpBotTaskList = "bot.task.list"
	OpBotTaskAdd  = "bot.task.add"
	OpBotTaskSet  = "bot.task.set"
	// OpBotTaskClear removes a bot's finished tasks (done or stopped);
	// their runs stay.
	OpBotTaskClear = "bot.task.clear"
	// OpBotSettings reads what every bot shares; OpBotSettingsSet replaces
	// it.
	OpBotSettings    = "bot.settings"
	OpBotSettingsSet = "bot.settings.set"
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
	// OpBotTemplates lists the bots Oni offers to start from; a template
	// names its schedules, which arrive switched off.
	OpBotTemplates = "bot.templates"
	// OpBotMemoryAdd and OpBotMemoryForget are the person adding or
	// removing one fact; OpBotMemoryUndo undoes one listed change of
	// MEMORY.md, a bot's own included.
	OpBotMemoryAdd    = "bot.memory.add"
	OpBotMemoryForget = "bot.memory.forget"
	OpBotMemoryUndo   = "bot.memory.undo"
	// The skill ops list a bot's skills, switch one on or off, add one
	// from a folder (copied, never linked) and remove one.
	OpBotSkillList   = "bot.skill.list"
	OpBotSkillSet    = "bot.skill.set"
	OpBotSkillAdd    = "bot.skill.add"
	OpBotSkillRemove = "bot.skill.remove"
	// OpBotGrants lists the Kura grants whose requester is the bot, made
	// ahead by the person in Kura or left by an answer; OpBotGrantRevoke
	// takes one back.
	OpBotGrants      = "bot.grants.list"
	OpBotGrantRevoke = "bot.grants.revoke"
	// OpBotScheduleSecret gives a webhook schedule a new secret, shown
	// once; the old one stops working.
	OpBotScheduleSecret = "bot.schedule.secret"
	// OpBotDreamCreate starts a dream: a manager bot with a dream task
	// that hires the helpers it needs inside the dream's folder and
	// budget and presents what it built. OpBotDreamAnswer accepts the
	// presentation or sends notes; OpBotDreamResume starts its manager
	// again on a dream whose run ended.
	OpBotDreamCreate = "bot.dream.create"
	OpBotDreamAnswer = "bot.dream.answer"
	OpBotDreamResume = "bot.dream.resume"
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
	// BotWarnPercent is a budget's warning level unless the bot sets one.
	BotWarnPercent = 80
	// BotRunningMax bounds the tasks a bot works at once; a bot works one
	// unless it says more.
	BotRunningMax = 4
	// BotHiresMax bounds the helpers a dream's manager has hired at once.
	BotHiresMax = 8
	// BotSkillsMax bounds a bot's skills; BotSkillBytes one skill folder.
	BotSkillsMax  = 64
	BotSkillBytes = 1 << 20
	// BotHookPort is the loopback port the shell listens on while a
	// webhook schedule is on; BotHookBytes bounds one payload and
	// BotHookHeader names the header that carries its secret.
	BotHookPort   = 47615
	BotHookBytes  = 200 << 10
	BotHookHeader = "X-Oni-Secret"
	// BotJitterMax is how far after the hour a schedule that fires on the
	// hour actually starts: a fixed spread per schedule, so that bots do
	// not all start in the same second.
	BotJitterMax = 60 * time.Second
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
	// Running is how many tasks the bot works at once, 1 to 4; a run
	// over it waits as queued until one ends. 0 reads as 1.
	Running int `json:"running"`
	// Home is the bot's own chat; it forks like any chat.
	Home string `json:"home,omitempty"`
	// Template is the template the bot started from, if any.
	Template string `json:"template,omitempty"`
	// Manager marks a bot that runs dreams; HiredBy names the manager
	// that hired this bot for a dream, which also releases it.
	Manager bool   `json:"manager,omitempty"`
	HiredBy string `json:"hiredBy,omitempty"`
	// SkillsOff are the skills in skills/ the person switched off.
	SkillsOff []string `json:"skillsOff"`
	// Quiet holds the bot's desktop notifications during these hours;
	// runs go on, and what was held is shown when they end.
	Quiet   *BotQuiet `json:"quiet,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// BotQuiet are quiet hours, From to To in the computer's zone as HH:MM; a
// From after To runs over midnight.
type BotQuiet struct {
	From string `json:"from"`
	To   string `json:"to"`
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
	// WarnPercent is how much of MonthTokens is used when an Inbox limit
	// card says so, 1 to 100; 0 reads as BotWarnPercent.
	WarnPercent int `json:"warnPercent,omitempty"`
	TaskTurns   int `json:"taskTurns,omitempty"`
	TaskMinutes int `json:"taskMinutes,omitempty"`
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
	// Spend is this month's tokens by schedule and by task.
	Spend BotSpend `json:"spend"`
	// Steps are what the bot lacks to work, most blocking first, at most
	// four.
	Steps []BotStep `json:"steps"`
}

// BotMemoryLog is one change of MEMORY.md. By is "bot" (its run's verb or
// a change its run made to the file itself, which Oni lists), "you" or
// "oni" (a line a run took out without `bot forget`, put back). A change
// that names a Line can be undone once.
type BotMemoryLog struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
	// Kind is added, forgot, edited, restored or undone.
	Kind string `json:"kind"`
	By   string `json:"by,omitempty"`
	Line string `json:"line,omitempty"`
	// Raw is the whole line as MEMORY.md has it, date and mark included.
	Raw  string `json:"raw,omitempty"`
	Run  string `json:"run,omitempty"`
	Undo bool   `json:"undo,omitempty"`
	// Undone is when the change was undone; Of names the change an undone
	// entry undid.
	Undone *time.Time `json:"undone,omitempty"`
	Of     string     `json:"of,omitempty"`
}

// BotMemoryArgs add or remove one fact of bot ID's memory.
type BotMemoryArgs struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// BotMemoryUndoArgs undo change Entry of bot ID's memory.
type BotMemoryUndoArgs struct {
	ID    string `json:"id"`
	Entry string `json:"entry"`
}

// BotMemoryResult is a bot's memory and its changes, newest first.
type BotMemoryResult struct {
	Memory  string         `json:"memory"`
	History []BotMemoryLog `json:"history"`
}

// BotCreateArgs make a bot. Name is required; Soul is SOUL.md's text.
// Template starts from one of bot.templates: its soul, mode and tool
// classes where the args leave them empty, and its schedules, off.
type BotCreateArgs struct {
	Name     string `json:"name"`
	Harness  string `json:"harness,omitempty"`
	Model    string `json:"model,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
	Soul     string `json:"soul,omitempty"`
	Template string `json:"template,omitempty"`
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
	Running       *int               `json:"running,omitempty"`
	Soul          *string            `json:"soul,omitempty"`
	Memory        *string            `json:"memory,omitempty"`
	// Quiet sets quiet hours; one with an empty From and To clears them.
	Quiet *BotQuiet `json:"quiet,omitempty"`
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
	// Event names what started an event run: webhook, or a source and
	// its change such as "battery low".
	Event string `json:"event,omitempty"`
}

// Run triggers and statuses.
const (
	BotTriggerSchedule = "schedule"
	BotTriggerManual   = "manual"
	BotTriggerHandoff  = "handoff"
	BotTriggerEvent    = "event"
	BotTriggerDream    = "dream"

	BotRunRunning = "running"
	BotRunParked  = "parked"
	BotRunDone    = "done"
	BotRunQuiet   = "quiet"
	BotRunSkipped = "skipped"
	BotRunBlocked = "blocked"
	BotRunFailed  = "failed"
	BotRunStopped = "stopped"
	// BotRunQueued is a run that waits for one of its bot's runs to end,
	// since the bot works only Running tasks at once.
	BotRunQueued = "queued"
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
	ID        string `json:"id"`
	Title     string `json:"title"`
	Brief     string `json:"brief,omitempty"`
	DoneMeans string `json:"doneMeans,omitempty"`
	Status    string `json:"status"`
	Origin    string `json:"origin"`
	Parent    string `json:"parent,omitempty"`
	Hops      int    `json:"hops,omitempty"`
	// Kind is "" for a task and dream for a dream, which Dream describes.
	Kind     string       `json:"kind,omitempty"`
	Dream    *BotDream    `json:"dream,omitempty"`
	Question *BotQuestion `json:"question,omitempty"`
	Waiting  *BotWaiting  `json:"waiting,omitempty"`
	Notes    []BotNote    `json:"notes,omitempty"`
	Runs     []string     `json:"runs,omitempty"`
	Version  int          `json:"version"`
	Created  time.Time    `json:"created"`
	Updated  time.Time    `json:"updated"`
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
	BotOriginTrigger  = "trigger"
	BotOriginDream    = "dream"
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

// BotWhen is when a schedule fires: Kind cron (Cron, five fields), once
// (At), manual (only Run now) or event (Event).
type BotWhen struct {
	Kind  string    `json:"kind"`
	Cron  string    `json:"cron,omitempty"`
	At    time.Time `json:"at,omitzero"`
	Event *BotEvent `json:"event,omitempty"`
}

// BotEvent is what starts an event schedule: a webhook call, or a change
// the shell sees on this computer.
//
//	webhook  a POST to URL with the schedule's secret in the X-Oni-Secret
//	         header; Match, when set, is a regular expression the payload
//	         must match
//	battery  On plugged, unplugged or low (the charge falls below Below
//	         percent, 20 when unset, while on battery)
//	network  On online or offline
//	usb      On added or removed
//	session  On locked, unlocked or login (the first start of the shell
//	         in a login)
//
// What came with the event goes into the run as data, marked untrusted.
// An event run starts at most every 15 minutes per schedule; events in
// between are dropped.
type BotEvent struct {
	Source string `json:"source"`
	On     string `json:"on,omitempty"`
	Below  int    `json:"below,omitempty"`
	Match  string `json:"match,omitempty"`
	// Hook and URL are Oni's for a webhook schedule; SecretHash is the
	// SHA-256 of its secret, which Oni never keeps. Secret is filled
	// only in the answer that made the secret.
	Hook       string `json:"hook,omitempty"`
	URL        string `json:"url,omitempty"`
	SecretHash string `json:"secretHash,omitempty"`
	Secret     string `json:"secret,omitempty"`
}

// Event sources and changes.
const (
	BotEventWebhook = "webhook"
	BotEventBattery = "battery"
	BotEventNetwork = "network"
	BotEventUSB     = "usb"
	BotEventSession = "session"

	BotOnPlugged   = "plugged"
	BotOnUnplugged = "unplugged"
	BotOnLow       = "low"
	BotOnOnline    = "online"
	BotOnOffline   = "offline"
	BotOnAdded     = "added"
	BotOnRemoved   = "removed"
	BotOnLocked    = "locked"
	BotOnUnlocked  = "unlocked"
	BotOnLogin     = "login"

	// BotLowDefault is the battery level a low event fires under when
	// Below is unset.
	BotLowDefault = 20
)

// Schedule kinds and policies.
const (
	BotWhenCron   = "cron"
	BotWhenOnce   = "once"
	BotWhenManual = "manual"
	BotWhenEvent  = "event"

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

// BotTemplate is a bot to start from, in Ryoni's own words. Its schedules
// arrive switched off; nothing runs until the person turns one on.
type BotTemplate struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about"`
	Soul  string `json:"soul"`
	Mode  string `json:"mode"`
	// Tools are the tool classes it needs; the others ask.
	Tools     map[string]string `json:"tools"`
	Schedules []BotSchedule     `json:"schedules"`
	// Needs says what the person gives it after creating it, such as a
	// folder to watch; empty when it needs nothing.
	Needs string `json:"needs,omitempty"`
}

// BotTemplatesResult is every template.
type BotTemplatesResult struct {
	Templates []BotTemplate `json:"templates"`
}

// BotSkill is one folder of a bot's skills/.
type BotSkill struct {
	Name    string `json:"name"`
	About   string `json:"about,omitempty"`
	Enabled bool   `json:"enabled"`
	Bytes   int64  `json:"bytes"`
}

// BotSkillListResult is a bot's skills by name.
type BotSkillListResult struct {
	Skills []BotSkill `json:"skills"`
}

// BotSkillSetArgs switch skill Name of bot ID on or off.
type BotSkillSetArgs struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

// BotSkillAddArgs copy the skill in folder Dir (a SKILL.md and what it
// uses) into bot ID's skills, as Name or the folder's own name.
type BotSkillAddArgs struct {
	ID   string `json:"id"`
	Dir  string `json:"dir"`
	Name string `json:"name,omitempty"`
}

// BotSkillRef names one skill of one bot.
type BotSkillRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BotGrantsResult is the Kura grants a bot holds; Locked says Kura is
// locked, so they cannot be read now.
type BotGrantsResult struct {
	Locked bool        `json:"locked"`
	Grants []KuraGrant `json:"grants"`
}

// BotGrantRef names one grant of one bot.
type BotGrantRef struct {
	ID    string `json:"id"`
	Grant string `json:"grant"`
}

// BotHookSecret is a webhook schedule's new secret, shown this once, with
// where and how to send to it.
type BotHookSecret struct {
	URL    string `json:"url"`
	Header string `json:"header"`
	Secret string `json:"secret"`
}

// Dream phases, in the order a dream usually moves through them; the
// manager says which one it is in, presenting waits for the person and
// done is set only when the person accepts.
const (
	BotDreamInterviewing = "interviewing"
	BotDreamDesigning    = "designing"
	BotDreamPlanning     = "planning"
	BotDreamBuilding     = "building"
	BotDreamTesting      = "testing"
	BotDreamPresenting   = "presenting"
	BotDreamDone         = "done"

	BotDreamAccepted = "accepted"
	BotDreamNotes    = "notes"
)

// BotDream is what makes a task a dream: a standing objective the person
// gave a manager bot, which hires the helpers it needs inside the dream's
// folder and budget, without asking, and works until what it built is
// presented and accepted. A dream asks the person only about the design
// and the task.
type BotDream struct {
	Statement string `json:"statement"`
	Brief     string `json:"brief,omitempty"`
	Phase     string `json:"phase"`
	Summary   string `json:"summary,omitempty"`
	// Folder is the dream's own folder: the manager and its hires change
	// files there and nowhere else they were not given.
	Folder       string           `json:"folder"`
	Hires        []BotHire        `json:"hires"`
	Rounds       int              `json:"rounds,omitempty"`
	Presentation *BotPresentation `json:"presentation,omitempty"`
	Started      time.Time        `json:"started"`
	Done         *time.Time       `json:"done,omitempty"`
}

// BotHire is a helper a dream's manager hired: a bot the person listed as
// its helper, or a new one made for the dream (New), which is removed
// when released.
type BotHire struct {
	Bot      string     `json:"bot"`
	Name     string     `json:"name"`
	Title    string     `json:"title,omitempty"`
	Why      string     `json:"why"`
	New      bool       `json:"new,omitempty"`
	Hired    time.Time  `json:"hired"`
	Released *time.Time `json:"released,omitempty"`
}

// BotPresentation is the manager's hand-over: what was built, how to use
// it, the evidence it works and the files to look at. Verdict and Note
// are the person's answer.
type BotPresentation struct {
	Title   string    `json:"title"`
	Body    string    `json:"body"`
	Tests   string    `json:"tests,omitempty"`
	Files   []string  `json:"files,omitempty"`
	Sources []string  `json:"sources,omitempty"`
	At      time.Time `json:"at"`
	Verdict string    `json:"verdict,omitempty"`
	Note    string    `json:"note,omitempty"`
}

// BotDreamCreateArgs start a dream. Bot names an existing bot to manage
// it; otherwise a manager bot called Name (or after the statement) is
// made on Harness and Model. Folder is the dream's folder, a new one
// under ~/Dreams when empty; MonthTokens caps the manager and its hires
// together, 0 for no cap.
type BotDreamCreateArgs struct {
	Statement   string `json:"statement"`
	Bot         string `json:"bot,omitempty"`
	Name        string `json:"name,omitempty"`
	Harness     string `json:"harness,omitempty"`
	Model       string `json:"model,omitempty"`
	Folder      string `json:"folder,omitempty"`
	MonthTokens int64  `json:"monthTokens,omitempty"`
}

// BotDreamResult is a started dream: its manager, its task and the run.
type BotDreamResult struct {
	Bot  Bot     `json:"bot"`
	Task BotTask `json:"task"`
	Run  BotRun  `json:"run"`
}

// BotDreamAnswerArgs answer the presentation of dream Task of bot ID:
// accepted ends it, notes send the manager back to work with Note.
type BotDreamAnswerArgs struct {
	ID      string `json:"id"`
	Task    string `json:"task"`
	Verdict string `json:"verdict"`
	Note    string `json:"note,omitempty"`
}

// BotTaskRef names one task of one bot.
type BotTaskRef struct {
	ID   string `json:"id"`
	Task string `json:"task"`
}

// BotSpend is a calendar month of a bot's tokens against its cap: Cap and
// WarnPercent are the limit that holds the bot (a dream's for its manager
// and hires, where Tokens counts them all), Schedules and Tasks the bot's
// own runs, heaviest first. A schedule ID of "" is the runs no schedule
// started.
type BotSpend struct {
	Month       string          `json:"month"`
	Tokens      int64           `json:"tokens"`
	Cap         int64           `json:"cap"`
	WarnPercent int             `json:"warnPercent"`
	Schedules   []BotNamedSpend `json:"schedules"`
	Tasks       []BotNamedSpend `json:"tasks"`
}

// BotNamedSpend is the tokens and runs of one schedule or task.
type BotNamedSpend struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Tokens int64  `json:"tokens"`
	Runs   int    `json:"runs"`
}

// BotStep is one thing a bot lacks to work, in a line, with the one
// action that gives it. Key names it for as long as it stands (so the app
// can keep a hidden step hidden); Subject is the schedule or folder it is
// about.
type BotStep struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Line    string `json:"line"`
	Action  string `json:"action"`
	Subject string `json:"subject,omitempty"`
}

// Kinds of next step.
const (
	BotStepHarness  = "harness"
	BotStepKura     = "kura"
	BotStepFolder   = "folder"
	BotStepPaused   = "paused"
	BotStepBudget   = "budget"
	BotStepFirst    = "first"
	BotStepSchedule = "schedule"
)

// BotTaskClearResult says how many finished tasks went.
type BotTaskClearResult struct {
	Removed int `json:"removed"`
}

// BotSettings are what every bot shares.
type BotSettings struct {
	// Paused holds every bot whatever its own pause says: no run starts,
	// no schedule fires and no event is watched. Setting it stops the runs
	// going and the ones queued.
	Paused bool `json:"paused"`
	// MaxRunning is how many runs work at once across all bots, 1 to
	// BotMaxRunningMax; a run over it waits as queued.
	MaxRunning int `json:"maxRunning"`
	// KeepDays is how long an ended run is kept, 1 to BotKeepDaysMax, or 0
	// for as long as the 500 newest of a bot; runs of this calendar month
	// stay whatever it says, since its tokens count them.
	KeepDays int `json:"keepDays"`
	// Wake lets the shell start onid for a bot: its schedule timer and its
	// event watches. Off, bots run only while onid runs for something else.
	Wake bool `json:"wake"`
	// Hidden are paths every bot sees as empty, beside its own hidden
	// ones, written "~/..." or absolute; at most BotHiddenMax.
	Hidden []string `json:"hidden"`
	// Defaults are what a new bot starts with when it says nothing else.
	Defaults BotDefaults `json:"defaults"`
}

// BotDefaults are what a new bot starts with.
type BotDefaults struct {
	// Mode is a chat mode; Notify is all, needs or none.
	Mode   string `json:"mode"`
	Notify string `json:"notify"`
	// MonthTokens is 0 for no limit; WarnPercent is 1 to 100.
	MonthTokens   int64 `json:"monthTokens"`
	WarnPercent   int   `json:"warnPercent"`
	ApprovalHours int   `json:"approvalHours"`
}

// Bounds and defaults of the bot settings.
const (
	BotMaxRunningDefault = 2
	BotMaxRunningMax     = 16
	BotKeepDaysDefault   = 30
	BotKeepDaysMax       = 3650
)
